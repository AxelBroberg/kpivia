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
	"github.com/AxelBroberg/kpivia/internal/auth/passwords"
	"github.com/AxelBroberg/kpivia/internal/auth/queries"
)

// NewSession is a freshly created session. Token goes into the cookie and
// is never stored or logged.
type NewSession struct {
	Token     string
	ExpiresAt time.Time
	Principal *Principal
}

var errMFAUnusable = errors.New("auth: second factor unavailable")

// touchInterval limits how often last_seen_at is written.
const touchInterval = time.Minute

func (s *Service) createSession(ctx context.Context, q *queries.Queries, u User, m Method) (*NewSession, error) {
	return s.createSessionMFA(ctx, q, u, m, m == MethodMFA)
}

// createSessionMFA creates a session; mfaVerified records that a second
// factor was proved (the method alone says so for password sessions).
func (s *Service) createSessionMFA(ctx context.Context, q *queries.Queries, u User, m Method, mfaVerified bool) (*NewSession, error) {
	token, hash := newToken()
	c := clientFrom(ctx)
	expires := time.Now().Add(s.cfg.MaxAge)
	row, err := q.CreateSession(ctx, queries.CreateSessionParams{
		ID:          uuid.Must(uuid.NewV7()),
		TokenHash:   hash,
		UserID:      u.ID,
		AuthMethod:  string(m),
		ExpiresAt:   expires,
		Ip:          parseIP(c.IP),
		UserAgent:   truncateUA(c.UserAgent),
		MfaVerified: mfaVerified,
	})
	if err != nil {
		return nil, err
	}
	p := &Principal{User: u, SessionID: row.ID, Method: m, AuthenticatedAt: row.AuthenticatedAt, CSRFToken: csrfToken(token), MFAVerified: mfaVerified}
	return &NewSession{Token: token, ExpiresAt: row.ExpiresAt, Principal: p}, nil
}

// needsMFACheck reports whether the MFA policy applies to a session: those
// that proved a password only, and OIDC sessions without a second factor.
func needsMFACheck(m Method, mfaVerified bool) bool {
	return m == MethodPassword || ((m == MethodOIDC || m == MethodSAML) && !mfaVerified)
}

// markRestriction sets whether the new password-only session is limited to
// MFA enrolment. It runs after the transaction that created the session: it
// reads the policy and roles through the pool, and a transaction that waits
// for a second connection can deadlock a busy pool.
func (s *Service) markRestriction(ctx context.Context, ns *NewSession) error {
	if ns == nil || !needsMFACheck(ns.Principal.Method, ns.Principal.MFAVerified) {
		return nil
	}
	var err error
	ns.Principal.MFAEnrolmentRequired, err = s.mfaRequiredFor(ctx, ns.Principal.User)
	return err
}

// SetupRequired reports whether no user exists yet, so the first-run setup
// form should be shown.
func (s *Service) SetupRequired(ctx context.Context) (bool, error) {
	n, err := s.q.CountUsers(ctx)
	return n == 0, err
}

// Setup creates the first user (who becomes an administrator through the
// FirstUserHook) and signs them in. It fails with ErrSetupDone once any user
// exists; concurrent calls are serialised.
func (s *Service) Setup(ctx context.Context, email, name, password string) (*NewSession, error) {
	if err := s.limitIP(ctx, "setup"); err != nil {
		return nil, err
	}
	email, err := NormaliseEmail(email)
	if err != nil {
		return nil, err
	}
	if name, err = normaliseName(name); err != nil {
		return nil, err
	}
	if err := s.checkPassword(ctx, password, email, name); err != nil {
		return nil, err
	}
	hash, err := s.hasher.Hash(ctx, password)
	if err != nil {
		return nil, err
	}
	var sess *NewSession
	err = s.inTx(ctx, func(tx pgx.Tx, q *queries.Queries) error {
		// Serialise setups; the count below then cannot race.
		if _, err := tx.Exec(ctx, "LOCK TABLE users IN SHARE ROW EXCLUSIVE MODE"); err != nil {
			return err
		}
		if n, err := q.CountUsers(ctx); err != nil {
			return err
		} else if n > 0 {
			return ErrSetupDone
		}
		row, err := q.CreateUser(ctx, queries.CreateUserParams{
			ID: uuid.Must(uuid.NewV7()), Kind: string(KindUser), Email: email, DisplayName: name,
			Status: string(StatusActive), PasswordHash: &hash,
		})
		if err != nil {
			return err
		}
		if s.firstUser != nil {
			if err := s.firstUser(ctx, tx, row.ID); err != nil {
				return err
			}
		}
		if err := q.RecordLoginSuccess(ctx, row.ID); err != nil {
			return err
		}
		u := toUser(row)
		if sess, err = s.createSession(ctx, q, u, MethodPassword); err != nil {
			return err
		}
		return s.record(ctx, tx, audit.Event{
			Actor: actorOf(u), Action: "auth.setup", Target: userTarget(u.ID), Outcome: audit.Success,
		})
	})
	if err != nil {
		return nil, err
	}
	if err := s.markRestriction(ctx, sess); err != nil {
		return nil, err
	}
	return sess, nil
}

