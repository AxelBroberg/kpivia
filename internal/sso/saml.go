// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package sso

import (
	"context"
	"crypto/ecdsa"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/AxelBroberg/kpivia/internal/audit"
	"github.com/AxelBroberg/kpivia/internal/auth"
	"github.com/AxelBroberg/kpivia/internal/sso/queries"
)

// Kinds of identity providers.
const (
	KindOIDC = "oidc"
	KindSAML = "saml"
)

// NameID formats an administrator can request. They are stored by their
// short name and sent as the URN.
const (
	NameIDUnspecified  = "unspecified"
	NameIDEmailAddress = "emailAddress"
	NameIDPersistent   = "persistent"
)

const (
	maxSAMLCerts      = 10
	maxCertBytes      = 16 << 10
	maxAttributeName  = 256
	maxEntityIDLength = 1024
)

// SAMLCertificate describes a signing certificate of an identity provider.
// Only the public certificate is stored; its key is what signatures are
// verified against.
type SAMLCertificate struct {
	// PEM is the certificate, normalised.
	PEM string
	// Subject is the certificate's subject, for display.
	Subject string
	// Fingerprint is the SHA-256 of the DER encoding, hex with colons.
	Fingerprint string
	NotBefore   time.Time
	NotAfter    time.Time
}

// SAMLProvider is a configured SAML identity provider.
type SAMLProvider struct {
	ID           uuid.UUID
	Name         string
	IDPEntityID  string
	SSOURL       string
	MetadataURL  string
	Certificates []SAMLCertificate
	NameIDFormat string
	// Attribute names; empty means the NameID or the well-known names.
	SubjectAttribute string
	EmailAttribute   string
	NameAttribute    string
	GroupsAttribute  string
	TrustEmail       bool
	TrustIDPMFA      bool
	// AllowPrivilegedLinking lets a sign-in link by email to an account that
	// holds privileged permissions.
	AllowPrivilegedLinking bool
	Enabled                bool
	JITProvisioning        bool
	DefaultRole            string
	GroupRoleMappings      []GroupRole
	CreatedAt              time.Time
	UpdatedAt              time.Time
}

// SAMLProviderInput is what administrators submit.
type SAMLProviderInput struct {
	Name        string
	IDPEntityID string
	SSOURL      string
	MetadataURL string
	// Certificates are PEM (or bare base64 DER) certificates; the stored
	// list is replaced by them.
	Certificates           []string
	NameIDFormat           string
	SubjectAttribute       string
	EmailAttribute         string
	NameAttribute          string
	GroupsAttribute        string
	TrustEmail             bool
	TrustIDPMFA            bool
	AllowPrivilegedLinking bool
	Enabled                bool
	JITProvisioning        bool
	DefaultRole            string
	GroupRoleMappings      []GroupRole
}

func (p SAMLProvider) policy() policy {
	// The identity provider's email address is only "verified" when the
	// administrator vouches for it (TrustEmail); a provisioned person
	// is created either way, an existing account is never linked without it.
	return policy{ID: p.ID, JIT: p.JITProvisioning, DefaultRole: p.DefaultRole, Mappings: p.GroupRoleMappings, RequireEmailVerified: false, AllowPrivilegedLinking: p.AllowPrivilegedLinking}
}

// SPEntityID is the entity ID of Kpivia as a service provider, and the
// audience of assertions. Empty without KPIVIA_PUBLIC_URL.
func (s *Service) SPEntityID() string {
	if s.publicURL == "" {
		return ""
	}
	return s.publicURL + "/api/v1/auth/saml/metadata"
}

// SPMetadataURL is where the service provider metadata is published.
func (s *Service) SPMetadataURL() string { return s.SPEntityID() }

// ACSURL is the assertion consumer service to register at the identity
// provider (HTTP-POST binding).
func (s *Service) ACSURL() string {
	if s.publicURL == "" {
		return ""
	}
	return s.publicURL + auth.SAMLACSPath
}

// SAMLConfigured reports whether the server can do SAML sign-in: it has a
// public URL (the entity ID and ACS URL derive from it). SAML stores no
// secrets, so it does not need encryption keys.
func (s *Service) SAMLConfigured() bool { return s.publicURL != "" }

func nameIDURN(short string) string {
	switch short {
	case NameIDEmailAddress:
		return "urn:oasis:names:tc:SAML:1.1:nameid-format:emailAddress"
	case NameIDPersistent:
		return "urn:oasis:names:tc:SAML:2.0:nameid-format:persistent"
	}
	return "urn:oasis:names:tc:SAML:1.1:nameid-format:unspecified"
}

