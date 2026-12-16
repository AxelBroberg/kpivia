// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package auth

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/AxelBroberg/kpivia/internal/audit"
	"github.com/AxelBroberg/kpivia/internal/auth/queries"
)

// API tokens are "kpv_" followed by 256 random bits in base64url. The
// prefix lets secret scanners and people recognise them; only their SHA-256
// is stored, which is safe for high-entropy secrets.
const (
	TokenPrefix = "kpv_"
	// displayPrefixLen characters of a token are stored to recognise it.
	displayPrefixLen = len(TokenPrefix) + 8
	// tokenTouchInterval throttles last-use updates; tokenAuditInterval
	// throttles usage audit events.
	tokenTouchInterval = time.Minute
	tokenAuditInterval = time.Hour
)

// serviceAccountDomain is a reserved, undeliverable domain (RFC 2606) for
// the placeholder email addresses of service accounts, which never receive
// mail and cannot sign in.
const serviceAccountDomain = "service-accounts.invalid"

// APIToken describes a token without its secret.
type APIToken struct {
	ID         uuid.UUID
	UserID     uuid.UUID
	Name       string
	Prefix     string
	Scopes     []string
	ExpiresAt  time.Time
	CreatedAt  time.Time
	LastUsedAt *time.Time
	LastUsedIP string
}

// NewAPIToken is a created token; Secret is shown to the caller once.
type NewAPIToken struct {
	APIToken
	Secret string
}

// TokenRequest describes a token to create.
type TokenRequest struct {
	Name string
	// Scopes limits the token; nil means all permissions of its owner. The
	// caller validates scope names.
	Scopes []string
	// ExpiresAt zero means Config.TokenDefaultLifetime from now.
	ExpiresAt time.Time
}

func toAPIToken(t queries.ApiToken) APIToken {
	out := APIToken{
		ID: t.ID, UserID: t.UserID, Name: t.Name, Prefix: t.Prefix, Scopes: t.Scopes,
		ExpiresAt: t.ExpiresAt, CreatedAt: t.CreatedAt, LastUsedAt: t.LastUsedAt,
	}
	if t.LastUsedIp != nil {
		out.LastUsedIP = t.LastUsedIp.String()
	}
	return out
}

func tokenTarget(id uuid.UUID) audit.Target { return audit.Target{Type: "api_token", ID: id.String()} }