// Login checks an email and password. For users without a second factor it
// creates a session; otherwise it returns a challenge for CompleteMFA and
// creates nothing else (no session, and the failure counter is not reset,
// so second-factor guessing cannot be interleaved with password successes).
// All failures
// that concern the account return ErrInvalidCredentials after the same
// amount of work.
func (s *Service) Login(ctx context.Context, email, password string) (*LoginResult, error) {
	if err := s.limitIP(ctx, "login"); err != nil {
		return nil, err
	}
	set, err := s.SSOSettings(ctx)
	if err != nil {
		return nil, err
	}
	blocked, breakGlass := passwordBlocked(set, email)
	if blocked {
		return nil, s.ssoRefused(ctx, MethodPassword)
	}
	norm, _ := NormaliseEmail(email)
	row, err := s.q.GetUserByEmail(ctx, norm)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && row.PasswordHash == nil) {
		s.hasher.Burn(ctx, password)
		return nil, s.loginFailed(ctx, nil, "unknown_account")
	}
	if err != nil {
		return nil, err
	}
	u := toUser(row)
	locked := row.LockedUntil != nil && row.LockedUntil.After(time.Now())
	rehash, verr := s.hasher.Verify(ctx, *row.PasswordHash, password)
	switch {
	case verr != nil && !errors.Is(verr, passwords.ErrMismatch):
		return nil, verr
	case locked:
		// Checked after hashing so timing does not reveal the lock.
		return nil, s.loginFailed(ctx, &u, "locked")
	case verr != nil:
		if _, err := s.q.RecordLoginFailure(ctx, s.failureParams(u.ID)); err != nil {
			return nil, err
		}
		return nil, s.loginFailed(ctx, &u, "wrong_password")
	case u.Status != StatusActive || u.Kind != KindUser:
		return nil, s.loginFailed(ctx, &u, "status_"+string(u.Status))
	}

	if rehash {
		if h, err := s.hasher.Hash(ctx, password); err == nil {
			_ = s.q.SetPassword(ctx, queries.SetPasswordParams{ID: u.ID, PasswordHash: &h})
		}
	}
	var res LoginResult
	err = s.inTx(ctx, func(tx pgx.Tx, q *queries.Queries) error {
		if breakGlass {
			if err := s.record(ctx, tx, audit.Event{
				Actor: actorOf(u), Action: "auth.sso.break_glass", Target: userTarget(u.ID), Outcome: audit.Success,
				Details: map[string]any{"method": string(MethodPassword)},
			}); err != nil {
				return err
			}
		}
		methods, err := s.mfaMethods(ctx, q, u.ID)
		if err != nil {
			return err
		}
		if len(methods) == 0 {
			// A user with a second factor that cannot be used (secrets
			// encryption or WebAuthn not configured) must not fall back to
			// the password alone.
			if enabled, err := q.CountUserMFAMethods(ctx, u.ID); err != nil {
				return err
			} else if enabled.Totp+enabled.Passkeys > 0 {
				return errMFAUnusable
			}
		}
		if len(methods) > 0 {
			token, exp, err := s.createChallenge(ctx, q, "mfa", &u.ID, nil)
			res.MFA = &MFAChallenge{Token: token, Methods: methods, ExpiresAt: exp}
			return err
		}
		if err := q.RecordLoginSuccess(ctx, u.ID); err != nil {
			return err
		}
		if res.Session, err = s.createSession(ctx, q, u, MethodPassword); err != nil {
			return err
		}
		return s.record(ctx, tx, audit.Event{
			Actor: actorOf(u), Action: "auth.login", Target: userTarget(u.ID), Outcome: audit.Success,
			Details: map[string]any{"method": string(MethodPassword)},
		})
	})
	if errors.Is(err, errMFAUnusable) {
		return nil, s.loginFailed(ctx, &u, "mfa_unavailable")
	}
	if err != nil {
		return nil, err
	}
	if err := s.markRestriction(ctx, res.Session); err != nil {
		return nil, err
	}
	return &res, nil
}

