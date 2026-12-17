// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Package sharing holds public dashboard links (ADR-0031): a secret URL that
// shows one dashboard to anyone who has it. Links are off unless an
// administrator enables them, always expire, can be protected by a password
// and can be revoked. The package only manages and checks links; showing the
// dashboard as the person who created the link is done by the API.
package sharing

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/AxelBroberg/kpivia/internal/audit"
	"github.com/AxelBroberg/kpivia/internal/auth/passwords"
	"github.com/AxelBroberg/kpivia/internal/sharing/queries"
)

// Prefix starts every link secret, so scanners can recognise a leaked one.
const Prefix = "kpl_"

// Password length limits, in characters.
const (
	MinPasswordLen = 8
	MaxPasswordLen = 128
)

// UnlockLifetime is how long a correct password keeps a link open.
const UnlockLifetime = time.Hour

// Failed password attempts allowed per link before it is locked for a while.
const (
	maxFailures    = 10
	failureWindow  = 15 * time.Minute
	prefixDisplay  = len(Prefix) + 4
	maxSecretBytes = 64
)

// Errors of the package.
var (
	// ErrDisabled: public links are turned off for the instance.
	ErrDisabled = errors.New("sharing: public links are disabled")
	// ErrNotFound: no such link, or it expired, was revoked or the instance
	// disabled links. These cases are not told apart.
	ErrNotFound = errors.New("sharing: link not found")
	// ErrInvalid: the request is not acceptable; the message says why.
	ErrInvalid = errors.New("sharing: invalid request")
	// ErrWrongPassword: the link's password did not match.
	ErrWrongPassword = errors.New("sharing: wrong password")
	// ErrLocked: too many wrong passwords; try again later.
	ErrLocked = errors.New("sharing: too many attempts")
)

// Config is the instance's policy for public links.
type Config struct {
	Enabled     bool
	MaxLifetime time.Duration
}

// Deps are the service's dependencies.
type Deps struct {
	DB     *pgxpool.Pool
	Hasher *passwords.Hasher
	Audit  audit.Recorder
	Config Config
	// Now is the clock; nil uses time.Now.
	Now func() time.Time
}

// Service manages public links.
type Service struct {
	deps Deps
	q    *queries.Queries

	mu       sync.Mutex
	failures map[uuid.UUID][]time.Time
}

// New returns a service.
func New(deps Deps) *Service {
	if deps.Audit == nil {
		deps.Audit = audit.Nop{}
	}
	if deps.Now == nil {
		deps.Now = time.Now
	}
	if deps.Hasher == nil {
		deps.Hasher = passwords.NewHasher(passwords.DefaultParams, 2)
	}
	return &Service{deps: deps, q: queries.New(deps.DB), failures: map[uuid.UUID][]time.Time{}}
}

// Config returns the instance policy.
func (s *Service) Config() Config { return s.deps.Config }

// Link is a public link as shown to the people who manage it.
type Link struct {
	ID          uuid.UUID
	DashboardID uuid.UUID
	// Prefix is the first characters of the secret.
	Prefix      string
	HasPassword bool
	CreatedBy   uuid.UUID
	CreatedAt   time.Time
	ExpiresAt   time.Time
	RevokedAt   *time.Time
	UseCount    int64
	LastUsedAt  *time.Time
}

func toLink(r queries.PublicLink) Link {
	return Link{
		ID: r.ID, DashboardID: r.DashboardID, Prefix: r.Prefix, HasPassword: r.PasswordHash != nil,
		CreatedBy: r.CreatedBy, CreatedAt: r.CreatedAt, ExpiresAt: r.ExpiresAt, RevokedAt: r.RevokedAt,
		UseCount: r.UseCount, LastUsedAt: r.LastUsedAt,
	}
}

