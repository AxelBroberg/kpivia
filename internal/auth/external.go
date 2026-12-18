// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package auth

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/AxelBroberg/kpivia/internal/audit"
	"github.com/AxelBroberg/kpivia/internal/auth/queries"
)

// This file is the surface internal/sso uses to sign people in who were
// authenticated by an external identity provider.

// AllowIP applies the per-client-address limit of operation op (for example
// "sso") and returns a *RateLimitError when it is exceeded.
//
// Single sign-on has its own, more generous bucket than password sign-in:
// every login takes two requests, and many people may share an office address.
func (s *Service) AllowIP(ctx context.Context, op string) error {
	ok, wait := s.ssoLimit.allow(op + "|" + clientFrom(ctx).IP)
	if !ok {
		return &RateLimitError{RetryAfter: wait}
	}
	return nil
}

// UserByEmail returns the user with the given (normalised) email address,
// or ErrNotFound.
func (s *Service) UserByEmail(ctx context.Context, email string) (User, error) {
	row, err := s.q.GetUserByEmail(ctx, email)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, ErrNotFound
	}
	if err != nil {
		return User{}, err
	}
	return toUser(row), nil
}

// UserByID returns the user or service account with the given id, or
// ErrNotFound.
func (s *Service) UserByID(ctx context.Context, id uuid.UUID) (User, error) {
	row, err := s.q.GetUserByID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, ErrNotFound
	}
	if err != nil {
		return User{}, err
	}
	return toUser(row), nil
}

// ProvisionExternalUser creates an active user without a password in tx.
// It does not run the first-user hook: people created by single sign-on
// never become administrators through the first-run rule. It returns
// ErrEmailTaken when the address exists and ErrInvalidEmail or
// ErrInvalidName for unusable values.
func (s *Service) ProvisionExternalUser(ctx context.Context, tx pgx.Tx, email, name string) (User, error) {
	email, err := NormaliseEmail(email)
	if err != nil {
		return User{}, err
	}
	if name, err = normaliseName(name); err != nil {
		return User{}, err
	}
	if err := s.allowActivation(ctx, tx); err != nil {
		return User{}, err
	}
	row, err := s.q.WithTx(tx).CreateUser(ctx, queries.CreateUserParams{
		ID: uuid.Must(uuid.NewV7()), Kind: string(KindUser), Email: email, DisplayName: name, Status: string(StatusActive),
	})
	if isUniqueViolation(err) {
		return User{}, ErrEmailTaken
	}
	if err != nil {
		return User{}, err
	}
	return toUser(row), nil
}

// ActivateInvitedUser marks an invited user active in tx, because the
// identity provider vouched for their email address.
func (s *Service) ActivateInvitedUser(ctx context.Context, tx pgx.Tx, id uuid.UUID) error {
	if err := s.allowActivation(ctx, tx); err != nil {
		return err
	}
	q := s.q.WithTx(tx)
	if _, err := q.SetUserStatus(ctx, queries.SetUserStatusParams{ID: id, Status: string(StatusActive)}); err != nil {
		return err
	}
	// The outstanding invite link must not set a password on, or sign in as,
	// the now active account.
	return q.InvalidateUserTokens(ctx, queries.InvalidateUserTokensParams{UserID: id, Purpose: purposeInvite})
}

// NormalisedName trims and validates a display name, falling back to the
// local part of email when name is empty or invalid.
func NormalisedName(name, email string) string {
	if n, err := normaliseName(name); err == nil {
		return n
	}
	for i, r := range email {
		if r == '@' && i > 0 {
			if n, err := normaliseName(email[:i]); err == nil {
				return n
			}
		}
	}
	return "User"
}

// ExternalSignIn describes a sign-in proved by an identity provider.
type ExternalSignIn struct {
	UserID uuid.UUID
	// Method is MethodOIDC (the default) or MethodSAML.
	Method Method
	// MFAAsserted: the provider says a second factor was used (the amr claim
	// of OpenID Connect, or the authentication context of SAML).
	MFAAsserted bool
	// Event is recorded in the transaction that creates the session; the
	// actor and target are set from the user.
	Event audit.Event
}

// SignInExternal creates the session of a person the identity provider
// authenticated. The user must be an active person; anything else returns
// ErrInvalidCredentials. When the provider did not assert a second factor
// users with an enrolled factor get a challenge to pass to CompleteMFA
// (nothing else is created, and Event is not recorded), whatever the MFA
// policy; others get a session, limited to enrolment when the policy
// requires a factor, exactly like password sign-in.
func (s *Service) SignInExternal(ctx context.Context, in ExternalSignIn) (*LoginResult, error) {
	row, err := s.q.GetUserByID(ctx, in.UserID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrInvalidCredentials
	}
	if err != nil {
		return nil, err
	}
	u := toUser(row)
	if u.Status != StatusActive || u.Kind != KindUser {
		return nil, ErrInvalidCredentials
	}
	method := in.Method
	if method != MethodSAML {
		method = MethodOIDC
	}
	// Unless the provider asserted a second factor, the person passes the
	// same check as after a password: anybody with an enrolled factor gets a
	// challenge, whatever the policy says (the policy only decides who must
	// enrol, which createSessionMFA applies to the session).
	required := !in.MFAAsserted
	var res LoginResult
	err = s.inTx(ctx, func(tx pgx.Tx, q *queries.Queries) error {
		if required {
			methods, err := s.mfaMethods(ctx, q, u.ID)
			if err != nil {
				return err
			}
			if len(methods) == 0 {
				if enabled, err := q.CountUserMFAMethods(ctx, u.ID); err != nil {
					return err
				} else if enabled.Totp+enabled.Passkeys > 0 {
					return errMFAUnusable
				}
			} else {
				data, err := json.Marshal(challengeData{Via: string(method)})
				if err != nil {
					return err
				}
				token, exp, err := s.createChallenge(ctx, q, "mfa", &u.ID, data)
				res.MFA = &MFAChallenge{Token: token, Methods: methods, ExpiresAt: exp}
				return err
			}
		}
		if err := q.RecordLoginSuccess(ctx, u.ID); err != nil {
			return err
		}
		if res.Session, err = s.createSessionMFA(ctx, q, u, method, in.MFAAsserted); err != nil {
			return err
		}
		e := in.Event
		e.Actor, e.Target = actorOf(u), userTarget(u.ID)
		return s.record(ctx, tx, e)
	})
	if errors.Is(err, errMFAUnusable) {
		return nil, ErrInvalidCredentials
	}
	if err != nil {
		return nil, err
	}
	if err := s.markRestriction(ctx, res.Session); err != nil {
		return nil, err
	}
	return &res, nil
}

// challengeData is stored with a pending second factor step.
type challengeData struct {
	// Via is "oidc" or "saml" when the first factor was a single sign-on, so
	// that CompleteMFA creates a session of the same method.
	Via string `json:"via,omitempty"`
}
