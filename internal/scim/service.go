// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package scim

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/AxelBroberg/kpivia/internal/audit"
	"github.com/AxelBroberg/kpivia/internal/auth"
	"github.com/AxelBroberg/kpivia/internal/authz"
	"github.com/AxelBroberg/kpivia/internal/scim/queries"
)

// TokenPrefix starts every SCIM bearer token, so that people and secret
// scanners recognise it. The rest is 256 random bits in base64url.
const TokenPrefix = "kps_"

const (
	displayPrefixLen = len(TokenPrefix) + 6
	// tokenTouchInterval throttles last-use updates; tokenAuditInterval
	// throttles audit events of token use.
	tokenTouchInterval = time.Minute
	tokenAuditInterval = time.Hour
	// maxScan bounds how many people or groups are loaded to evaluate a
	// filter the database cannot answer.
	maxScan = 5000
)

// Lifetime of the bearer token, in days.
const (
	DefaultTokenDays = 365
	MinTokenDays     = 1
	MaxTokenDays     = 730
	// ExpiresSoonDays is when the admin UI starts to warn.
	ExpiresSoonDays = 14
)

// Errors of administration.
var (
	// ErrUnauthenticated: no valid SCIM token.
	ErrUnauthenticated = errors.New("scim: invalid token")
	// ErrDisabled: the token is valid but SCIM is switched off.
	ErrDisabled = errors.New("scim: provisioning is disabled")
	// ErrInvalidProvider: the chosen identity provider does not exist.
	ErrInvalidProvider = errors.New("scim: unknown identity provider")
	// ErrNoToken: there is no token to revoke.
	ErrNoToken = errors.New("scim: no token")
	// ErrInvalidExpiry: the requested token lifetime is outside 1 to 730 days.
	ErrInvalidExpiry = errors.New("scim: invalid token lifetime")
	// ErrTokenExpired: the token is correct but past its expiry.
	ErrTokenExpired = errors.New("scim: token expired")
)

// Error is a failure that the protocol reports to the client (RFC 7644
// section 3.12). Its detail is written for the client and holds no internals.
type Error struct {
	Status   int
	ScimType string
	Detail   string
}

func (e *Error) Error() string { return e.Detail }

func errNotFound(what string) *Error {
	return &Error{Status: 404, Detail: what + " not found."}
}

func errConflict(detail string) *Error {
	return &Error{Status: 409, ScimType: "uniqueness", Detail: detail}
}

func errForbidden(detail string) *Error { return &Error{Status: 403, Detail: detail} }

func errInvalid(detail string) *Error {
	return &Error{Status: 400, ScimType: "invalidValue", Detail: detail}
}

// Deps are the collaborators of Service.
type Deps struct {
	DB *pgxpool.Pool
	// Users creates and changes people.
	Users *auth.Service
	// Groups changes groups and their members.
	Groups *authz.Service
	Audit  audit.TxRecorder
	// Privileged reports whether a person holds privileged permissions;
	// SCIM never adopts such accounts.
	Privileged func(ctx context.Context, userID uuid.UUID) (bool, error)
	// PublicURL is KPIVIA_PUBLIC_URL; it forms the base URL shown to
	// administrators and in resource locations.
	PublicURL string
}

// Service implements SCIM provisioning and its administration.
type Service struct {
	d Deps
	q *queries.Queries
	// throttle limits failed bearer authentication per client address.
	throttle *failureThrottle
}

// New returns a Service.
func New(d Deps) *Service {
	return &Service{d: d, q: queries.New(d.DB), throttle: newFailureThrottle()}
}

// BaseURL is the SCIM base URL ("" without KPIVIA_PUBLIC_URL).
func (s *Service) BaseURL() string {
	if s.d.PublicURL == "" {
		return ""
	}
	return strings.TrimRight(s.d.PublicURL, "/") + "/scim/v2"
}

// TokenInfo describes the bearer token without its secret.
type TokenInfo struct {
	Prefix     string
	CreatedAt  time.Time
	ExpiresAt  time.Time
	LastUsedAt *time.Time
}

// Settings is the SCIM configuration.
type Settings struct {
	Enabled bool
	// AllowAdminGroups lets the identity provider put people into groups
	// that carry privileged roles.
	AllowAdminGroups bool
	// ProviderID is the single sign-on provider whose directory SCIM
	// provisions; its sign-ins may link to SCIM users by email even when the
	// provider does not mark the address verified.
	ProviderID *uuid.UUID
	Token      *TokenInfo
}

func toSettings(r queries.ScimSetting) Settings {
	out := Settings{Enabled: r.Enabled, AllowAdminGroups: r.AllowAdminGroups, ProviderID: r.ProviderID}
	if r.TokenHash != nil && r.TokenCreatedAt != nil && r.TokenPrefix != nil && r.TokenExpiresAt != nil {
		out.Token = &TokenInfo{Prefix: *r.TokenPrefix, CreatedAt: *r.TokenCreatedAt, ExpiresAt: *r.TokenExpiresAt, LastUsedAt: r.TokenLastUsedAt}
	}
	return out
}

