// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/AxelBroberg/kpivia/internal/audit"
	"github.com/AxelBroberg/kpivia/internal/auth/passwords"
	"github.com/AxelBroberg/kpivia/internal/auth/queries"
)

// Cipher encrypts the secrets Service stores (TOTP seeds); internal/crypto's
// Service implements it.
type Cipher interface {
	Encrypt(ctx context.Context, plaintext, aad []byte) ([]byte, error)
	Decrypt(ctx context.Context, ciphertext, aad []byte) ([]byte, error)
}

// PrivilegedFunc reports whether a user holds a role with administrative
// permissions (users.manage, roles.manage, settings.manage, tokens.manage),
// for the "privileged" MFA policy. internal/app wires it to internal/authz.
type PrivilegedFunc func(ctx context.Context, userID uuid.UUID) (bool, error)

// WithCipher sets the encryption of stored TOTP secrets. Without it,
// authenticator apps are unavailable (passkeys still work).
func WithCipher(c Cipher) Option { return func(s *Service) { s.cipher = c } }

// WithPrivilegedCheck sets the check used by the "privileged" MFA policy.
// Without it, that policy applies to nobody.
func WithPrivilegedCheck(f PrivilegedFunc) Option { return func(s *Service) { s.privileged = f } }

// MFAPolicy says who must use multi-factor authentication.
type MFAPolicy string

// MFA policies.
const (
	MFAOff        MFAPolicy = "off"
	MFAAll        MFAPolicy = "all"
	MFAPrivileged MFAPolicy = "privileged"
)

const settingMFARequired = "mfa.required"

// ParseMFAPolicy parses a policy name.
func ParseMFAPolicy(s string) (MFAPolicy, bool) {
	p := MFAPolicy(s)
	return p, p == MFAOff || p == MFAAll || p == MFAPrivileged
}

// policyTTL bounds how stale a replica's view of the policy can be.
const policyTTL = 5 * time.Second

type policyCache struct {
	mu  sync.Mutex
	val MFAPolicy
	at  time.Time
}

// MFAPolicy returns the instance's MFA policy (default off).
func (s *Service) MFAPolicy(ctx context.Context) (MFAPolicy, error) {
	s.mfaPolicy.mu.Lock()
	defer s.mfaPolicy.mu.Unlock()
	if s.mfaPolicy.val != "" && time.Since(s.mfaPolicy.at) < policyTTL {
		return s.mfaPolicy.val, nil
	}
	v, err := s.q.GetAuthSetting(ctx, settingMFARequired)
	p := MFAOff
	switch {
	case errors.Is(err, pgx.ErrNoRows):
	case err != nil:
		return "", err
	default:
		if pp, ok := ParseMFAPolicy(v); ok {
			p = pp
		}
	}
	s.mfaPolicy.val, s.mfaPolicy.at = p, time.Now()
	return p, nil
}

// SetMFAPolicy changes the policy. The caller must hold settings.manage
// (checked by the API layer).
func (s *Service) SetMFAPolicy(ctx context.Context, p MFAPolicy) error {
	if _, ok := ParseMFAPolicy(string(p)); !ok {
		return ErrInvalidMFAPolicy
	}
	pr, ok := PrincipalFrom(ctx)
	if !ok {
		return ErrUnauthenticated
	}
	old, err := s.MFAPolicy(ctx)
	if err != nil {
		return err
	}
	err = s.inTx(ctx, func(tx pgx.Tx, q *queries.Queries) error {
		if err := q.SetAuthSetting(ctx, queries.SetAuthSettingParams{Key: settingMFARequired, Value: string(p), UpdatedBy: &pr.User.ID}); err != nil {
			return err
		}
		return s.record(ctx, tx, audit.Event{
			Actor: principalActor(pr), Action: "auth.settings.update", Target: audit.Target{Type: "setting", ID: settingMFARequired},
			Outcome: audit.Success, Details: map[string]any{"setting": settingMFARequired, "from": string(old), "to": string(p)},
		})
	})
	if err != nil {
		return err
	}
	s.mfaPolicy.mu.Lock()
	s.mfaPolicy.val, s.mfaPolicy.at = p, time.Now()
	s.mfaPolicy.mu.Unlock()
	return nil
}

