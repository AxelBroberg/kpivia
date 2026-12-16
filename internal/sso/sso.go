// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package sso

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/netip"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/AxelBroberg/kpivia/internal/audit"
	"github.com/AxelBroberg/kpivia/internal/auth"
	"github.com/AxelBroberg/kpivia/internal/authz"
	"github.com/AxelBroberg/kpivia/internal/sso/queries"
)

// Errors returned by Service. The API maps them to problem details.
var (
	ErrNotFound = errors.New("sso: provider not found")
	ErrInvalid  = errors.New("sso: invalid provider settings")
	ErrConflict = errors.New("sso: a provider with this name already exists")
	// ErrUnavailable: SSO cannot be used (no KPIVIA_PUBLIC_URL, no
	// encryption keys, or the provider is disabled or unknown).
	ErrUnavailable = errors.New("sso: single sign-on is not available")
)

// InvalidError explains which setting of a provider is wrong. It wraps
// ErrInvalid; its message is written for administrators and contains no
// secrets.
type InvalidError struct{ Detail string }

func (e *InvalidError) Error() string { return "sso: invalid provider settings: " + e.Detail }

// Unwrap makes errors.Is(err, ErrInvalid) work.
func (e *InvalidError) Unwrap() error { return ErrInvalid }

// Cipher encrypts stored secrets; internal/crypto's Service implements it.
type Cipher interface {
	Encrypt(ctx context.Context, plaintext, aad []byte) ([]byte, error)
	Decrypt(ctx context.Context, ciphertext, aad []byte) ([]byte, error)
}

// Roles changes role assignments; internal/authz's Service implements it.
type Roles interface {
	AssignRole(ctx context.Context, roleKey string, p authz.Principal) error
	AssignRoleTx(ctx context.Context, tx pgx.Tx, roleKey string, p authz.Principal) error
	UnassignRole(ctx context.Context, roleKey string, p authz.Principal) error
}

// Auditor records events, also inside a transaction.
type Auditor interface {
	audit.Recorder
	audit.TxRecorder
}

// Directory lets a provisioning source vouch for people (internal/scim).
type Directory interface {
	// TrustsEmail reports whether a sign-in through the provider may link to
	// the person by email although the provider does not mark the address
	// verified, because the person was provisioned for that provider.
	TrustsEmail(ctx context.Context, providerID, userID uuid.UUID) (bool, error)
}

// Deps are the collaborators of Service.
type Deps struct {
	DB     *pgxpool.Pool
	Auth   *auth.Service
	Roles  Roles
	Cipher Cipher
	Audit  Auditor
	// Privileged reports whether a user holds privileged permissions
	// (authz.PrivilegedPermissions). Without it no existing account is linked
	// by email.
	Privileged func(ctx context.Context, userID uuid.UUID) (bool, error)
	// Directory is optional: SCIM provisioning.
	Directory Directory
	Logger    *slog.Logger
	// PublicURL is KPIVIA_PUBLIC_URL; without it SSO is unavailable (the
	// callback URL derives from it).
	PublicURL string
	// EgressAllow lists private ranges that identity providers may be
	// reached at (KPIVIA_SSO_EGRESS_ALLOW); without it loopback, private
	// and link-local addresses are refused.
	EgressAllow []netip.Prefix
	// HTTPClient replaces the guarded client for identity provider traffic;
	// tests only.
	HTTPClient *http.Client
	// EmbedAudiences are the token audiences (application ID URI and client
	// ID of the Entra app registration) accepted by the Microsoft 365
	// embedding token exchange. Empty disables the exchange.
	EmbedAudiences []string
	// EmbedScope is the delegated scope an Entra token must carry for the
	// exchange; empty means DefaultEmbedScope.
	EmbedScope string
}

// Service manages identity providers and performs OIDC sign-ins.
type Service struct {
	pool       *pgxpool.Pool
	q          *queries.Queries
	auth       *auth.Service
	roles      Roles
	cipher     Cipher
	audit      Auditor
	directory  Directory
	privileged func(ctx context.Context, userID uuid.UUID) (bool, error)
	logger     *slog.Logger
	publicURL  string
	client     *http.Client

	embedAudiences []string
	embedScope     string

	mu        sync.Mutex
	discovery map[string]discovered
}

type discovered struct {
	p  *oidc.Provider
	at time.Time
}

// discoveryTTL bounds how long a provider's discovery document is reused.
const discoveryTTL = 10 * time.Minute

// New returns a Service.
func New(d Deps) *Service {
	s := &Service{
		pool: d.DB, q: queries.New(d.DB), auth: d.Auth, roles: d.Roles, cipher: d.Cipher, audit: d.Audit, directory: d.Directory, privileged: d.Privileged,
		logger: d.Logger, publicURL: d.PublicURL, client: d.HTTPClient, discovery: map[string]discovered{},
		embedAudiences: d.EmbedAudiences, embedScope: d.EmbedScope,
	}
	if s.embedScope == "" {
		s.embedScope = DefaultEmbedScope
	}
	if s.logger == nil {
		s.logger = slog.New(slog.DiscardHandler)
	}
	if s.client == nil {
		s.client = newHTTPClient(d.EgressAllow)
	}
	return s
}

// CallbackURL is the redirect URI to register at the identity provider, or
// "" when KPIVIA_PUBLIC_URL is not set.
func (s *Service) CallbackURL() string {
	if s.publicURL == "" {
		return ""
	}
	return s.publicURL + "/api/v1/auth/sso/callback"
}

// Configured reports whether the server can do SSO at all: it has a public
// URL (for the callback) and encryption keys (for secrets and PKCE
// verifiers).
func (s *Service) Configured() bool { return s.publicURL != "" && s.cipher != nil }

// Available reports whether people can sign in with SSO now: the server is
// configured for a kind of provider and at least one of that kind is enabled.
func (s *Service) Available(ctx context.Context) (bool, error) {
	if s.Configured() {
		if n, err := s.q.CountEnabledProviders(ctx); err != nil || n > 0 {
			return n > 0, err
		}
	}
	if s.SAMLConfigured() {
		n, err := s.q.CountEnabledSAMLProviders(ctx)
		return n > 0, err
	}
	return false, nil
}

func (s *Service) inTx(ctx context.Context, fn func(pgx.Tx, *queries.Queries) error) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error { return fn(tx, s.q.WithTx(tx)) })
}

func (s *Service) record(ctx context.Context, tx pgx.Tx, e audit.Event) error {
	if tx != nil {
		return s.audit.RecordTx(ctx, tx, e)
	}
	return s.audit.Record(ctx, e)
}

func providerTarget(id uuid.UUID) audit.Target {
	return audit.Target{Type: "sso_provider", ID: id.String()}
}

// currentActor is the signed-in administrator, for audit events of provider
// management.
func currentActor(ctx context.Context) audit.Actor {
	if p, ok := auth.PrincipalFrom(ctx); ok {
		a := audit.Actor{Type: audit.ActorUser, ID: p.User.ID.String(), Name: p.User.Email}
		if p.Method == auth.MethodAPIToken {
			a.Type, a.ID = audit.ActorAPIToken, p.TokenID.String()
		}
		return a
	}
	return audit.Actor{Type: audit.ActorAnonymous}
}
