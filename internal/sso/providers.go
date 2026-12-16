// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package sso

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/AxelBroberg/kpivia/internal/audit"
	"github.com/AxelBroberg/kpivia/internal/auth"
	"github.com/AxelBroberg/kpivia/internal/authz"
	"github.com/AxelBroberg/kpivia/internal/sso/queries"
)

// Provider is a configured identity provider. It never carries the client
// secret, only whether one is set.
type Provider struct {
	ID                   uuid.UUID
	Name                 string
	IssuerURL            string
	ClientID             string
	SecretSet            bool
	Scopes               []string
	Enabled              bool
	JITProvisioning      bool
	DefaultRole          string
	EmailClaim           string
	NameClaim            string
	GroupsClaim          string
	GroupRoleMappings    []GroupRole
	RequireEmailVerified bool
	// TrustEmail: the provider only issues verified addresses in EmailClaim.
	TrustEmail bool
	// AllowPrivilegedLinking lets a sign-in link by email to an account that
	// holds privileged permissions.
	AllowPrivilegedLinking bool
	CreatedAt              time.Time
	UpdatedAt              time.Time
}

// ProviderInput is what administrators submit.
type ProviderInput struct {
	Name      string
	IssuerURL string
	ClientID  string
	// ClientSecret replaces the stored secret when non-nil; nil keeps it
	// (on update) or means a public client (on create).
	ClientSecret           *string
	Scopes                 []string
	Enabled                bool
	JITProvisioning        bool
	DefaultRole            string
	EmailClaim             string
	NameClaim              string
	GroupsClaim            string
	GroupRoleMappings      []GroupRole
	RequireEmailVerified   bool
	TrustEmail             bool
	AllowPrivilegedLinking bool
}

// Defaults for claim names and scopes.
const (
	DefaultEmailClaim  = "email"
	DefaultNameClaim   = "name"
	DefaultGroupsClaim = "groups"
)

// DefaultScopes are requested when none are configured.
func DefaultScopes() []string { return []string{"openid", "email", "profile"} }

var scopeToken = regexp.MustCompile(`^[\x21\x23-\x5B\x5D-\x7E]{1,100}$`)

func secretAAD(id uuid.UUID) []byte {
	return []byte("oidc_providers:" + id.String() + ":client_secret")
}

func verifierAAD(id uuid.UUID) []byte {
	return []byte("sso_login_states:" + id.String() + ":code_verifier")
}

func invalid(format string, args ...any) error {
	return &InvalidError{Detail: fmt.Sprintf(format, args...)}
}

func toProvider(r queries.OidcProvider) Provider {
	p := Provider{
		ID: r.ID, Name: r.Name, IssuerURL: r.IssuerUrl, ClientID: r.ClientID, SecretSet: len(r.ClientSecret) > 0,
		Scopes: r.Scopes, Enabled: r.Enabled, JITProvisioning: r.JitProvisioning,
		EmailClaim: r.EmailClaim, NameClaim: r.NameClaim, GroupsClaim: r.GroupsClaim,
		RequireEmailVerified: r.RequireEmailVerified, TrustEmail: r.TrustEmail, AllowPrivilegedLinking: r.AllowPrivilegedLinking,
		CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
	}
	if r.DefaultRole != nil {
		p.DefaultRole = *r.DefaultRole
	}
	p.GroupRoleMappings = parseMappings(r.GroupRoleMappings)
	return p
}

// parseMappings reads the stored JSON of group-to-role mappings.
func parseMappings(raw []byte) []GroupRole {
	var list []struct {
		Group string `json:"group"`
		Role  string `json:"role"`
	}
	_ = json.Unmarshal(raw, &list)
	out := make([]GroupRole, len(list))
	for i, m := range list {
		out[i] = GroupRole{Group: m.Group, Role: m.Role}
	}
	return out
}

func cleanText(s string, maxRunes int) (string, bool) {
	s = strings.TrimSpace(s)
	if s == "" || utf8.RuneCountInString(s) > maxRunes {
		return "", false
	}
	for _, r := range s {
		if unicode.IsControl(r) {
			return "", false
		}
	}
	return s, true
}

// ValidateIssuerURL checks an issuer: https, or http for localhost only,
// without credentials, query or fragment.
func ValidateIssuerURL(raw string) error {
	if len(raw) > 2048 {
		return invalid("the issuer URL is too long")
	}
	u, err := url.Parse(raw)
	if err != nil || checkURL(u) != nil {
		return invalid("the issuer URL must be an absolute https URL (http is allowed only for localhost)")
	}
	if u.RawQuery != "" || u.Fragment != "" || strings.Contains(raw, "#") || strings.Contains(raw, "?") {
		return invalid("the issuer URL must not contain a query or fragment")
	}
	return nil
}