// mfaRequiredFor reports whether the policy obliges u to use MFA.
func (s *Service) mfaRequiredFor(ctx context.Context, u User) (bool, error) {
	if u.Kind != KindUser {
		return false, nil
	}
	p, err := s.MFAPolicy(ctx)
	if err != nil {
		return false, err
	}
	switch p {
	case MFAAll:
		return true, nil
	case MFAPrivileged:
		if s.privileged == nil {
			return false, nil
		}
		return s.privileged(ctx, u.ID)
	}
	return false, nil
}

// PasskeyInfo describes a registered passkey.
type PasskeyInfo struct {
	ID         uuid.UUID
	Name       string
	CreatedAt  time.Time
	LastUsedAt *time.Time
}

// MFAStatus is the current user's second-factor state.
type MFAStatus struct {
	Policy MFAPolicy
	// Required: the policy obliges this user to use MFA.
	Required bool
	// EnrolmentRequired: required, but nothing set up yet or the session
	// predates the second factor.
	EnrolmentRequired      bool
	TOTPEnabled            bool
	TOTPAvailable          bool
	PasskeysAvailable      bool
	Passkeys               []PasskeyInfo
	RecoveryCodesRemaining int
}

func (s *Service) sessionPrincipal(ctx context.Context) (*Principal, error) {
	p, ok := PrincipalFrom(ctx)
	if !ok {
		return nil, ErrUnauthenticated
	}
	if p.SessionID == uuid.Nil {
		return nil, ErrSessionRequired
	}
	return p, nil
}

