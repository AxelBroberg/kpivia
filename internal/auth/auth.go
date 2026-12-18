// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Package auth authenticates people and service accounts: local accounts
// with Argon2id passwords, server-side sessions, invites and password resets
// (and, in later changes, MFA, OIDC and API tokens).
//
// Other modules depend only on the small surface in this file:
//
//   - CurrentUser(ctx) returns the authenticated user of a request;
//   - Middleware authenticates requests and enforces CSRF protection;
//   - FirstUserHook lets internal/authz make the first user an administrator.
//
// Permissions of API operations are enforced centrally by internal/api from
// the OpenAPI spec (x-kpivia-permission); this package only authenticates.
//
// Sessions are opaque random tokens in an HttpOnly cookie. Only their
// SHA-256 is stored, so a database leak does not yield usable sessions.
// Unsafe requests from a session must carry the session's CSRF token in the
// X-CSRF-Token header, in addition to the cross-origin checks of
// http.CrossOriginProtection.
package auth

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
)

// Kind distinguishes people from non-human identities.
type Kind string

// User kinds.
const (
	KindUser           Kind = "user"
	KindServiceAccount Kind = "service_account"
)

// Status is a user's lifecycle state.
type Status string

// User statuses.
const (
	StatusInvited  Status = "invited"
	StatusActive   Status = "active"
	StatusDisabled Status = "disabled"
)

// Who disabled a person (users.disabled_by). The identity provider (SCIM)
// may re-enable only people it disabled itself.
const (
	DisabledByAdmin = "admin"
	DisabledByScim  = "scim"
)

// User is an account. It never carries credentials.
type User struct {
	ID          uuid.UUID
	Kind        Kind
	Email       string
	DisplayName string
	Status      Status
	HasPassword bool
	// FormatRegion is the region (for example sv-SE) that formats the
	// person's numbers and dates; empty follows the interface language.
	FormatRegion string
	// Language is the interface language the person chose (for example sv or
	// nl-BE); empty means not chosen. It selects the language of emails.
	Language string
	// MFAEnabled is set by ListUsers and GetUser.
	MFAEnabled  bool
	LastLoginAt *time.Time
	CreatedAt   time.Time
}

// SAMLACSPath is the assertion consumer service of SAML sign-in. It is the
// one unsafe endpoint that browsers legitimately call cross-site.
const SAMLACSPath = "/api/v1/auth/saml/acs"

// EmbedExchangePath exchanges a Microsoft Entra ID token for an embed
// session. The token is the credential, so cookies are neither read nor
// subject to the CSRF check on it, like the SAML ACS.
const EmbedExchangePath = "/api/v1/embed/microsoft/session"

// Method says how a principal authenticated.
type Method string

// Authentication methods.
const (
	MethodPassword Method = "password"
	// MethodMFA is a password plus a second factor (TOTP, recovery code or
	// passkey as second factor).
	MethodMFA      Method = "mfa"
	MethodOIDC     Method = "oidc"
	MethodSAML     Method = "saml"
	MethodPasskey  Method = "passkey"
	MethodAPIToken Method = "api_token"
)

// Principal is the authenticated identity of a request.
type Principal struct {
	User User
	// SessionID is set for browser sessions.
	SessionID uuid.UUID
	Method    Method
	// AuthenticatedAt is when credentials were last presented.
	AuthenticatedAt time.Time
	// CSRFToken must accompany unsafe requests made with the session cookie.
	CSRFToken string
	// TokenID and TokenName are set for API tokens (Method MethodAPIToken).
	TokenID   uuid.UUID
	TokenName string
	// Scopes, when non-nil, limits an API token to these permissions.
	Scopes []string
	// Embed is set for embed sessions (Method MethodAPIToken, token kind
	// embed): short-lived tokens from the Microsoft 365 token exchange.
	Embed bool
	// MFAEnrolmentRequired is set for sessions of users whom the instance's
	// MFA policy requires to enrol a second factor but who have not yet
	// done so. Such sessions may only use the enrolment operations.
	MFAEnrolmentRequired bool
	// MFAVerified is set for sessions that proved a second factor: the
	// identity provider's amr claim or a local factor after an OIDC sign-in.
	MFAVerified bool
}

type principalKey struct{}

// WithPrincipal returns ctx carrying p. Tests and other authenticators
// (API tokens) use it; Middleware sets it for sessions.
func WithPrincipal(ctx context.Context, p *Principal) context.Context {
	return context.WithValue(ctx, principalKey{}, p)
}