// ssoRefused audits a sign-in refused because SSO is enforced and returns
// ErrSSOEnforced. The address is not recorded (it may not be an account).
func (s *Service) ssoRefused(ctx context.Context, m Method) error {
	if err := s.record(ctx, nil, audit.Event{
		Actor: audit.Actor{Type: audit.ActorAnonymous}, Action: "auth.login", Outcome: audit.Failure,
		Details: map[string]any{"method": string(m), "reason": "sso_enforced"},
	}); err != nil {
		return err
	}
	return ErrSSOEnforced
}

func (s *Service) loginFailed(ctx context.Context, u *User, reason string) error {
	e := audit.Event{
		Actor: audit.Actor{Type: audit.ActorAnonymous}, Action: "auth.login", Outcome: audit.Failure,
		Details: map[string]any{"method": string(MethodPassword), "reason": reason},
	}
	if u != nil {
		e.Actor = actorOf(*u)
		e.Target = userTarget(u.ID)
	}
	if err := s.record(ctx, nil, e); err != nil {
		return err
	}
	return ErrInvalidCredentials
}

// Authenticate resolves a session token. It returns ErrUnauthenticated for
// unknown, expired or idle sessions and for users who can no longer sign in.
func (s *Service) Authenticate(ctx context.Context, token string) (*Principal, error) {
	if token == "" || len(token) > 128 {
		return nil, ErrUnauthenticated
	}
	row, err := s.q.GetSessionByTokenHash(ctx, hashToken(token))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrUnauthenticated
	}
	if err != nil {
		return nil, err
	}
	now := time.Now()
	sess, u := row.Session, toUser(row.User)
	if now.After(sess.ExpiresAt) || now.Sub(sess.LastSeenAt) > s.cfg.IdleTimeout || u.Status != StatusActive {
		_ = s.q.DeleteSession(ctx, sess.ID)
		return nil, ErrUnauthenticated
	}
	if now.Sub(sess.LastSeenAt) > touchInterval {
		if err := s.q.TouchSession(ctx, sess.ID); err != nil {
			return nil, err
		}
	}
	p := &Principal{
		User: u, SessionID: sess.ID, Method: Method(sess.AuthMethod),
		AuthenticatedAt: sess.AuthenticatedAt, CSRFToken: csrfToken(token), MFAVerified: sess.MfaVerified,
	}
	// Sessions that only proved a password (or an OIDC sign-in without a
	// second factor) are limited to enrolment while the policy requires MFA
	// of the user.
	if needsMFACheck(p.Method, p.MFAVerified) {
		if p.MFAEnrolmentRequired, err = s.mfaRequiredFor(ctx, u); err != nil {
			return nil, err
		}
	}
	return p, nil
}

// Logout ends the current session.
func (s *Service) Logout(ctx context.Context) error {
	p, ok := PrincipalFrom(ctx)
	if !ok || p.SessionID == uuid.Nil {
		return nil
	}
	if err := s.q.DeleteSession(ctx, p.SessionID); err != nil {
		return err
	}
	return s.record(ctx, nil, audit.Event{
		Actor: actorOf(p.User), Action: "auth.logout", Target: userTarget(p.User.ID), Outcome: audit.Success,
	})
}

// LogoutEverywhere ends all sessions of the current user, including this one.
func (s *Service) LogoutEverywhere(ctx context.Context) error {
	p, ok := PrincipalFrom(ctx)
	if !ok {
		return ErrUnauthenticated
	}
	n, err := s.q.DeleteUserSessions(ctx, p.User.ID)
	if err != nil {
		return err
	}
	return s.record(ctx, nil, audit.Event{
		Actor: actorOf(p.User), Action: "auth.logout_everywhere", Target: userTarget(p.User.ID), Outcome: audit.Success,
		Details: map[string]any{"sessions": n},
	})
}

// SessionInfo describes a session for the "your sessions" list.
type SessionInfo struct {
	ID         uuid.UUID
	Method     Method
	CreatedAt  time.Time
	LastSeenAt time.Time
	ExpiresAt  time.Time
	IP         string
	UserAgent  string
	Current    bool
}

// Sessions lists the active sessions of the current user.
func (s *Service) Sessions(ctx context.Context) ([]SessionInfo, error) {
	p, ok := PrincipalFrom(ctx)
	if !ok {
		return nil, ErrUnauthenticated
	}
	rows, err := s.q.ListUserSessions(ctx, p.User.ID)
	if err != nil {
		return nil, err
	}
	out := make([]SessionInfo, 0, len(rows))
	for _, r := range rows {
		if time.Since(r.LastSeenAt) > s.cfg.IdleTimeout {
			continue
		}
		si := SessionInfo{ID: r.ID, Method: Method(r.AuthMethod), CreatedAt: r.CreatedAt, LastSeenAt: r.LastSeenAt, ExpiresAt: r.ExpiresAt, Current: r.ID == p.SessionID}
		if r.Ip != nil {
			si.IP = r.Ip.String()
		}
		if r.UserAgent != nil {
			si.UserAgent = *r.UserAgent
		}
		out = append(out, si)
	}
	return out, nil
}

