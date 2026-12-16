// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package auth_test

import (
	"context"
	"crypto/hmac"
	"crypto/sha1" //nolint:gosec // RFC 6238 test helper
	"encoding/base32"
	"encoding/binary"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/AxelBroberg/kpivia/internal/audit"
	"github.com/AxelBroberg/kpivia/internal/auth"
	"github.com/AxelBroberg/kpivia/internal/auth/passwords"
	"github.com/AxelBroberg/kpivia/internal/crypto"
	"github.com/AxelBroberg/kpivia/internal/testutil/pgtest"
)

// auditLog captures audit events.
type auditLog struct {
	mu     sync.Mutex
	events []audit.Event
}

func (a *auditLog) Record(_ context.Context, e audit.Event) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.events = append(a.events, e)
	return e.Validate()
}

func (a *auditLog) count(action string, outcome audit.Outcome) int {
	a.mu.Lock()
	defer a.mu.Unlock()
	n := 0
	for _, e := range a.events {
		if e.Action == action && e.Outcome == outcome {
			n++
		}
	}
	return n
}

type mfaEnv struct {
	svc   *auth.Service
	log   *auditLog
	db    *pgtest.DB
	admin func(uuid.UUID) bool
	cfg   auth.Config
	base  []auth.Option
}

// opts returns the base options plus extra, for building another Service.
func (e *mfaEnv) opts(extra ...auth.Option) []auth.Option {
	return append(append([]auth.Option{}, e.base...), extra...)
}

const pw = "glacier-trumpet-velvet"

func newMFAEnv(t *testing.T) *mfaEnv {
	t.Helper()
	db := pgtest.New(t)
	entry, err := crypto.GenerateKeyEntry("k1")
	if err != nil {
		t.Fatal(err)
	}
	ring, err := crypto.ParseKeyring(entry)
	if err != nil {
		t.Fatal(err)
	}
	env := &mfaEnv{log: &auditLog{}, db: db}
	cfg := auth.DefaultConfig()
	cfg.PublicURL = "https://bi.example.com"
	env.cfg = cfg
	env.base = []auth.Option{
		auth.WithHasher(passwords.NewHasher(passwords.Params{Memory: 64, Time: 1, Threads: 1, KeyLen: 32, SaltLen: 16}, 2)),
		auth.WithCipher(crypto.NewService(ring)),
		auth.WithAudit(env.log),
		auth.WithPrivilegedCheck(func(_ context.Context, id uuid.UUID) (bool, error) { return env.admin != nil && env.admin(id), nil }),
	}
	env.svc = auth.NewService(db.Pool, cfg, env.base...)
	return env
}

// totpCode computes the RFC 6238 code (SHA-1, 6 digits, 30 s) for the step
// offset from now.
func totpCode(t *testing.T, secretB32 string, offset int64) string {
	t.Helper()
	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(secretB32)
	if err != nil {
		t.Fatal(err)
	}
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], uint64(time.Now().Unix()/30+offset)) //nolint:gosec // positive
	m := hmac.New(sha1.New, key)
	m.Write(msg[:])
	sum := m.Sum(nil)
	o := sum[len(sum)-1] & 0xf
	n := binary.BigEndian.Uint32(sum[o:o+4]) & 0x7fffffff
	return fmt.Sprintf("%06d", n%1000000)
}

