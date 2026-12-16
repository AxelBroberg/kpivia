// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package auth

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/AxelBroberg/kpivia/internal/audit"
	"github.com/AxelBroberg/kpivia/internal/auth/queries"
)

// newWebAuthn configures the relying party from the public URL. WebAuthn
// needs a stable origin, so without KPIVIA_PUBLIC_URL passkeys are off.
func newWebAuthn(cfg Config) *webauthn.WebAuthn {
	u, err := url.Parse(cfg.PublicURL)
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return nil
	}
	wa, err := webauthn.New(&webauthn.Config{
		RPID:          u.Hostname(),
		RPDisplayName: cfg.ProductName,
		RPOrigins:     []string{u.Scheme + "://" + u.Host},
		Timeouts: webauthn.TimeoutsConfig{
			Login:        webauthn.TimeoutConfig{Enforce: true, Timeout: cfg.MFAChallengeTTL},
			Registration: webauthn.TimeoutConfig{Enforce: true, Timeout: cfg.MFAChallengeTTL},
		},
	})
	if err != nil {
		return nil
	}
	return wa
}

// PasskeysAvailable reports whether WebAuthn is configured (the public URL is set).
func (s *Service) PasskeysAvailable() bool { return s.wa != nil }

// waUser adapts a user and their credentials to webauthn.User. The user
// handle is the user's UUID, which carries no personal data.
type waUser struct {
	u     User
	creds []webauthn.Credential
}

func (w waUser) WebAuthnID() []byte                         { return w.u.ID[:] }
func (w waUser) WebAuthnName() string                       { return w.u.Email }
func (w waUser) WebAuthnDisplayName() string                { return w.u.DisplayName }
func (w waUser) WebAuthnCredentials() []webauthn.Credential { return w.creds }

func (s *Service) loadWebAuthnUser(ctx context.Context, q *queries.Queries, u User) (waUser, []queries.UserPasskey, error) {
	rows, err := q.ListUserPasskeys(ctx, u.ID)
	if err != nil {
		return waUser{}, nil, err
	}
	w := waUser{u: u}
	for _, r := range rows {
		var c webauthn.Credential
		if err := json.Unmarshal(r.Credential, &c); err != nil {
			return waUser{}, nil, err
		}
		w.creds = append(w.creds, c)
	}
	return w, rows, nil
}

// BeginPasskeyRegistration starts registering a passkey for the current
// user. It returns the JSON for navigator.credentials.create() and the token
// that identifies the ceremony in FinishPasskeyRegistration.
func (s *Service) BeginPasskeyRegistration(ctx context.Context) (options json.RawMessage, token string, err error) {
	p, err := s.sessionPrincipal(ctx)
	if err != nil {
		return nil, "", err
	}
	if s.wa == nil {
		return nil, "", ErrMFAUnavailable
	}
	if err := s.requireRecentAuthIfEnrolled(ctx, p); err != nil {
		return nil, "", err
	}
	if err := s.limitUser(p.User.ID, "passkey-register"); err != nil {
		return nil, "", err
	}
	err = s.inTx(ctx, func(_ pgx.Tx, q *queries.Queries) error {
		wu, _, err := s.loadWebAuthnUser(ctx, q, p.User)
		if err != nil {
			return err
		}
		exclude := make([]protocol.CredentialDescriptor, len(wu.creds))
		for i := range wu.creds {
			exclude[i] = wu.creds[i].Descriptor()
		}
		creation, sd, err := s.wa.BeginRegistration(wu,
			webauthn.WithResidentKeyRequirement(protocol.ResidentKeyRequirementRequired),
			webauthn.WithExclusions(exclude),
		)
		if err != nil {
			return err
		}
		if options, err = json.Marshal(creation); err != nil {
			return err
		}
		data, err := json.Marshal(sd)
		if err != nil {
			return err
		}
		token, _, err = s.createChallenge(ctx, q, "passkey_register", &p.User.ID, data)
		return err
	})
	return options, token, err
}