// Settings returns the configuration.
func (s *Service) Settings(ctx context.Context) (Settings, error) {
	r, err := s.q.GetSettings(ctx)
	if err != nil {
		return Settings{}, err
	}
	return toSettings(r), nil
}

// SettingsInput is a change of the configuration.
type SettingsInput struct {
	Enabled          bool
	AllowAdminGroups bool
	ProviderID       *uuid.UUID
}

// adminActor is who the administrator's request acts as, for audit events.
func adminActor(ctx context.Context) (audit.Actor, *auth.Principal, error) {
	p, ok := auth.PrincipalFrom(ctx)
	if !ok {
		return audit.Actor{}, nil, auth.ErrUnauthenticated
	}
	a := audit.Actor{Type: audit.ActorUser, ID: p.User.ID.String(), Name: p.User.Email}
	if p.Method == auth.MethodAPIToken {
		a.Type, a.ID = audit.ActorAPIToken, p.TokenID.String()
	}
	return a, p, nil
}

// UpdateSettings changes the configuration. The caller holds
// settings.manage (checked by the API layer).
func (s *Service) UpdateSettings(ctx context.Context, in SettingsInput) (Settings, error) {
	actor, _, err := adminActor(ctx)
	if err != nil {
		return Settings{}, err
	}
	old, err := s.Settings(ctx)
	if err != nil {
		return Settings{}, err
	}
	var out Settings
	err = pgx.BeginFunc(ctx, s.d.DB, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		if in.ProviderID != nil {
			ok, err := q.ProviderExists(ctx, *in.ProviderID)
			if err != nil {
				return err
			}
			if !ok {
				return ErrInvalidProvider
			}
		}
		row, err := q.UpdateSettings(ctx, queries.UpdateSettingsParams{
			Enabled: in.Enabled, AllowAdminGroups: in.AllowAdminGroups, ProviderID: in.ProviderID,
		})
		if err != nil {
			return err
		}
		out = toSettings(row)
		return s.d.Audit.RecordTx(ctx, tx, audit.Event{
			Actor: actor, Action: "scim.settings.update", Target: audit.Target{Type: "setting", ID: "scim"},
			Outcome: audit.Success, Details: map[string]any{
				"enabled_from": old.Enabled, "enabled_to": in.Enabled,
				"allow_admin_groups_from": old.AllowAdminGroups, "allow_admin_groups_to": in.AllowAdminGroups,
				"provider_set": in.ProviderID != nil,
			},
		})
	})
	return out, err
}

func hashToken(t string) []byte {
	h := sha256.Sum256([]byte(t))
	return h[:]
}

// NewToken is a created token; Secret is shown to the administrator once.
type NewToken struct {
	TokenInfo
	Secret string
}