// MFAStatus returns the second-factor state of the current user.
func (s *Service) MFAStatus(ctx context.Context) (*MFAStatus, error) {
	p, err := s.sessionPrincipal(ctx)
	if err != nil {
		return nil, err
	}
	pol, err := s.MFAPolicy(ctx)
	if err != nil {
		return nil, err
	}
	req, err := s.mfaRequiredFor(ctx, p.User)
	if err != nil {
		return nil, err
	}
	st := &MFAStatus{Policy: pol, Required: req, EnrolmentRequired: p.MFAEnrolmentRequired, TOTPAvailable: s.cipher != nil, PasskeysAvailable: s.wa != nil}
	if t, err := s.q.GetUserTOTP(ctx, p.User.ID); err == nil {
		st.TOTPEnabled = t.ConfirmedAt != nil
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	keys, err := s.q.ListUserPasskeys(ctx, p.User.ID)
	if err != nil {
		return nil, err
	}
	st.Passkeys = make([]PasskeyInfo, len(keys))
	for i, k := range keys {
		st.Passkeys[i] = PasskeyInfo{ID: k.ID, Name: k.Name, CreatedAt: k.CreatedAt, LastUsedAt: k.LastUsedAt}
	}
	if st.RecoveryCodesRemaining, err = s.countRecovery(ctx, s.q, p.User.ID); err != nil {
		return nil, err
	}
	return st, nil
}

func (s *Service) countRecovery(ctx context.Context, q *queries.Queries, userID uuid.UUID) (int, error) {
	n, err := q.CountUnusedRecoveryCodes(ctx, userID)
	return int(n), err
}

func totpAAD(userID uuid.UUID) []byte { return []byte("user_totp:" + userID.String() + ":secret") }

// TOTPEnrolment is returned when enrolment starts. The secret is shown once
// to the user for entry in an authenticator app.
type TOTPEnrolment struct {
	Secret string
	URI    string
}

// StartTOTPEnrolment creates a pending authenticator-app credential. It is
// not active, and a second factor at sign-in, until ConfirmTOTPEnrolment.
// Starting again replaces the pending secret.
func (s *Service) StartTOTPEnrolment(ctx context.Context) (*TOTPEnrolment, error) {
	p, err := s.sessionPrincipal(ctx)
	if err != nil {
		return nil, err
	}
	if s.cipher == nil {
		return nil, ErrMFAUnavailable
	}
	if err := s.requireRecentAuthIfEnrolled(ctx, p); err != nil {
		return nil, err
	}
	secret, err := newTOTPSecret()
	if err != nil {
		return nil, err
	}
	enc, err := s.cipher.Encrypt(ctx, secret, totpAAD(p.User.ID))
	if err != nil {
		return nil, fmt.Errorf("encrypt totp secret: %w", err)
	}
	err = s.inTx(ctx, func(_ pgx.Tx, q *queries.Queries) error {
		if cur, err := q.GetUserTOTPForUpdate(ctx, p.User.ID); err == nil && cur.ConfirmedAt != nil {
			return ErrMFAAlreadyEnrolled
		} else if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		return q.UpsertPendingTOTP(ctx, queries.UpsertPendingTOTPParams{UserID: p.User.ID, Secret: enc})
	})
	if err != nil {
		return nil, err
	}
	return &TOTPEnrolment{Secret: totpSecretText(secret), URI: totpURI(s.cfg.ProductName, p.User.Email, secret)}, nil
}

// ConfirmTOTPEnrolment activates the pending credential if code is valid.
// When the user has no recovery codes yet, it generates them and returns
// them (this is the only time they are shown).
func (s *Service) ConfirmTOTPEnrolment(ctx context.Context, code string) ([]string, error) {
	p, err := s.sessionPrincipal(ctx)
	if err != nil {
		return nil, err
	}
	if s.cipher == nil {
		return nil, ErrMFAUnavailable
	}
	if err := s.requireRecentAuthIfEnrolled(ctx, p); err != nil {
		return nil, err
	}
	if err := s.limitIP(ctx, "mfa"); err != nil {
		return nil, err
	}
	if err := s.limitUser(p.User.ID, "mfa-enrol"); err != nil {
		return nil, err
	}
	var codes []string
	failed := false
	err = s.inTx(ctx, func(tx pgx.Tx, q *queries.Queries) error {
		row, err := q.GetUserTOTPForUpdate(ctx, p.User.ID)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && row.ConfirmedAt != nil) {
			failed = true
			return nil
		}
		if err != nil {
			return err
		}
		secret, err := s.cipher.Decrypt(ctx, row.Secret, totpAAD(p.User.ID))
		if err != nil {
			return fmt.Errorf("decrypt totp secret: %w", err)
		}
		step, ok := verifyTOTP(secret, code, time.Now(), 0)
		if !ok {
			failed = true
			return nil
		}
		if _, err := q.ConfirmTOTP(ctx, queries.ConfirmTOTPParams{UserID: p.User.ID, LastStep: step}); err != nil {
			return err
		}
		if codes, err = s.ensureRecoveryCodes(ctx, q, p.User.ID); err != nil {
			return err
		}
		if err := q.UpgradeSessionToMFA(ctx, p.SessionID); err != nil {
			return err
		}
		return s.record(ctx, tx, audit.Event{
			Actor: principalActor(p), Action: "auth.mfa.enrol", Target: userTarget(p.User.ID), Outcome: audit.Success,
			Details: map[string]any{"method": "totp"},
		})
	})
	if err != nil {
		return nil, err
	}
	if failed {
		_ = s.record(ctx, nil, audit.Event{
			Actor: principalActor(p), Action: "auth.mfa.enrol", Target: userTarget(p.User.ID), Outcome: audit.Failure,
			Details: map[string]any{"method": "totp"},
		})
		return nil, ErrInvalidCode
	}
	return codes, nil
}

