// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package sso

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"golang.org/x/oauth2"

	"github.com/AxelBroberg/kpivia/internal/audit"
	"github.com/AxelBroberg/kpivia/internal/auth"
	"github.com/AxelBroberg/kpivia/internal/authz"
	"github.com/AxelBroberg/kpivia/internal/platform/logging"
	"github.com/AxelBroberg/kpivia/internal/sso/queries"
)

// LoginTTL is how long a started login stays valid.
const LoginTTL = 10 * time.Minute

// Failure codes of a sign-in. They are the only detail the browser gets
// (as ?ssoError=<code> on the sign-in page) and what the audit log records.
const (
	CodeUnavailable    = "sso_unavailable"
	CodeInvalidState   = "invalid_state"
	CodeIDPError       = "idp_error"
	CodeExchangeFailed = "exchange_failed"
	CodeTokenInvalid   = "token_invalid"
	CodeNoEmail        = "no_email"
	CodeEmailUnverif   = "email_unverified"
	CodeNoAccount      = "no_account"
	CodePrivilegedLink = "privileged_account"
	CodeAccountOff     = "account_disabled"
	// CodeSeatLimit: the license has no free seat for a new person.
	CodeSeatLimit   = "seat_limit"
	CodeRateLimited = "rate_limited"
	CodeInternal    = "error"
)

// Failure is a sign-in that did not succeed, with the code to show.
type Failure struct{ Code string }

func (f *Failure) Error() string { return "sso: sign-in failed: " + f.Code }

// StartResult is a started login.
type StartResult struct {
	// URL is where to send the browser.
	URL string
	// State goes into the browser cookie (see auth.SetSSOCookie).
	State string
}

// Start creates a pending login and returns the provider's authorisation
// URL. redirect is the same-origin path to return to after sign-in.
func (s *Service) Start(ctx context.Context, providerID uuid.UUID, redirect string) (*StartResult, error) {
	if !s.Configured() {
		return nil, ErrUnavailable
	}
	if err := s.auth.AllowIP(ctx, "sso"); err != nil {
		return nil, err
	}
	row, err := s.q.GetProvider(ctx, providerID)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && !row.Enabled) {
		return nil, ErrUnavailable
	}
	if err != nil {
		return nil, err
	}
	p := toProvider(row)
	prov, err := s.discover(ctx, p.IssuerURL)
	if err != nil {
		logging.FromContext(ctx).WarnContext(ctx, "sso discovery failed", "provider_id", p.ID.String(), "result", failedDiscovery(err).Code)
		return nil, ErrUnavailable
	}
	state, err := newSecret()
	if err != nil {
		return nil, err
	}
	nonce, err := newSecret()
	if err != nil {
		return nil, err
	}
	verifier := oauth2.GenerateVerifier()
	id := uuid.Must(uuid.NewV7())
	enc, err := s.cipher.Encrypt(ctx, []byte(verifier), verifierAAD(id))
	if err != nil {
		return nil, err
	}
	_, _ = s.q.DeleteExpiredLoginStates(ctx)
	if err := s.q.CreateLoginState(ctx, queries.CreateLoginStateParams{
		ID: id, StateHash: hashState(state), ProviderID: p.ID, Nonce: nonce, CodeVerifier: enc,
		RedirectTo: SafeRedirect(redirect), ExpiresAt: time.Now().Add(LoginTTL),
	}); err != nil {
		return nil, err
	}
	cfg := s.oauthConfig(p, "", prov)
	return &StartResult{
		URL:   cfg.AuthCodeURL(state, oauth2.S256ChallengeOption(verifier), oidc.Nonce(nonce)),
		State: state,
	}, nil
}

func (s *Service) oauthConfig(p Provider, secret string, prov *oidc.Provider) *oauth2.Config {
	return &oauth2.Config{
		ClientID: p.ClientID, ClientSecret: secret, Endpoint: prov.Endpoint(), RedirectURL: s.CallbackURL(), Scopes: p.Scopes,
	}
}

// discover returns the (cached) provider for issuer. The context of
// NewProvider also serves the key set's later fetches, so it must outlive
// the request; the client's timeouts bound each call.
func (s *Service) discover(ctx context.Context, issuer string) (*oidc.Provider, error) {
	if err := ValidateIssuerURL(issuer); err != nil {
		return nil, err
	}
	s.mu.Lock()
	d, ok := s.discovery[issuer]
	s.mu.Unlock()
	if ok && time.Since(d.at) < discoveryTTL {
		return d.p, nil
	}
	bg := oidc.ClientContext(context.WithoutCancel(ctx), s.client)
	p, err := oidc.NewProvider(bg, issuer)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	s.discovery[issuer] = discovered{p: p, at: time.Now()}
	s.mu.Unlock()
	return p, nil
}

