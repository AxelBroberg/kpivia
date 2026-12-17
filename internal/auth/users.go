// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package auth

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/AxelBroberg/kpivia/internal/audit"
	"github.com/AxelBroberg/kpivia/internal/auth/queries"
	"github.com/AxelBroberg/kpivia/internal/platform/logging"
	kmail "github.com/AxelBroberg/kpivia/internal/platform/mail"
)

// Token purposes.
const (
	purposeInvite = "invite"
	purposeReset  = "password_reset"
)

// Link paths in the web UI; the token travels in the URL fragment so that it
// is not sent to the server in requests for the page, nor logged by proxies.
const (
	invitePath = "/invite#token="
	resetPath  = "/reset-password#token="
)

func (s *Service) link(path, token string) string {
	if s.cfg.PublicURL == "" {
		return ""
	}
	return s.cfg.PublicURL + path + token
}

// ListUsers returns all users.
func (s *Service) ListUsers(ctx context.Context) ([]User, error) {
	rows, err := s.q.ListUsers(ctx)
	if err != nil {
		return nil, err
	}
	ids, err := s.q.ListMFAUserIDs(ctx)
	if err != nil {
		return nil, err
	}
	mfa := make(map[uuid.UUID]bool, len(ids))
	for _, id := range ids {
		mfa[id] = true
	}
	out := make([]User, len(rows))
	for i, r := range rows {
		out[i] = toUser(r)
		out[i].MFAEnabled = mfa[r.ID]
	}
	return out, nil
}

// GetUser returns one user.
func (s *Service) GetUser(ctx context.Context, id uuid.UUID) (User, error) {
	r, err := s.q.GetUserByID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, ErrNotFound
	}
	if err != nil {
		return User{}, err
	}
	u := toUser(r)
	if u.MFAEnabled, err = s.mfaEnabledFor(ctx, id); err != nil {
		return User{}, err
	}
	return u, nil
}

func (s *Service) mfaEnabledFor(ctx context.Context, id uuid.UUID) (bool, error) {
	c, err := s.q.CountUserMFAMethods(ctx, id)
	return c.Totp+c.Passkeys > 0, err
}

// Invitation is the result of Invite. Link is empty when no public URL is
// configured; Emailed reports whether the invite was sent by email.
type Invitation struct {
	User    User
	Link    string
	Emailed bool
}

// Invite creates an invited user and a single-use invite link. The caller
// must hold users.manage (checked by the API layer).
func (s *Service) Invite(ctx context.Context, email, name string) (*Invitation, error) {
	email, err := NormaliseEmail(email)
	if err != nil {
		return nil, err
	}
	if name, err = normaliseName(name); err != nil {
		return nil, err
	}
	actor := currentActor(ctx)
	token, hash := newToken()
	var u User
	err = s.inTx(ctx, func(tx pgx.Tx, q *queries.Queries) error {
		row, err := q.CreateUser(ctx, queries.CreateUserParams{
			ID: uuid.Must(uuid.NewV7()), Kind: string(KindUser), Email: email, DisplayName: name, Status: string(StatusInvited),
		})
		if isUniqueViolation(err) {
			return ErrEmailTaken
		}
		if err != nil {
			return err
		}
		u = toUser(row)
		if err := s.createToken(ctx, q, u.ID, purposeInvite, hash, s.cfg.InviteTTL); err != nil {
			return err
		}
		return s.record(ctx, tx, audit.Event{Actor: actor, Action: "user.invite", Target: userTarget(u.ID), Outcome: audit.Success})
	})
	if err != nil {
		return nil, err
	}
	inv := &Invitation{User: u, Link: s.link(invitePath, token)}
	if inv.Link != "" && s.mailer != nil {
		inv.Emailed = s.send(ctx, s.inviteMessage(email, name, inv.Link, ""))
	}
	return inv, nil
}