// DisableTOTP removes the authenticator app. It needs a recent password
// confirmation. Recovery codes are removed with the last second factor.
func (s *Service) DisableTOTP(ctx context.Context) error {
	p, err := s.sessionPrincipal(ctx)
	if err != nil {
		return err
	}
	if err := s.requireRecentAuth(p); err != nil {
		return err
	}
	return s.inTx(ctx, func(tx pgx.Tx, q *queries.Queries) error {
		n, err := q.DeleteUserTOTP(ctx, p.User.ID)
		if err != nil {
			return err
		}
		if n == 0 {
			return ErrNotFound
		}
		if err := s.dropRecoveryIfNoFactor(ctx, q, p.User.ID); err != nil {
			return err
		}
		return s.record(ctx, tx, audit.Event{
			Actor: principalActor(p), Action: "auth.mfa.remove", Target: userTarget(p.User.ID), Outcome: audit.Success,
			Details: map[string]any{"method": "totp"},
		})
	})
}

func (s *Service) dropRecoveryIfNoFactor(ctx context.Context, q *queries.Queries, userID uuid.UUID) error {
	c, err := q.CountUserMFAMethods(ctx, userID)
	if err != nil {
		return err
	}
	if c.Totp+c.Passkeys == 0 {
		_, err = q.DeleteUserRecoveryCodes(ctx, userID)
	}
	return err
}

// ensureRecoveryCodes generates codes if the user has never had any.
func (s *Service) ensureRecoveryCodes(ctx context.Context, q *queries.Queries, userID uuid.UUID) ([]string, error) {
	has, err := q.HasAnyRecoveryCode(ctx, userID)
	if err != nil || has {
		return nil, err
	}
	return s.replaceRecoveryCodes(ctx, q, userID)
}

func (s *Service) replaceRecoveryCodes(ctx context.Context, q *queries.Queries, userID uuid.UUID) ([]string, error) {
	if _, err := q.DeleteUserRecoveryCodes(ctx, userID); err != nil {
		return nil, err
	}
	codes := make([]string, recoveryCodeCount)
	for i := range codes {
		c, err := newRecoveryCode()
		if err != nil {
			return nil, err
		}
		codes[i] = c
		if err := q.CreateRecoveryCode(ctx, queries.CreateRecoveryCodeParams{ID: uuid.Must(uuid.NewV7()), UserID: userID, CodeHash: recoveryHash(c)}); err != nil {
			return nil, err
		}
	}
	return codes, nil
}