// PrincipalFrom returns the request's principal, if authenticated.
func PrincipalFrom(ctx context.Context) (*Principal, bool) {
	p, ok := ctx.Value(principalKey{}).(*Principal)
	return p, ok && p != nil
}

// CurrentUser returns the authenticated user of the request.
func CurrentUser(ctx context.Context) (User, bool) {
	p, ok := PrincipalFrom(ctx)
	if !ok {
		return User{}, false
	}
	return p.User, true
}

// Errors returned by Service methods. The API maps them to problem
// details with user-facing messages.
var (
	// ErrInvalidCredentials covers unknown email, wrong password, locked,
	// disabled and invited accounts alike, so that sign-in does not reveal
	// which accounts exist.
	ErrInvalidCredentials = errors.New("auth: invalid credentials")
	ErrUnauthenticated    = errors.New("auth: not authenticated")
	ErrRateLimited        = errors.New("auth: rate limited")
	ErrInvalidToken       = errors.New("auth: invalid or expired token")
	ErrSetupDone          = errors.New("auth: setup already completed")
	ErrEmailTaken         = errors.New("auth: email already in use")
	// ErrSeatLimit: the license's seats are used up and the courtesy window
	// has passed, so nobody new can be activated (internal/seats). People who
	// are already active are never affected.
	ErrSeatLimit    = errors.New("auth: license seat limit reached")
	ErrInvalidEmail = errors.New("auth: invalid email address")
	ErrInvalidName  = errors.New("auth: invalid display name")
	// ErrInvalidRegion: not one of the supported format regions.
	ErrInvalidRegion = errors.New("auth: unsupported format region")
	// ErrInvalidLanguage: not one of the supported interface languages.
	ErrInvalidLanguage = errors.New("auth: unsupported language")
	ErrNotFound        = errors.New("auth: not found")
	ErrWrongPassword   = errors.New("auth: current password is incorrect")
	ErrNoPublicURL     = errors.New("auth: KPIVIA_PUBLIC_URL is not set")
	ErrSelf            = errors.New("auth: cannot do this to your own account")
	// ErrInvalidExpiry: an API token's expiry is in the past or beyond the
	// configured maximum lifetime.
	ErrInvalidExpiry = errors.New("auth: invalid token expiry")
	// ErrSessionRequired: the operation needs a browser session, not an API
	// token (creating tokens, changing passwords).
	ErrSessionRequired = errors.New("auth: a signed-in browser session is required")
	// ErrInvalidScope: an API token scope is not a known permission.
	ErrInvalidScope = errors.New("auth: unknown token scope")
	// ErrInvalidMFA covers every failure of the second step of a sign-in
	// (wrong or reused code, expired or unknown challenge, locked account).
	ErrInvalidMFA = errors.New("auth: invalid verification code")
	// ErrInvalidCode: a second-factor code or WebAuthn response given while
	// enrolling was wrong (a client error, unlike ErrInvalidMFA at sign-in).
	ErrInvalidCode = errors.New("auth: invalid code")
	// ErrReauthRequired: the operation needs a recent password confirmation.
	ErrReauthRequired = errors.New("auth: recent re-authentication required")
	// ErrMFAUnavailable: stored-secret encryption or WebAuthn is not configured.
	ErrMFAUnavailable = errors.New("auth: this authentication method is not available")
	// ErrMFAAlreadyEnrolled: the user already has an active authenticator app.
	ErrMFAAlreadyEnrolled = errors.New("auth: authenticator app already set up")
	// ErrMFANotEnrolled: the operation needs a second factor the user lacks.
	ErrMFANotEnrolled = errors.New("auth: no second factor is set up")
	// ErrInvalidMFAPolicy: unknown value for the MFA policy.
	ErrInvalidMFAPolicy = errors.New("auth: unknown MFA policy")
	// ErrMFAEnrolmentRequired: the session may only enrol a second factor.
	ErrMFAEnrolmentRequired = errors.New("auth: multi-factor authentication must be set up first")
	// ErrSSOEnforced: password sign-in is refused because the instance
	// enforces single sign-on and the email is not on the break-glass list.
	ErrSSOEnforced = errors.New("auth: single sign-on is required")
	// ErrInvalidSSOSettings: the SSO settings are invalid (for example an
	// invalid break-glass email address).
	ErrInvalidSSOSettings = errors.New("auth: invalid single sign-on settings")
)