// CreateToken creates the SCIM bearer token, replacing (rotating) any
// earlier one, which stops working at once. Only browser sessions may do
// this, so that a leaked API token cannot mint SCIM access. The token
// works for days days (0: DefaultTokenDays; at most MaxTokenDays).
func (s *Service) CreateToken(ctx context.Context, days int) (*NewToken, error) {
	if days == 0 {
		days = DefaultTokenDays
	}
	if days < MinTokenDays || days > MaxTokenDays {
		return nil, ErrInvalidExpiry
	}
	actor, p, err := adminActor(ctx)
	if err != nil {
		return nil, err
	}
	if p.Method == auth.MethodAPIToken {
		return nil, auth.ErrSessionRequired
	}
	raw := make([]byte, 32)
	_, _ = rand.Read(raw) // never fails (crypto/rand panics instead)
	secret := TokenPrefix + base64.RawURLEncoding.EncodeToString(raw)
	id := uuid.Must(uuid.NewV7())
	var out *NewToken
	err = pgx.BeginFunc(ctx, s.d.DB, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		prefix := secret[:displayPrefixLen]
		row, err := q.SetToken(ctx, queries.SetTokenParams{TokenID: &id, TokenHash: hashToken(secret), TokenPrefix: &prefix, TokenCreatedBy: &p.User.ID, Days: int32(days)}) //nolint:gosec // validated above, 1..730
		if err != nil {
			return err
		}
		st := toSettings(row)
		out = &NewToken{TokenInfo: *st.Token, Secret: secret}
		return s.d.Audit.RecordTx(ctx, tx, audit.Event{
			Actor: actor, Action: "scim.token.create", Target: audit.Target{Type: "scim_token", ID: id.String()}, Outcome: audit.Success,
			Details: map[string]any{"expires_at": out.ExpiresAt.UTC().Format(time.RFC3339), "days": days},
		})
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// RevokeToken removes the token; SCIM requests stop working until a new
// one is created.
func (s *Service) RevokeToken(ctx context.Context) error {
	actor, _, err := adminActor(ctx)
	if err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, s.d.DB, func(tx pgx.Tx) error {
		cur, err := s.q.WithTx(tx).GetSettings(ctx)
		if err != nil {
			return err
		}
		n, err := s.q.WithTx(tx).ClearToken(ctx)
		if err != nil {
			return err
		}
		if n == 0 {
			return ErrNoToken
		}
		id := ""
		if cur.TokenID != nil {
			id = cur.TokenID.String()
		}
		return s.d.Audit.RecordTx(ctx, tx, audit.Event{
			Actor: actor, Action: "scim.token.revoke", Target: audit.Target{Type: "scim_token", ID: id}, Outcome: audit.Success,
		})
	})
}

// session is an authenticated SCIM request.
type session struct {
	actor    audit.Actor
	settings Settings
}

// authenticate checks a bearer token. The comparison is constant-time. A
// valid token while SCIM is disabled is ErrDisabled. Token use is audited
// at most once an hour.
func (s *Service) authenticate(ctx context.Context, secret string) (*session, error) {
	row, err := s.q.GetSettings(ctx)
	if err != nil {
		return nil, err
	}
	// Always hash and compare, whether or not a token exists, so that the
	// time taken does not depend on the stored value.
	stored := row.TokenHash
	if stored == nil {
		stored = make([]byte, sha256.Size)
	}
	match := subtle.ConstantTimeCompare(hashToken(secret), stored) == 1
	if !match || row.TokenHash == nil || row.TokenID == nil || !strings.HasPrefix(secret, TokenPrefix) {
		return nil, ErrUnauthenticated
	}
	actor := audit.Actor{Type: audit.ActorAPIToken, ID: row.TokenID.String()}
	now := time.Now()
	if row.TokenExpiresAt == nil || !now.Before(*row.TokenExpiresAt) {
		// The audit event of an expired token's use is throttled like the
		// event of its use, so that a client retrying cannot flood the log.
		if row.TokenExpiryAuditedAt == nil || now.Sub(*row.TokenExpiryAuditedAt) > tokenAuditInterval {
			err := pgx.BeginFunc(ctx, s.d.DB, func(tx pgx.Tx) error {
				if err := s.q.WithTx(tx).MarkTokenExpiryAudited(ctx, row.TokenID); err != nil {
					return err
				}
				return s.d.Audit.RecordTx(ctx, tx, audit.Event{
					Actor: actor, Action: "scim.token.expired", Target: audit.Target{Type: "scim_token", ID: row.TokenID.String()}, Outcome: audit.Failure,
				})
			})
			if err != nil {
				return nil, err
			}
		}
		return nil, ErrTokenExpired
	}
	if !row.Enabled {
		return nil, ErrDisabled
	}
	if row.TokenLastUsedAt == nil || now.Sub(*row.TokenLastUsedAt) > tokenTouchInterval {
		if err := s.q.TouchToken(ctx, row.TokenID); err != nil {
			return nil, fmt.Errorf("record scim token use: %w", err)
		}
	}
	if row.TokenLastAuditedAt == nil || now.Sub(*row.TokenLastAuditedAt) > tokenAuditInterval {
		err := pgx.BeginFunc(ctx, s.d.DB, func(tx pgx.Tx) error {
			if err := s.q.WithTx(tx).MarkTokenAudited(ctx, row.TokenID); err != nil {
				return err
			}
			return s.d.Audit.RecordTx(ctx, tx, audit.Event{
				Actor: actor, Action: "scim.token.use", Target: audit.Target{Type: "scim_token", ID: row.TokenID.String()}, Outcome: audit.Success,
			})
		})
		if err != nil {
			return nil, err
		}
	}
	return &session{actor: actor, settings: toSettings(row)}, nil
}

// TrustsEmail reports whether a sign-in through the given single sign-on
// provider may link to the person although the provider does not vouch for
// the email address: SCIM is on, the person was provisioned (or adopted)
// through SCIM, and the provider is the one SCIM is bound to. The identity
// provider's administrator vouched for the address by provisioning it.
func (s *Service) TrustsEmail(ctx context.Context, providerID, userID uuid.UUID) (bool, error) {
	row, err := s.q.GetSettings(ctx)
	if err != nil {
		return false, err
	}
	if !row.Enabled || row.ProviderID == nil || *row.ProviderID != providerID {
		return false, nil
	}
	return s.q.IsScimUser(ctx, userID)
}

func isUniqueViolation(err error) bool {
	var pe *pgconn.PgError
	return errors.As(err, &pe) && pe.Code == "23505"
}
