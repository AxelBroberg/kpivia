// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package sso

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/beevik/etree"
	"github.com/crewjam/saml"

	"github.com/AxelBroberg/kpivia/internal/sso/samltest"
)

const (
	testIDP       = "https://idp.example.test/entity"
	testRequestID = "id-request-1"
)

type memReplay struct {
	mu   sync.Mutex
	seen map[string]bool
}

func (m *memReplay) Consume(id string, _ time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.seen == nil {
		m.seen = map[string]bool{}
	}
	if m.seen[id] {
		return saml.ErrAssertionReplayed
	}
	m.seen[id] = true
	return nil
}

type samlEnv struct {
	t      *testing.T
	svc    *Service
	key    *samltest.Key
	p      SAMLProvider
	replay *memReplay
}

func newSAMLEnv(t *testing.T) *samlEnv {
	t.Helper()
	key := samltest.NewKey(t)
	cert, err := ParseCertificate(key.PEM())
	if err != nil {
		t.Fatal(err)
	}
	return &samlEnv{
		t: t, key: key, replay: &memReplay{},
		svc: &Service{publicURL: "https://kpivia.example.test"},
		p: SAMLProvider{
			Name: "Test", IDPEntityID: testIDP, SSOURL: "https://idp.example.test/sso", Certificates: []SAMLCertificate{cert},
			NameIDFormat: NameIDUnspecified, Enabled: true,
		},
	}
}

// params is a valid response for the environment; tests change one field.
func (e *samlEnv) params() samltest.Params {
	return samltest.Params{
		Key: e.key, IDPEntityID: testIDP, Audience: e.svc.SPEntityID(), Destination: e.svc.ACSURL(), Recipient: e.svc.ACSURL(),
		InResponseTo: testRequestID, NameID: "sub-1", NameIDFormat: samltest.FormatPersistent,
		Attributes: []samltest.Attr{{Name: samltest.AttrEmail, Values: []string{"ada@example.com"}}},
	}
}

func (e *samlEnv) verify(doc []byte) (*saml.Assertion, error) {
	return e.svc.verifySAML(e.p, doc, testRequestID, e.replay)
}

func (e *samlEnv) mustVerify(doc []byte) *saml.Assertion {
	e.t.Helper()
	a, err := e.verify(doc)
	if err != nil {
		e.t.Fatalf("valid response refused: %v", err)
	}
	return a
}

func (e *samlEnv) mustRefuse(what string, doc []byte, want error) {
	e.t.Helper()
	_, err := e.verify(doc)
	if err == nil {
		e.t.Fatalf("%s: accepted", what)
	}
	if want != nil && !errors.Is(err, want) {
		e.t.Fatalf("%s: refused for another reason: %v", what, err)
	}
}

func TestSAMLValidResponses(t *testing.T) {
	for name, mode := range map[string]samltest.Sign{"assertion": samltest.SignAssertion, "response": samltest.SignResponse, "both": samltest.SignBoth} {
		t.Run(name, func(t *testing.T) {
			e := newSAMLEnv(t)
			p := e.params()
			p.Sign = mode
			a := e.mustVerify(samltest.Build(t, p))
			id, err := MapAssertion(e.p, a)
			if err != nil || id.Subject != "sub-1" || id.Email != "ada@example.com" {
				t.Fatalf("identity %+v, %v", id, err)
			}
		})
	}
}

func TestSAMLRejectsUnsignedAndForeignSignatures(t *testing.T) {
	e := newSAMLEnv(t)
	p := e.params()
	p.Sign = samltest.SignNone
	e.mustRefuse("unsigned", samltest.Build(t, p), nil)

	// Signed by a key that is not configured, with its own certificate in the
	// message: the message's certificate is never trusted.
	p = e.params()
	p.Key = samltest.NewKey(t)
	e.mustRefuse("unknown key", samltest.Build(t, p), saml.ErrInvalidSignature)
	p.Sign = samltest.SignResponse
	e.mustRefuse("unknown key on response", samltest.Build(t, p), saml.ErrInvalidSignature)
}

func TestSAMLRejectsTampering(t *testing.T) {
	e := newSAMLEnv(t)
	for _, mode := range []samltest.Sign{samltest.SignAssertion, samltest.SignResponse} {
		p := e.params()
		p.Sign = mode
		doc := string(samltest.Build(t, p))
		if !strings.Contains(doc, ">sub-1<") {
			t.Fatal("test document has no NameID")
		}
		e.mustRefuse("tampered NameID", []byte(strings.Replace(doc, ">sub-1<", ">sub-2<", 1)), nil)
		e.mustRefuse("tampered email", []byte(strings.Replace(doc, "ada@example.com", "eve@example.com", 1)), nil)
		e.mustRefuse("tampered audience", []byte(strings.Replace(doc, "kpivia.example.test", "other.example.test", 1)), nil)
	}
}

