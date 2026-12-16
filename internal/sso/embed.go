// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package sso

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/AxelBroberg/kpivia/internal/audit"
	"github.com/AxelBroberg/kpivia/internal/auth"
	"github.com/AxelBroberg/kpivia/internal/authz"
)

// DefaultEmbedScope is the delegated scope that an Entra ID token must carry
// to be exchanged for an embed session; it is the scope the Entra app
// registration exposes for Kpivia's API.
const DefaultEmbedScope = "access_as_user"

// EmbedScopes are the permissions of an embed session: reading dashboards and
// the questions on them, and running the queries behind them. They only
// narrow what the viewer's roles allow; an embed session can never create,
// change, share or administer anything.
func EmbedScopes() []string {
	return []string{string(authz.ContentRead), string(authz.QueryBuilder), string(authz.QuerySQL)}
}

// Reason codes of failed embed token exchanges (audit log only; the API
// answers all token problems alike).
const (
	embedNoIssuer  = "unknown_issuer"
	embedBadToken  = "token_invalid"
	embedAudience  = "audience"
	embedTenant    = "tenant"
	embedVersion   = "version"
	embedScope     = "scope"
	embedNotUser   = "not_delegated_user"
	embedUnavail   = "unavailable"
	embedRateLimit = "rate_limited"
)

// maxEmbedTokenBytes bounds the identity token we are willing to parse.
const maxEmbedTokenBytes = 16 << 10

// EmbedConfigured reports whether the Microsoft 365 token exchange is set up:
// it needs at least one accepted audience.
func (s *Service) EmbedConfigured() bool { return len(s.embedAudiences) > 0 }

// EmbedAudiences returns the accepted audiences, for the embed page to know
// which resource to ask the host for.
func (s *Service) EmbedAudiences() []string { return slices.Clone(s.embedAudiences) }

// ExchangeEntraToken verifies a Microsoft Entra ID access token that a
// Microsoft 365 host obtained for Kpivia's API and returns an embed session
// of the Kpivia user it identifies (ADR-0022).
//
// The issuer of the token must be the issuer of an enabled OpenID Connect
// provider, which makes the configured providers the tenant allow-list. The
// signature, issuer, expiry and not-before are verified against that
// provider's key set; audience, tenant, version and delegated scope are
// checked here. The person is found, linked or provisioned by the provider's
// rules, and the provider's group mappings are applied. Failures are
// *Failure values (or *auth.RateLimitError); details go to the audit log.
func (s *Service) ExchangeEntraToken(ctx context.Context, raw string) (*auth.NewAPIToken, error) {
	if err := s.auth.AllowIP(ctx, "embed"); err != nil {
		return nil, &Failure{Code: CodeRateLimited}
	}
	if !s.EmbedConfigured() {
		return nil, s.embedFailed(ctx, uuid.Nil, nil, embedUnavail, CodeUnavailable)
	}
	if raw == "" || len(raw) > maxEmbedTokenBytes {
		return nil, s.embedFailed(ctx, uuid.Nil, nil, embedBadToken, CodeTokenInvalid)
	}
	iss, ok := unverifiedIssuer(raw)
	if !ok {
		return nil, s.embedFailed(ctx, uuid.Nil, nil, embedBadToken, CodeTokenInvalid)
	}
	row, err := s.q.GetEnabledProviderByIssuer(ctx, iss)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, s.embedFailed(ctx, uuid.Nil, nil, embedNoIssuer, CodeTokenInvalid)
	}
	if err != nil {
		return nil, err
	}
	p := toProvider(row)
	prov, err := s.discover(ctx, p.IssuerURL)
	if err != nil {
		return nil, s.embedFailed(ctx, p.ID, nil, embedUnavail, CodeUnavailable)
	}
	hc := oidc.ClientContext(ctx, s.client)
	// The audience is checked below against the embed audiences: the token is
	// an access token for Kpivia's API, not an ID token for the client.
	idt, err := prov.Verifier(&oidc.Config{
		SkipClientIDCheck: true, SupportedSigningAlgs: []string{oidc.RS256, oidc.ES256, oidc.PS256},
	}).Verify(hc, raw)
	if err != nil {
		return nil, s.embedFailed(ctx, p.ID, nil, embedBadToken, CodeTokenInvalid)
	}
	var claims map[string]any
	if err := idt.Claims(&claims); err != nil {
		return nil, s.embedFailed(ctx, p.ID, nil, embedBadToken, CodeTokenInvalid)
	}
	identity, reason := s.entraIdentity(p, idt.Issuer, idt.Audience, claims)
	if reason != "" {
		return nil, s.embedFailed(ctx, p.ID, nil, reason, CodeTokenInvalid)
	}

	user, code, err := s.resolveUser(ctx, p.policy(), identity)
	if err != nil {
		return nil, err
	}
	if code != "" {
		return nil, s.embedFailed(ctx, p.ID, user, code, code)
	}
	// Group mappings follow the token's groups, but only when it carries
	// them: with too many groups Entra sends a reference instead, and an
	// absent claim must not strip roles that an earlier sign-in granted.
	if hasGroups(claims, p.GroupsClaim) {
		if err := s.syncRoles(ctx, p.policy(), *user, identity.Groups); err != nil {
			return nil, err
		}
	}

	session, err := s.auth.CreateEmbedSession(ctx, auth.EmbedSessionRequest{
		UserID: user.ID, Scopes: EmbedScopes(), Lifetime: time.Until(idt.Expiry), Source: "microsoft",
		Details: map[string]any{"provider_id": p.ID.String(), "tenant_id": tenantOf(claims)},
	})
	switch {
	case errors.Is(err, auth.ErrNotFound), errors.Is(err, auth.ErrInvalidExpiry):
		return nil, s.embedFailed(ctx, p.ID, user, CodeAccountOff, CodeAccountOff)
	case err != nil:
		return nil, err
	}
	return session, nil
}