// CallbackInput is what the browser brings back.
type CallbackInput struct {
	// CookieState is the value of the state cookie ("" if absent).
	CookieState string
	// State, Code and Error are the query parameters of the callback URL.
	State, Code, Error string
}

// CallbackResult is a successful sign-in: a session, or a second-factor
// challenge to complete (auth.CompleteMFA) first.
type CallbackResult struct {
	Session *auth.NewSession
	MFA     *auth.MFAChallenge
	// Redirect is the same-origin path to continue at.
	Redirect string
}

// Callback completes a login. Every failure is a *Failure (or a
// *auth.RateLimitError); details stay in the audit log's reason code.
func (s *Service) Callback(ctx context.Context, in CallbackInput) (*CallbackResult, error) {
	if err := s.auth.AllowIP(ctx, "sso"); err != nil {
		return nil, &Failure{Code: CodeRateLimited}
	}
	if !s.Configured() {
		return nil, s.failed(ctx, uuid.Nil, nil, CodeUnavailable)
	}
	if !sameState(in.CookieState, in.State) {
		return nil, s.failed(ctx, uuid.Nil, nil, CodeInvalidState)
	}
	st, err := s.q.ConsumeLoginState(ctx, hashState(in.State)) // single use
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, s.failed(ctx, uuid.Nil, nil, CodeInvalidState)
	}
	if err != nil {
		return nil, err
	}
	row, err := s.q.GetProvider(ctx, st.ProviderID)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && !row.Enabled) {
		return nil, s.failed(ctx, st.ProviderID, nil, CodeUnavailable)
	}
	if err != nil {
		return nil, err
	}
	p := toProvider(row)
	if in.Error != "" || in.Code == "" || len(in.Code) > 4096 {
		return nil, s.failed(ctx, p.ID, nil, CodeIDPError)
	}
	id, code, err := s.exchange(ctx, p, row.ClientSecret, st, in.Code)
	if err != nil {
		return nil, err
	}
	if code != "" {
		return nil, s.failed(ctx, p.ID, nil, code)
	}
	return s.completeSignIn(ctx, auth.MethodOIDC, p.policy(), id, st.RedirectTo)
}

// completeSignIn is what follows a verified identity, whatever the protocol:
// find or create the person, synchronise roles and create the session (or the
// second-factor challenge).
func (s *Service) completeSignIn(ctx context.Context, method auth.Method, p policy, id Identity, redirect string) (*CallbackResult, error) {
	user, code, err := s.resolveUser(ctx, p, id)
	if err != nil {
		return nil, err
	}
	if code != "" {
		return nil, s.failedAs(ctx, method, p.ID, user, code)
	}
	if err := s.syncRoles(ctx, p, *user, id.Groups); err != nil {
		return nil, err
	}
	res, err := s.auth.SignInExternal(ctx, auth.ExternalSignIn{
		UserID: user.ID, Method: method, MFAAsserted: id.MFAAsserted,
		Event: audit.Event{
			Action: "auth.sso.login", Outcome: audit.Success,
			Details: map[string]any{"provider_id": p.ID.String(), "method": string(method), "mfa_asserted": id.MFAAsserted},
		},
	})
	if errors.Is(err, auth.ErrInvalidCredentials) {
		return nil, s.failedAs(ctx, method, p.ID, user, CodeAccountOff)
	}
	if err != nil {
		return nil, err
	}
	if res.MFA != nil {
		err = s.record(ctx, nil, audit.Event{
			Actor: audit.Actor{Type: audit.ActorUser, ID: user.ID.String(), Name: user.Email}, Action: "auth.sso.login",
			Target: audit.Target{Type: "user", ID: user.ID.String()}, Outcome: audit.Success,
			Details: map[string]any{"provider_id": p.ID.String(), "method": string(method), "second_factor": "pending"},
		})
		if err != nil {
			return nil, err
		}
	}
	return &CallbackResult{Session: res.Session, MFA: res.MFA, Redirect: redirect}, nil
}

