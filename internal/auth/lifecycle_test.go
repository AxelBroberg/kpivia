// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package auth_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/AxelBroberg/kpivia/internal/auth"
	kmail "github.com/AxelBroberg/kpivia/internal/platform/mail"
)

// lifeEnv is an MFA environment with a mailer, an admin and a second user.
type lifeEnv struct {
	*mfaEnv
	mail  *fakeMailer
	admin context.Context
}

func newLifeEnv(t *testing.T) *lifeEnv {
	t.Helper()
	m := &fakeMailer{}
	e := newMFAEnv(t)
	e.svc = auth.NewService(e.db.Pool, e.cfg, e.opts(auth.WithMailer(m))...)
	sess, err := e.svc.Setup(t.Context(), "ada@example.com", "Ada", pw)
	if err != nil {
		t.Fatal(err)
	}
	return &lifeEnv{mfaEnv: e, mail: m, admin: auth.WithPrincipal(t.Context(), sess.Principal)}
}

func tokenOf(link string) string { return link[strings.Index(link, "token=")+len("token="):] }

// invitee invites an address and returns the user id and the invite token.
func (e *lifeEnv) invitee(t *testing.T, email string) (uuid.UUID, string) {
	t.Helper()
	inv, err := e.svc.Invite(e.admin, email, "Bob")
	if err != nil {
		t.Fatal(err)
	}
	return inv.User.ID, tokenOf(inv.Link)
}

// activeUser creates a user with a password and returns the id.
func (e *lifeEnv) activeUser(t *testing.T, email string) uuid.UUID {
	t.Helper()
	id, tok := e.invitee(t, email)
	if _, err := e.svc.AcceptInvite(t.Context(), tok, "Bob", pw); err != nil {
		t.Fatal(err)
	}
	return id
}

func (e *lifeEnv) resetLink(t *testing.T, id uuid.UUID) string {
	t.Helper()
	l, err := e.svc.CreateResetLink(e.admin, id)
	if err != nil {
		t.Fatal(err)
	}
	return tokenOf(l)
}

func disabled(v bool) auth.UserUpdate { return auth.UserUpdate{Disabled: &v} }

func TestIntegrationAcceptInviteRequiresInvitedUser(t *testing.T) {
	e := newLifeEnv(t)
	id, tok := e.invitee(t, "bob@example.com")
	// The user became active by another path without the token being used.
	if _, err := e.db.Pool.Exec(t.Context(), `UPDATE users SET status='active', password_hash='x' WHERE id=$1`, id); err != nil {
		t.Fatal(err)
	}
	sess, err := e.svc.AcceptInvite(t.Context(), tok, "Mallory", "another-glacier-trumpet")
	if !errors.Is(err, auth.ErrInvalidToken) || sess != nil {
		t.Fatalf("accepted invite of an active user: %v %v", sess, err)
	}
	var hash string
	if err := e.db.Pool.QueryRow(t.Context(), `SELECT password_hash FROM users WHERE id=$1`, id).Scan(&hash); err != nil || hash != "x" {
		t.Fatalf("password changed: %q %v", hash, err)
	}
}

func TestIntegrationSSOActivationInvalidatesInvite(t *testing.T) {
	e := newLifeEnv(t)
	id, tok := e.invitee(t, "bob@example.com")
	tx, err := e.db.Pool.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if err := e.svc.ActivateInvitedUser(t.Context(), tx, id); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.AcceptInvite(t.Context(), tok, "Bob", pw); !errors.Is(err, auth.ErrInvalidToken) {
		t.Fatalf("invite survived SSO activation: %v", err)
	}
}