func TestSAMLRejectsSignatureWrapping(t *testing.T) {
	e := newSAMLEnv(t)
	p := e.params()
	doc := etree.NewDocument()
	if err := doc.ReadFromBytes(samltest.Build(t, p)); err != nil {
		t.Fatal(err)
	}
	build := func(mutate func(root, signed, evil *etree.Element)) []byte {
		d := doc.Copy()
		root := d.Root()
		signed := root.FindElement("./Assertion")
		evil := signed.Copy()
		evil.RemoveChild(evil.SelectElement("Signature"))
		evil.FindElement("./Subject/NameID").SetText("admin")
		mutate(root, signed, evil)
		out, _ := d.WriteToBytes()
		return out
	}
	cases := map[string]func(root, signed, evil *etree.Element){
		"evil assertion first": func(root, signed, evil *etree.Element) { root.InsertChildAt(signed.Index(), evil) },
		"evil assertion last":  func(root, _, evil *etree.Element) { root.AddChild(evil) },
		"signed assertion in the evil one's Advice": func(root, signed, evil *etree.Element) {
			root.RemoveChild(signed)
			advice := evil.CreateElement("saml:Advice")
			advice.AddChild(signed)
			root.AddChild(evil)
		},
		"signed assertion in an Extensions element": func(root, signed, evil *etree.Element) {
			root.RemoveChild(signed)
			ext := root.CreateElement("samlp:Extensions")
			ext.AddChild(signed)
			root.AddChild(evil)
		},
	}
	for name, mutate := range cases {
		a, err := e.verify(build(mutate))
		if err == nil {
			// Accepting is only tolerable when it is the genuine assertion.
			if a.Subject.NameID.Value != "sub-1" {
				t.Errorf("%s: evil identity %q accepted", name, a.Subject.NameID.Value)
			}
			t.Errorf("%s: accepted", name)
		}
		e.replay = &memReplay{}
	}
}

func TestSAMLRejectsWrongClaims(t *testing.T) {
	e := newSAMLEnv(t)
	now := time.Now()
	cases := []struct {
		name string
		edit func(p *samltest.Params)
		want error
	}{
		{"wrong audience", func(p *samltest.Params) { p.Audience = "https://other.example.test/metadata" }, saml.ErrAudienceMismatch},
		{"no audience restriction", func(p *samltest.Params) { p.OmitCondition = true }, nil},
		{"wrong issuer", func(p *samltest.Params) { p.IDPEntityID = "https://evil.example.test/entity" }, saml.ErrIssuerMismatch},
		{"expired", func(p *samltest.Params) {
			p.IssueInstant, p.NotBefore, p.NotOnOrAfter = now.Add(-time.Hour), now.Add(-time.Hour), now.Add(-30*time.Minute)
		}, saml.ErrExpired},
		{"not yet valid", func(p *samltest.Params) { p.NotBefore = now.Add(time.Hour) }, saml.ErrNotYetValid},
		{"wrong destination", func(p *samltest.Params) { p.Destination = "https://evil.example.test/acs" }, saml.ErrDestinationMismatch},
		{"wrong recipient", func(p *samltest.Params) { p.Recipient = "https://evil.example.test/acs" }, saml.ErrDestinationMismatch},
		{"other request", func(p *samltest.Params) { p.InResponseTo = "id-somebody-elses" }, saml.ErrRequestIDMismatch},
		{"unsolicited", func(p *samltest.Params) { p.InResponseTo = "" }, saml.ErrRequestIDMismatch},
		{"failed status", func(p *samltest.Params) { p.Status = "urn:oasis:names:tc:SAML:2.0:status:AuthnFailed" }, nil},
		{"old instant", func(p *samltest.Params) { p.IssueInstant = now.Add(-10 * time.Minute) }, nil},
	}
	for _, c := range cases {
		for _, mode := range []samltest.Sign{samltest.SignAssertion, samltest.SignResponse} {
			p := e.params()
			p.Sign = mode
			c.edit(&p)
			e.mustRefuse(c.name, samltest.Build(t, p), c.want)
		}
	}
	// The clock-skew allowance is small but real.
	p := e.params()
	p.NotBefore = now.Add(20 * time.Second)
	e.mustVerify(samltest.Build(t, p))
}

func TestSAMLRejectsReplay(t *testing.T) {
	e := newSAMLEnv(t)
	doc := samltest.Build(t, e.params())
	e.mustVerify(doc)
	e.mustRefuse("replayed assertion", doc, saml.ErrAssertionReplayed)
	if samlDetail(saml.ErrAssertionReplayed) != DetailReplay {
		t.Fatal("replay detail")
	}
}

