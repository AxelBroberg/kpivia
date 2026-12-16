// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Package samltest is a small SAML 2.0 identity provider for tests. Build
// makes signed (and deliberately broken) responses without depending on the
// library under test for the XML or the signature; IDP serves metadata and
// the HTTP-Redirect single sign-on endpoint on an httptest server and
// answers with an auto-submitting HTTP-POST form, like a real provider.
//
// Keys and certificates are generated when a test runs; nothing in this
// package is a credential.
package samltest

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/pem"
	"fmt"
	"math/big"
	"strings"
	"testing"
	"time"

	"github.com/beevik/etree"
	dsig "github.com/russellhaering/goxmldsig"
)

// Standard attribute names.
const (
	AttrEmail  = "http://schemas.xmlsoap.org/ws/2005/05/identity/claims/emailaddress"
	AttrName   = "http://schemas.xmlsoap.org/ws/2005/05/identity/claims/name"
	AttrGroups = "http://schemas.microsoft.com/ws/2008/06/identity/claims/groups"

	FormatEmail      = "urn:oasis:names:tc:SAML:1.1:nameid-format:emailAddress"
	FormatPersistent = "urn:oasis:names:tc:SAML:2.0:nameid-format:persistent"
	FormatTransient  = "urn:oasis:names:tc:SAML:2.0:nameid-format:transient"

	ClassPlain = "urn:oasis:names:tc:SAML:2.0:ac:classes:PasswordProtectedTransport"
	ClassMFA   = "urn:oasis:names:tc:SAML:2.0:ac:classes:MobileTwoFactorContract"
)

// Key is a signing key with a self-signed certificate.
type Key struct {
	Private *rsa.PrivateKey
	DER     []byte
}

// NewKey generates a 2048-bit RSA key and a certificate valid from an hour
// ago for a year.
func NewKey(t testing.TB) *Key {
	return NewKeyValid(t, time.Now().Add(-time.Hour), time.Now().Add(365*24*time.Hour))
}

// NewKeyValid is NewKey with an explicit validity period.
func NewKeyValid(t testing.TB, from, to time.Time) *Key {
	t.Helper()
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	serial, _ := rand.Int(rand.Reader, big.NewInt(1<<62))
	tpl := &x509.Certificate{
		SerialNumber: serial, Subject: pkix.Name{CommonName: "samltest idp"}, NotBefore: from, NotAfter: to,
		KeyUsage: x509.KeyUsageDigitalSignature,
	}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &priv.PublicKey, priv)
	if err != nil {
		t.Fatal(err)
	}
	return &Key{Private: priv, DER: der}
}

// PEM is the certificate in PEM form.
func (k *Key) PEM() string {
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: k.DER}))
}

// Base64 is the DER certificate as in X509Certificate elements.
func (k *Key) Base64() string { return base64.StdEncoding.EncodeToString(k.DER) }

// Sign selects what carries a signature.
type Sign int

// Signature placements.
const (
	SignAssertion Sign = iota
	SignResponse
	SignBoth
	SignNone
)

// Attr is one attribute of the assertion.
type Attr struct {
	Name   string
	Values []string
}

// Params describe a response. Zero values are filled in by Build with a
// valid, signed login for Subject; tests override single fields to break it.
type Params struct {
	Key          *Key
	Sign         Sign
	IDPEntityID  string
	Audience     string
	Destination  string
	Recipient    string
	InResponseTo string
	NameID       string
	NameIDFormat string
	// NameIDXML replaces the escaped NameID text with raw XML (comments).
	NameIDXML     string
	AuthnContext  string
	Attributes    []Attr
	Status        string
	IssueInstant  time.Time
	NotBefore     time.Time
	NotOnOrAfter  time.Time
	AssertionID   string
	ResponseID    string
	OmitCondition bool
	// Doctype is put in front of the document (entity expansion tests).
	Doctype string
}