// CreateAPIToken creates a token acting as owner (a user or service
// account). Only browser sessions may create tokens, so a leaked token
// cannot mint further tokens.
func (s *Service) CreateAPIToken(ctx context.Context, owner uuid.UUID, req TokenRequest) (*NewAPIToken, error) {
	p, ok := PrincipalFrom(ctx)
	if !ok {
		return nil, ErrUnauthenticated
	}
	if p.Method == MethodAPIToken {
		return nil, ErrSessionRequired
	}
	name, err := normaliseName(req.Name)
	if err != nil || len(name) > 100 {
		return nil, ErrInvalidName
	}
	now := time.Now()
	expires := req.ExpiresAt
	if expires.IsZero() {
		expires = now.Add(s.cfg.TokenDefaultLifetime)
	}
	if !expires.After(now) || expires.After(now.Add(s.cfg.TokenMaxLifetime+time.Minute)) {
		return nil, ErrInvalidExpiry
	}
	raw, _ := newToken()
	secret := TokenPrefix + raw

	var out *NewAPIToken
	err = s.inTx(ctx, func(tx pgx.Tx, q *queries.Queries) error {
		u, err := q.GetUserByID(ctx, owner)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if u.Status != string(StatusActive) {
			return ErrNotFound
		}
		row, err := q.CreateAPIToken(ctx, queries.CreateAPITokenParams{
			ID:        uuid.Must(uuid.NewV7()),
			UserID:    owner,
			Name:      name,
			Prefix:    secret[:displayPrefixLen],
			TokenHash: hashToken(secret),
			Scopes:    req.Scopes,
			ExpiresAt: expires,
			CreatedBy: &p.User.ID,
		})
		if err != nil {
			return err
		}
		out = &NewAPIToken{APIToken: toAPIToken(row), Secret: secret}
		details := map[string]any{"owner_id": owner.String(), "expires_at": expires.UTC().Format(time.RFC3339)}
		if req.Scopes != nil {
			details["scopes"] = req.Scopes
		}
		return s.record(ctx, tx, audit.Event{
			Actor: principalActor(p), Action: "auth.token.create", Target: tokenTarget(row.ID),
			Outcome: audit.Success, Details: details,
		})
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// APITokens lists the active (unrevoked) tokens of a user or service
// account, including expired ones until they are purged.
func (s *Service) APITokens(ctx context.Context, owner uuid.UUID) ([]APIToken, error) {
	rows, err := s.q.ListAPITokens(ctx, owner)
	if err != nil {
		return nil, err
	}
	out := make([]APIToken, len(rows))
	for i, r := range rows {
		out[i] = toAPIToken(r)
	}
	return out, nil
}

// APITokenOwner returns the owner of a token, for authorisation checks
// before RevokeAPIToken. Unknown and revoked tokens are ErrNotFound.
func (s *Service) APITokenOwner(ctx context.Context, id uuid.UUID) (uuid.UUID, error) {
	t, err := s.q.GetAPIToken(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && t.RevokedAt != nil) {
		return uuid.Nil, ErrNotFound
	}
	if err != nil {
		return uuid.Nil, err
	}
	return t.UserID, nil
}

// RevokeAPIToken revokes a token; it stops working immediately.
func (s *Service) RevokeAPIToken(ctx context.Context, id uuid.UUID) error {
	return s.inTx(ctx, func(tx pgx.Tx, q *queries.Queries) error {
		n, err := q.RevokeAPIToken(ctx, id)
		if err != nil {
			return err
		}
		if n == 0 {
			return ErrNotFound
		}
		return s.record(ctx, tx, audit.Event{
			Actor: currentActor(ctx), Action: "auth.token.revoke", Target: tokenTarget(id), Outcome: audit.Success,
		})
	})
}

// AuthenticateToken resolves an API token. Unknown, revoked and expired
// tokens, and tokens of disabled owners, are ErrUnauthenticated.
func (s *Service) AuthenticateToken(ctx context.Context, secret string) (*Principal, error) {
	if !strings.HasPrefix(secret, TokenPrefix) || len(secret) > 128 {
		return nil, ErrUnauthenticated
	}
	row, err := s.q.GetAPITokenByHash(ctx, hashToken(secret))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrUnauthenticated
	}
	if err != nil {
		return nil, err
	}
	t, u := row.ApiToken, toUser(row.User)
	now := time.Now()
	if t.RevokedAt != nil || !now.Before(t.ExpiresAt) || u.Status != StatusActive {
		return nil, ErrUnauthenticated
	}
	p := &Principal{
		User: u, Method: MethodAPIToken, AuthenticatedAt: now,
		TokenID: t.ID, TokenName: t.Name, Scopes: t.Scopes, Embed: t.Kind == EmbedTokenKind,
	}
	if t.LastUsedAt == nil || now.Sub(*t.LastUsedAt) > tokenTouchInterval {
		if err := s.q.TouchAPIToken(ctx, queries.TouchAPITokenParams{ID: t.ID, Ip: parseIP(clientFrom(ctx).IP)}); err != nil {
			return nil, fmt.Errorf("record token use: %w", err)
		}
	}
	// Token use is audited at most hourly per token; individual requests
	// are in the access log and in the audit events of what they change.
	if t.LastUsedAt == nil || now.Sub(*t.LastUsedAt) > tokenAuditInterval {
		if err := s.record(ctx, nil, audit.Event{
			Actor: principalActor(p), Action: "auth.token.use", Target: tokenTarget(t.ID), Outcome: audit.Success,
		}); err != nil {
			return nil, err
		}
	}
	return p, nil
}

// CreateServiceAccount creates an active service account: a non-human
// identity that authenticates only with API tokens. Give it roles through
// internal/authz like any user.
func (s *Service) CreateServiceAccount(ctx context.Context, displayName string) (User, error) {
	name, err := normaliseName(displayName)
	if err != nil {
		return User{}, err
	}
	var out User
	err = s.inTx(ctx, func(tx pgx.Tx, q *queries.Queries) error {
		id := uuid.Must(uuid.NewV7())
		row, err := q.CreateUser(ctx, queries.CreateUserParams{
			ID: id, Kind: string(KindServiceAccount),
			Email:       "sa-" + id.String() + "@" + serviceAccountDomain,
			DisplayName: name, Status: string(StatusActive),
		})
		if err != nil {
			return err
		}
		out = toUser(row)
		return s.record(ctx, tx, audit.Event{
			Actor: currentActor(ctx), Action: "auth.service_account.create", Target: userTarget(id), Outcome: audit.Success,
		})
	})
	return out, err
}

// ServiceAccounts lists all service accounts.
func (s *Service) ServiceAccounts(ctx context.Context) ([]User, error) {
	rows, err := s.q.ListServiceAccounts(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]User, len(rows))
	for i, r := range rows {
		out[i] = toUser(r)
	}
	return out, nil
}

// ServiceAccount returns one service account; users are ErrNotFound.
func (s *Service) ServiceAccount(ctx context.Context, id uuid.UUID) (User, error) {
	u, err := s.GetUser(ctx, id)
	if err == nil && u.Kind != KindServiceAccount {
		return User{}, ErrNotFound
	}
	return u, err
}

// DeleteServiceAccount deletes a service account and its tokens.
func (s *Service) DeleteServiceAccount(ctx context.Context, id uuid.UUID) error {
	return s.inTx(ctx, func(tx pgx.Tx, q *queries.Queries) error {
		if s.onDelete != nil {
			if err := s.onDelete(ctx, tx, id); err != nil {
				return err
			}
		}
		n, err := q.DeleteUser(ctx, queries.DeleteUserParams{ID: id, Kind: string(KindServiceAccount)})
		if err != nil {
			return err
		}
		if n == 0 {
			return ErrNotFound
		}
		return s.record(ctx, tx, audit.Event{
			Actor: currentActor(ctx), Action: "auth.service_account.delete", Target: userTarget(id), Outcome: audit.Success,
		})
	})
}