// RevokeSession ends one of the current user's sessions.
func (s *Service) RevokeSession(ctx context.Context, id uuid.UUID) error {
	p, ok := PrincipalFrom(ctx)
	if !ok {
		return ErrUnauthenticated
	}
	n, err := s.q.DeleteUserSession(ctx, queries.DeleteUserSessionParams{ID: id, UserID: p.User.ID})
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return s.record(ctx, nil, audit.Event{
		Actor: actorOf(p.User), Action: "auth.session.revoke", Target: audit.Target{Type: "session", ID: id.String()}, Outcome: audit.Success,
	})
}

// ChangePassword replaces the current user's password after checking the
// current one, and ends all their other sessions.
func (s *Service) ChangePassword(ctx context.Context, current, next string) error {
	p, ok := PrincipalFrom(ctx)
	if !ok || p.SessionID == uuid.Nil {
		return ErrUnauthenticated
	}
	if err := s.limitIP(ctx, "password"); err != nil {
		return err
	}
	row, err := s.q.GetUserByID(ctx, p.User.ID)
	if err != nil {
		return err
	}
	if row.PasswordHash == nil {
		return ErrWrongPassword
	}
	locked := row.LockedUntil != nil && row.LockedUntil.After(time.Now())
	_, verr := s.hasher.Verify(ctx, *row.PasswordHash, current)
	if verr == nil && locked {
		// A correct password does not lift a lockout, as at sign-in.
		verr = passwords.ErrMismatch
	}
	if verr != nil {
		err := verr
		if errors.Is(err, passwords.ErrMismatch) {
			if !locked {
				if _, ferr := s.q.RecordLoginFailure(ctx, s.failureParams(row.ID)); ferr != nil {
					return ferr
				}
			}
			_ = s.record(ctx, nil, audit.Event{Actor: actorOf(p.User), Action: "auth.password.change", Target: userTarget(p.User.ID), Outcome: audit.Failure})
			return ErrWrongPassword
		}
		return err
	}
	if err := s.checkPassword(ctx, next, row.Email, row.DisplayName); err != nil {
		return err
	}
	hash, err := s.hasher.Hash(ctx, next)
	if err != nil {
		return err
	}
	return s.inTx(ctx, func(tx pgx.Tx, q *queries.Queries) error {
		if err := q.SetPassword(ctx, queries.SetPasswordParams{ID: p.User.ID, PasswordHash: &hash}); err != nil {
			return err
		}
		n, err := q.DeleteOtherUserSessions(ctx, queries.DeleteOtherUserSessionsParams{UserID: p.User.ID, ID: p.SessionID})
		if err != nil {
			return err
		}
		return s.record(ctx, tx, audit.Event{
			Actor: actorOf(p.User), Action: "auth.password.change", Target: userTarget(p.User.ID), Outcome: audit.Success,
			Details: map[string]any{"other_sessions_ended": n},
		})
	})
}

// Purge deletes expired sessions and stale tokens in batches. Run calls it
// periodically.
func (s *Service) Purge(ctx context.Context) (int64, error) {
	var total int64
	for {
		n, err := s.q.DeleteExpiredSessions(ctx, s.cfg.IdleTimeout.Seconds())
		total += n
		if err != nil || n < 1000 {
			if err == nil {
				_, err = s.q.DeleteStaleUserTokens(ctx)
			}
			if err == nil {
				_, err = s.q.PurgeAPITokens(ctx)
			}
			if err == nil {
				_, err = s.q.DeleteExpiredChallenges(ctx)
			}
			return total, err
		}
	}
}

// Run purges expired sessions every interval until ctx ends. It always
// returns nil after ctx ends, so it can run next to the HTTP servers.
func (s *Service) Run(ctx context.Context) error {
	t := time.NewTicker(10 * time.Minute)
	defer t.Stop()
	for {
		if n, err := s.Purge(ctx); err != nil && ctx.Err() == nil {
			s.logger.WarnContext(ctx, "purging expired sessions failed", "error", err)
		} else if n > 0 {
			s.logger.DebugContext(ctx, "purged expired sessions", "count", n)
		}
		select {
		case <-ctx.Done():
			return nil
		case <-t.C:
		}
	}
}