// exchange trades the code for tokens and verifies the ID token. It returns
// a failure code, never an error, for anything the identity provider or the
// user caused.
func (s *Service) exchange(ctx context.Context, p Provider, encSecret []byte, st queries.SsoLoginState, code string) (Identity, string, error) {
	var secret string
	if len(encSecret) > 0 {
		b, err := s.cipher.Decrypt(ctx, encSecret, secretAAD(p.ID))
		if err != nil {
			return Identity{}, "", fmt.Errorf("decrypt client secret: %w", err)
		}
		secret = string(b)
	}
	verifier, err := s.cipher.Decrypt(ctx, st.CodeVerifier, verifierAAD(st.ID))
	if err != nil {
		return Identity{}, "", fmt.Errorf("decrypt code verifier: %w", err)
	}
	prov, err := s.discover(ctx, p.IssuerURL)
	if err != nil {
		return Identity{}, CodeUnavailable, nil
	}
	hc := oidc.ClientContext(ctx, s.client)
	tok, err := s.oauthConfig(p, secret, prov).Exchange(hc, code, oauth2.VerifierOption(string(verifier)))
	if err != nil {
		return Identity{}, CodeExchangeFailed, nil
	}
	raw, _ := tok.Extra("id_token").(string)
	if raw == "" {
		return Identity{}, CodeTokenInvalid, nil
	}
	idt, err := prov.Verifier(&oidc.Config{
		ClientID: p.ClientID, SupportedSigningAlgs: []string{oidc.RS256, oidc.ES256, oidc.PS256},
	}).Verify(hc, raw)
	if err != nil || !sameNonce(idt.Nonce, st.Nonce) {
		return Identity{}, CodeTokenInvalid, nil
	}
	var claims map[string]any
	if err := idt.Claims(&claims); err != nil {
		return Identity{}, CodeTokenInvalid, nil
	}
	id, err := MapClaims(p.EmailClaim, p.NameClaim, p.GroupsClaim, p.TrustEmail, claims)
	if err != nil {
		return Identity{}, CodeTokenInvalid, nil
	}
	return id, "", nil
}

// policy is what the sign-in rules (linking, provisioning, role mapping)
// need of a provider, whatever its kind: OpenID Connect and SAML providers
// share them.
type policy struct {
	ID                   uuid.UUID
	JIT                  bool
	DefaultRole          string
	Mappings             []GroupRole
	RequireEmailVerified bool
	// AllowPrivilegedLinking: an existing account that holds privileged
	// permissions may be linked by email (never through a directory's trust).
	AllowPrivilegedLinking bool
}

func (p Provider) policy() policy {
	return policy{ID: p.ID, JIT: p.JITProvisioning, DefaultRole: p.DefaultRole, Mappings: p.GroupRoleMappings,
		RequireEmailVerified: p.RequireEmailVerified, AllowPrivilegedLinking: p.AllowPrivilegedLinking}
}

// failed audits a failed sign-in and returns it. No tokens, codes or
// claims are recorded, only the provider and a reason code.
func (s *Service) failed(ctx context.Context, providerID uuid.UUID, u *auth.User, code string) error {
	return s.failedAs(ctx, auth.MethodOIDC, providerID, u, code)
}

// failedAs is failed for a sign-in by the given method (oidc or saml).
func (s *Service) failedAs(ctx context.Context, method auth.Method, providerID uuid.UUID, u *auth.User, code string) error {
	return s.failedWith(ctx, method, providerID, u, code, "")
}