func TestSAMLRejectsDoctypeAndEntities(t *testing.T) {
	e := newSAMLEnv(t)
	for name, dt := range map[string]string{
		"external entity":  `<!DOCTYPE r [<!ENTITY x SYSTEM "file:///etc/passwd">]>`,
		"entity expansion": `<!DOCTYPE r [<!ENTITY a "aaaaaaaaaa"><!ENTITY b "&a;&a;&a;&a;&a;&a;&a;&a;&a;&a;">]>`,
		"plain doctype":    `<!DOCTYPE r>`,
	} {
		p := e.params()
		p.Doctype = dt
		e.mustRefuse(name, samltest.Build(t, p), nil)
	}
	// An entity reference in the value is not expanded either.
	doc := string(samltest.Build(t, e.params()))
	e.mustRefuse("undefined entity", []byte(strings.Replace(doc, ">sub-1<", ">sub&x;<", 1)), nil)
}

func TestSAMLCommentInjectionInNameID(t *testing.T) {
	e := newSAMLEnv(t)
	p := e.params()
	p.NameIDXML = "victim@example.com<!---->.attacker.example"
	a, err := e.verify(samltest.Build(t, p))
	if err == nil && a.Subject.NameID.Value != "victim@example.com.attacker.example" {
		t.Fatalf("comment truncated the NameID: %q", a.Subject.NameID.Value)
	}
}

func TestSAMLCertificateRotation(t *testing.T) {
	e := newSAMLEnv(t)
	next := samltest.NewKey(t)
	cert, err := ParseCertificate(next.PEM())
	if err != nil {
		t.Fatal(err)
	}
	// Before the switch only the old key works; with both configured either does.
	p := e.params()
	p.Key = next
	e.mustRefuse("new key not configured yet", samltest.Build(t, p), saml.ErrInvalidSignature)
	e.p.Certificates = append(e.p.Certificates, cert)
	e.mustVerify(samltest.Build(t, p))
	e.mustVerify(samltest.Build(t, e.params()))
}

func TestSAMLRejectsExpiredSigningCertificate(t *testing.T) {
	e := newSAMLEnv(t)
	old := samltest.NewKeyValid(t, time.Now().Add(-48*time.Hour), time.Now().Add(-24*time.Hour))
	if _, err := ParseCertificate(old.PEM()); err == nil {
		t.Fatal("expired certificate accepted at configuration")
	}
	// A certificate that expires later is rejected at verification time.
	e.p.Certificates = []SAMLCertificate{{PEM: old.PEM()}}
	p := e.params()
	p.Key = old
	e.mustRefuse("expired certificate", samltest.Build(t, p), nil)
}

func TestMapAssertion(t *testing.T) {
	e := newSAMLEnv(t)
	assertion := func(edit func(p *samltest.Params)) *saml.Assertion {
		t.Helper()
		p := e.params()
		edit(&p)
		e.replay = &memReplay{}
		return e.mustVerify(samltest.Build(t, p))
	}
	// Email from the NameID when the format says so; attributes by default names.
	a := assertion(func(p *samltest.Params) {
		p.NameID, p.NameIDFormat, p.Attributes = "Ada@Example.com", samltest.FormatEmail, []samltest.Attr{
			{Name: samltest.AttrName, Values: []string{"Ada L"}}, {Name: samltest.AttrGroups, Values: []string{"analysts", "analysts", "x"}},
		}
	})
	id, err := MapAssertion(e.p, a)
	if err != nil || id.Subject != "Ada@Example.com" || id.Email != "Ada@Example.com" || id.Name != "Ada L" || len(id.Groups) != 2 || id.EmailVerified || id.MFAAsserted {
		t.Fatalf("identity %+v, %v", id, err)
	}
	// A persistent NameID is opaque: never an email address.
	a = assertion(func(p *samltest.Params) { p.Attributes = nil })
	if id, _ = MapAssertion(e.p, a); id.Email != "" {
		t.Fatalf("opaque NameID taken as email: %+v", id)
	}
	// Configured attribute names, subject attribute and trust flags.
	cfg := e.p
	cfg.EmailAttribute, cfg.NameAttribute, cfg.GroupsAttribute, cfg.SubjectAttribute = "mail2", "dn", "roles", "oid"
	cfg.TrustEmail, cfg.TrustIDPMFA = true, true
	a = assertion(func(p *samltest.Params) {
		p.AuthnContext = samltest.ClassMFA
		p.Attributes = []samltest.Attr{
			{Name: "mail2", Values: []string{"a@example.com"}}, {Name: "dn", Values: []string{"Ada"}},
			{Name: "roles", Values: []string{"r1"}}, {Name: "oid", Values: []string{"oid-1"}},
			{Name: samltest.AttrEmail, Values: []string{"wrong@example.com"}},
		}
	})
	id, err = MapAssertion(cfg, a)
	if err != nil || id.Subject != "oid-1" || id.Email != "a@example.com" || id.Name != "Ada" || len(id.Groups) != 1 || !id.EmailVerified || !id.MFAAsserted {
		t.Fatalf("identity %+v, %v", id, err)
	}
	// The identity provider's MFA claim counts only when trusted.
	if id, _ = MapAssertion(e.p, a); id.MFAAsserted || id.EmailVerified {
		t.Fatalf("untrusted provider: %+v", id)
	}
	// Entra's authentication methods attribute.
	cfg = e.p
	cfg.TrustIDPMFA = true
	a = assertion(func(p *samltest.Params) {
		p.Attributes = []samltest.Attr{{Name: "http://schemas.microsoft.com/claims/authnmethodsreferences", Values: []string{"http://schemas.microsoft.com/claims/multipleauthn"}}}
	})
	if id, _ = MapAssertion(cfg, a); !id.MFAAsserted {
		t.Fatal("multipleauthn not recognised")
	}
	// Transient NameIDs cannot identify anybody; a wrong format is refused.
	a = assertion(func(p *samltest.Params) { p.NameIDFormat = samltest.FormatTransient })
	if _, err = MapAssertion(e.p, a); err == nil {
		t.Fatal("transient NameID accepted")
	}
	cfg = e.p
	cfg.NameIDFormat = NameIDEmailAddress
	a = assertion(func(*samltest.Params) {})
	if _, err = MapAssertion(cfg, a); err == nil {
		t.Fatal("NameID format mismatch accepted")
	}
	// Control characters never reach the subject.
	a = assertion(func(p *samltest.Params) { p.NameID = "a\tb" })
	if _, err = MapAssertion(e.p, a); err == nil {
		t.Fatal("control character accepted in the subject")
	}
}

