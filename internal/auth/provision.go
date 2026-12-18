// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package auth

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/AxelBroberg/kpivia/internal/audit"
	"github.com/AxelBroberg/kpivia/internal/auth/queries"
)

// ExternalUserUpdate is a partial change of a person by the identity
// provider (SCIM). Nil fields stay as they are.
type ExternalUserUpdate struct {
	Email       *string
	DisplayName *string
	// Active false disables the person; true re-enables a disabled person.
	Active *bool
}

// UpdateExternalUser changes a person's email, display name and status in tx
// for the identity provider. Service accounts are ErrNotFound: the identity
// provider never manages them. Disabling ends every session and revokes
// every API token of the person, withdraws their pending invite and
// password-reset links, and is audited with the actor in ctx
// (audit.WithActor). The caller is responsible for refusing to disable the
// last administrator (see authz.Service.WithAdminGuard).
func (s *Service) UpdateExternalUser(ctx context.Context, tx pgx.Tx, id uuid.UUID, upd ExternalUserUpdate) (User, error) {
	q := s.q.WithTx(tx)
	row, err := q.GetUserByID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && row.Kind != string(KindUser)) {
		return User{}, ErrNotFound
	}
	if err != nil {
		return User{}, err
	}
	var fields []string
	if upd.Email != nil {
		email, err := NormaliseEmail(*upd.Email)
		if err != nil {
			return User{}, err
		}
		if email != row.Email {
			if row, err = q.UpdateUserEmail(ctx, queries.UpdateUserEmailParams{ID: id, Email: email}); isUniqueViolation(err) {
				return User{}, ErrEmailTaken
			} else if err != nil {
				return User{}, err
			}
			fields = append(fields, "email")
			if err := s.invalidateLifecycleTokens(ctx, q, id); err != nil {
				return User{}, err
			}
		}
	}
	if upd.DisplayName != nil {
		name, err := normaliseName(*upd.DisplayName)
		if err != nil {
			return User{}, err
		}
		if name != row.DisplayName {
			if row, err = q.UpdateUserProfile(ctx, queries.UpdateUserProfileParams{ID: id, DisplayName: name}); err != nil {
				return User{}, err
			}
			fields = append(fields, "display_name")
		}
	}
	if len(fields) > 0 {
		if err := s.record(ctx, tx, audit.Event{
			Actor: currentActor(ctx), Action: "user.update", Target: userTarget(id), Outcome: audit.Success,
			Details: map[string]any{"fields": fields, "via": "scim"},
		}); err != nil {
			return User{}, err
		}
	}
	if upd.Active != nil {
		switch {
		case !*upd.Active && row.Status != string(StatusDisabled):
			if row, err = q.SetUserStatus(ctx, queries.SetUserStatusParams{ID: id, Status: string(StatusDisabled), DisabledBy: ptr(DisabledByScim)}); err != nil {
				return User{}, err
			}
			sessions, err := q.DeleteUserSessions(ctx, id)
			if err != nil {
				return User{}, err
			}
			tokens, err := q.RevokeUserAPITokens(ctx, id)
			if err != nil {
				return User{}, err
			}
			if err := s.invalidateLifecycleTokens(ctx, q, id); err != nil {
				return User{}, err
			}
			if err := s.record(ctx, tx, audit.Event{
				Actor: currentActor(ctx), Action: "user.disable", Target: userTarget(id), Outcome: audit.Success,
				Details: map[string]any{"via": "scim", "sessions_revoked": sessions, "tokens_revoked": tokens},
			}); err != nil {
				return User{}, err
			}
		case *upd.Active && row.Status == string(StatusDisabled) && row.DisabledBy != nil && *row.DisabledBy == DisabledByAdmin:
			// A Kpivia administrator disabled this person: the identity
			// provider may not undo it. The answer is not an error, so that
			// the provider does not retry forever; it sees active=false.
			if err := s.record(ctx, tx, audit.Event{
				Actor: currentActor(ctx), Action: "scim.user.enable_refused", Target: userTarget(id), Outcome: audit.Denied,
				Details: map[string]any{"reason": "disabled_by_admin"},
			}); err != nil {
				return User{}, err
			}
		case *upd.Active && row.Status == string(StatusDisabled):
			if err := s.allowActivation(ctx, tx); err != nil {
				return User{}, err
			}
			if row, err = q.SetUserStatus(ctx, queries.SetUserStatusParams{ID: id, Status: string(StatusActive)}); err != nil {
				return User{}, err
			}
			if err := s.invalidateLifecycleTokens(ctx, q, id); err != nil {
				return User{}, err
			}
			if err := s.record(ctx, tx, audit.Event{
				Actor: currentActor(ctx), Action: "user.enable", Target: userTarget(id), Outcome: audit.Success,
				Details: map[string]any{"via": "scim"},
			}); err != nil {
				return User{}, err
			}
		}
	}
	return toUser(row), nil
}