// failedWith is failedAs with a detail code for the audit log (SAML).
func (s *Service) failedWith(ctx context.Context, method auth.Method, providerID uuid.UUID, u *auth.User, code, detail string) error {
	e := audit.Event{
		Actor: audit.Actor{Type: audit.ActorAnonymous}, Action: "auth.sso.login", Outcome: audit.Failure,
		Details: map[string]any{"reason": code, "method": string(method)},
	}
	if detail != "" {
		e.Details["detail"] = detail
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

// resolveUser finds or creates the person for id. A non-empty code means
// the sign-in is refused (the returned user, if any, is who it concerned).
// Linking by email needs the provider to assert that the address is
// verified; an unverified address is never matched.
func (s *Service) resolveUser(ctx context.Context, p policy, id Identity) (*auth.User, string, error) {
	var lastErr error
	for range 2 { // a concurrent first sign-in of the same person may win the race
		u, code, err := s.resolveOnce(ctx, p, id)
		if err == nil {
			return u, code, nil
		}
		if !errors.Is(err, errRaced) {
			return nil, "", err
		}
		lastErr = err
	}
	return nil, "", lastErr
}

var errRaced = errors.New("sso: concurrent sign-in")

func (s *Service) resolveOnce(ctx context.Context, p policy, id Identity) (*auth.User, string, error) {
	ident, err := s.q.GetIdentity(ctx, queries.GetIdentityParams{ProviderID: p.ID, Subject: id.Subject})
	if err == nil {
		u, err := s.auth.UserByID(ctx, ident.UserID)
		if err != nil {
			return nil, "", err
		}
		if u.Status == auth.StatusDisabled || u.Kind != auth.KindUser {
			return &u, CodeAccountOff, nil
		}
		_ = s.q.TouchIdentity(ctx, ident.ID)
		return &u, "", nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return nil, "", err
	}

	email, nerr := auth.NormaliseEmail(id.Email)
	if nerr != nil {
		return nil, CodeNoEmail, nil
	}
	existing, err := s.auth.UserByEmail(ctx, email)
	switch {
	case err == nil:
		// Never link on an address nobody vouches for: the provider, or the
		// provisioning source (SCIM) that created the person for it.
		viaDirectory := false
		// An account that holds privileged permissions is only linked by
		// email when the provider verified the address and an administrator
		// allowed it for this provider; the directory's word is not enough.
		if existing.Kind == auth.KindUser {
			priv, err := s.isPrivileged(ctx, existing.ID)
			if err != nil {
				return nil, "", err
			}
			if priv && (!id.EmailVerified || !p.AllowPrivilegedLinking) {
				return nil, CodePrivilegedLink, nil
			}
		}
		if !id.EmailVerified {
			if viaDirectory, err = s.directoryVouches(ctx, p.ID, existing.ID); err != nil {
				return nil, "", err
			}
			if !viaDirectory {
				return nil, CodeEmailUnverif, nil
			}
		}
		return s.link(ctx, p, id, existing, viaDirectory)
	case errors.Is(err, auth.ErrNotFound):
		if !id.EmailVerified && p.RequireEmailVerified {
			return nil, CodeEmailUnverif, nil
		}
		if !p.JIT {
			return nil, CodeNoAccount, nil
		}
		return s.provision(ctx, p, id, email)
	default:
		return nil, "", err
	}
}

// isPrivileged reports whether the user holds privileged permissions. It
// fails closed: without a check every account counts as privileged.
func (s *Service) isPrivileged(ctx context.Context, userID uuid.UUID) (bool, error) {
	if s.privileged == nil {
		return true, nil
	}
	return s.privileged(ctx, userID)
}

func (s *Service) directoryVouches(ctx context.Context, providerID, userID uuid.UUID) (bool, error) {
	if s.directory == nil {
		return false, nil
	}
	return s.directory.TrustsEmail(ctx, providerID, userID)
}

// link attaches the identity to an existing user whose email the provider
// verified or the provisioning source vouched for (the caller checked). A
// person that SCIM provisioned gets the provider's default role when first
// linked, like a person provisioned by their first sign-in.
func (s *Service) link(ctx context.Context, p policy, id Identity, u auth.User, viaDirectory bool) (*auth.User, string, error) {
	if u.Kind != auth.KindUser {
		return nil, CodeNoAccount, nil
	}
	if u.Status == auth.StatusDisabled {
		return &u, CodeAccountOff, nil
	}
	activated := u.Status == auth.StatusInvited
	err := s.inTx(ctx, func(tx pgx.Tx, q *queries.Queries) error {
		if activated {
			if err := s.auth.ActivateInvitedUser(ctx, tx, u.ID); err != nil {
				return err
			}
		}
		if err := q.CreateIdentity(ctx, queries.CreateIdentityParams{ID: uuid.Must(uuid.NewV7()), ProviderID: p.ID, Subject: id.Subject, UserID: u.ID}); err != nil {
			if isUniqueViolation(err) {
				return errRaced
			}
			return err
		}
		if viaDirectory && p.DefaultRole != "" {
			if err := s.roles.AssignRoleTx(ctx, tx, p.DefaultRole, authz.UserPrincipal(u.ID)); err != nil && !errors.Is(err, authz.ErrNotFound) {
				return err
			}
		}
		return s.record(ctx, tx, audit.Event{
			Actor: audit.Actor{Type: audit.ActorUser, ID: u.ID.String(), Name: u.Email}, Action: "auth.sso.link",
			Target: audit.Target{Type: "user", ID: u.ID.String()}, Outcome: audit.Success,
			Details: map[string]any{"provider_id": p.ID.String(), "activated_invite": activated, "via_scim": viaDirectory},
		})
	})
	if errors.Is(err, auth.ErrSeatLimit) {
		return nil, CodeSeatLimit, nil
	}
	if err != nil {
		return nil, "", err
	}
	u.Status = auth.StatusActive
	return &u, "", nil
}

// provision creates the user of a first sign-in (JIT). The first-user hook
// does not run, so nobody becomes an administrator this way; the provider's
// default role is assigned in the same transaction.
func (s *Service) provision(ctx context.Context, p policy, id Identity, email string) (*auth.User, string, error) {
	var u auth.User
	err := s.inTx(ctx, func(tx pgx.Tx, q *queries.Queries) error {
		var err error
		if u, err = s.auth.ProvisionExternalUser(ctx, tx, email, id.displayName()); err != nil {
			if errors.Is(err, auth.ErrEmailTaken) {
				return errRaced
			}
			return err
		}
		if err := q.CreateIdentity(ctx, queries.CreateIdentityParams{ID: uuid.Must(uuid.NewV7()), ProviderID: p.ID, Subject: id.Subject, UserID: u.ID}); err != nil {
			if isUniqueViolation(err) {
				return errRaced
			}
			return err
		}
		if p.DefaultRole != "" {
			if err := s.roles.AssignRoleTx(ctx, tx, p.DefaultRole, authz.UserPrincipal(u.ID)); err != nil {
				return err
			}
		}
		return s.record(ctx, tx, audit.Event{
			Actor: audit.Actor{Type: audit.ActorUser, ID: u.ID.String(), Name: u.Email}, Action: "auth.sso.provision",
			Target: audit.Target{Type: "user", ID: u.ID.String()}, Outcome: audit.Success,
			Details: map[string]any{"provider_id": p.ID.String(), "default_role": p.DefaultRole},
		})
	})
	if errors.Is(err, auth.ErrSeatLimit) {
		return nil, CodeSeatLimit, nil
	}
	if err != nil {
		return nil, "", err
	}
	return &u, "", nil
}

// syncRoles makes the roles that group mappings grant match the groups of
// this sign-in. It adds missing roles and removes roles it granted earlier
// that no longer apply, and touches nothing else: a role somebody assigned
// by hand is neither tracked nor removed.
func (s *Service) syncRoles(ctx context.Context, p policy, u auth.User, groups []string) error {
	tracked, err := s.q.ListSyncedRoles(ctx, queries.ListSyncedRolesParams{UserID: u.ID, ProviderID: p.ID})
	if err != nil {
		return err
	}
	if len(p.Mappings) == 0 && len(tracked) == 0 {
		return nil
	}
	desired := DesiredRoles(p.Mappings, groups)
	principal := authz.UserPrincipal(u.ID)
	var added, removed []string
	for _, role := range desired {
		has, err := s.q.UserHasRole(ctx, queries.UserHasRoleParams{PrincipalID: u.ID, Key: role})
		if err != nil {
			return err
		}
		if has {
			continue // tracked already, or assigned by hand: leave it
		}
		if err := s.roles.AssignRole(ctx, role, principal); err != nil {
			if errors.Is(err, authz.ErrNotFound) {
				logging.FromContext(ctx).WarnContext(ctx, "sso group mapping refers to a missing role", "provider_id", p.ID.String(), "role", role)
				continue
			}
			return err
		}
		if err := s.q.AddSyncedRole(ctx, queries.AddSyncedRoleParams{UserID: u.ID, ProviderID: p.ID, RoleKey: role}); err != nil {
			return err
		}
		added = append(added, role)
	}
	for _, role := range tracked {
		if slices.Contains(desired, role) {
			continue
		}
		others, err := s.q.CountOtherSyncedRoleSources(ctx, queries.CountOtherSyncedRoleSourcesParams{UserID: u.ID, RoleKey: role, ProviderID: p.ID})
		if err != nil {
			return err
		}
		if others == 0 {
			err := s.roles.UnassignRole(ctx, role, principal)
			switch {
			case err == nil, errors.Is(err, authz.ErrNotFound):
			case errors.Is(err, authz.ErrLastAdmin):
				// Keep the last administrator; the next sign-in tries again.
				logging.FromContext(ctx).WarnContext(ctx, "sso did not remove the last admin role", "provider_id", p.ID.String())
				continue
			default:
				return err
			}
		}
		if err := s.q.RemoveSyncedRole(ctx, queries.RemoveSyncedRoleParams{UserID: u.ID, ProviderID: p.ID, RoleKey: role}); err != nil {
			return err
		}
		removed = append(removed, role)
	}
	if len(added)+len(removed) == 0 {
		return nil
	}
	return s.record(ctx, nil, audit.Event{
		Actor: audit.Actor{Type: audit.ActorSystem}, Action: "auth.sso.roles.sync",
		Target: audit.Target{Type: "user", ID: u.ID.String()}, Outcome: audit.Success,
		Details: map[string]any{"provider_id": p.ID.String(), "added": added, "removed": removed},
	})
}