// ResendInvite replaces a pending invite's link (the old one stops working).
func (s *Service) ResendInvite(ctx context.Context, id uuid.UUID) (*Invitation, error) {
	u, err := s.GetUser(ctx, id)
	if err != nil {
		return nil, err
	}
	if u.Status != StatusInvited {
		return nil, ErrNotFound
	}
	token, hash := newToken()
	if err := s.inTx(ctx, func(tx pgx.Tx, q *queries.Queries) error {
		if err := q.InvalidateUserTokens(ctx, queries.InvalidateUserTokensParams{UserID: id, Purpose: purposeInvite}); err != nil {
			return err
		}
		if err := s.createToken(ctx, q, id, purposeInvite, hash, s.cfg.InviteTTL); err != nil {
			return err
		}
		return s.record(ctx, tx, audit.Event{Actor: currentActor(ctx), Action: "user.invite", Target: userTarget(id), Outcome: audit.Success, Details: map[string]any{"resend": true}})
	}); err != nil {
		return nil, err
	}
	inv := &Invitation{User: u, Link: s.link(invitePath, token)}
	if inv.Link != "" && s.mailer != nil {
		inv.Emailed = s.send(ctx, s.inviteMessage(u.Email, u.DisplayName, inv.Link, u.Language))
	}
	return inv, nil
}

// invalidateLifecycleTokens withdraws a user's outstanding invite and
// password-reset links. It runs when the user is disabled or re-enabled or
// their email changes, so a link issued for an earlier state of the account
// cannot be used afterwards.
func (s *Service) invalidateLifecycleTokens(ctx context.Context, q *queries.Queries, userID uuid.UUID) error {
	for _, purpose := range []string{purposeInvite, purposeReset} {
		if err := q.InvalidateUserTokens(ctx, queries.InvalidateUserTokensParams{UserID: userID, Purpose: purpose}); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) createToken(ctx context.Context, q *queries.Queries, userID uuid.UUID, purpose string, hash []byte, ttl time.Duration) error {
	var by *uuid.UUID
	if u, ok := CurrentUser(ctx); ok {
		by = &u.ID
	}
	return q.CreateUserToken(ctx, queries.CreateUserTokenParams{
		ID: uuid.Must(uuid.NewV7()), UserID: userID, Purpose: purpose, TokenHash: hash,
		ExpiresAt: time.Now().Add(ttl), CreatedBy: by,
	})
}

// send delivers mail and logs (without the message) when that fails.
func (s *Service) send(ctx context.Context, m kmail.Message) bool {
	if err := s.mailer.Send(ctx, m); err != nil {
		logging.FromContext(ctx).WarnContext(ctx, "sending email failed", "error", err)
		return false
	}
	return true
}

// InviteDetails returns the invited user of a valid invite token, so the
// accept page can greet them, without consuming the token.
func (s *Service) InviteDetails(ctx context.Context, token string) (User, error) {
	if err := s.limitIP(ctx, "token"); err != nil {
		return User{}, err
	}
	row, err := s.q.PeekUserToken(ctx, queries.PeekUserTokenParams{TokenHash: hashToken(token), Purpose: purposeInvite})
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && row.User.Status != string(StatusInvited)) {
		return User{}, ErrInvalidToken
	}
	if err != nil {
		return User{}, err
	}
	return toUser(row.User), nil
}