func TestIntegrationDisableAndEnableInvalidateTokens(t *testing.T) {
	e := newLifeEnv(t)
	// Invite token dies on disable.
	id, inv := e.invitee(t, "bob@example.com")
	if _, err := e.svc.UpdateUser(e.admin, id, disabled(true)); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.UpdateUser(e.admin, id, disabled(false)); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.AcceptInvite(t.Context(), inv, "Bob", pw); !errors.Is(err, auth.ErrInvalidToken) {
		t.Fatalf("invite survived disable/enable: %v", err)
	}

	// Reset token dies on disable, and a disabled user cannot reset anyway.
	cid := e.activeUser(t, "carol@example.com")
	rt := e.resetLink(t, cid)
	if _, err := e.svc.UpdateUser(e.admin, cid, disabled(true)); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.ResetPassword(t.Context(), rt, "another-glacier-trumpet"); !errors.Is(err, auth.ErrInvalidToken) {
		t.Fatalf("reset on disabled user: %v", err)
	}
	if _, err := e.svc.UpdateUser(e.admin, cid, disabled(false)); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.ResetPassword(t.Context(), rt, "another-glacier-trumpet"); !errors.Is(err, auth.ErrInvalidToken) {
		t.Fatalf("reset token survived disable/enable: %v", err)
	}
	if _, err := e.svc.Login(t.Context(), "carol@example.com", pw); err != nil {
		t.Fatalf("password changed by dead token: %v", err)
	}

	// A token that somehow outlives the disable still cannot set a password.
	rt2 := e.resetLink(t, cid)
	if _, err := e.db.Pool.Exec(t.Context(), `UPDATE users SET status='disabled' WHERE id=$1`, cid); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.ResetPassword(t.Context(), rt2, "another-glacier-trumpet"); !errors.Is(err, auth.ErrInvalidToken) {
		t.Fatalf("reset on disabled user with live token: %v", err)
	}
}

func TestIntegrationSCIMEmailChangeInvalidatesTokens(t *testing.T) {
	e := newLifeEnv(t)
	id := e.activeUser(t, "bob@example.com")
	rt := e.resetLink(t, id)
	tx, err := e.db.Pool.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	newEmail := "bob.new@example.com"
	if _, err := e.svc.UpdateExternalUser(e.admin, tx, id, auth.ExternalUserUpdate{Email: &newEmail}); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.ResetPassword(t.Context(), rt, "another-glacier-trumpet"); !errors.Is(err, auth.ErrInvalidToken) {
		t.Fatalf("reset token survived email change: %v", err)
	}
}

func TestIntegrationResetRefusedWhenSSOEnforced(t *testing.T) {
	e := newLifeEnv(t)
	id := e.activeUser(t, "bob@example.com")
	rt := e.resetLink(t, id)
	if _, err := e.svc.SetSSOSettings(e.admin, auth.SSOSettings{Enforce: true}); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.ResetPassword(t.Context(), rt, "another-glacier-trumpet"); err == nil {
		t.Fatal("password reset while SSO is enforced")
	}
}

func TestIntegrationNoResetMailWithoutPassword(t *testing.T) {
	e := newLifeEnv(t)
	e.activeUser(t, "bob@example.com")
	if _, err := e.db.Pool.Exec(t.Context(), `UPDATE users SET password_hash=NULL WHERE email='bob@example.com'`); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.RequestPasswordReset(t.Context(), "bob@example.com"); err != nil {
		t.Fatal(err)
	}
	e.svc.WaitBackground()
	e.mail.mu.Lock()
	defer e.mail.mu.Unlock()
	for _, m := range e.mail.sent {
		if strings.Contains(m.Subject, "Reset") {
			t.Fatalf("reset mail sent to a user without a password")
		}
	}
}

// slowMailer blocks Send until released.
type slowMailer struct {
	release chan struct{}
	mu      sync.Mutex
	n       int
}

func (m *slowMailer) Send(_ context.Context, _ kmail.Message) error {
	<-m.release
	m.mu.Lock()
	m.n++
	m.mu.Unlock()
	return nil
}