func esc(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch r {
		case '&':
			b.WriteString("&amp;")
		case '<':
			b.WriteString("&lt;")
		case '>':
			b.WriteString("&gt;")
		case '"':
			b.WriteString("&quot;")
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func ts(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05Z") }

func randomID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return fmt.Sprintf("_%x", b)
}

// Build returns the response document, base64-encoding is left to the
// caller (see Encode).
func Build(t testing.TB, p Params) []byte {
	t.Helper()
	now := time.Now()
	if p.IssueInstant.IsZero() {
		p.IssueInstant = now
	}
	if p.NotBefore.IsZero() {
		p.NotBefore = now.Add(-time.Minute)
	}
	if p.NotOnOrAfter.IsZero() {
		p.NotOnOrAfter = now.Add(5 * time.Minute)
	}
	if p.AssertionID == "" {
		p.AssertionID = randomID()
	}
	if p.ResponseID == "" {
		p.ResponseID = randomID()
	}
	if p.Status == "" {
		p.Status = "urn:oasis:names:tc:SAML:2.0:status:Success"
	}
	if p.AuthnContext == "" {
		p.AuthnContext = ClassPlain
	}
	nameID := esc(p.NameID)
	if p.NameIDXML != "" {
		nameID = p.NameIDXML
	}
	format := ""
	if p.NameIDFormat != "" {
		format = ` Format="` + esc(p.NameIDFormat) + `"`
	}
	var attrs strings.Builder
	if len(p.Attributes) > 0 {
		attrs.WriteString("<saml:AttributeStatement>")
		for _, a := range p.Attributes {
			attrs.WriteString(`<saml:Attribute Name="` + esc(a.Name) + `">`)
			for _, v := range a.Values {
				attrs.WriteString(`<saml:AttributeValue>` + esc(v) + `</saml:AttributeValue>`)
			}
			attrs.WriteString("</saml:Attribute>")
		}
		attrs.WriteString("</saml:AttributeStatement>")
	}
	cond := ""
	if !p.OmitCondition {
		cond = fmt.Sprintf(`<saml:Conditions NotBefore="%s" NotOnOrAfter="%s"><saml:AudienceRestriction><saml:Audience>%s</saml:Audience></saml:AudienceRestriction></saml:Conditions>`,
			ts(p.NotBefore), ts(p.NotOnOrAfter), esc(p.Audience))
	}
	inResp := ""
	if p.InResponseTo != "" {
		inResp = ` InResponseTo="` + esc(p.InResponseTo) + `"`
	}
	assertion := fmt.Sprintf(`<saml:Assertion xmlns:saml="urn:oasis:names:tc:SAML:2.0:assertion" ID="%s" Version="2.0" IssueInstant="%s"><saml:Issuer>%s</saml:Issuer>`+
		`<saml:Subject><saml:NameID%s>%s</saml:NameID><saml:SubjectConfirmation Method="urn:oasis:names:tc:SAML:2.0:cm:bearer">`+
		`<saml:SubjectConfirmationData%s NotOnOrAfter="%s" Recipient="%s"/></saml:SubjectConfirmation></saml:Subject>%s`+
		`<saml:AuthnStatement AuthnInstant="%s" SessionIndex="%s"><saml:AuthnContext><saml:AuthnContextClassRef>%s</saml:AuthnContextClassRef></saml:AuthnContext></saml:AuthnStatement>%s</saml:Assertion>`,
		p.AssertionID, ts(p.IssueInstant), esc(p.IDPEntityID), format, nameID, inResp, ts(p.NotOnOrAfter), esc(p.Recipient), cond,
		ts(p.IssueInstant), randomID(), esc(p.AuthnContext), attrs.String())
	resp := fmt.Sprintf(`<samlp:Response xmlns:samlp="urn:oasis:names:tc:SAML:2.0:protocol" xmlns:saml="urn:oasis:names:tc:SAML:2.0:assertion" ID="%s" Version="2.0" IssueInstant="%s" Destination="%s"%s>`+
		`<saml:Issuer>%s</saml:Issuer><samlp:Status><samlp:StatusCode Value="%s"/></samlp:Status>%s</samlp:Response>`,
		p.ResponseID, ts(p.IssueInstant), esc(p.Destination), inResp, esc(p.IDPEntityID), esc(p.Status), assertion)

	doc := etree.NewDocument()
	if err := doc.ReadFromString(resp); err != nil {
		t.Fatal(err)
	}
	root := doc.Root()
	if p.Key != nil && p.Sign != SignNone {
		ctx, err := dsig.NewSigningContext(p.Key.Private, [][]byte{p.Key.DER})
		if err != nil {
			t.Fatal(err)
		}
		ctx.Canonicalizer = dsig.MakeC14N10ExclusiveCanonicalizerWithPrefixList("")
		sign := func(el *etree.Element) {
			sig, err := ctx.ConstructSignature(el, true)
			if err != nil {
				t.Fatal(err)
			}
			// The schema puts the signature right after the issuer.
			el.InsertChildAt(el.SelectElement("Issuer").Index()+1, sig)
		}
		if p.Sign == SignAssertion || p.Sign == SignBoth {
			sign(root.FindElement("./Assertion"))
		}
		if p.Sign == SignResponse || p.Sign == SignBoth {
			sign(root)
		}
	}
	out, err := doc.WriteToString()
	if err != nil {
		t.Fatal(err)
	}
	return []byte(p.Doctype + out)
}

// Encode is the value of the SAMLResponse form field.
func Encode(xml []byte) string { return base64.StdEncoding.EncodeToString(xml) }

var _ crypto.Signer = (*rsa.PrivateKey)(nil)
