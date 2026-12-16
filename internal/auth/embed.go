// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package auth

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/AxelBroberg/kpivia/internal/audit"
	"github.com/AxelBroberg/kpivia/internal/auth/queries"
)

// EmbedTokenKind is the kind of API tokens minted for embeds.
const EmbedTokenKind = "embed"

// MaxEmbedLifetime is the longest an embed session may live. Hosts renew
// before expiry by presenting a fresh identity token.
const MaxEmbedLifetime = 15 * time.Minute

// EmbedSessionRequest describes an embed session to mint for a person who
// authenticated through an embedding host (ADR-0022).
type EmbedSessionRequest struct {
	UserID uuid.UUID
	// Scopes limits the session; it must not be empty, so that an embed
	// session never carries all permissions of its owner.
	Scopes []string
	// Lifetime is capped at MaxEmbedLifetime.
	Lifetime time.Duration
	// Source and Details are recorded in the audit event (provider and
	// tenant, never tokens or claims).
	Source  string
	Details map[string]any
}

// ErrNoScopes is returned for an embed session without scopes.
var ErrNoScopes = errors.New("auth: embed sessions need scopes")

// CreateEmbedSession mints an embed session for a user whose identity the
// caller has verified. It needs no principal: the caller is the exchange of
// an identity token. The user must be an active person, not a service
// account. The returned secret is shown once.
func (s *Service) CreateEmbedSession(ctx context.Context, req EmbedSessionRequest) (*NewAPIToken, error) {
	if len(req.Scopes) == 0 {
		return nil, ErrNoScopes
	}
	life := min(req.Lifetime, MaxEmbedLifetime)
	if life <= 0 {
		return nil, ErrInvalidExpiry
	}
	raw, _ := newToken()
	secret := TokenPrefix + raw
	expires := time.Now().Add(life)

	var out *NewAPIToken
	err := s.inTx(ctx, func(tx pgx.Tx, q *queries.Queries) error {
		u, err := q.GetUserByID(ctx, req.UserID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if u.Status != string(StatusActive) || u.Kind != string(KindUser) {
			return ErrNotFound
		}
		row, err := q.CreateEmbedToken(ctx, queries.CreateEmbedTokenParams{
			ID: uuid.Must(uuid.NewV7()), UserID: req.UserID, Name: "embed " + req.Source,
			Prefix: secret[:displayPrefixLen], TokenHash: hashToken(secret), Scopes: req.Scopes, ExpiresAt: expires,
		})
		if err != nil {
			return err
		}
		out = &NewAPIToken{APIToken: toAPIToken(row), Secret: secret}
		details := map[string]any{"source": req.Source, "expires_at": expires.UTC().Format(time.RFC3339), "scopes": req.Scopes}
		for k, v := range req.Details {
			details[k] = v
		}
		return s.record(ctx, tx, audit.Event{
			Actor: actorOf(toUser(u)), Action: "auth.embed.session.create", Target: tokenTarget(row.ID),
			Outcome: audit.Success, Details: details,
		})
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}
