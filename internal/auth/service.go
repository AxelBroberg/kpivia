// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package auth

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/mail"
	"net/netip"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/go-webauthn/webauthn/webauthn"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/AxelBroberg/kpivia/internal/audit"
	"github.com/AxelBroberg/kpivia/internal/auth/passwords"
	"github.com/AxelBroberg/kpivia/internal/auth/queries"
	"github.com/AxelBroberg/kpivia/internal/platform/logging"
	kmail "github.com/AxelBroberg/kpivia/internal/platform/mail"
)

// Config holds the settings of Service.
type Config struct {
	IdleTimeout time.Duration
	MaxAge      time.Duration
	// LockoutThreshold failed sign-ins lock an account for LockoutBase,
	// doubling with each further failure up to LockoutMax.
	LockoutThreshold int
	LockoutBase      time.Duration
	LockoutMax       time.Duration
	InviteTTL        time.Duration
	ResetTTL         time.Duration
	// PublicURL is the external base URL for links in emails ("" disables them).
	PublicURL string
	// ProductName appears in emails.
	ProductName string
	// DefaultLanguage is the language of emails to people who have not chosen
	// one and sent no Accept-Language; empty means English.
	DefaultLanguage string
	// TokenDefaultLifetime applies to API tokens created without an expiry;
	// TokenMaxLifetime caps every token's lifetime.
	TokenDefaultLifetime time.Duration
	TokenMaxLifetime     time.Duration
	// MFAChallengeTTL is how long a pending second-factor step or WebAuthn
	// ceremony stays valid.
	MFAChallengeTTL time.Duration
	// ReauthWindow is how recently a password must have been confirmed for
	// sensitive operations (removing a second factor, new recovery codes).
	ReauthWindow time.Duration
}

// DefaultConfig returns secure defaults.
func DefaultConfig() Config {
	return Config{
		IdleTimeout:      30 * time.Minute,
		MaxAge:           12 * time.Hour,
		LockoutThreshold: 5,
		LockoutBase:      30 * time.Second,
		LockoutMax:       time.Hour,
		InviteTTL:        7 * 24 * time.Hour,
		ResetTTL:         time.Hour,
		ProductName:      "Kpivia",

		TokenDefaultLifetime: 90 * 24 * time.Hour,
		TokenMaxLifetime:     365 * 24 * time.Hour,

		MFAChallengeTTL: 5 * time.Minute,
		ReauthWindow:    10 * time.Minute,
	}
}

// FirstUserHook runs in the transaction that creates the first user, so
// that internal/authz can grant it the Admin role atomically.
type FirstUserHook func(ctx context.Context, tx pgx.Tx, userID uuid.UUID) error

// Service implements local accounts and sessions.
type Service struct {
	pool       *pgxpool.Pool
	q          *queries.Queries
	cfg        Config
	hasher     *passwords.Hasher
	policy     passwords.Policy
	mailer     kmail.Sender
	audit      audit.Recorder
	firstUser  FirstUserHook
	onDelete   UserDeleteHook
	adminGuard AdminGuard
	activation ActivationGuard
	logger     *slog.Logger

	cipher     Cipher
	privileged PrivilegedFunc
	wa         *webauthn.WebAuthn
	mfaPolicy  policyCache
	sso        ssoCache
	// Per user: attempts at confirming a second factor while enrolling.
	userLimit *limiter

	// Per client IP: sign-in, setup and token redemption attempts.
	ipLimit *limiter
	// Per client IP: single sign-on starts and callbacks.
	ssoLimit *limiter
	// Per email address: reset emails, so nobody can flood an inbox.
	mailLimit *limiter

	// Background reset-mail work: bounded in flight, awaited by WaitBackground.
	bg    sync.WaitGroup
	bgSem chan struct{}
}

// Option configures NewService.
type Option func(*Service)

// WithMailer enables emails for invites and password resets.
func WithMailer(m kmail.Sender) Option { return func(s *Service) { s.mailer = m } }

// WithAudit sets the audit recorder (default audit.Nop).
func WithAudit(r audit.Recorder) Option { return func(s *Service) { s.audit = r } }