// RegenerateRecoveryCodes replaces the user's recovery codes with ten new
// ones (shown once). It needs a recent password confirmation and an
// existing second factor.
func (s *Service) RegenerateRecoveryCodes(ctx context.Context) ([]string, error) {
	p, err := s.sessionPrincipal(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.requireRecentAuth(p); err != nil {
		return nil, err
	}
	var codes []string
	err = s.inTx(ctx, func(tx pgx.Tx, q *queries.Queries) error {
		c, err := q.CountUserMFAMethods(ctx, p.User.ID)
		if err != nil {
			return err
		}
		if c.Totp+c.Passkeys == 0 {
			return ErrMFANotEnrolled
		}
		if codes, err = s.replaceRecoveryCodes(ctx, q, p.User.ID); err != nil {
			return err
		}
		return s.record(ctx, tx, audit.Event{
			Actor: principalActor(p), Action: "auth.mfa.recovery_regenerate", Target: userTarget(p.User.ID), Outcome: audit.Success,
		})
	})
	return codes, err
}

// requireRecentAuthIfEnrolled demands recent authentication when the user
// already has a second factor, so a hijacked idle session cannot add a
// factor of its own. A user's first factor can be enrolled without it:
// that is what a session restricted to enrolment is for. Sessions that
// cannot confirm a password (single sign-on only) satisfy it by their own
// sign-in time, which is when the identity provider last vouched for them.
func (s *Service) requireRecentAuthIfEnrolled(ctx context.Context, p *Principal) error {
	if has, err := s.mfaEnabledFor(ctx, p.User.ID); err != nil {
		return err
	} else if !has {
		return nil
	}
	return s.requireRecentAuth(p)
}

func (s *Service) requireRecentAuth(p *Principal) error {
	if p.SessionID == uuid.Nil {
		return ErrSessionRequired
	}
	if time.Since(p.AuthenticatedAt) > s.cfg.ReauthWindow {
		return ErrReauthRequired
	}
	return nil
}

// Reauthenticate confirms the current user's password, so that sensitive
// operations (removing a second factor, new recovery codes) are allowed for
// ReauthWindow. Wrong passwords count towards the account lockout like
// failed sign-ins.
func (s *Service) Reauthenticate(ctx context.Context, password string) (time.Time, error) {
	p, err := s.sessionPrincipal(ctx)
	if err != nil {
		return time.Time{}, err
	}
	if err := s.limitIP(ctx, "reauth"); err != nil {
		return time.Time{}, err
	}
	row, err := s.q.GetUserByID(ctx, p.User.ID)
	if err != nil {
		return time.Time{}, err
	}
	if row.PasswordHash == nil {
		return time.Time{}, ErrWrongPassword
	}
	locked := row.LockedUntil != nil && row.LockedUntil.After(time.Now())
	_, verr := s.hasher.Verify(ctx, *row.PasswordHash, password)
	if verr != nil && !errors.Is(verr, passwords.ErrMismatch) {
		return time.Time{}, verr
	}
	if verr != nil || locked {
		if !locked {
			if _, err := s.q.RecordLoginFailure(ctx, s.failureParams(row.ID)); err != nil {
				return time.Time{}, err
			}
		}
		_ = s.record(ctx, nil, audit.Event{Actor: principalActor(p), Action: "auth.reauth", Target: userTarget(p.User.ID), Outcome: audit.Failure})
		return time.Time{}, ErrWrongPassword
	}
	now := time.Now()
	if err := s.q.TouchSessionAuthenticated(ctx, p.SessionID); err != nil {
		return time.Time{}, err
	}
	if err := s.record(ctx, nil, audit.Event{Actor: principalActor(p), Action: "auth.reauth", Target: userTarget(p.User.ID), Outcome: audit.Success}); err != nil {
		return time.Time{}, err
	}
	return now, nil
}

func (s *Service) failureParams(id uuid.UUID) queries.RecordLoginFailureParams {
	return queries.RecordLoginFailureParams{
		ID:              id,
		Threshold:       int32(s.cfg.LockoutThreshold), //nolint:gosec // validated config, 3..100
		BaseLockSeconds: s.cfg.LockoutBase.Seconds(),
		MaxLockSeconds:  s.cfg.LockoutMax.Seconds(),
	}
}

// ResetMFA removes every second factor of a user (lost device) and ends
// their sessions. The caller must hold users.manage (checked by the API
// layer). Administrators cannot reset their own factors this way.
func (s *Service) ResetMFA(ctx context.Context, userID uuid.UUID) error {
	p, ok := PrincipalFrom(ctx)
	if !ok {
		return ErrUnauthenticated
	}
	if p.User.ID == userID {
		return ErrSelf
	}
	return s.inTx(ctx, func(tx pgx.Tx, q *queries.Queries) error {
		if _, err := q.GetUserByID(ctx, userID); errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		} else if err != nil {
			return err
		}
		t, err := q.DeleteUserTOTP(ctx, userID)
		if err != nil {
			return err
		}
		k, err := q.DeleteUserPasskeys(ctx, userID)
		if err != nil {
			return err
		}
		if _, err := q.DeleteUserRecoveryCodes(ctx, userID); err != nil {
			return err
		}
		if err := q.DeleteUserChallenges(ctx, &userID); err != nil {
			return err
		}
		n, err := q.DeleteUserSessions(ctx, userID)
		if err != nil {
			return err
		}
		return s.record(ctx, tx, audit.Event{
			Actor: principalActor(p), Action: "auth.mfa.reset", Target: userTarget(userID), Outcome: audit.Success,
			Details: map[string]any{"totp_removed": t > 0, "passkeys_removed": k, "sessions_ended": n},
		})
	})
}

