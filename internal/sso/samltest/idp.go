// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package samltest

import (
	"bytes"
	"compress/flate"
	"encoding/base64"
	"encoding/xml"
	"html"
	"html/template"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/beevik/etree"
)

// User is who signs in at the provider.
type User struct {
	// NameID is the subject; Format its NameID format (default persistent).
	NameID string
	Format string
	Email  string
	Name   string
	Groups []string
	// AuthnContext is the class reference (default password over TLS).
	AuthnContext string
	// Extra attributes are added as they are.
	Extra []Attr
	// NoEmail leaves the email attribute out.
	NoEmail bool
}

// Fault is a way for the provider to send a bad response.
type Fault string

// Faults.
const (
	NoFault        Fault = ""
	Unsigned       Fault = "unsigned"
	WrongKey       Fault = "wrong_key"
	Tampered       Fault = "tampered"
	Wrapped        Fault = "wrapped"
	WrongAudience  Fault = "audience"
	WrongIssuer    Fault = "issuer"
	Expired        Fault = "expired"
	NotYetValid    Fault = "not_yet_valid"
	WrongDest      Fault = "destination"
	WrongRecipient Fault = "recipient"
	WrongRequest   Fault = "in_response_to"
	ReusedID       Fault = "reused_assertion_id"
	CommentInName  Fault = "comment_in_nameid"
	Transient      Fault = "transient"
	AuthnFailed    Fault = "status"
	ResponseSigned Fault = "response_signed"
)

// AuthnRequest is what the provider saw of the last sign-in request.
type AuthnRequest struct {
	ID, Issuer, ACS, Destination, NameIDFormat string
}

// IDP is the fake identity provider.
type IDP struct {
	// URL is the base URL of the provider's server.
	URL string
	// EntityID is the issuer of its responses.
	EntityID string
	// SSOURL is the HTTP-Redirect single sign-on endpoint.
	SSOURL string

	mu       sync.Mutex
	user     User
	fault    Fault
	keys     []*Key
	active   int
	acs      map[string]bool
	last     AuthnRequest
	lastAsID string
	requests int
}

// New starts a provider that stops with the test.
func New(t testing.TB) *IDP {
	t.Helper()
	i := &IDP{keys: []*Key{NewKey(t)}, acs: map[string]bool{}}
	mux := http.NewServeMux()
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	i.URL, i.EntityID, i.SSOURL = srv.URL, srv.URL+"/entity", srv.URL+"/sso"
	mux.HandleFunc("/metadata", i.serveMetadata)
	mux.HandleFunc("/sso", func(w http.ResponseWriter, r *http.Request) { i.serveSSO(t, w, r) })
	return i
}

// RegisterACS registers an assertion consumer service URL, as an
// administrator does in a real provider. Requests naming any other URL are
// refused; the provider never posts to a URL it was not given.
func (i *IDP) RegisterACS(u string) {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.acs[u] = true
}

// SetUser sets who signs in.
func (i *IDP) SetUser(u User) { i.mu.Lock(); i.user = u; i.mu.Unlock() }

// SetFault makes the provider misbehave (NoFault stops it).
func (i *IDP) SetFault(f Fault) { i.mu.Lock(); i.fault = f; i.mu.Unlock() }

// Cert is the active signing certificate (PEM).
func (i *IDP) Cert() string { i.mu.Lock(); defer i.mu.Unlock(); return i.keys[i.active].PEM() }

// AddKey creates a new signing key without using it yet (certificate
// rotation); Activate switches to it.
func (i *IDP) AddKey(t testing.TB) *Key {
	k := NewKey(t)
	i.mu.Lock()
	i.keys = append(i.keys, k)
	i.mu.Unlock()
	return k
}

// Activate signs with the key n (0 is the first).
func (i *IDP) Activate(n int) { i.mu.Lock(); i.active = n; i.mu.Unlock() }

// LastRequest is the last AuthnRequest received.
func (i *IDP) LastRequest() AuthnRequest { i.mu.Lock(); defer i.mu.Unlock(); return i.last }