// UserDeleteHook runs in the transaction that deletes a user or service
// account, so other modules can remove what refers to it (for example role
// assignments) or refuse the deletion.
type UserDeleteHook func(ctx context.Context, tx pgx.Tx, userID uuid.UUID) error

// WithUserDeleteHook sets the hook run when a user is deleted.
func WithUserDeleteHook(h UserDeleteHook) Option { return func(s *Service) { s.onDelete = h } }

// AdminGuard runs fn in a transaction that holds the role-assignment lock
// and fails with the last-administrator error, rolling fn back, if fn left
// the instance without an active admin; authz.Service.WithAdminGuard
// implements it.
type AdminGuard func(ctx context.Context, fn func(tx pgx.Tx) error) error

// WithAdminGuard sets the guard that stops the last active administrator
// from being disabled.
func WithAdminGuard(g AdminGuard) Option { return func(s *Service) { s.adminGuard = g } }

// ActivationGuard runs in the transaction that makes a person active (invite
// accepted, disabled person re-enabled, person provisioned by single sign-on
// or SCIM). Returning an error, which should wrap ErrSeatLimit, refuses the
// activation and rolls the transaction back. People who are already active
// are never checked, so a guard can never lock anyone out.
type ActivationGuard func(ctx context.Context, tx pgx.Tx) error

// WithActivationGuard sets the guard run before a person becomes active (seat
// metering, internal/seats). The first user (setup) is not checked.
func WithActivationGuard(g ActivationGuard) Option { return func(s *Service) { s.activation = g } }

// allowActivation runs the activation guard, if any.
func (s *Service) allowActivation(ctx context.Context, tx pgx.Tx) error {
	if s.activation == nil {
		return nil
	}
	return s.activation(ctx, tx)
}

// WithFirstUserHook registers h; see FirstUserHook.
func WithFirstUserHook(h FirstUserHook) Option { return func(s *Service) { s.firstUser = h } }

// WithPasswordPolicy replaces the default policy (minimum length 12).
func WithPasswordPolicy(p passwords.Policy) Option { return func(s *Service) { s.policy = p } }

// WithHasher replaces the default Argon2id hasher; tests use cheap parameters.
func WithHasher(h *passwords.Hasher) Option { return func(s *Service) { s.hasher = h } }

// WithLogger sets the logger for background work (requests use the request logger).
func WithLogger(l *slog.Logger) Option { return func(s *Service) { s.logger = l } }

// NewService returns a Service on pool.
func NewService(pool *pgxpool.Pool, cfg Config, opts ...Option) *Service {
	s := &Service{
		pool:      pool,
		q:         queries.New(pool),
		cfg:       cfg,
		hasher:    passwords.NewHasher(passwords.DefaultParams, 4),
		policy:    passwords.Policy{MinLength: 12},
		audit:     audit.Nop{},
		logger:    slog.New(slog.DiscardHandler),
		ipLimit:   newLimiter(20, 10, time.Now),
		mailLimit: newLimiter(2, 3, time.Now),
		ssoLimit:  newLimiter(120, 60, time.Now),

		userLimit: newLimiter(10, 10, time.Now),
		bgSem:     make(chan struct{}, 8),
	}
	for _, o := range opts {
		o(s)
	}
	s.wa = newWebAuthn(s.cfg)
	return s
}

// PasswordMinLength is the minimum length new passwords must have.
func (s *Service) PasswordMinLength() int { return s.policy.MinLength }

// ClientInfo describes the client of a request, for sessions and limits.
type ClientInfo struct {
	IP        string
	UserAgent string
}

func clientFrom(ctx context.Context) ClientInfo {
	c := audit.ClientFromContext(ctx)
	return ClientInfo{IP: c.IP, UserAgent: c.UserAgent}
}

// RateLimitError carries the time until the next attempt is allowed.
type RateLimitError struct{ RetryAfter time.Duration }

func (e *RateLimitError) Error() string { return ErrRateLimited.Error() }

// Unwrap makes errors.Is(err, ErrRateLimited) work.
func (e *RateLimitError) Unwrap() error { return ErrRateLimited }

func (s *Service) limitIP(ctx context.Context, op string) error {
	ok, wait := s.ipLimit.allow(op + "|" + clientFrom(ctx).IP)
	if !ok {
		return &RateLimitError{RetryAfter: wait}
	}
	return nil
}

