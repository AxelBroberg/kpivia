// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package auth_test

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/AxelBroberg/kpivia/internal/auth"
	"github.com/AxelBroberg/kpivia/internal/auth/passwords"
	"github.com/AxelBroberg/kpivia/internal/platform/mail"
	"github.com/AxelBroberg/kpivia/internal/testutil/pgtest"
)

func TestMain(m *testing.M) { pgtest.Main(m) }

type fakeMailer struct {
	mu   sync.Mutex
	sent []mail.Message
}

func (f *fakeMailer) Send(_ context.Context, m mail.Message) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sent = append(f.sent, m)
	return nil
}

func newService(t *testing.T, opts ...auth.Option) *auth.Service {
	db := pgtest.New(t)
	cfg := auth.DefaultConfig()
	cfg.PublicURL = "https://bi.example.com"
	opts = append([]auth.Option{auth.WithHasher(passwords.NewHasher(passwords.Params{Memory: 64, Time: 1, Threads: 1, KeyLen: 32, SaltLen: 16}, 2))}, opts...)
	return auth.NewService(db.Pool, cfg, opts...)
}

func TestIntegrationPasswordResetEmail(t *testing.T) {
	m := &fakeMailer{}
	svc := newService(t, auth.WithMailer(m))
	ctx := t.Context()
	if _, err := svc.Setup(ctx, "ada@example.com", "Ada", "glacier-trumpet-velvet"); err != nil {
		t.Fatal(err)
	}
	for _, email := range []string{"nobody@example.com", "not an email", "ADA@example.com"} {
		if err := svc.RequestPasswordReset(ctx, email); err != nil {
			t.Fatalf("%s: %v", email, err)
		}
		svc.WaitBackground()
	}
	if len(m.sent) != 1 || m.sent[0].To != "ada@example.com" {
		t.Fatalf("sent %+v", m.sent)
	}
	text := m.sent[0].Text
	i := strings.Index(text, "https://bi.example.com/reset-password#token=")
	if i < 0 {
		t.Fatalf("no link in %q", text)
	}
	token := strings.Fields(text[i+len("https://bi.example.com/reset-password#token="):])[0]

	// A second request invalidates the first link.
	if err := svc.RequestPasswordReset(ctx, "ada@example.com"); err != nil {
		t.Fatal(err)
	}
	svc.WaitBackground()
	if err := svc.ResetPassword(ctx, token, "another-glacier-trumpet"); err == nil {
		t.Fatal("superseded reset token accepted")
	}
	// The per-address mail limit stops floods.
	for range 5 {
		_ = svc.RequestPasswordReset(ctx, "ada@example.com")
		svc.WaitBackground()
	}
	if len(m.sent) > 3 {
		t.Fatalf("sent %d reset emails, want at most 3", len(m.sent))
	}
}

func TestIntegrationInviteEmail(t *testing.T) {
	m := &fakeMailer{}
	svc := newService(t, auth.WithMailer(m))
	ctx := t.Context()
	s, err := svc.Setup(ctx, "ada@example.com", "Ada", "glacier-trumpet-velvet")
	if err != nil {
		t.Fatal(err)
	}
	inv, err := svc.Invite(auth.WithPrincipal(ctx, s.Principal), "grace@example.com", "Grace")
	if err != nil || !inv.Emailed || len(m.sent) != 1 || !strings.Contains(m.sent[0].Text, inv.Link) {
		t.Fatalf("invite %+v %v %+v", inv, err, m.sent)
	}
}

func TestIntegrationConcurrentSetup(t *testing.T) {
	svc := newService(t)
	var wg sync.WaitGroup
	errs := make(chan error, 5)
	for i := range 5 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := svc.Setup(t.Context(), "admin"+string(rune('a'+i))+"@example.com", "Admin", "glacier-trumpet-velvet")
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)
	ok := 0
	for err := range errs {
		if err == nil {
			ok++
		}
	}
	users, _ := svc.ListUsers(t.Context())
	if ok != 1 || len(users) != 1 {
		t.Fatalf("%d setups succeeded, %d users", ok, len(users))
	}
}

func TestIntegrationLoginRateLimit(t *testing.T) {
	svc := newService(t)
	ctx := t.Context()
	limited := false
	start := time.Now()
	for range 15 {
		if _, err := svc.Login(ctx, "x@example.com", "whatever-password"); err != nil && strings.Contains(err.Error(), "rate limited") {
			limited = true
			break
		}
	}
	if !limited {
		t.Fatalf("no rate limit after 15 attempts in %s", time.Since(start))
	}
}