// AcceptInvite sets the invited user's name and password, activates the
// account and signs them in.
func (s *Service) AcceptInvite(ctx context.Context, token, name, password string) (*NewSession, error) {
	if err := s.limitIP(ctx, "token"); err != nil {
		return nil, err
	}
	name, err := normaliseName(name)
	if err != nil {
		return nil, err
	}
	peek, err := s.q.PeekUserToken(ctx, queries.PeekUserTokenParams{TokenHash: hashToken(token), Purpose: purposeInvite})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrInvalidToken
	}
	if err != nil {
		return nil, err
	}
	if peek.User.Status != string(StatusInvited) {
		return nil, ErrInvalidToken
	}
	set, err := s.SSOSettings(ctx)
	if err != nil {
		return nil, err
	}
	if blocked, _ := passwordBlocked(set, peek.User.Email); blocked {
		return nil, s.ssoRefused(ctx, MethodPassword)
	}
	if err := s.checkPassword(ctx, password, peek.User.Email, name); err != nil {
		return nil, err
	}
	hash, err := s.hasher.Hash(ctx, password)
	if err != nil {
		return nil, err
	}
	var sess *NewSession
	err = s.inTx(ctx, func(tx pgx.Tx, q *queries.Queries) error {
		t, err := q.ConsumeUserToken(ctx, queries.ConsumeUserTokenParams{TokenHash: hashToken(token), Purpose: purposeInvite})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrInvalidToken
		}
		if err != nil {
			return err
		}
		n, err := q.ActivateInvitedUser(ctx, queries.ActivateInvitedUserParams{ID: t.UserID, DisplayName: name, PasswordHash: &hash})
		if err != nil {
			return err
		}
		if n != 1 {
			return ErrInvalidToken // not (or no longer) an invited user
		}
		row, err := q.GetUserByID(ctx, t.UserID)
		if err != nil {
			return err
		}
		if row.Status != string(StatusActive) {
			return ErrInvalidToken // disabled while the invite was pending
		}
		if err := q.RecordLoginSuccess(ctx, row.ID); err != nil {
			return err
		}
		u := toUser(row)
		if sess, err = s.createSession(ctx, q, u, MethodPassword); err != nil {
			return err
		}
		return s.record(ctx, tx, audit.Event{Actor: actorOf(u), Action: "user.invite.accept", Target: userTarget(u.ID), Outcome: audit.Success})
	})
	if err != nil {
		return nil, err
	}
	if err := s.markRestriction(ctx, sess); err != nil {
		return nil, err
	}
	return sess, nil
}

// RequestPasswordReset emails a reset link if the address belongs to an
// active user with a password and email is configured. It always succeeds
// from the caller's point of view, so it reveals nothing about accounts.
func (s *Service) RequestPasswordReset(ctx context.Context, email string) error {
	if err := s.limitIP(ctx, "reset"); err != nil {
		return err
	}
	email, err := NormaliseEmail(email)
	if err != nil || s.mailer == nil || s.cfg.PublicURL == "" {
		return nil
	}
	if ok, _ := s.mailLimit.allow(email); !ok {
		return nil
	}
	// The lookup, the token and the mail run in the background so that the
	// response takes the same time whether or not the address is known.
	select {
	case s.bgSem <- struct{}{}:
	default:
		return nil // too much mail in flight; the caller may try again
	}
	bg := context.WithoutCancel(ctx)
	s.bg.Add(1)
	go func() {
		defer s.bg.Done()
		defer func() { <-s.bgSem }()
		bg, cancel := context.WithTimeout(bg, bgMailTimeout)
		defer cancel()
		if err := s.sendResetMail(bg, email); err != nil {
			logging.FromContext(bg).WarnContext(bg, "password reset request failed", "error", err)
		}
	}()
	return nil
}

// WaitBackground blocks until background work started by requests (reset
// emails) has finished. Shutdown and tests use it.
func (s *Service) WaitBackground() { s.bg.Wait() }

// bgMailTimeout bounds one background reset request, including SMTP.
const bgMailTimeout = 30 * time.Second