// NormaliseEmail trims and lower-cases an address and checks its syntax.
func NormaliseEmail(email string) (string, error) {
	e := strings.ToLower(strings.TrimSpace(email))
	if len(e) < 3 || len(e) > 254 {
		return "", ErrInvalidEmail
	}
	a, err := mail.ParseAddress(e)
	if err != nil || a.Address != e || a.Name != "" {
		return "", ErrInvalidEmail
	}
	return e, nil
}

func normaliseName(name string) (string, error) {
	n := strings.Join(strings.Fields(name), " ")
	if n == "" || utf8.RuneCountInString(n) > 200 {
		return "", ErrInvalidName
	}
	for _, r := range n {
		if r < 0x20 || r == 0x7f {
			return "", ErrInvalidName
		}
	}
	return n, nil
}

func toUser(u queries.User) User {
	return User{
		ID:           u.ID,
		Kind:         Kind(u.Kind),
		Email:        u.Email,
		DisplayName:  u.DisplayName,
		Status:       Status(u.Status),
		HasPassword:  u.PasswordHash != nil,
		FormatRegion: u.FormatRegion,
		Language:     u.Language,
		LastLoginAt:  u.LastLoginAt,
		CreatedAt:    u.CreatedAt,
	}
}

func actorOf(u User) audit.Actor {
	if u.Kind == KindServiceAccount {
		return audit.Actor{Type: audit.ActorServiceAccount, ID: u.ID.String(), Name: u.DisplayName}
	}
	return audit.Actor{Type: audit.ActorUser, ID: u.ID.String(), Name: u.Email}
}

// principalActor is the audit actor of p: the API token for token requests
// (named after its owner), else the user.
func principalActor(p *Principal) audit.Actor {
	a := actorOf(p.User)
	if p.Method == MethodAPIToken {
		a.Type, a.ID = audit.ActorAPIToken, p.TokenID.String()
	}
	return a
}

func currentActor(ctx context.Context) audit.Actor {
	if a, ok := audit.ActorFromContext(ctx); ok {
		return a
	}
	if p, ok := PrincipalFrom(ctx); ok {
		return principalActor(p)
	}
	return audit.Actor{Type: audit.ActorAnonymous}
}

func userTarget(id uuid.UUID) audit.Target { return audit.Target{Type: "user", ID: id.String()} }

// record writes an audit event. Failing to audit a security event fails the
// operation (the caller returns the error).
func (s *Service) record(ctx context.Context, tx pgx.Tx, e audit.Event) error {
	if tx != nil {
		if txr, ok := s.audit.(interface {
			RecordTx(context.Context, pgx.Tx, audit.Event) error
		}); ok {
			return txr.RecordTx(ctx, tx, e)
		}
	}
	if err := s.audit.Record(ctx, e); err != nil {
		return fmt.Errorf("record audit event %s: %w", e.Action, err)
	}
	return nil
}

func (s *Service) inTx(ctx context.Context, fn func(pgx.Tx, *queries.Queries) error) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error { return fn(tx, s.q.WithTx(tx)) })
}

func isUniqueViolation(err error) bool {
	var pe *pgconn.PgError
	return errors.As(err, &pe) && pe.Code == "23505"
}

// checkPassword applies the password policy. A failing breach service does
// not block the change (it is logged).
func (s *Service) checkPassword(ctx context.Context, password string, context ...string) error {
	err := s.policy.Check(ctx, password, context...)
	if err == nil {
		return nil
	}
	if _, rejected := passwords.IsRejected(err); rejected {
		return err
	}
	logging.FromContext(ctx).WarnContext(ctx, "breached-password check unavailable; password accepted", slog.Any("error", err))
	return nil
}

func ptr[T any](v T) *T { return &v }

func parseIP(s string) *netip.Addr {
	a, err := netip.ParseAddr(s)
	if err != nil {
		return nil
	}
	return ptr(a.Unmap())
}

func truncateUA(ua string) *string {
	if ua == "" {
		return nil
	}
	if len(ua) > 512 {
		ua = ua[:512]
		for !utf8.ValidString(ua) {
			ua = ua[:len(ua)-1]
		}
	}
	return &ua
}