// ErrNotPerson means the account is a service account, which has no second factors.
var ErrNotPerson = errors.New("auth: the account is a service account")

// OperatorResetMFA removes every second factor of the person with the given
// email address and ends their sessions. It is the recovery path for an
// administrator who is locked out (`kpivia users reset-mfa`) and is audited
// as the system. Whoever runs it holds the database credentials already, so
// no principal is needed. Unknown addresses are ErrNotFound and service
// accounts ErrNotPerson.
func (s *Service) OperatorResetMFA(ctx context.Context, email string) (uuid.UUID, error) {
	email, err := NormaliseEmail(email)
	if err != nil {
		return uuid.Nil, err
	}
	var id uuid.UUID
	err = s.inTx(ctx, func(tx pgx.Tx, q *queries.Queries) error {
		row, err := q.GetUserByEmail(ctx, email)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		} else if err != nil {
			return err
		}
		if row.Kind != string(KindUser) {
			return ErrNotPerson
		}
		id = row.ID
		t, err := q.DeleteUserTOTP(ctx, id)
		if err != nil {
			return err
		}
		k, err := q.DeleteUserPasskeys(ctx, id)
		if err != nil {
			return err
		}
		if _, err := q.DeleteUserRecoveryCodes(ctx, id); err != nil {
			return err
		}
		if err := q.DeleteUserChallenges(ctx, &id); err != nil {
			return err
		}
		n, err := q.DeleteUserSessions(ctx, id)
		if err != nil {
			return err
		}
		return s.record(ctx, tx, audit.Event{
			Actor: audit.Actor{Type: audit.ActorSystem}, Action: "auth.mfa.reset", Target: userTarget(id), Outcome: audit.Success,
			Details: map[string]any{"totp_removed": t > 0, "passkeys_removed": k, "sessions_ended": n, "via": "cli"},
		})
	})
	return id, err
}

// limitUser rate-limits an operation per user.
func (s *Service) limitUser(id uuid.UUID, op string) error {
	ok, wait := s.userLimit.allow(op + "|" + id.String())
	if !ok {
		return &RateLimitError{RetryAfter: wait}
	}
	return nil
}

// MFAChallenge is the pending state after a correct password for a user
// with a second factor.
type MFAChallenge struct {
	Token     string
	Methods   []string
	ExpiresAt time.Time
}

// LoginResult is the outcome of a correct email and password: either a
// session, or a challenge to complete with CompleteMFA.
type LoginResult struct {
	Session *NewSession
	MFA     *MFAChallenge
}

// Second-factor method names.
const (
	FactorTOTP     = "totp"
	FactorRecovery = "recovery"
	FactorPasskey  = "passkey"
)

// mfaMethods lists the factors u can use now.
func (s *Service) mfaMethods(ctx context.Context, q *queries.Queries, userID uuid.UUID) ([]string, error) {
	c, err := q.CountUserMFAMethods(ctx, userID)
	if err != nil {
		return nil, err
	}
	var m []string
	if c.Totp > 0 && s.cipher != nil {
		m = append(m, FactorTOTP)
	}
	if c.Passkeys > 0 && s.wa != nil {
		m = append(m, FactorPasskey)
	}
	if len(m) == 0 {
		return nil, nil
	}
	if n, err := s.countRecovery(ctx, q, userID); err != nil {
		return nil, err
	} else if n > 0 {
		m = append(m, FactorRecovery)
	}
	return m, nil
}