// Requests counts the AuthnRequests received.
func (i *IDP) Requests() int { i.mu.Lock(); defer i.mu.Unlock(); return i.requests }

// Metadata is the provider's metadata document.
func (i *IDP) Metadata() string {
	i.mu.Lock()
	defer i.mu.Unlock()
	var kd strings.Builder
	for _, k := range i.keys {
		kd.WriteString(`<KeyDescriptor use="signing"><ds:KeyInfo><ds:X509Data><ds:X509Certificate>` + k.Base64() + `</ds:X509Certificate></ds:X509Data></ds:KeyInfo></KeyDescriptor>`)
	}
	return `<?xml version="1.0"?><EntityDescriptor xmlns="urn:oasis:names:tc:SAML:2.0:metadata" xmlns:ds="http://www.w3.org/2000/09/xmldsig#" entityID="` + i.EntityID + `">` +
		`<IDPSSODescriptor protocolSupportEnumeration="urn:oasis:names:tc:SAML:2.0:protocol" WantAuthnRequestsSigned="false">` + kd.String() +
		`<NameIDFormat>` + FormatPersistent + `</NameIDFormat>` +
		`<SingleSignOnService Binding="urn:oasis:names:tc:SAML:2.0:bindings:HTTP-POST" Location="` + i.SSOURL + `"/>` +
		`<SingleSignOnService Binding="urn:oasis:names:tc:SAML:2.0:bindings:HTTP-Redirect" Location="` + i.SSOURL + `"/>` +
		`</IDPSSODescriptor></EntityDescriptor>`
}

func (i *IDP) serveMetadata(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/samlmetadata+xml")
	_, _ = io.WriteString(w, i.Metadata())
}

type authnRequestXML struct {
	ID          string `xml:"ID,attr"`
	Destination string `xml:"Destination,attr"`
	ACS         string `xml:"AssertionConsumerServiceURL,attr"`
	Issuer      string `xml:"Issuer"`
	Policy      struct {
		Format string `xml:"Format,attr"`
	} `xml:"NameIDPolicy"`
}

func decodeRedirectRequest(v string) (authnRequestXML, error) {
	var out authnRequestXML
	raw, err := base64.StdEncoding.DecodeString(v)
	if err != nil {
		return out, err
	}
	data, err := io.ReadAll(io.LimitReader(flate.NewReader(bytes.NewReader(raw)), 1<<20))
	if err != nil {
		return out, err
	}
	return out, xml.Unmarshal(data, &out)
}

func (i *IDP) serveSSO(t testing.TB, w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	req, err := decodeRedirectRequest(q.Get("SAMLRequest"))
	if err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	i.mu.Lock()
	// The response goes to a registered ACS only, never to a URL taken from
	// the request.
	acs := ""
	for registered := range i.acs {
		if registered == req.ACS {
			acs = registered
		}
	}
	if acs == "" {
		i.mu.Unlock()
		http.Error(w, "unregistered assertion consumer service", http.StatusBadRequest)
		return
	}
	i.last = AuthnRequest{ID: req.ID, Issuer: req.Issuer, ACS: acs, Destination: req.Destination, NameIDFormat: req.Policy.Format}
	i.requests++
	p := i.paramsLocked(req, acs)
	fault := i.fault
	i.mu.Unlock()

	doc := i.finish(t, p, fault)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = formPage.Execute(w, struct{ Action, Response, RelayState string }{acs, Encode(doc), q.Get("RelayState")})
}

func (i *IDP) paramsLocked(req authnRequestXML, acs string) Params {
	u := i.user
	format := u.Format
	if format == "" {
		format = FormatPersistent
	}
	var attrs []Attr
	if u.Email != "" && !u.NoEmail {
		attrs = append(attrs, Attr{Name: AttrEmail, Values: []string{u.Email}})
	}
	if u.Name != "" {
		attrs = append(attrs, Attr{Name: AttrName, Values: []string{u.Name}})
	}
	if len(u.Groups) > 0 {
		attrs = append(attrs, Attr{Name: AttrGroups, Values: u.Groups})
	}
	attrs = append(attrs, u.Extra...)
	return Params{
		Key: i.keys[i.active], Sign: SignAssertion, IDPEntityID: i.EntityID, Audience: req.Issuer, Destination: acs, Recipient: acs,
		InResponseTo: req.ID, NameID: u.NameID, NameIDFormat: format, AuthnContext: u.AuthnContext, Attributes: attrs,
	}
}