func TestParseCertificate(t *testing.T) {
	k := samltest.NewKey(t)
	for _, in := range []string{k.PEM(), k.Base64(), "  " + k.PEM() + "\n"} {
		c, err := ParseCertificate(in)
		if err != nil || !strings.HasPrefix(c.PEM, "-----BEGIN CERTIFICATE-----") || c.Fingerprint == "" {
			t.Fatalf("%v", err)
		}
	}
	future := samltest.NewKeyValid(t, time.Now().Add(24*time.Hour), time.Now().Add(48*time.Hour))
	if _, err := ParseCertificate(future.PEM()); err != nil {
		t.Fatalf("future certificate refused: %v", err)
	}
	for name, in := range map[string]string{"empty": "", "garbage": "not a certificate", "two blocks": k.PEM() + k.PEM(), "private key": "-----BEGIN PRIVATE KEY-----\nAAAA\n-----END PRIVATE KEY-----\n"} {
		if _, err := ParseCertificate(in); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

func TestParseIDPMetadata(t *testing.T) {
	k := samltest.NewKey(t)
	const tpl = `<?xml version="1.0"?>%s<EntityDescriptor xmlns="urn:oasis:names:tc:SAML:2.0:metadata" entityID="https://idp.example.test/e">
<IDPSSODescriptor protocolSupportEnumeration="urn:oasis:names:tc:SAML:2.0:protocol">
<KeyDescriptor use="signing"><KeyInfo xmlns="http://www.w3.org/2000/09/xmldsig#"><X509Data><X509Certificate>%s</X509Certificate></X509Data></KeyInfo></KeyDescriptor>
<NameIDFormat>urn:oasis:names:tc:SAML:1.1:nameid-format:emailAddress</NameIDFormat>
<SingleSignOnService Binding="urn:oasis:names:tc:SAML:2.0:bindings:HTTP-POST" Location="https://idp.example.test/post"/>
<SingleSignOnService Binding="urn:oasis:names:tc:SAML:2.0:bindings:HTTP-Redirect" Location="https://idp.example.test/redirect"/>
</IDPSSODescriptor></EntityDescriptor>`
	md, err := parseIDPMetadata([]byte(fmt.Sprintf(tpl, "", k.Base64())))
	if err != nil || md.EntityID != "https://idp.example.test/e" || md.SSOURL != "https://idp.example.test/redirect" || len(md.Certificates) != 1 || md.NameIDFormat != NameIDEmailAddress {
		t.Fatalf("%+v, %v", md, err)
	}
	if _, err := parseIDPMetadata([]byte(fmt.Sprintf(tpl, `<!DOCTYPE x [<!ENTITY y "z">]>`, k.Base64()))); err == nil {
		t.Fatal("DOCTYPE accepted")
	}
	if _, err := parseIDPMetadata([]byte(fmt.Sprintf(tpl, "", "AAAA"))); err == nil {
		t.Fatal("unusable certificate accepted")
	}
	if _, err := parseIDPMetadata([]byte("<nope/>")); err == nil {
		t.Fatal("non-metadata accepted")
	}
}