type validated struct {
	in       ProviderInput
	mappings []byte
}

func (s *Service) validate(ctx context.Context, in ProviderInput) (validated, error) {
	var v validated
	var ok bool
	if in.Name, ok = cleanText(in.Name, 100); !ok {
		return v, invalid("the name must be 1 to 100 characters")
	}
	if in.ClientID, ok = cleanText(in.ClientID, 512); !ok {
		return v, invalid("the client ID must be 1 to 512 characters")
	}
	in.IssuerURL = strings.TrimSpace(in.IssuerURL)
	if err := ValidateIssuerURL(in.IssuerURL); err != nil {
		return v, err
	}
	if in.ClientSecret != nil && (*in.ClientSecret == "" || len(*in.ClientSecret) > 4096) {
		return v, invalid("the client secret must be 1 to 4096 characters")
	}
	if len(in.Scopes) == 0 {
		in.Scopes = DefaultScopes()
	}
	if len(in.Scopes) > 20 {
		return v, invalid("at most 20 scopes")
	}
	scopes := []string{"openid"}
	for _, sc := range in.Scopes {
		sc = strings.TrimSpace(sc)
		if !scopeToken.MatchString(sc) {
			return v, invalid("scopes must be single tokens without spaces or quotes")
		}
		if !slices.Contains(scopes, sc) {
			scopes = append(scopes, sc)
		}
	}
	in.Scopes = scopes
	for _, c := range []*struct {
		val  *string
		def  string
		what string
	}{
		{&in.EmailClaim, DefaultEmailClaim, "email"}, {&in.NameClaim, DefaultNameClaim, "name"}, {&in.GroupsClaim, DefaultGroupsClaim, "groups"},
	} {
		if strings.TrimSpace(*c.val) == "" {
			*c.val = c.def
		}
		if *c.val, ok = cleanText(*c.val, 100); !ok {
			return v, invalid("the %s claim name must be 1 to 100 characters", c.what)
		}
	}
	var err error
	if in.GroupRoleMappings, in.DefaultRole, v.mappings, err = s.checkPolicy(ctx, in.GroupRoleMappings, in.DefaultRole); err != nil {
		return v, err
	}
	v.in = in
	return v, nil
}

// checkPolicy validates the group-to-role mappings and the default role of
// a provider of either kind, and returns them cleaned together with the
// mappings as stored JSON.
func (s *Service) checkPolicy(ctx context.Context, in []GroupRole, defaultRole string) ([]GroupRole, string, []byte, error) {
	if len(in) > 200 {
		return nil, "", nil, invalid("at most 200 group mappings")
	}
	maps := make([]GroupRole, 0, len(in))
	for _, m := range in {
		g, ok := cleanText(m.Group, maxGroupBytes)
		if !ok || len(g) > maxGroupBytes {
			return nil, "", nil, invalid("group names must be 1 to 256 characters")
		}
		m = GroupRole{Group: g, Role: strings.TrimSpace(m.Role)}
		if err := s.checkRole(ctx, m.Role); err != nil {
			return nil, "", nil, err
		}
		if !slices.Contains(maps, m) {
			maps = append(maps, m)
		}
	}
	if defaultRole = strings.TrimSpace(defaultRole); defaultRole != "" {
		if defaultRole == authz.RoleAdmin {
			return nil, "", nil, invalid("the default role must not be Admin; map an identity provider group to Admin instead")
		}
		if err := s.checkRole(ctx, defaultRole); err != nil {
			return nil, "", nil, err
		}
	}
	type mj struct {
		Group string `json:"group"`
		Role  string `json:"role"`
	}
	raw := make([]mj, len(maps))
	for i, m := range maps {
		raw[i] = mj(m)
	}
	enc, err := json.Marshal(raw)
	if err != nil {
		return nil, "", nil, err
	}
	return maps, defaultRole, enc, nil
}

func (s *Service) checkRole(ctx context.Context, key string) error {
	ok, err := s.q.RoleExists(ctx, key)
	if err != nil {
		return err
	}
	if !ok {
		return invalid("unknown role %q", key)
	}
	return nil
}

// List returns all providers, enabled or not.
func (s *Service) List(ctx context.Context) ([]Provider, error) {
	rows, err := s.q.ListProviders(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Provider, len(rows))
	for i, r := range rows {
		out[i] = toProvider(r)
	}
	return out, nil
}