// FinishPasskeyRegistration verifies the browser's response and stores the
// passkey. When the user has no recovery codes yet it returns new ones.
func (s *Service) FinishPasskeyRegistration(ctx context.Context, token, name string, response []byte) (*PasskeyInfo, []string, error) {
	p, err := s.sessionPrincipal(ctx)
	if err != nil {
		return nil, nil, err
	}
	if s.wa == nil {
		return nil, nil, ErrMFAUnavailable
	}
	if err := s.requireRecentAuthIfEnrolled(ctx, p); err != nil {
		return nil, nil, err
	}
	name, err = normalisePasskeyName(name)
	if err != nil {
		return nil, nil, err
	}
	var (
		info   PasskeyInfo
		codes  []string
		failed bool
	)
	err = s.inTx(ctx, func(tx pgx.Tx, q *queries.Queries) error {
		ch, err := q.GetChallengeForUpdate(ctx, queries.GetChallengeForUpdateParams{TokenHash: hashToken(token), Kind: "passkey_register"})
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && (ch.UserID == nil || *ch.UserID != p.User.ID)) {
			failed = true
			return nil
		}
		if err != nil {
			return err
		}
		// A ceremony is single use, whatever its outcome.
		if err := q.DeleteChallenge(ctx, ch.ID); err != nil {
			return err
		}
		var sd webauthn.SessionData
		if err := json.Unmarshal(ch.SessionData, &sd); err != nil {
			return err
		}
		parsed, err := protocol.ParseCredentialCreationResponseBytes(response)
		if err != nil {
			failed = true
			return nil
		}
		wu, _, err := s.loadWebAuthnUser(ctx, q, p.User)
		if err != nil {
			return err
		}
		cred, err := s.wa.CreateCredential(wu, sd, parsed)
		if err != nil {
			failed = true
			return nil
		}
		raw, err := json.Marshal(cred)
		if err != nil {
			return err
		}
		id := uuid.Must(uuid.NewV7())
		if err := q.CreatePasskey(ctx, queries.CreatePasskeyParams{ID: id, UserID: p.User.ID, CredentialID: cred.ID, Name: name, Credential: raw}); err != nil {
			if isUniqueViolation(err) {
				failed = true
				return nil
			}
			return err
		}
		info = PasskeyInfo{ID: id, Name: name, CreatedAt: time.Now()}
		if codes, err = s.ensureRecoveryCodes(ctx, q, p.User.ID); err != nil {
			return err
		}
		if err := q.UpgradeSessionToMFA(ctx, p.SessionID); err != nil {
			return err
		}
		return s.record(ctx, tx, audit.Event{
			Actor: principalActor(p), Action: "auth.passkey.add", Target: audit.Target{Type: "passkey", ID: id.String()}, Outcome: audit.Success,
			Details: map[string]any{"user_id": p.User.ID.String()},
		})
	})
	if err != nil {
		return nil, nil, err
	}
	if failed {
		_ = s.record(ctx, nil, audit.Event{Actor: principalActor(p), Action: "auth.passkey.add", Target: userTarget(p.User.ID), Outcome: audit.Failure})
		return nil, nil, ErrInvalidCode
	}
	return &info, codes, nil
}

func normalisePasskeyName(name string) (string, error) {
	n := strings.Join(strings.Fields(name), " ")
	if n == "" || utf8.RuneCountInString(n) > 100 {
		return "", ErrInvalidName
	}
	for _, r := range n {
		if r < 0x20 || r == 0x7f {
			return "", ErrInvalidName
		}
	}
	return n, nil
}

// RenamePasskey renames one of the current user's passkeys.
func (s *Service) RenamePasskey(ctx context.Context, id uuid.UUID, name string) error {
	p, err := s.sessionPrincipal(ctx)
	if err != nil {
		return err
	}
	if name, err = normalisePasskeyName(name); err != nil {
		return err
	}
	n, err := s.q.RenamePasskey(ctx, queries.RenamePasskeyParams{ID: id, UserID: p.User.ID, Name: name})
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// DeletePasskey removes one of the current user's passkeys. It needs a
// recent password confirmation.
func (s *Service) DeletePasskey(ctx context.Context, id uuid.UUID) error {
	p, err := s.sessionPrincipal(ctx)
	if err != nil {
		return err
	}
	if err := s.requireRecentAuth(p); err != nil {
		return err
	}
	return s.inTx(ctx, func(tx pgx.Tx, q *queries.Queries) error {
		n, err := q.DeletePasskey(ctx, queries.DeletePasskeyParams{ID: id, UserID: p.User.ID})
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
			Actor: principalActor(p), Action: "auth.passkey.remove", Target: audit.Target{Type: "passkey", ID: id.String()}, Outcome: audit.Success,
			Details: map[string]any{"user_id": p.User.ID.String()},
		})
	})
}