// sendResetMail creates a reset token for email and mails it, if the address
// belongs to an active person with a password.
func (s *Service) sendResetMail(ctx context.Context, email string) error {
	row, err := s.q.GetUserByEmail(ctx, email)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && (row.Status != string(StatusActive) || row.Kind != string(KindUser) || row.PasswordHash == nil)) {
		return nil
	}
	if err != nil {
		return err
	}
	token, hash := newToken()
	if err := s.inTx(ctx, func(tx pgx.Tx, q *queries.Queries) error {
		if err := q.InvalidateUserTokens(ctx, queries.InvalidateUserTokensParams{UserID: row.ID, Purpose: purposeReset}); err != nil {
			return err
		}
		if err := s.createToken(ctx, q, row.ID, purposeReset, hash, s.cfg.ResetTTL); err != nil {
			return err
		}
		return s.record(ctx, tx, audit.Event{Actor: audit.Actor{Type: audit.ActorAnonymous}, Action: "auth.password_reset.request", Target: userTarget(row.ID), Outcome: audit.Success})
	}); err != nil {
		return err
	}
	s.send(ctx, s.resetMessage(email, row.DisplayName, s.link(resetPath, token), row.Language, acceptLanguageFrom(ctx)))
	return nil
}

// CreateResetLink creates a password reset link for a user, for an
// administrator to pass on. It requires users.manage (API layer).
func (s *Service) CreateResetLink(ctx context.Context, id uuid.UUID) (string, error) {
	if s.cfg.PublicURL == "" {
		return "", ErrNoPublicURL
	}
	u, err := s.GetUser(ctx, id)
	if err != nil {
		return "", err
	}
	if u.Status != StatusActive || u.Kind != KindUser {
		return "", ErrNotFound
	}
	token, hash := newToken()
	if err := s.inTx(ctx, func(tx pgx.Tx, q *queries.Queries) error {
		if err := q.InvalidateUserTokens(ctx, queries.InvalidateUserTokensParams{UserID: id, Purpose: purposeReset}); err != nil {
			return err
		}
		if err := s.createToken(ctx, q, id, purposeReset, hash, s.cfg.ResetTTL); err != nil {
			return err
		}
		return s.record(ctx, tx, audit.Event{Actor: currentActor(ctx), Action: "auth.password_reset.link", Target: userTarget(id), Outcome: audit.Success})
	}); err != nil {
		return "", err
	}
	return s.link(resetPath, token), nil
}

// ResetPassword sets a new password with a reset token and ends all of the
// user's sessions. The user signs in afterwards.
func (s *Service) ResetPassword(ctx context.Context, token, password string) error {
	if err := s.limitIP(ctx, "token"); err != nil {
		return err
	}
	peek, err := s.q.PeekUserToken(ctx, queries.PeekUserTokenParams{TokenHash: hashToken(token), Purpose: purposeReset})
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrInvalidToken
	}
	if err != nil {
		return err
	}
	if peek.User.Status != string(StatusActive) || peek.User.Kind != string(KindUser) {
		return ErrInvalidToken
	}
	set, err := s.SSOSettings(ctx)
	if err != nil {
		return err
	}
	if blocked, _ := passwordBlocked(set, peek.User.Email); blocked {
		return s.ssoRefused(ctx, MethodPassword)
	}
	if err := s.checkPassword(ctx, password, peek.User.Email, peek.User.DisplayName); err != nil {
		return err
	}
	hash, err := s.hasher.Hash(ctx, password)
	if err != nil {
		return err
	}
	return s.inTx(ctx, func(tx pgx.Tx, q *queries.Queries) error {
		t, err := q.ConsumeUserToken(ctx, queries.ConsumeUserTokenParams{TokenHash: hashToken(token), Purpose: purposeReset})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrInvalidToken
		}
		if err != nil {
			return err
		}
		cur, err := q.GetUserByID(ctx, t.UserID)
		if err != nil {
			return err
		}
		if cur.Status != string(StatusActive) || cur.Kind != string(KindUser) {
			return ErrInvalidToken // disabled since the link was issued
		}
		if err := q.SetPassword(ctx, queries.SetPasswordParams{ID: t.UserID, PasswordHash: &hash}); err != nil {
			return err
		}
		if _, err := q.DeleteUserSessions(ctx, t.UserID); err != nil {
			return err
		}
		u := toUser(peek.User)
		return s.record(ctx, tx, audit.Event{Actor: actorOf(u), Action: "auth.password_reset", Target: userTarget(u.ID), Outcome: audit.Success})
	})
}