// Create makes a link for a dashboard that shows it as createdBy. The secret
// is returned once and not stored. A password is optional.
func (s *Service) Create(ctx context.Context, actor audit.Actor, dashboardID, createdBy uuid.UUID, expiresAt time.Time, password string) (Link, string, error) {
	if !s.deps.Config.Enabled {
		return Link{}, "", ErrDisabled
	}
	now := s.deps.Now()
	if !expiresAt.After(now) {
		return Link{}, "", fmt.Errorf("%w: the link must expire in the future", ErrInvalid)
	}
	if expiresAt.After(now.Add(s.deps.Config.MaxLifetime)) {
		return Link{}, "", fmt.Errorf("%w: a link may be valid for at most %s", ErrInvalid, s.deps.Config.MaxLifetime)
	}
	var pwHash *string
	if password != "" {
		if n := len([]rune(password)); n < MinPasswordLen || n > MaxPasswordLen {
			return Link{}, "", fmt.Errorf("%w: the password needs %d to %d characters", ErrInvalid, MinPasswordLen, MaxPasswordLen)
		}
		h, err := s.deps.Hasher.Hash(ctx, password)
		if err != nil {
			return Link{}, "", err
		}
		pwHash = &h
	}
	secret := Prefix + randomText(32)
	unlockKey := make([]byte, 32)
	_, _ = rand.Read(unlockKey)
	row, err := s.q.CreatePublicLink(ctx, queries.CreatePublicLinkParams{
		ID: uuid.Must(uuid.NewV7()), DashboardID: dashboardID, Prefix: secret[:prefixDisplay],
		TokenHash: hash(secret), PasswordHash: pwHash, UnlockKey: unlockKey, CreatedBy: createdBy,
		ExpiresAt: expiresAt.UTC(),
	})
	if err != nil {
		return Link{}, "", err
	}
	s.record(ctx, actor, "sharing.public_link.create", row.ID, dashboardID, audit.Success, map[string]any{
		"expires_at": row.ExpiresAt.UTC().Format(time.RFC3339), "password": pwHash != nil,
	})
	return toLink(row), secret, nil
}

// List returns the links of a dashboard, newest first, revoked and expired
// ones included.
func (s *Service) List(ctx context.Context, dashboardID uuid.UUID) ([]Link, error) {
	rows, err := s.q.ListPublicLinks(ctx, dashboardID)
	if err != nil {
		return nil, err
	}
	out := make([]Link, len(rows))
	for i, r := range rows {
		out[i] = toLink(r)
	}
	return out, nil
}

// Revoke ends a link at once. Revoking is allowed while links are disabled.
func (s *Service) Revoke(ctx context.Context, actor audit.Actor, dashboardID, linkID uuid.UUID) error {
	_, err := s.q.RevokePublicLink(ctx, queries.RevokePublicLinkParams{ID: linkID, DashboardID: dashboardID})
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	s.record(ctx, actor, "sharing.public_link.revoke", linkID, dashboardID, audit.Success, nil)
	return nil
}

// Resolved is a link that may be used now.
type Resolved struct {
	Link
	unlockKey    []byte
	passwordHash string
}

// Resolve finds the link of a secret. Unknown, expired and revoked links and
// a disabled feature are all ErrNotFound.
func (s *Service) Resolve(ctx context.Context, secret string) (*Resolved, error) {
	if !s.deps.Config.Enabled || !strings.HasPrefix(secret, Prefix) || len(secret) > maxSecretBytes {
		return nil, ErrNotFound
	}
	row, err := s.q.GetPublicLinkByHash(ctx, hash(secret))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if row.RevokedAt != nil || !s.deps.Now().Before(row.ExpiresAt) {
		return nil, ErrNotFound
	}
	r := &Resolved{Link: toLink(row), unlockKey: row.UnlockKey}
	if row.PasswordHash != nil {
		r.passwordHash = *row.PasswordHash
	}
	return r, nil
}