// Get returns one provider.
func (s *Service) Get(ctx context.Context, id uuid.UUID) (Provider, error) {
	r, err := s.q.GetProvider(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Provider{}, ErrNotFound
	}
	if err != nil {
		return Provider{}, err
	}
	return toProvider(r), nil
}

func isUniqueViolation(err error) bool {
	var pe *pgconn.PgError
	return errors.As(err, &pe) && pe.Code == "23505"
}

// Create adds a provider.
func (s *Service) Create(ctx context.Context, in ProviderInput) (Provider, error) {
	v, err := s.validate(ctx, in)
	if err != nil {
		return Provider{}, err
	}
	in = v.in
	if s.cipher == nil && in.ClientSecret != nil {
		return Provider{}, ErrUnavailable
	}
	id := uuid.Must(uuid.NewV7())
	var secret []byte
	if in.ClientSecret != nil {
		if secret, err = s.cipher.Encrypt(ctx, []byte(*in.ClientSecret), secretAAD(id)); err != nil {
			return Provider{}, err
		}
	}
	actor := currentActor(ctx)
	var created queries.OidcProvider
	err = s.inTx(ctx, func(tx pgx.Tx, q *queries.Queries) error {
		var by *uuid.UUID
		if u, ok := auth.CurrentUser(ctx); ok {
			by = &u.ID
		}
		var err error
		if err = q.RegisterProvider(ctx, queries.RegisterProviderParams{ID: id, Kind: "oidc"}); err != nil {
			return err
		}
		created, err = q.CreateProvider(ctx, queries.CreateProviderParams{
			ID: id, Name: in.Name, IssuerUrl: in.IssuerURL, ClientID: in.ClientID, ClientSecret: secret, Scopes: in.Scopes,
			Enabled: in.Enabled, JitProvisioning: in.JITProvisioning, DefaultRole: nilIfEmpty(in.DefaultRole),
			EmailClaim: in.EmailClaim, NameClaim: in.NameClaim, GroupsClaim: in.GroupsClaim, GroupRoleMappings: v.mappings,
			RequireEmailVerified: in.RequireEmailVerified, CreatedBy: by,
			TrustEmail: in.TrustEmail, AllowPrivilegedLinking: in.AllowPrivilegedLinking,
		})
		if isUniqueViolation(err) {
			return ErrConflict
		}
		if err != nil {
			return err
		}
		return s.record(ctx, tx, audit.Event{
			Actor: actor, Action: "auth.sso.provider.create", Target: providerTarget(id), Outcome: audit.Success,
			Details: providerDetails(in, in.ClientSecret != nil),
		})
	})
	if err != nil {
		return Provider{}, err
	}
	return toProvider(created), nil
}

func nilIfEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// providerDetails describes a provider for the audit log. Nothing here is
// secret or personal.
func providerDetails(in ProviderInput, secretChanged bool) map[string]any {
	return map[string]any{
		"name": in.Name, "issuer": in.IssuerURL, "enabled": in.Enabled, "jit_provisioning": in.JITProvisioning,
		"mappings": len(in.GroupRoleMappings), "secret_changed": secretChanged,
		"trust_email": in.TrustEmail, "allow_privileged_linking": in.AllowPrivilegedLinking,
	}
}