// MFAPasskeyOptions returns the WebAuthn request options for using a passkey
// as the second factor of a pending sign-in (JSON for
// navigator.credentials.get()).
func (s *Service) MFAPasskeyOptions(ctx context.Context, token string) (json.RawMessage, error) {
	if s.wa == nil {
		return nil, ErrMFAUnavailable
	}
	if err := s.limitIP(ctx, "mfa"); err != nil {
		return nil, err
	}
	var out json.RawMessage
	failed := false
	err := s.inTx(ctx, func(_ pgx.Tx, q *queries.Queries) error {
		ch, err := q.GetChallengeForUpdate(ctx, queries.GetChallengeForUpdateParams{TokenHash: hashToken(token), Kind: "mfa"})
		if errors.Is(err, pgx.ErrNoRows) {
			failed = true
			return nil
		}
		if err != nil {
			return err
		}
		row, err := q.GetUserByID(ctx, *ch.UserID)
		if err != nil {
			return err
		}
		wu, _, err := s.loadWebAuthnUser(ctx, q, toUser(row))
		if err != nil {
			return err
		}
		if len(wu.creds) == 0 {
			failed = true
			return nil
		}
		assertion, sd, err := s.wa.BeginLogin(wu, webauthn.WithUserVerification(protocol.VerificationPreferred))
		if err != nil {
			return err
		}
		if out, err = json.Marshal(assertion); err != nil {
			return err
		}
		data, err := json.Marshal(sd)
		if err != nil {
			return err
		}
		return q.SetChallengeSessionData(ctx, queries.SetChallengeSessionDataParams{ID: ch.ID, SessionData: data})
	})
	if err != nil {
		return nil, err
	}
	if failed {
		return nil, ErrInvalidMFA
	}
	return out, nil
}

// checkPasskeyFactor verifies a passkey assertion for a pending sign-in.
func (s *Service) checkPasskeyFactor(ctx context.Context, q *queries.Queries, row queries.User, ch queries.AuthChallenge, assertion []byte) (string, error) {
	if s.wa == nil {
		return "unavailable", nil
	}
	if ch.SessionData == nil {
		return "no_ceremony", nil
	}
	// The ceremony is single use, whatever its outcome.
	if err := q.SetChallengeSessionData(ctx, queries.SetChallengeSessionDataParams{ID: ch.ID, SessionData: nil}); err != nil {
		return "", err
	}
	var sd webauthn.SessionData
	if err := json.Unmarshal(ch.SessionData, &sd); err != nil {
		return "", err
	}
	parsed, err := protocol.ParseCredentialRequestResponseBytes(assertion)
	if err != nil {
		return "malformed", nil
	}
	wu, rows, err := s.loadWebAuthnUser(ctx, q, toUser(row))
	if err != nil {
		return "", err
	}
	cred, err := s.wa.ValidateLogin(wu, sd, parsed)
	if err != nil {
		return "wrong_assertion", nil
	}
	return "", s.saveCredential(ctx, q, rows, cred)
}

// saveCredential stores the updated sign counter of a used credential.
func (s *Service) saveCredential(ctx context.Context, q *queries.Queries, rows []queries.UserPasskey, cred *webauthn.Credential) error {
	for _, r := range rows {
		if bytes.Equal(r.CredentialID, cred.ID) {
			raw, err := json.Marshal(cred)
			if err != nil {
				return err
			}
			return q.UpdatePasskeyCredential(ctx, queries.UpdatePasskeyCredentialParams{ID: r.ID, Credential: raw})
		}
	}
	return nil
}

// PasskeyLoginOptions starts a passwordless sign-in with a discoverable
// passkey. It returns the JSON for navigator.credentials.get() and the
// token to pass to PasskeyLogin.
func (s *Service) PasskeyLoginOptions(ctx context.Context) (json.RawMessage, string, error) {
	if s.wa == nil {
		return nil, "", ErrMFAUnavailable
	}
	if err := s.limitIP(ctx, "passkey-login"); err != nil {
		return nil, "", err
	}
	assertion, sd, err := s.wa.BeginDiscoverableLogin(webauthn.WithUserVerification(protocol.VerificationRequired))
	if err != nil {
		return nil, "", err
	}
	opts, err := json.Marshal(assertion)
	if err != nil {
		return nil, "", err
	}
	data, err := json.Marshal(sd)
	if err != nil {
		return nil, "", err
	}
	token, _, err := s.createChallenge(ctx, s.q, "passkey_login", nil, data)
	return opts, token, err
}

