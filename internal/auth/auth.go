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

// User is an account. It never carries credentials.
type User struct {
	ID          uuid.UUID
	Kind        Kind
	Email       string
	DisplayName string
	Status      Status
	HasPassword bool
	LastLoginAt *time.Time
	CreatedAt   time.Time
}

// Method says how a principal authenticated.
type Method string

// Authentication methods.
const (
	MethodPassword Method = "password"
	MethodOIDC     Method = "oidc"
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
	ErrInvalidEmail       = errors.New("auth: invalid email address")
	ErrInvalidName        = errors.New("auth: invalid display name")
	ErrNotFound           = errors.New("auth: not found")
	ErrWrongPassword      = errors.New("auth: current password is incorrect")
	ErrNoPublicURL        = errors.New("auth: KPIVIA_PUBLIC_URL is not set")
	ErrSelf               = errors.New("auth: cannot do this to your own account")
	// ErrInvalidExpiry: an API token's expiry is in the past or beyond the
	// configured maximum lifetime.
	ErrInvalidExpiry = errors.New("auth: invalid token expiry")
	// ErrSessionRequired: the operation needs a browser session, not an API
	// token (creating tokens, changing passwords).
	ErrSessionRequired = errors.New("auth: a signed-in browser session is required")
	// ErrInvalidScope: an API token scope is not a known permission.
	ErrInvalidScope = errors.New("auth: unknown token scope")
)