// Update replaces a provider's settings.
func (s *Service) Update(ctx context.Context, id uuid.UUID, in ProviderInput) (Provider, error) {
	v, err := s.validate(ctx, in)
	if err != nil {
		return Provider{}, err
	}
	in = v.in
	actor := currentActor(ctx)
	var updated queries.OidcProvider
	err = s.inTx(ctx, func(tx pgx.Tx, q *queries.Queries) error {
		cur, err := q.GetProvider(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		secret := cur.ClientSecret
		if in.ClientSecret != nil {
			if s.cipher == nil {
				return ErrUnavailable
			}
			if secret, err = s.cipher.Encrypt(ctx, []byte(*in.ClientSecret), secretAAD(id)); err != nil {
				return err
			}
		}
		updated, err = q.UpdateProvider(ctx, queries.UpdateProviderParams{
			ID: id, Name: in.Name, IssuerUrl: in.IssuerURL, ClientID: in.ClientID, ClientSecret: secret, Scopes: in.Scopes,
			Enabled: in.Enabled, JitProvisioning: in.JITProvisioning, DefaultRole: nilIfEmpty(in.DefaultRole),
			EmailClaim: in.EmailClaim, NameClaim: in.NameClaim, GroupsClaim: in.GroupsClaim, GroupRoleMappings: v.mappings,
			RequireEmailVerified: in.RequireEmailVerified, TrustEmail: in.TrustEmail, AllowPrivilegedLinking: in.AllowPrivilegedLinking,
		})
		if isUniqueViolation(err) {
			return ErrConflict
		}
		if err != nil {
			return err
		}
		return s.record(ctx, tx, audit.Event{
			Actor: actor, Action: "auth.sso.provider.update", Target: providerTarget(id), Outcome: audit.Success,
			Details: providerDetails(in, in.ClientSecret != nil),
		})
	})
	if err != nil {
		return Provider{}, err
	}
	s.forget(id)
	return toProvider(updated), nil
}

// Delete removes a provider with its linked identities (the people keep
// their accounts) and pending logins.
func (s *Service) Delete(ctx context.Context, id uuid.UUID) error {
	actor := currentActor(ctx)
	err := s.inTx(ctx, func(tx pgx.Tx, q *queries.Queries) error {
		p, err := q.GetProvider(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if _, err := q.DeleteProvider(ctx, id); err != nil {
			return err
		}
		return s.record(ctx, tx, audit.Event{
			Actor: actor, Action: "auth.sso.provider.delete", Target: providerTarget(id), Outcome: audit.Success,
			Details: map[string]any{"name": p.Name},
		})
	})
	if err != nil {
		return err
	}
	s.forget(id)
	return nil
}

// forget drops cached discovery documents, because a provider changed.
func (s *Service) forget(uuid.UUID) {
	s.mu.Lock()
	clear(s.discovery)
	s.mu.Unlock()
}

// PublicProvider is what the sign-in page may know: no settings.
type PublicProvider struct {
	ID   uuid.UUID
	Name string
	// Kind is KindOIDC or KindSAML.
	Kind string
}

// ListPublic returns the providers people can sign in with now, OpenID
// Connect before SAML, each sorted by name. It is empty when SSO is not
// configured.
func (s *Service) ListPublic(ctx context.Context) ([]PublicProvider, error) {
	out := []PublicProvider{}
	if s.Configured() {
		rows, err := s.q.ListEnabledProviders(ctx)
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			out = append(out, PublicProvider{ID: r.ID, Name: r.Name, Kind: KindOIDC})
		}
	}
	if s.SAMLConfigured() {
		rows, err := s.q.ListEnabledSAMLProviders(ctx)
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			out = append(out, PublicProvider{ID: r.ID, Name: r.Name, Kind: KindSAML})
		}
	}
	return out, nil
}

// TestResult is the outcome of a discovery test. Message is a fixed text
// per Code; nothing from the identity provider's response is echoed back.
type TestResult struct {
	OK      bool
	Code    string
	Message string
	// PKCE reports whether the provider advertises S256 (only when OK).
	PKCE bool
}

// Test codes.
const (
	TestOK              = "ok"
	TestInvalidURL      = "invalid_url"
	TestUnreachable     = "unreachable"
	TestInvalidResponse = "invalid_response"
)

// TestIssuer performs discovery against issuerURL and reports the result.
func (s *Service) TestIssuer(ctx context.Context, issuerURL string) TestResult {
	issuerURL = strings.TrimSpace(issuerURL)
	if err := ValidateIssuerURL(issuerURL); err != nil {
		return TestResult{Code: TestInvalidURL, Message: "The issuer URL must be an absolute https URL (http is allowed only for localhost)."}
	}
	p, err := s.discover(ctx, issuerURL)
	if err != nil {
		return failedDiscovery(err)
	}
	var meta struct {
		Methods []string `json:"code_challenge_methods_supported"`
	}
	if err := p.Claims(&meta); err != nil {
		return TestResult{Code: TestInvalidResponse, Message: "The discovery document could not be read."}
	}
	return TestResult{
		OK: true, Code: TestOK, Message: "Discovery succeeded.",
		PKCE: len(meta.Methods) == 0 || slices.Contains(meta.Methods, "S256"),
	}
}

// TestProvider tests the issuer of a saved provider.
func (s *Service) TestProvider(ctx context.Context, id uuid.UUID) (TestResult, error) {
	p, err := s.Get(ctx, id)
	if err != nil {
		return TestResult{}, err
	}
	return s.TestIssuer(ctx, p.IssuerURL), nil
}

func failedDiscovery(err error) TestResult {
	var ue *url.Error
	if errors.As(err, &ue) {
		return TestResult{Code: TestUnreachable, Message: "The issuer could not be reached (check the address, TLS certificate and network access from Kpivia)."}
	}
	return TestResult{Code: TestInvalidResponse, Message: "The server answered, but not with a valid OpenID Connect discovery document for this issuer (check the issuer URL, including any path)."}
}