// UserUpdate is a partial update of a user by an administrator.
type UserUpdate struct {
	DisplayName *string
	// Disabled true disables the user and ends their sessions; false
	// re-enables a disabled user.
	Disabled *bool
}

// UpdateUser changes a user's profile or status. It requires users.manage
// (API layer). Administrators cannot disable themselves, and the last active
// administrator cannot be disabled (see WithAdminGuard).
func (s *Service) UpdateUser(ctx context.Context, id uuid.UUID, upd UserUpdate) (User, error) {
	var out User
	run := func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		row, err := q.GetUserByID(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if upd.DisplayName != nil {
			name, err := normaliseName(*upd.DisplayName)
			if err != nil {
				return err
			}
			if row, err = q.UpdateUserProfile(ctx, queries.UpdateUserProfileParams{ID: id, DisplayName: name}); err != nil {
				return err
			}
			if err := s.record(ctx, tx, audit.Event{Actor: currentActor(ctx), Action: "user.update", Target: userTarget(id), Outcome: audit.Success, Details: map[string]any{"fields": []string{"display_name"}}}); err != nil {
				return err
			}
		}
		if upd.Disabled != nil {
			if me, ok := CurrentUser(ctx); ok && me.ID == id && *upd.Disabled {
				return ErrSelf
			}
			switch {
			case *upd.Disabled && row.Status != string(StatusDisabled):
				if row, err = q.SetUserStatus(ctx, queries.SetUserStatusParams{ID: id, Status: string(StatusDisabled), DisabledBy: ptr(DisabledByAdmin)}); err != nil {
					return err
				}
				if _, err := q.DeleteUserSessions(ctx, id); err != nil {
					return err
				}
				if err := s.invalidateLifecycleTokens(ctx, q, id); err != nil {
					return err
				}
				if err := s.record(ctx, tx, audit.Event{Actor: currentActor(ctx), Action: "user.disable", Target: userTarget(id), Outcome: audit.Success}); err != nil {
					return err
				}
			case !*upd.Disabled && row.Status == string(StatusDisabled):
				status := StatusActive
				if row.Kind == string(KindUser) && row.PasswordHash == nil && row.LastLoginAt == nil {
					status = StatusInvited
				}
				if row, err = q.SetUserStatus(ctx, queries.SetUserStatusParams{ID: id, Status: string(status)}); err != nil {
					return err
				}
				if err := s.invalidateLifecycleTokens(ctx, q, id); err != nil {
					return err
				}
				if err := s.record(ctx, tx, audit.Event{Actor: currentActor(ctx), Action: "user.enable", Target: userTarget(id), Outcome: audit.Success}); err != nil {
					return err
				}
			}
		}
		out = toUser(row)
		return nil
	}
	var err error
	if upd.Disabled != nil && *upd.Disabled && s.adminGuard != nil {
		// Disabling can remove the last active administrator: run under the
		// role-assignment lock, which fails with ErrLastAdmin and rolls back.
		err = s.adminGuard(ctx, run)
	} else {
		err = pgx.BeginFunc(ctx, s.pool, run)
	}
	return out, err
}

// RevokeUserSessions ends all sessions of a user (administrators).
func (s *Service) RevokeUserSessions(ctx context.Context, id uuid.UUID) (int64, error) {
	if _, err := s.GetUser(ctx, id); err != nil {
		return 0, err
	}
	var n int64
	err := s.inTx(ctx, func(tx pgx.Tx, q *queries.Queries) error {
		var err error
		if n, err = q.DeleteUserSessions(ctx, id); err != nil {
			return err
		}
		return s.record(ctx, tx, audit.Event{Actor: currentActor(ctx), Action: "auth.session.revoke_all", Target: userTarget(id), Outcome: audit.Success, Details: map[string]any{"sessions": n}})
	})
	return n, err
}

