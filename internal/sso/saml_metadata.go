// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package sso

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/xml"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"github.com/crewjam/saml"
	"github.com/crewjam/saml/samlsp"
)

const maxMetadataBytes = 1 << 20

var whitespace = regexp.MustCompile(`\s+`)

func decodeBase64(s string) ([]byte, error) {
	return base64.StdEncoding.DecodeString(whitespace.ReplaceAllString(s, ""))
}

// Metadata import codes.
const (
	MetadataInvalidURL   = "invalid_url"
	MetadataUnreachable  = "unreachable"
	MetadataInvalid      = "invalid_metadata"
	MetadataNoRedirect   = "no_redirect_binding"
	MetadataNoCertificat = "no_certificate"
)

// MetadataError is a failed metadata import with a code; its message is
// fixed text and never echoes the document.
type MetadataError struct{ Code, Message string }

func (e *MetadataError) Error() string { return "sso: metadata import failed: " + e.Code }

// SAMLMetadata is what an identity provider's metadata says that Kpivia
// uses. Nothing is stored by importing.
type SAMLMetadata struct {
	EntityID     string
	SSOURL       string
	Certificates []SAMLCertificate
	NameIDFormat string
}

// ImportMetadata reads identity provider metadata from a URL (fetched with
// the guarded client) or from pasted XML. Exactly one of metadataURL and xmlText
// must be set. Metadata signatures are not verified: the administrator
// chooses the source, and the certificates are pinned when the provider is
// saved, never refreshed during a sign-in.
func (s *Service) ImportMetadata(ctx context.Context, metadataURL, xmlText string) (SAMLMetadata, error) {
	var data []byte
	switch metadataURL = strings.TrimSpace(metadataURL); {
	case metadataURL != "" && xmlText != "", metadataURL == "" && strings.TrimSpace(xmlText) == "":
		return SAMLMetadata{}, &MetadataError{MetadataInvalid, "Give either a metadata URL or the metadata XML."}
	case metadataURL != "":
		if err := validateEndpointURL(metadataURL); err != nil {
			return SAMLMetadata{}, &MetadataError{MetadataInvalidURL, "The metadata URL must be an absolute https URL (http is allowed only for localhost)."}
		}
		var err error
		if data, err = s.fetchMetadata(ctx, metadataURL); err != nil {
			return SAMLMetadata{}, &MetadataError{MetadataUnreachable, "The metadata could not be fetched (check the address, TLS certificate and network access from Kpivia)."}
		}
	default:
		if len(xmlText) > maxMetadataBytes {
			return SAMLMetadata{}, &MetadataError{MetadataInvalid, "The metadata is too large."}
		}
		data = []byte(xmlText)
	}
	return parseIDPMetadata(data)
}

func (s *Service) fetchMetadata(ctx context.Context, raw string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/samlmetadata+xml, application/xml, text/xml")
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, errors.New("unexpected status")
	}
	return io.ReadAll(io.LimitReader(resp.Body, maxMetadataBytes))
}

// errDTD: SAML documents never need a document type declaration, and
// refusing it keeps entity definitions and expansion out of every parser.
var errDTD = errors.New("sso: document type declarations are not allowed")

// rejectDTD refuses XML that declares a DOCTYPE or an entity.
func rejectDTD(data []byte) error {
	upper := bytes.ToUpper(data)
	if bytes.Contains(upper, []byte("<!DOCTYPE")) || bytes.Contains(upper, []byte("<!ENTITY")) {
		return errDTD
	}
	return nil
}

func parseIDPMetadata(data []byte) (SAMLMetadata, error) {
	bad := func(code, msg string) (SAMLMetadata, error) { return SAMLMetadata{}, &MetadataError{code, msg} }
	// ParseMetadata rejects documents that are not well-formed after an XML
	// round trip, and Go's decoder never expands entities or reads DTDs.
	if rejectDTD(data) != nil {
		return bad(MetadataInvalid, "The document is not SAML identity provider metadata (document type declarations are not allowed).")
	}
	ed, err := samlsp.ParseMetadata(data)
	if err != nil || ed == nil || len(ed.IDPSSODescriptors) == 0 {
		return bad(MetadataInvalid, "The document is not SAML identity provider metadata (it must hold exactly one identity provider).")
	}
	idp := ed.IDPSSODescriptors[0]
	out := SAMLMetadata{EntityID: ed.EntityID}
	for _, e := range idp.SingleSignOnServices {
		if e.Binding == saml.HTTPRedirectBinding {
			out.SSOURL = e.Location
			break
		}
	}
	if out.SSOURL == "" {
		return bad(MetadataNoRedirect, "The identity provider offers no HTTP-Redirect single sign-on endpoint.")
	}
	if validateEndpointURL(out.SSOURL) != nil {
		return bad(MetadataInvalidURL, "The single sign-on endpoint is not an https URL.")
	}
	seen := map[string]bool{}
	for _, kd := range idp.KeyDescriptors {
		if kd.Use != "" && kd.Use != "signing" {
			continue
		}
		for _, c := range kd.KeyInfo.X509Data.X509Certificates {
			cert, err := ParseCertificate(c.Data)
			if err != nil || seen[cert.Fingerprint] {
				continue // unusable (expired, weak) certificates are skipped
			}
			seen[cert.Fingerprint] = true
			out.Certificates = append(out.Certificates, cert)
		}
	}
	if len(out.Certificates) == 0 {
		return bad(MetadataNoCertificat, "The metadata holds no usable signing certificate (RSA 2048 bits or more, or ECDSA, not expired).")
	}
	out.NameIDFormat = NameIDUnspecified
	for _, f := range idp.NameIDFormats {
		if f == saml.EmailAddressNameIDFormat || f == saml.PersistentNameIDFormat {
			out.NameIDFormat = nameIDShort(string(f))
			break
		}
	}
	return out, nil
}

// SPMetadata returns Kpivia's service provider metadata for identity
// providers: entity ID, the ACS endpoint (HTTP-POST) and signed assertions
// required. Empty without a public URL.
func (s *Service) SPMetadata() ([]byte, error) {
	if !s.SAMLConfigured() {
		return nil, ErrUnavailable
	}
	meta, _ := url.Parse(s.SPMetadataURL())
	acs, _ := url.Parse(s.ACSURL())
	sp := saml.ServiceProvider{
		EntityID: s.SPEntityID(), MetadataURL: *meta, AcsURL: *acs, MetadataOmitValidUntil: true,
		AssertionConsumerServiceBindings: []string{saml.HTTPPostBinding},
	}
	return xml.MarshalIndent(sp.Metadata(), "", "  ")
}