// entraIdentity checks the claims of a verified token and maps them to the
// identity that signs in. A non-empty reason means the token is refused.
func (s *Service) entraIdentity(p Provider, issuer string, audience []string, claims map[string]any) (Identity, string) {
	if !slices.ContainsFunc(audience, func(a string) bool { return slices.Contains(s.embedAudiences, a) }) {
		return Identity{}, embedAudience
	}
	if v, _ := claims["ver"].(string); v != "2.0" {
		return Identity{}, embedVersion
	}
	tid, issuerTenant := tenantOf(claims), tenantOfIssuer(issuer)
	if tid == "" || issuerTenant == "" || !strings.EqualFold(tid, issuerTenant) {
		return Identity{}, embedTenant
	}
	oid, _ := claims["oid"].(string)
	if _, err := uuid.Parse(oid); err != nil {
		return Identity{}, embedNotUser
	}
	if t, _ := claims["idtyp"].(string); t == "app" {
		return Identity{}, embedNotUser
	}
	scp, _ := claims["scp"].(string)
	if !slices.Contains(strings.Fields(scp), s.embedScope) {
		return Identity{}, embedScope
	}

	// Entra ID does not send email_verified. xms_edov, an optional claim, says
	// the domain owner verified the address; without it the address does not
	// count as verified and linking falls back to SCIM provisioning.
	mapped := make(map[string]any, len(claims)+2)
	for k, v := range claims {
		mapped[k] = v
	}
	mapped["sub"] = "entra:" + strings.ToLower(tid) + ":" + strings.ToLower(oid)
	mapped["email_verified"] = boolClaim(mapped["xms_edov"]) || oneClaim(mapped["xms_edov"])
	if stringClaim(mapped, p.EmailClaim) == "" {
		for _, k := range []string{"preferred_username", "upn"} {
			if v, _ := claims[k].(string); strings.Contains(v, "@") {
				mapped[p.EmailClaim] = v
				break
			}
		}
	}
	id, err := MapClaims(p.EmailClaim, p.NameClaim, p.GroupsClaim, p.TrustEmail, mapped)
	if err != nil {
		return Identity{}, embedBadToken
	}
	id.MFAAsserted = false // Kpivia's MFA policy is not satisfied by an embed
	return id, ""
}

// embedFailed audits a failed exchange (reason code only, never claims) and
// returns the failure for the caller.
func (s *Service) embedFailed(ctx context.Context, providerID uuid.UUID, u *auth.User, reason, code string) error {
	e := audit.Event{
		Actor: audit.Actor{Type: audit.ActorAnonymous}, Action: "auth.embed.session.failed", Outcome: audit.Failure,
		Details: map[string]any{"reason": reason, "source": "microsoft"},
	}
	if providerID != uuid.Nil {
		e.Target = providerTarget(providerID)
		e.Details["provider_id"] = providerID.String()
	}
	if u != nil {
		e.Actor = audit.Actor{Type: audit.ActorUser, ID: u.ID.String(), Name: u.Email}
	}
	if err := s.record(ctx, nil, e); err != nil {
		return err
	}
	return &Failure{Code: code}
}

// unverifiedIssuer reads the iss claim of a JWT without verifying it, only to
// choose which provider's keys verify the token. Nothing else is read from an
// unverified token.
func unverifiedIssuer(raw string) (string, bool) {
	parts := strings.Split(raw, ".")
	if len(parts) != 3 {
		return "", false
	}
	body, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return "", false
	}
	var c struct {
		Iss string `json:"iss"`
	}
	if json.Unmarshal(body, &c) != nil || c.Iss == "" || len(c.Iss) > 2048 {
		return "", false
	}
	return c.Iss, true
}

// tenantOfIssuer returns the tenant ID in an Entra ID v2.0 issuer
// (https://login.microsoftonline.com/<tenant>/v2.0), or "".
func tenantOfIssuer(issuer string) string {
	u, err := url.Parse(issuer)
	if err != nil {
		return ""
	}
	segs := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(segs) != 2 || segs[1] != "v2.0" {
		return ""
	}
	if _, err := uuid.Parse(segs[0]); err != nil {
		return ""
	}
	return segs[0]
}

func tenantOf(claims map[string]any) string {
	t, _ := claims["tid"].(string)
	if _, err := uuid.Parse(t); err != nil {
		return ""
	}
	return t
}

// oneClaim accepts the numeric 1 that Entra uses for some optional claims.
func oneClaim(v any) bool {
	switch x := v.(type) {
	case float64:
		return x == 1
	case string:
		return x == "1"
	}
	return false
}

// hasGroups reports whether the token carries its groups: the claim is
// present and not replaced by an overage reference.
func hasGroups(claims map[string]any, name string) bool {
	if names, ok := claims["_claim_names"].(map[string]any); ok {
		if _, over := names["groups"]; over {
			return false
		}
	}
	return lookupClaim(claims, name) != nil
}