func TestIntegrationResetRequestDoesNotWaitForMail(t *testing.T) {
	m := &slowMailer{release: make(chan struct{})}
	e := newMFAEnv(t)
	e.svc = auth.NewService(e.db.Pool, e.cfg, e.opts(auth.WithMailer(m))...)
	if _, err := e.svc.Setup(t.Context(), "ada@example.com", "Ada", pw); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- e.svc.RequestPasswordReset(t.Context(), "ada@example.com") }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("request blocked on SMTP")
	}
	close(m.release)
	e.svc.WaitBackground()
	if m.n != 1 {
		t.Fatalf("sent %d", m.n)
	}
}

func TestIntegrationChangePasswordCountsFailures(t *testing.T) {
	e := newLifeEnv(t)
	id := e.activeUser(t, "bob@example.com")
	res, err := e.svc.Login(t.Context(), "bob@example.com", pw)
	if err != nil || res.Session == nil {
		t.Fatal(err)
	}
	bctx := auth.WithPrincipal(t.Context(), res.Session.Principal)
	for i := range 5 {
		if err := e.svc.ChangePassword(bctx, "wrong-"+pw, "another-glacier-trumpet"); !errors.Is(err, auth.ErrWrongPassword) {
			t.Fatalf("attempt %d: %v", i, err)
		}
	}
	var locked bool
	if err := e.db.Pool.QueryRow(t.Context(), `SELECT locked_until > now() FROM users WHERE id=$1`, id).Scan(&locked); err != nil || !locked {
		t.Fatalf("account not locked: %v %v", locked, err)
	}
	if err := e.svc.ChangePassword(bctx, pw, "another-glacier-trumpet"); !errors.Is(err, auth.ErrWrongPassword) {
		t.Fatalf("correct password accepted while locked: %v", err)
	}
}

func TestIntegrationLockedUserKeepsTOTPCode(t *testing.T) {
	e := newMFAEnv(t)
	_, secret, _, email := e.setupWithTOTP(t)
	res, err := e.svc.Login(t.Context(), email, pw)
	if err != nil || res.MFA == nil {
		t.Fatal(err)
	}
	if _, err := e.db.Pool.Exec(t.Context(), `UPDATE users SET locked_until = now() + interval '1 hour' WHERE email=$1`, email); err != nil {
		t.Fatal(err)
	}
	code := totpCode(t, secret, 1)
	if _, err := e.svc.CompleteMFA(t.Context(), res.MFA.Token, auth.MFAAttempt{Method: auth.FactorTOTP, Code: code}); !errors.Is(err, auth.ErrInvalidMFA) {
		t.Fatalf("locked user passed MFA: %v", err)
	}
	var step int64
	if err := e.db.Pool.QueryRow(t.Context(), `SELECT last_step FROM user_totp`).Scan(&step); err != nil {
		t.Fatal(err)
	}
	if want := time.Now().Unix()/30 + 1; step >= want {
		t.Fatalf("TOTP step consumed by a locked user: %d", step)
	}
}