// nameIDShort maps a NameID format URN to its short name; "" for others.
func nameIDShort(urn string) string {
	for _, s := range []string{NameIDUnspecified, NameIDEmailAddress, NameIDPersistent} {
		if nameIDURN(s) == urn {
			return s
		}
	}
	return ""
}

func toSAMLProvider(r queries.SamlProvider) SAMLProvider {
	p := SAMLProvider{
		ID: r.ID, Name: r.Name, IDPEntityID: r.IdpEntityID, SSOURL: r.SsoUrl, NameIDFormat: r.NameIDFormat,
		SubjectAttribute: r.SubjectAttribute, EmailAttribute: r.EmailAttribute, NameAttribute: r.NameAttribute,
		GroupsAttribute: r.GroupsAttribute, TrustEmail: r.TrustEmail, TrustIDPMFA: r.TrustIdpMfa, AllowPrivilegedLinking: r.AllowPrivilegedLinking, Enabled: r.Enabled,
		JITProvisioning: r.JitProvisioning, GroupRoleMappings: parseMappings(r.GroupRoleMappings),
		CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
	}
	if r.MetadataUrl != nil {
		p.MetadataURL = *r.MetadataUrl
	}
	if r.DefaultRole != nil {
		p.DefaultRole = *r.DefaultRole
	}
	for _, pemText := range r.SigningCerts {
		if c, err := ParseCertificate(pemText); err == nil {
			p.Certificates = append(p.Certificates, c)
		}
	}
	return p
}

// ParseCertificate reads one X.509 certificate, given as PEM or as bare
// base64 DER, and checks that it can serve as a signing certificate: an RSA
// key of at least 2048 bits or an elliptic curve key, and not expired. A
// certificate that is not valid yet is accepted, so that a successor can be
// added before a rotation.
func ParseCertificate(text string) (SAMLCertificate, error) {
	var out SAMLCertificate
	text = strings.TrimSpace(text)
	if text == "" || len(text) > maxCertBytes {
		return out, invalid("a certificate is empty or too large")
	}
	var der []byte
	if block, rest := pem.Decode([]byte(text)); block != nil {
		if block.Type != "CERTIFICATE" || strings.TrimSpace(string(rest)) != "" {
			return out, invalid("each certificate must be a single PEM CERTIFICATE block")
		}
		der = block.Bytes
	} else {
		var err error
		if der, err = decodeBase64(text); err != nil {
			return out, invalid("a certificate is neither PEM nor base64 DER")
		}
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		return out, invalid("a certificate cannot be parsed")
	}
	switch k := cert.PublicKey.(type) {
	case *rsa.PublicKey:
		if k.N.BitLen() < 2048 {
			return out, invalid("RSA signing keys must be at least 2048 bits")
		}
	case *ecdsa.PublicKey:
	default:
		return out, invalid("signing keys must be RSA or ECDSA")
	}
	if time.Now().After(cert.NotAfter) {
		return out, invalid("a certificate has expired (expired %s)", cert.NotAfter.UTC().Format("2006-01-02"))
	}
	sum := sha256.Sum256(cert.Raw)
	fp := strings.ToUpper(hex.EncodeToString(sum[:]))
	var colon strings.Builder
	for i := 0; i < len(fp); i += 2 {
		if i > 0 {
			colon.WriteByte(':')
		}
		colon.WriteString(fp[i : i+2])
	}
	subject := cert.Subject.String()
	if len(subject) > 200 {
		subject = subject[:200]
	}
	return SAMLCertificate{
		PEM:         string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cert.Raw})),
		Subject:     subject,
		Fingerprint: colon.String(),
		NotBefore:   cert.NotBefore,
		NotAfter:    cert.NotAfter,
	}, nil
}

type samlValidated struct {
	in       SAMLProviderInput
	certs    []string
	mappings []byte
}