func (s *Service) createChallenge(ctx context.Context, q *queries.Queries, kind string, userID *uuid.UUID, data []byte) (string, time.Time, error) {
	token, hash := newToken()
	exp := time.Now().Add(s.cfg.MFAChallengeTTL)
	err := q.CreateChallenge(ctx, queries.CreateChallengeParams{
		ID: uuid.Must(uuid.NewV7()), TokenHash: hash, Kind: kind, UserID: userID, SessionData: data, ExpiresAt: exp,
	})
	return token, exp, err
}

// MFAAttempt is the second step of a sign-in.
type MFAAttempt struct {
	// Method is FactorTOTP, FactorRecovery or FactorPasskey.
	Method string
	// Code is the TOTP or recovery code.
	Code string
	// Assertion is the JSON of the browser's PublicKeyCredential for FactorPasskey.
	Assertion []byte
}

// maxChallengeAttempts failures delete a pending sign-in.
const maxChallengeAttempts = 5

// CompleteMFA verifies the second factor of a pending sign-in and creates
// the session. Every failure returns ErrInvalidMFA and counts towards the
// account lockout like a wrong password.
func (s *Service) CompleteMFA(ctx context.Context, token string, a MFAAttempt) (*NewSession, error) {
	if err := s.limitIP(ctx, "mfa"); err != nil {
		return nil, err
	}
	if token == "" || len(token) > 128 {
		return nil, s.mfaFailed(ctx, nil, a.Method, "invalid_challenge")
	}
	var (
		sess    *NewSession
		failure string
		actor   *User
	)
	err := s.inTx(ctx, func(tx pgx.Tx, q *queries.Queries) error {
		ch, err := q.GetChallengeForUpdate(ctx, queries.GetChallengeForUpdateParams{TokenHash: hashToken(token), Kind: "mfa"})
		if errors.Is(err, pgx.ErrNoRows) {
			failure = "invalid_challenge"
			return nil
		}
		if err != nil {
			return err
		}
		row, err := q.GetUserByID(ctx, *ch.UserID)
		if err != nil {
			return err
		}
		u := toUser(row)
		actor = &u
		locked := row.LockedUntil != nil && row.LockedUntil.After(time.Now())
		// Lock and status are checked before the factor is checked, because a
		// correct TOTP step or recovery code is consumed by checking it.
		switch {
		case locked:
			failure = "locked"
		case u.Status != StatusActive || u.Kind != KindUser:
			failure = "status_" + string(u.Status)
		default:
			failure, err = s.checkFactor(ctx, q, row, ch, a)
			if err != nil {
				return err
			}
		}
		if failure != "" {
			if !locked {
				if _, err := q.RecordLoginFailure(ctx, s.failureParams(u.ID)); err != nil {
					return err
				}
			}
			n, err := q.BumpChallengeAttempts(ctx, ch.ID)
			if err != nil {
				return err
			}
			if int(n) >= maxChallengeAttempts {
				return q.DeleteChallenge(ctx, ch.ID)
			}
			return nil
		}
		if err := q.DeleteChallenge(ctx, ch.ID); err != nil {
			return err
		}
		if err := q.RecordLoginSuccess(ctx, u.ID); err != nil {
			return err
		}
		method := MethodMFA
		var cd challengeData
		if len(ch.SessionData) > 0 {
			_ = json.Unmarshal(ch.SessionData, &cd)
		}
		switch Method(cd.Via) {
		case MethodOIDC, MethodSAML:
			method = Method(cd.Via)
		}
		if sess, err = s.createSessionMFA(ctx, q, u, method, true); err != nil {
			return err
		}
		if err := s.record(ctx, tx, audit.Event{
			Actor: actorOf(u), Action: "auth.mfa.verify", Target: userTarget(u.ID), Outcome: audit.Success,
			Details: map[string]any{"method": a.Method},
		}); err != nil {
			return err
		}
		if a.Method == FactorRecovery {
			left, err := s.countRecovery(ctx, q, u.ID)
			if err != nil {
				return err
			}
			if err := s.record(ctx, tx, audit.Event{
				Actor: actorOf(u), Action: "auth.mfa.recovery_used", Target: userTarget(u.ID), Outcome: audit.Success,
				Details: map[string]any{"remaining": left},
			}); err != nil {
				return err
			}
		}
		return s.record(ctx, tx, audit.Event{
			Actor: actorOf(u), Action: "auth.login", Target: userTarget(u.ID), Outcome: audit.Success,
			Details: map[string]any{"method": string(method), "factor": a.Method},
		})
	})
	if err != nil {
		return nil, err
	}
	if failure != "" {
		return nil, s.mfaFailed(ctx, actor, a.Method, failure)
	}
	return sess, nil
}