// Unlock checks a link's password and returns a token that opens the link
// for UnlockLifetime (or until the link expires). Ten wrong passwords lock
// the link for fifteen minutes. A link without a password unlocks with any
// password.
func (s *Service) Unlock(ctx context.Context, secret, password string) (string, time.Time, error) {
	l, err := s.Resolve(ctx, secret)
	if err != nil {
		return "", time.Time{}, err
	}
	now := s.deps.Now()
	if s.locked(l.ID, now) {
		return "", time.Time{}, ErrLocked
	}
	if l.HasPassword {
		if len(password) > MaxPasswordLen*4 {
			return "", time.Time{}, ErrWrongPassword
		}
		if _, err := s.deps.Hasher.Verify(ctx, l.passwordHash, password); err != nil {
			if !errors.Is(err, passwords.ErrMismatch) {
				return "", time.Time{}, err
			}
			s.fail(l.ID, now)
			s.record(ctx, audit.Actor{Type: audit.ActorAnonymous}, "sharing.public_link.unlock", l.ID, l.DashboardID, audit.Failure, nil)
			return "", time.Time{}, ErrWrongPassword
		}
	}
	exp := now.Add(UnlockLifetime)
	if exp.After(l.ExpiresAt) {
		exp = l.ExpiresAt
	}
	return sign(l.unlockKey, l.ID, exp), exp, nil
}

// Unlocked reports whether the link may be shown with the unlock token: always
// for a link without a password, otherwise when the token is valid.
func (s *Service) Unlocked(l *Resolved, token string) bool {
	if !l.HasPassword {
		return true
	}
	return verify(l.unlockKey, l.ID, token, s.deps.Now())
}

// Touch counts one opening of the link.
func (s *Service) Touch(ctx context.Context, id uuid.UUID) error {
	return s.q.TouchPublicLink(ctx, id)
}

func (s *Service) locked(id uuid.UUID, now time.Time) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.recent(id, now)) >= maxFailures
}

func (s *Service) fail(id uuid.UUID, now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.failures[id] = append(s.recent(id, now), now)
}

// recent drops failures older than the window; the caller holds the lock.
func (s *Service) recent(id uuid.UUID, now time.Time) []time.Time {
	var keep []time.Time
	for _, t := range s.failures[id] {
		if now.Sub(t) < failureWindow {
			keep = append(keep, t)
		}
	}
	if len(keep) == 0 {
		delete(s.failures, id)
		return nil
	}
	s.failures[id] = keep
	return keep
}

// record writes an audit event. Secrets never go in it.
func (s *Service) record(ctx context.Context, actor audit.Actor, action string, linkID, dashboardID uuid.UUID, out audit.Outcome, details map[string]any) {
	if details == nil {
		details = map[string]any{}
	}
	details["dashboard_id"] = dashboardID.String()
	_ = s.deps.Audit.Record(ctx, audit.Event{
		Actor: actor, Action: action, Target: audit.Target{Type: "public_link", ID: linkID.String()},
		Outcome: out, Details: details,
	})
}

func hash(secret string) []byte {
	h := sha256.Sum256([]byte(secret))
	return h[:]
}

func randomText(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

func mac(key []byte, id uuid.UUID, exp int64) []byte {
	m := hmac.New(sha256.New, key)
	_, _ = m.Write([]byte("kpivia-public-link-unlock-v1|" + id.String() + "|" + strconv.FormatInt(exp, 10)))
	return m.Sum(nil)
}

func sign(key []byte, id uuid.UUID, exp time.Time) string {
	e := exp.Unix()
	return strconv.FormatInt(e, 10) + "." + base64.RawURLEncoding.EncodeToString(mac(key, id, e))
}

func verify(key []byte, id uuid.UUID, token string, now time.Time) bool {
	expText, sig, ok := strings.Cut(token, ".")
	if !ok {
		return false
	}
	exp, err := strconv.ParseInt(expText, 10, 64)
	if err != nil || now.Unix() >= exp {
		return false
	}
	got, err := base64.RawURLEncoding.DecodeString(sig)
	return err == nil && subtle.ConstantTimeCompare(got, mac(key, id, exp)) == 1
}