func (s *Service) validateSAML(ctx context.Context, in SAMLProviderInput) (samlValidated, error) {
	var v samlValidated
	var ok bool
	if in.Name, ok = cleanText(in.Name, 100); !ok {
		return v, invalid("the name must be 1 to 100 characters")
	}
	if in.IDPEntityID, ok = cleanText(in.IDPEntityID, maxEntityIDLength); !ok {
		return v, invalid("the identity provider's entity ID must be 1 to 1024 characters")
	}
	in.SSOURL = strings.TrimSpace(in.SSOURL)
	if err := validateEndpointURL(in.SSOURL); err != nil {
		return v, invalid("the single sign-on URL must be an absolute https URL (http is allowed only for localhost)")
	}
	if in.MetadataURL = strings.TrimSpace(in.MetadataURL); in.MetadataURL != "" {
		if err := validateEndpointURL(in.MetadataURL); err != nil {
			return v, invalid("the metadata URL must be an absolute https URL (http is allowed only for localhost)")
		}
	}
	if len(in.Certificates) == 0 || len(in.Certificates) > maxSAMLCerts {
		return v, invalid("between 1 and %d signing certificates are required", maxSAMLCerts)
	}
	seen := map[string]bool{}
	for _, text := range in.Certificates {
		c, err := ParseCertificate(text)
		if err != nil {
			return v, err
		}
		if !seen[c.Fingerprint] {
			seen[c.Fingerprint] = true
			v.certs = append(v.certs, c.PEM)
		}
	}
	switch in.NameIDFormat {
	case "":
		in.NameIDFormat = NameIDUnspecified
	case NameIDUnspecified, NameIDEmailAddress, NameIDPersistent:
	default:
		return v, invalid("the NameID format must be unspecified, emailAddress or persistent")
	}
	for _, a := range []struct {
		val  *string
		what string
	}{{&in.SubjectAttribute, "subject"}, {&in.EmailAttribute, "email"}, {&in.NameAttribute, "name"}, {&in.GroupsAttribute, "groups"}} {
		if strings.TrimSpace(*a.val) == "" {
			*a.val = ""
			continue
		}
		if *a.val, ok = cleanText(*a.val, maxAttributeName); !ok {
			return v, invalid("the %s attribute name must be at most 256 characters", a.what)
		}
	}
	var err error
	if in.GroupRoleMappings, in.DefaultRole, v.mappings, err = s.checkPolicy(ctx, in.GroupRoleMappings, in.DefaultRole); err != nil {
		return v, err
	}
	v.in = in
	return v, nil
}

// validateEndpointURL accepts an absolute https URL (http for loopback)
// without credentials or fragment.
func validateEndpointURL(raw string) error {
	if raw == "" || len(raw) > 2048 || strings.Contains(raw, "#") {
		return errors.New("invalid URL")
	}
	u, err := url.Parse(raw)
	if err != nil {
		return err
	}
	return checkURL(u)
}

func samlDetails(in SAMLProviderInput) map[string]any {
	return map[string]any{
		"kind": KindSAML, "name": in.Name, "idp_entity_id": in.IDPEntityID, "enabled": in.Enabled, "jit_provisioning": in.JITProvisioning,
		"mappings": len(in.GroupRoleMappings), "certificates": len(in.Certificates), "trust_email": in.TrustEmail, "trust_idp_mfa": in.TrustIDPMFA,
		"allow_privileged_linking": in.AllowPrivilegedLinking,
	}
}

// ListSAML returns all SAML providers, enabled or not.
func (s *Service) ListSAML(ctx context.Context) ([]SAMLProvider, error) {
	rows, err := s.q.ListSAMLProviders(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]SAMLProvider, len(rows))
	for i, r := range rows {
		out[i] = toSAMLProvider(r)
	}
	return out, nil
}

// GetSAML returns one SAML provider.
func (s *Service) GetSAML(ctx context.Context, id uuid.UUID) (SAMLProvider, error) {
	r, err := s.q.GetSAMLProvider(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return SAMLProvider{}, ErrNotFound
	}
	if err != nil {
		return SAMLProvider{}, err
	}
	return toSAMLProvider(r), nil
}