func (s *Service) mfaFailed(ctx context.Context, u *User, method, reason string) error {
	if !slices.Contains([]string{FactorTOTP, FactorRecovery, FactorPasskey}, method) {
		method = "unknown"
	}
	e := audit.Event{
		Actor: audit.Actor{Type: audit.ActorAnonymous}, Action: "auth.mfa.verify", Outcome: audit.Failure,
		Details: map[string]any{"method": method, "reason": reason},
	}
	if u != nil {
		e.Actor, e.Target = actorOf(*u), userTarget(u.ID)
	}
	if err := s.record(ctx, nil, e); err != nil {
		return err
	}
	return ErrInvalidMFA
}

// checkFactor verifies the attempt and returns a failure reason ("" if the
// factor is valid). TOTP and recovery codes are consumed here.
func (s *Service) checkFactor(ctx context.Context, q *queries.Queries, row queries.User, ch queries.AuthChallenge, a MFAAttempt) (string, error) {
	switch a.Method {
	case FactorTOTP:
		if s.cipher == nil {
			return "unavailable", nil
		}
		t, err := q.GetUserTOTPForUpdate(ctx, row.ID)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && t.ConfirmedAt == nil) {
			return "no_factor", nil
		}
		if err != nil {
			return "", err
		}
		secret, err := s.cipher.Decrypt(ctx, t.Secret, totpAAD(row.ID))
		if err != nil {
			return "", fmt.Errorf("decrypt totp secret: %w", err)
		}
		step, ok := verifyTOTP(secret, a.Code, time.Now(), t.LastStep)
		if !ok {
			return "wrong_code", nil
		}
		// The row is locked, so a concurrent use of the same code fails here.
		if n, err := q.AdvanceTOTPStep(ctx, queries.AdvanceTOTPStepParams{UserID: row.ID, LastStep: step}); err != nil {
			return "", err
		} else if n != 1 {
			return "replayed", nil
		}
		return "", nil
	case FactorRecovery:
		if !looksLikeRecoveryCode(a.Code) {
			return "wrong_code", nil
		}
		n, err := q.UseRecoveryCode(ctx, queries.UseRecoveryCodeParams{UserID: row.ID, CodeHash: recoveryHash(a.Code)})
		if err != nil {
			return "", err
		}
		if n != 1 {
			return "wrong_code", nil
		}
		return "", nil
	case FactorPasskey:
		return s.checkPasskeyFactor(ctx, q, row, ch, a.Assertion)
	}
	return "unknown_method", nil
}

// RequireRecentAuth refuses with ErrReauthRequired when the caller has an
// authenticator app or passkey but has not confirmed their password
// recently. Callers without a second factor pass, as for the other sensitive
// operations. Use it before irreversible administrative actions.
func (s *Service) RequireRecentAuth(ctx context.Context) error {
	p, ok := PrincipalFrom(ctx)
	if !ok {
		return ErrUnauthenticated
	}
	return s.requireRecentAuthIfEnrolled(ctx, p)
}