func (i *IDP) finish(t testing.TB, p Params, fault Fault) []byte {
	now := time.Now()
	switch fault {
	case Unsigned:
		p.Sign = SignNone
	case WrongKey:
		p.Key = NewKey(t)
	case WrongAudience:
		p.Audience = "https://other.example.test/metadata"
	case WrongIssuer:
		p.IDPEntityID = "https://evil.example.test/entity"
	case Expired:
		p.IssueInstant, p.NotBefore, p.NotOnOrAfter = now.Add(-time.Hour), now.Add(-time.Hour), now.Add(-30*time.Minute)
	case NotYetValid:
		p.NotBefore = now.Add(time.Hour)
	case WrongDest:
		p.Destination = "https://evil.example.test/acs"
	case WrongRecipient:
		p.Recipient = "https://evil.example.test/acs"
	case WrongRequest:
		p.InResponseTo = "id-somebody-elses"
	case CommentInName:
		p.NameIDXML = esc(p.NameID[:len(p.NameID)/2]) + "<!---->" + esc(p.NameID[len(p.NameID)/2:])
	case Transient:
		p.NameIDFormat = FormatTransient
	case AuthnFailed:
		p.Status = "urn:oasis:names:tc:SAML:2.0:status:AuthnFailed"
	case ResponseSigned:
		p.Sign = SignResponse
	case ReusedID:
		i.mu.Lock()
		if i.lastAsID == "" {
			i.lastAsID = randomID()
		}
		p.AssertionID = i.lastAsID
		i.mu.Unlock()
	}
	doc := Build(t, p)
	switch fault {
	case Tampered:
		doc = bytes.Replace(doc, []byte(">"+esc(p.NameID)+"<"), []byte(">admin@example.com<"), 1)
	case Wrapped:
		doc = wrap(t, doc)
	}
	return doc
}

// wrap is the classic signature wrapping attack: an unsigned assertion for
// somebody else in front of the genuine signed one.
func wrap(t testing.TB, doc []byte) []byte {
	t.Helper()
	d := etree.NewDocument()
	if err := d.ReadFromBytes(doc); err != nil {
		t.Fatal(err)
	}
	root := d.Root()
	orig := root.FindElement("./Assertion")
	evil := orig.Copy()
	if sig := evil.SelectElement("Signature"); sig != nil {
		evil.RemoveChild(sig)
	}
	evil.FindElement("./Subject/NameID").SetText("admin@example.com")
	root.InsertChildAt(orig.Index(), evil)
	out, err := d.WriteToBytes()
	if err != nil {
		t.Fatal(err)
	}
	return out
}

var formPage = template.Must(template.New("form").Parse(`<!DOCTYPE html><html><body><form method="post" action="{{.Action}}">` +
	`<input type="hidden" name="SAMLResponse" value="{{.Response}}"/>` +
	`<input type="hidden" name="RelayState" value="{{.RelayState}}"/></form></body></html>`))

var inputTag = regexp.MustCompile(`<input[^>]*name="([^"]+)"[^>]*value="([^"]*)"`)
var formAction = regexp.MustCompile(`<form[^>]*action="([^"]*)"`)

// ParseForm reads the auto-submitting form of a response page: the URL it
// posts to and its fields.
func ParseForm(page string) (action string, fields url.Values) {
	fields = url.Values{}
	if m := formAction.FindStringSubmatch(page); m != nil {
		action = html.UnescapeString(m[1])
	}
	for _, m := range inputTag.FindAllStringSubmatch(page, -1) {
		fields.Set(m[1], html.UnescapeString(m[2]))
	}
	return action, fields
}