// enrolled returns a context signed in as a new user with an active
// authenticator app, plus the secret and recovery codes.
func (e *mfaEnv) setupWithTOTP(t *testing.T) (ctx context.Context, secret string, codes []string, email string) {
	t.Helper()
	email = "ada@example.com"
	sess, err := e.svc.Setup(t.Context(), email, "Ada", pw)
	if err != nil {
		t.Fatal(err)
	}
	ctx = auth.WithPrincipal(t.Context(), sess.Principal)
	// Pending enrolment is not a second factor yet.
	enr, err := e.svc.StartTOTPEnrolment(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(enr.URI, "otpauth://totp/") || !strings.Contains(enr.URI, "secret="+enr.Secret) {
		t.Fatalf("uri %q", enr.URI)
	}
	res, err := e.svc.Login(t.Context(), email, pw)
	if err != nil || res.Session == nil {
		t.Fatalf("pending enrolment must not require MFA: %+v %v", res, err)
	}
	if _, err := e.svc.ConfirmTOTPEnrolment(ctx, "000000"); !errors.Is(err, auth.ErrInvalidCode) {
		t.Fatalf("wrong code: %v", err)
	}
	// Use the next step so that tests can still replay the current one.
	codes, err = e.svc.ConfirmTOTPEnrolment(ctx, totpCode(t, enr.Secret, 0))
	if err != nil {
		t.Fatal(err)
	}
	if len(codes) != 10 {
		t.Fatalf("%d recovery codes", len(codes))
	}
	return ctx, enr.Secret, codes, email
}

func TestIntegrationTOTPLoginAndReplay(t *testing.T) {
	e := newMFAEnv(t)
	_, secret, codes, email := e.setupWithTOTP(t)
	if len(codes) != 10 || e.log.count("auth.mfa.enrol", audit.Success) != 1 || e.log.count("auth.mfa.enrol", audit.Failure) != 1 {
		t.Fatal("enrolment not audited")
	}

	res, err := e.svc.Login(t.Context(), email, pw)
	if err != nil {
		t.Fatal(err)
	}
	if res.Session != nil || res.MFA == nil {
		t.Fatalf("password alone must not create a session: %+v", res)
	}
	if got := strings.Join(res.MFA.Methods, ","); got != "totp,recovery" {
		t.Fatalf("methods %s", got)
	}
	// The step used to confirm enrolment is spent; the next one is valid.
	if _, err := e.svc.CompleteMFA(t.Context(), res.MFA.Token, auth.MFAAttempt{Method: auth.FactorTOTP, Code: totpCode(t, secret, 0)}); !errors.Is(err, auth.ErrInvalidMFA) {
		t.Fatalf("replay of the enrolment code: %v", err)
	}
	next := totpCode(t, secret, 1)
	sess, err := e.svc.CompleteMFA(t.Context(), res.MFA.Token, auth.MFAAttempt{Method: auth.FactorTOTP, Code: next})
	if err != nil {
		t.Fatal(err)
	}
	if sess.Principal.Method != auth.MethodMFA {
		t.Fatalf("method %s", sess.Principal.Method)
	}
	if _, err := e.svc.Authenticate(t.Context(), sess.Token); err != nil {
		t.Fatal(err)
	}
	// The challenge is single use, and so is the code.
	if _, err := e.svc.CompleteMFA(t.Context(), res.MFA.Token, auth.MFAAttempt{Method: auth.FactorTOTP, Code: next}); !errors.Is(err, auth.ErrInvalidMFA) {
		t.Fatalf("challenge reuse: %v", err)
	}
	res, err = e.svc.Login(t.Context(), email, pw)
	if err != nil || res.MFA == nil {
		t.Fatal(err)
	}
	if _, err := e.svc.CompleteMFA(t.Context(), res.MFA.Token, auth.MFAAttempt{Method: auth.FactorTOTP, Code: next}); !errors.Is(err, auth.ErrInvalidMFA) {
		t.Fatalf("replayed code accepted: %v", err)
	}
	if e.log.count("auth.mfa.verify", audit.Success) != 1 || e.log.count("auth.mfa.verify", audit.Failure) < 3 {
		t.Fatalf("verify audit: ok=%d fail=%d", e.log.count("auth.mfa.verify", audit.Success), e.log.count("auth.mfa.verify", audit.Failure))
	}
	// No secret, code or token reaches the audit log.
	for _, ev := range e.log.events {
		s := fmt.Sprint(ev.Details, ev.Target, ev.Actor)
		for _, bad := range append([]string{secret, next, res.MFA.Token}, codes...) {
			if strings.Contains(s, bad) {
				t.Fatalf("audit event %s leaks %q", ev.Action, bad)
			}
		}
	}
}

func TestIntegrationRecoveryCodeSingleUse(t *testing.T) {
	e := newMFAEnv(t)
	_, _, codes, email := e.setupWithTOTP(t)

	login := func() *auth.MFAChallenge {
		res, err := e.svc.Login(t.Context(), email, pw)
		if err != nil || res.MFA == nil {
			t.Fatalf("login: %v", err)
		}
		return res.MFA
	}
	sess, err := e.svc.CompleteMFA(t.Context(), login().Token, auth.MFAAttempt{Method: auth.FactorRecovery, Code: strings.ToLower(codes[0])})
	if err != nil || sess == nil {
		t.Fatalf("recovery code: %v", err)
	}
	if e.log.count("auth.mfa.recovery_used", audit.Success) != 1 {
		t.Fatal("recovery use not audited")
	}
	if _, err := e.svc.CompleteMFA(t.Context(), login().Token, auth.MFAAttempt{Method: auth.FactorRecovery, Code: codes[0]}); !errors.Is(err, auth.ErrInvalidMFA) {
		t.Fatalf("reused recovery code: %v", err)
	}
	if _, err := e.svc.CompleteMFA(t.Context(), login().Token, auth.MFAAttempt{Method: auth.FactorRecovery, Code: codes[1]}); err != nil {
		t.Fatalf("second code: %v", err)
	}
	// Regenerating needs a recent password confirmation and invalidates old codes.
	ctx := auth.WithPrincipal(t.Context(), sess.Principal)
	if _, err := e.svc.RegenerateRecoveryCodes(ctx); err != nil {
		t.Fatal(err) // the session is fresh
	}
	if _, err := e.svc.CompleteMFA(t.Context(), login().Token, auth.MFAAttempt{Method: auth.FactorRecovery, Code: codes[2]}); !errors.Is(err, auth.ErrInvalidMFA) {
		t.Fatalf("old code after regeneration: %v", err)
	}
	// An old session must confirm the password first.
	if _, err := e.db.Pool.Exec(t.Context(), "UPDATE sessions SET authenticated_at = now() - interval '1 hour'"); err != nil {
		t.Fatal(err)
	}
	p, err := e.svc.Authenticate(t.Context(), sess.Token)
	if err != nil {
		t.Fatal(err)
	}
	ctx = auth.WithPrincipal(t.Context(), p)
	if _, err := e.svc.RegenerateRecoveryCodes(ctx); !errors.Is(err, auth.ErrReauthRequired) {
		t.Fatalf("stale session: %v", err)
	}
	if err := e.svc.DisableTOTP(ctx); !errors.Is(err, auth.ErrReauthRequired) {
		t.Fatalf("stale session: %v", err)
	}
	if _, err := e.svc.Reauthenticate(ctx, "wrong-password-here"); !errors.Is(err, auth.ErrWrongPassword) {
		t.Fatalf("wrong password: %v", err)
	}
	if _, err := e.svc.Reauthenticate(ctx, pw); err != nil {
		t.Fatal(err)
	}
	if p, err = e.svc.Authenticate(t.Context(), sess.Token); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.DisableTOTP(auth.WithPrincipal(t.Context(), p)); err != nil {
		t.Fatal(err)
	}
	// Without a second factor the password is enough again.
	if res, err := e.svc.Login(t.Context(), email, pw); err != nil || res.Session == nil {
		t.Fatalf("after removing TOTP: %+v %v", res, err)
	}
}

func TestIntegrationMFALockout(t *testing.T) {
	e := newMFAEnv(t)
	_, secret, _, email := e.setupWithTOTP(t)
	res, err := e.svc.Login(t.Context(), email, pw)
	if err != nil || res.MFA == nil {
		t.Fatal(err)
	}
	tok := res.MFA.Token
	for i := range 5 {
		_, err := e.svc.CompleteMFA(t.Context(), tok, auth.MFAAttempt{Method: auth.FactorTOTP, Code: "123456"})
		if !errors.Is(err, auth.ErrInvalidMFA) {
			t.Fatalf("attempt %d: %v", i, err)
		}
	}
	// The challenge is gone after five failures, even for the right code,
	// and the account is locked for the password step as well.
	if _, err := e.svc.CompleteMFA(t.Context(), tok, auth.MFAAttempt{Method: auth.FactorTOTP, Code: totpCode(t, secret, 1)}); !errors.Is(err, auth.ErrInvalidMFA) {
		t.Fatalf("challenge after lockout: %v", err)
	}
	if _, err := e.svc.Login(t.Context(), email, pw); !errors.Is(err, auth.ErrInvalidCredentials) {
		t.Fatalf("login while locked: %v", err)
	}
	// Unknown challenge tokens fail the same way.
	if _, err := e.svc.CompleteMFA(t.Context(), "nonsense", auth.MFAAttempt{Method: auth.FactorTOTP, Code: "123456"}); !errors.Is(err, auth.ErrInvalidMFA) {
		t.Fatalf("unknown token: %v", err)
	}
}

func TestIntegrationPolicyRestrictsSession(t *testing.T) {
	e := newMFAEnv(t)
	ctx, secret, _, email := e.setupWithTOTP(t)
	_ = secret
	// A second user without MFA, invited by nobody: create through Setup is
	// impossible, so use an invite.
	inv, err := e.svc.Invite(ctx, "bob@example.com", "Bob")
	if err != nil {
		t.Fatal(err)
	}
	token := inv.Link[strings.Index(inv.Link, "token=")+len("token="):]
	bob, err := e.svc.AcceptInvite(t.Context(), token, "Bob", pw)
	if err != nil {
		t.Fatal(err)
	}

	pol, err := e.svc.MFAPolicy(ctx)
	if err != nil || pol != auth.MFAOff {
		t.Fatalf("default policy %q %v", pol, err)
	}
	if bp, _ := e.svc.Authenticate(t.Context(), bob.Token); bp.MFAEnrolmentRequired {
		t.Fatal("restricted while the policy is off")
	}
	if err := e.svc.SetMFAPolicy(ctx, "sometimes"); !errors.Is(err, auth.ErrInvalidMFAPolicy) {
		t.Fatalf("invalid policy: %v", err)
	}

	// privileged: only users the check names.
	e.admin = func(id uuid.UUID) bool { return id == bob.Principal.User.ID }
	if err := e.svc.SetMFAPolicy(ctx, auth.MFAPrivileged); err != nil {
		t.Fatal(err)
	}
	bp, err := e.svc.Authenticate(t.Context(), bob.Token)
	if err != nil || !bp.MFAEnrolmentRequired {
		t.Fatalf("privileged user not restricted: %+v %v", bp, err)
	}
	e.admin = nil
	// The policy is cached briefly per replica but the changing replica sees it at once.
	if err := e.svc.SetMFAPolicy(ctx, auth.MFAAll); err != nil {
		t.Fatal(err)
	}
	if bp, _ = e.svc.Authenticate(t.Context(), bob.Token); !bp.MFAEnrolmentRequired {
		t.Fatal("policy all: not restricted")
	}
	st, err := e.svc.MFAStatus(auth.WithPrincipal(t.Context(), bp))
	if err != nil || !st.Required || !st.EnrolmentRequired || st.TOTPEnabled {
		t.Fatalf("status %+v %v", st, err)
	}
	// A user who signed in with MFA is not restricted.
	res, err := e.svc.Login(t.Context(), email, pw)
	if err != nil || res.MFA == nil {
		t.Fatal(err)
	}
	full, err := e.svc.CompleteMFA(t.Context(), res.MFA.Token, auth.MFAAttempt{Method: auth.FactorTOTP, Code: totpCode(t, secret, 1)})
	if err != nil {
		t.Fatal(err)
	}
	if fp, _ := e.svc.Authenticate(t.Context(), full.Token); fp.MFAEnrolmentRequired {
		t.Fatal("MFA session restricted")
	}
	if e.log.count("auth.settings.update", audit.Success) != 2 {
		t.Fatal("policy changes not audited")
	}

	// Bob enrols from the restricted session and is released at once.
	bctx := auth.WithPrincipal(t.Context(), bp)
	enr, err := e.svc.StartTOTPEnrolment(bctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.ConfirmTOTPEnrolment(bctx, totpCode(t, enr.Secret, 0)); err != nil {
		t.Fatal(err)
	}
	if bp, _ = e.svc.Authenticate(t.Context(), bob.Token); bp.MFAEnrolmentRequired || bp.Method != auth.MethodMFA {
		t.Fatalf("still restricted after enrolment: %+v", bp)
	}
}

func TestIntegrationResetMFA(t *testing.T) {
	e := newMFAEnv(t)
	ctx, _, _, email := e.setupWithTOTP(t)
	inv, err := e.svc.Invite(ctx, "root@example.com", "Root")
	if err != nil {
		t.Fatal(err)
	}
	token := inv.Link[strings.Index(inv.Link, "token=")+len("token="):]
	root, err := e.svc.AcceptInvite(t.Context(), token, "Root", pw)
	if err != nil {
		t.Fatal(err)
	}
	rctx := auth.WithPrincipal(t.Context(), root.Principal)
	users, err := e.svc.ListUsers(rctx)
	if err != nil {
		t.Fatal(err)
	}
	enabled := map[string]bool{}
	for _, u := range users {
		enabled[u.Email] = u.MFAEnabled
	}
	if !enabled[email] || enabled["root@example.com"] {
		t.Fatalf("mfaEnabled %v", enabled)
	}
	if err := e.svc.ResetMFA(rctx, root.Principal.User.ID); !errors.Is(err, auth.ErrSelf) {
		t.Fatalf("self reset: %v", err)
	}
	if err := e.svc.ResetMFA(rctx, uuid.New()); !errors.Is(err, auth.ErrNotFound) {
		t.Fatalf("unknown user: %v", err)
	}
	adaID := uuid.Nil
	for _, u := range users {
		if u.Email == email {
			adaID = u.ID
		}
	}
	if err := e.svc.ResetMFA(rctx, adaID); err != nil {
		t.Fatal(err)
	}
	if e.log.count("auth.mfa.reset", audit.Success) != 1 {
		t.Fatal("reset not audited")
	}
	if res, err := e.svc.Login(t.Context(), email, pw); err != nil || res.Session == nil {
		t.Fatalf("after reset: %+v %v", res, err)
	}
	if _, err := e.svc.Authenticate(t.Context(), ""); err == nil {
		t.Fatal("empty token accepted")
	}
}