func nilIfBlank(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// CreateSAML adds a SAML provider.
func (s *Service) CreateSAML(ctx context.Context, in SAMLProviderInput) (SAMLProvider, error) {
	v, err := s.validateSAML(ctx, in)
	if err != nil {
		return SAMLProvider{}, err
	}
	in = v.in
	id := uuid.Must(uuid.NewV7())
	actor := currentActor(ctx)
	var created queries.SamlProvider
	err = s.inTx(ctx, func(tx pgx.Tx, q *queries.Queries) error {
		var by *uuid.UUID
		if u, ok := auth.CurrentUser(ctx); ok {
			by = &u.ID
		}
		if err := q.RegisterProvider(ctx, queries.RegisterProviderParams{ID: id, Kind: KindSAML}); err != nil {
			return err
		}
		created, err = q.CreateSAMLProvider(ctx, queries.CreateSAMLProviderParams{
			ID: id, Name: in.Name, IdpEntityID: in.IDPEntityID, SsoUrl: in.SSOURL, MetadataUrl: nilIfBlank(in.MetadataURL),
			SigningCerts: v.certs, NameIDFormat: in.NameIDFormat, SubjectAttribute: in.SubjectAttribute, EmailAttribute: in.EmailAttribute,
			NameAttribute: in.NameAttribute, GroupsAttribute: in.GroupsAttribute, TrustEmail: in.TrustEmail, TrustIdpMfa: in.TrustIDPMFA,
			Enabled: in.Enabled, JitProvisioning: in.JITProvisioning, DefaultRole: nilIfEmpty(in.DefaultRole),
			GroupRoleMappings: v.mappings, CreatedBy: by, AllowPrivilegedLinking: in.AllowPrivilegedLinking,
		})
		if isUniqueViolation(err) {
			return ErrConflict
		}
		if err != nil {
			return err
		}
		return s.record(ctx, tx, audit.Event{
			Actor: actor, Action: "auth.sso.provider.create", Target: providerTarget(id), Outcome: audit.Success, Details: samlDetails(in),
		})
	})
	if err != nil {
		return SAMLProvider{}, err
	}
	return toSAMLProvider(created), nil
}

// UpdateSAML replaces a SAML provider's settings.
func (s *Service) UpdateSAML(ctx context.Context, id uuid.UUID, in SAMLProviderInput) (SAMLProvider, error) {
	v, err := s.validateSAML(ctx, in)
	if err != nil {
		return SAMLProvider{}, err
	}
	in = v.in
	actor := currentActor(ctx)
	var updated queries.SamlProvider
	err = s.inTx(ctx, func(tx pgx.Tx, q *queries.Queries) error {
		old, err := q.GetSAMLProvider(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		updated, err = q.UpdateSAMLProvider(ctx, queries.UpdateSAMLProviderParams{
			ID: id, Name: in.Name, IdpEntityID: in.IDPEntityID, SsoUrl: in.SSOURL, MetadataUrl: nilIfBlank(in.MetadataURL),
			SigningCerts: v.certs, NameIDFormat: in.NameIDFormat, SubjectAttribute: in.SubjectAttribute, EmailAttribute: in.EmailAttribute,
			NameAttribute: in.NameAttribute, GroupsAttribute: in.GroupsAttribute, TrustEmail: in.TrustEmail, TrustIdpMfa: in.TrustIDPMFA,
			Enabled: in.Enabled, JitProvisioning: in.JITProvisioning, DefaultRole: nilIfEmpty(in.DefaultRole), GroupRoleMappings: v.mappings,
			AllowPrivilegedLinking: in.AllowPrivilegedLinking,
		})
		if isUniqueViolation(err) {
			return ErrConflict
		}
		if err != nil {
			return err
		}
		d := samlDetails(in)
		d["certificates_changed"] = !slices.Equal(old.SigningCerts, v.certs)
		return s.record(ctx, tx, audit.Event{
			Actor: actor, Action: "auth.sso.provider.update", Target: providerTarget(id), Outcome: audit.Success, Details: d,
		})
	})
	if err != nil {
		return SAMLProvider{}, err
	}
	return toSAMLProvider(updated), nil
}

// DeleteSAML removes a SAML provider with its linked identities (the people
// keep their accounts).
func (s *Service) DeleteSAML(ctx context.Context, id uuid.UUID) error {
	actor := currentActor(ctx)
	return s.inTx(ctx, func(tx pgx.Tx, q *queries.Queries) error {
		p, err := q.GetSAMLProvider(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if _, err := q.DeleteSAMLProvider(ctx, id); err != nil {
			return err
		}
		return s.record(ctx, tx, audit.Event{
			Actor: actor, Action: "auth.sso.provider.delete", Target: providerTarget(id), Outcome: audit.Success,
			Details: map[string]any{"kind": KindSAML, "name": p.Name},
		})
	})
}

// String implements fmt.Stringer for log-safe descriptions of certificates.
func (c SAMLCertificate) String() string {
	return fmt.Sprintf("sha256:%s", c.Fingerprint)
}