func TestIntegrationReauthWindowNotExtendedByEnrolment(t *testing.T) {
	e := newMFAEnv(t)
	sess, err := e.svc.Setup(t.Context(), "ada@example.com", "Ada", pw)
	if err != nil {
		t.Fatal(err)
	}
	stale := func() context.Context {
		if _, err := e.db.Pool.Exec(t.Context(), `UPDATE sessions SET authenticated_at = now() - interval '1 hour'`); err != nil {
			t.Fatal(err)
		}
		p, err := e.svc.Authenticate(t.Context(), sess.Token)
		if err != nil {
			t.Fatal(err)
		}
		return auth.WithPrincipal(t.Context(), p)
	}
	// First factor: no recent authentication needed, even on a stale session.
	ctx := stale()
	enr, err := e.svc.StartTOTPEnrolment(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.ConfirmTOTPEnrolment(ctx, totpCode(t, enr.Secret, 0)); err != nil {
		t.Fatal(err)
	}
	var age time.Duration
	var ageSecs float64
	if err := e.db.Pool.QueryRow(t.Context(), `SELECT extract(epoch from now() - authenticated_at) FROM sessions`).Scan(&ageSecs); err != nil {
		t.Fatal(err)
	}
	age = time.Duration(ageSecs * float64(time.Second))
	if age < 50*time.Minute {
		t.Fatalf("enrolment refreshed authenticated_at (age %s)", age)
	}
	// With a factor enrolled, further enrolment and removal need a recent sign-in.
	ctx = stale()
	if _, err := e.svc.StartTOTPEnrolment(ctx); !errors.Is(err, auth.ErrReauthRequired) {
		t.Fatalf("start totp: %v", err)
	}
	if _, err := e.svc.ConfirmTOTPEnrolment(ctx, "123456"); !errors.Is(err, auth.ErrReauthRequired) {
		t.Fatalf("confirm totp: %v", err)
	}
	if err := e.svc.DisableTOTP(ctx); !errors.Is(err, auth.ErrReauthRequired) {
		t.Fatalf("disable totp: %v", err)
	}
	if _, _, err := e.svc.BeginPasskeyRegistration(ctx); !errors.Is(err, auth.ErrReauthRequired) {
		t.Fatalf("begin passkey: %v", err)
	}
	if _, _, err := e.svc.FinishPasskeyRegistration(ctx, "tok", "key", []byte("{}")); !errors.Is(err, auth.ErrReauthRequired) {
		t.Fatalf("finish passkey: %v", err)
	}
	// Reauthenticating makes it recent again.
	if _, err := e.svc.Reauthenticate(ctx, pw); err != nil {
		t.Fatal(err)
	}
	p, _ := e.svc.Authenticate(t.Context(), sess.Token)
	if _, _, err := e.svc.BeginPasskeyRegistration(auth.WithPrincipal(t.Context(), p)); errors.Is(err, auth.ErrReauthRequired) {
		t.Fatalf("begin passkey after reauth: %v", err)
	}
}

func TestIntegrationActivationGuard(t *testing.T) {
	m := &fakeMailer{}
	e := newMFAEnv(t)
	var deny atomic.Bool
	guard := auth.WithActivationGuard(func(context.Context, pgx.Tx) error {
		if deny.Load() {
			return auth.ErrSeatLimit
		}
		return nil
	})
	e.svc = auth.NewService(e.db.Pool, e.cfg, e.opts(auth.WithMailer(m), guard)...)
	// The first user (setup) is never refused.
	deny.Store(true)
	sess, err := e.svc.Setup(t.Context(), "ada@example.com", "Ada", pw)
	if err != nil {
		t.Fatalf("setup: %v", err)
	}
	admin := auth.WithPrincipal(t.Context(), sess.Principal)
	inv, err := e.svc.Invite(admin, "bob@example.com", "Bob")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.AcceptInvite(t.Context(), tokenOf(inv.Link), "Bob", pw); !errors.Is(err, auth.ErrSeatLimit) {
		t.Fatalf("accept invite = %v, want ErrSeatLimit", err)
	}
	// The refusal rolled back: the invite is still usable once seats are free.
	deny.Store(false)
	if _, err := e.svc.AcceptInvite(t.Context(), tokenOf(inv.Link), "Bob", pw); err != nil {
		t.Fatalf("accept invite after seats freed: %v", err)
	}
	// Re-enabling a disabled person is refused, signing in is not.
	if _, err := e.svc.UpdateUser(admin, inv.User.ID, disabled(true)); err != nil {
		t.Fatal(err)
	}
	deny.Store(true)
	if _, err := e.svc.UpdateUser(admin, inv.User.ID, disabled(false)); !errors.Is(err, auth.ErrSeatLimit) {
		t.Fatalf("enable = %v, want ErrSeatLimit", err)
	}
	if _, err := e.svc.Login(t.Context(), "ada@example.com", pw); err != nil {
		t.Fatalf("an existing user must still sign in: %v", err)
	}
}