func humanDuration(d time.Duration) string {
	switch {
	case d >= 48*time.Hour:
		return fmt.Sprintf("%d days", int(d.Hours()/24))
	case d >= 2*time.Hour:
		return fmt.Sprintf("%d hours", int(d.Hours()))
	default:
		return fmt.Sprintf("%d minutes", int(d.Minutes()))
	}
}

// DirectoryUser is the limited view of a user that the share dialog gets.
type DirectoryUser struct {
	ID          uuid.UUID
	DisplayName string
	Email       string // empty unless the caller may see emails
}

// EscapeLike escapes the wildcards of a LIKE pattern.
func EscapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

// SearchUsers finds active users by display name, and by email too when
// withEmail is set. Callers enforce the minimum query length and limit.
func (s *Service) SearchUsers(ctx context.Context, q string, limit int, withEmail bool) ([]DirectoryUser, error) {
	rows, err := s.q.SearchUsers(ctx, queries.SearchUsersParams{Pattern: EscapeLike(q), MatchEmail: withEmail, MaxRows: int32(limit)}) //nolint:gosec // limit is capped by the caller
	if err != nil {
		return nil, err
	}
	out := make([]DirectoryUser, len(rows))
	for i, r := range rows {
		out[i] = DirectoryUser{ID: r.ID, DisplayName: r.DisplayName}
		if withEmail {
			out[i].Email = r.Email
		}
	}
	return out, nil
}

// FormatRegions are the regions a person can choose for number and date
// formats. The empty string follows the interface language.
var FormatRegions = []string{
	"", "en-US", "en-GB", "sv-SE", "de-DE", "de-CH", "fr-FR", "fr-CH",
	"nl-NL", "nl-BE", "nb-NO", "da-DK", "fi-FI",
}

// Languages are the interface languages a person can choose (keep in sync
// with config.SupportedLanguages). The empty string means not chosen.
var Languages = []string{"", "en", "sv", "de", "fr", "nl", "nl-BE", "fr-BE", "de-BE"}

// SetLanguage saves the signed-in person's interface language.
func (s *Service) SetLanguage(ctx context.Context, language string) (User, error) {
	p, ok := PrincipalFrom(ctx)
	if !ok {
		return User{}, ErrUnauthenticated
	}
	if !slices.Contains(Languages, language) {
		return User{}, ErrInvalidLanguage
	}
	var out User
	err := s.inTx(ctx, func(tx pgx.Tx, q *queries.Queries) error {
		row, err := q.SetUserLanguage(ctx, queries.SetUserLanguageParams{ID: p.User.ID, Language: language})
		if err != nil {
			return err
		}
		out = toUser(row)
		return s.record(ctx, tx, audit.Event{Actor: actorOf(p.User), Action: "user.preferences.update", Target: userTarget(p.User.ID), Outcome: audit.Success, Details: map[string]any{"fields": []string{"language"}}})
	})
	return out, err
}

// SetFormatRegion saves the signed-in person's format region.
func (s *Service) SetFormatRegion(ctx context.Context, region string) (User, error) {
	p, ok := PrincipalFrom(ctx)
	if !ok {
		return User{}, ErrUnauthenticated
	}
	if !slices.Contains(FormatRegions, region) {
		return User{}, ErrInvalidRegion
	}
	var out User
	err := s.inTx(ctx, func(tx pgx.Tx, q *queries.Queries) error {
		row, err := q.SetUserFormatRegion(ctx, queries.SetUserFormatRegionParams{ID: p.User.ID, FormatRegion: region})
		if err != nil {
			return err
		}
		out = toUser(row)
		return s.record(ctx, tx, audit.Event{Actor: actorOf(p.User), Action: "user.preferences.update", Target: userTarget(p.User.ID), Outcome: audit.Success, Details: map[string]any{"fields": []string{"format_region"}}})
	})
	return out, err
}