// PasskeyLogin completes a passwordless sign-in. User verification
// (PIN or biometrics) is required, so a passkey is both factors at once and
// the session is exempt from the MFA policy. Failures return
// ErrInvalidCredentials.
func (s *Service) PasskeyLogin(ctx context.Context, token string, response []byte) (*NewSession, error) {
	if s.wa == nil {
		return nil, ErrMFAUnavailable
	}
	if err := s.limitIP(ctx, "passkey-login"); err != nil {
		return nil, err
	}
	set, err := s.SSOSettings(ctx)
	if err != nil {
		return nil, err
	}
	var (
		sess    *NewSession
		failure string
		actor   *User
	)
	err = s.inTx(ctx, func(tx pgx.Tx, q *queries.Queries) error {
		ch, err := q.GetChallengeForUpdate(ctx, queries.GetChallengeForUpdateParams{TokenHash: hashToken(token), Kind: "passkey_login"})
		if errors.Is(err, pgx.ErrNoRows) {
			failure = "invalid_challenge"
			return nil
		}
		if err != nil {
			return err
		}
		if err := q.DeleteChallenge(ctx, ch.ID); err != nil { // single use
			return err
		}
		var sd webauthn.SessionData
		if err := json.Unmarshal(ch.SessionData, &sd); err != nil {
			return err
		}
		parsed, err := protocol.ParseCredentialRequestResponseBytes(response)
		if err != nil {
			failure = "malformed"
			return nil
		}
		var (
			found queries.UserPasskey
			wu    waUser
			u     User
		)
		handler := func(rawID, userHandle []byte) (webauthn.User, error) {
			k, err := q.GetPasskeyByCredentialID(ctx, rawID)
			if err != nil {
				return nil, err
			}
			uid, err := uuid.FromBytes(userHandle)
			if err != nil || uid != k.UserID {
				return nil, errors.New("user handle mismatch")
			}
			row, err := q.GetUserByID(ctx, k.UserID)
			if err != nil {
				return nil, err
			}
			found, u = k, toUser(row)
			if row.LockedUntil != nil && row.LockedUntil.After(time.Now()) {
				return nil, errors.New("locked")
			}
			if u.Status != StatusActive || u.Kind != KindUser {
				return nil, errors.New("not active")
			}
			if wu, _, err = s.loadWebAuthnUser(ctx, q, u); err != nil {
				return nil, err
			}
			return wu, nil
		}
		_, cred, err := s.wa.ValidatePasskeyLogin(handler, sd, parsed)
		if err != nil {
			failure = "wrong_assertion"
			if u.ID != uuid.Nil {
				actor = &u
			}
			return nil
		}
		actor = &u
		if blocked, _ := passwordBlocked(set, u.Email); blocked {
			failure = "sso_enforced"
			return nil
		}
		if err := s.saveCredential(ctx, q, []queries.UserPasskey{found}, cred); err != nil {
			return err
		}
		if err := q.RecordLoginSuccess(ctx, u.ID); err != nil {
			return err
		}
		if sess, err = s.createSession(ctx, q, u, MethodPasskey); err != nil {
			return err
		}
		return s.record(ctx, tx, audit.Event{
			Actor: actorOf(u), Action: "auth.login", Target: userTarget(u.ID), Outcome: audit.Success,
			Details: map[string]any{"method": string(MethodPasskey)},
		})
	})
	if err != nil {
		return nil, err
	}
	if failure != "" {
		e := audit.Event{
			Actor: audit.Actor{Type: audit.ActorAnonymous}, Action: "auth.login", Outcome: audit.Failure,
			Details: map[string]any{"method": string(MethodPasskey), "reason": failure},
		}
		if actor != nil {
			e.Actor, e.Target = actorOf(*actor), userTarget(actor.ID)
		}
		if err := s.record(ctx, nil, e); err != nil {
			return nil, err
		}
		return nil, ErrInvalidCredentials
	}
	return sess, nil
}
