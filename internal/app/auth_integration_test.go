// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/AxelBroberg/kpivia/internal/auth/passwords"
	"github.com/AxelBroberg/kpivia/internal/crypto"
	"github.com/AxelBroberg/kpivia/internal/platform/config"
	"github.com/AxelBroberg/kpivia/internal/platform/database"
	"github.com/AxelBroberg/kpivia/internal/testutil/pgtest"
)

// client is a browser-like test client: a cookie jar plus the CSRF token.
type client struct {
	t    *testing.T
	base string
	http *http.Client
	csrf string
}

func newAuthApp(t *testing.T, mutate func(*config.Config)) (*App, *httptest.Server) {
	t.Helper()
	db := pgtest.New(t)
	logger := slog.New(slog.DiscardHandler)
	cfg := config.Default()
	cfg.Auth.CookieSecure = false
	cfg.PublicURL = "http://localhost:8080"
	// The fake identity providers and the Keycloak container listen on
	// loopback; operators opt in to that the same way.
	cfg.SSO.EgressAllow = []string{"127.0.0.0/8", "::1/128"}
	if mutate != nil {
		mutate(&cfg)
	}
	pool, err := database.Connect(t.Context(), db.Config(), logger)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	entry, err := crypto.GenerateKeyEntry("k1")
	if err != nil {
		t.Fatal(err)
	}
	ring, err := crypto.ParseKeyring(entry)
	if err != nil {
		t.Fatal(err)
	}
	a, err := New(cfg, logger, WithDatabase(pool), WithCrypto(crypto.NewService(ring)),
		WithPasswordHasher(passwords.NewHasher(passwords.Params{Memory: 64, Time: 1, Threads: 1, KeyLen: 32, SaltLen: 16}, 4)))
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(a.Handler())
	t.Cleanup(srv.Close)
	return a, srv
}

func newClient(t *testing.T, srv *httptest.Server) *client {
	jar, _ := cookiejar.New(nil)
	return &client{t: t, base: srv.URL, http: &http.Client{Jar: jar}}
}

func (c *client) do(method, path string, body any, hdr ...string) (int, map[string]any) {
	c.t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, _ := http.NewRequestWithContext(c.t.Context(), method, c.base+path, rd)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.csrf != "" {
		req.Header.Set("X-CSRF-Token", c.csrf)
	}
	for i := 0; i+1 < len(hdr); i += 2 {
		req.Header.Set(hdr[i], hdr[i+1])
	}
	resp, err := c.http.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	var m map[string]any
	b, _ := io.ReadAll(resp.Body)
	_ = json.Unmarshal(b, &m)
	if s, ok := m["csrfToken"].(string); ok {
		c.csrf = s
	}
	return resp.StatusCode, m
}

func expect(t *testing.T, what string, got, want int, body map[string]any) {
	t.Helper()
	if got != want {
		t.Fatalf("%s: status %d, want %d (%v)", what, got, want, body)
	}
}

func TestIntegrationAuthFlow(t *testing.T) {
	a, srv := newAuthApp(t, nil)
	c := newClient(t, srv)
	const pw = "glacier-trumpet-velvet"

	code, body := c.do("GET", "/api/v1/auth/setup", nil)
	expect(t, "setup status", code, 200, body)
	if body["required"] != true {
		t.Fatalf("setup required = %v", body)
	}
	code, body = c.do("GET", "/api/v1/auth/session", nil)
	expect(t, "session before sign-in", code, 401, body)

	code, body = c.do("POST", "/api/v1/auth/setup", map[string]any{"email": "Ada@Example.com", "displayName": "Ada", "password": "password1234"})
	expect(t, "setup with common password", code, 422, body)
	if body["code"] != "password_common" {
		t.Fatalf("code = %v", body["code"])
	}
	code, body = c.do("POST", "/api/v1/auth/setup", map[string]any{"email": "Ada@Example.com", "displayName": "Ada Lovelace", "password": pw})
	expect(t, "setup", code, 201, body)
	if body["user"].(map[string]any)["email"] != "ada@example.com" || c.csrf == "" {
		t.Fatalf("setup body %v", body)
	}
	code, body = c.do("POST", "/api/v1/auth/setup", map[string]any{"email": "eve@example.com", "displayName": "Eve", "password": pw})
	expect(t, "second setup", code, 409, body)

	code, body = c.do("GET", "/api/v1/auth/session", nil)
	expect(t, "session", code, 200, body)

	// CSRF: unsafe requests with the session cookie need the token.
	token := c.csrf
	c.csrf = ""
	code, body = c.do("POST", "/api/v1/auth/logout-everywhere", nil)
	expect(t, "unsafe request without CSRF token", code, 403, body)
	c.csrf = "wrong"
	code, body = c.do("POST", "/api/v1/auth/logout-everywhere", nil)
	expect(t, "wrong CSRF token", code, 403, body)
	c.csrf = token
	// Cross-site browser requests are rejected before anything else.
	code, body = c.do("POST", "/api/v1/auth/login", map[string]any{"email": "ada@example.com", "password": pw},
		"Sec-Fetch-Site", "cross-site", "Origin", "https://evil.example")
	expect(t, "cross-site login", code, 403, body)

	// A second device.
	d2 := newClient(t, srv)
	code, body = d2.do("POST", "/api/v1/auth/login", map[string]any{"email": "ADA@example.com ", "password": pw})
	expect(t, "login", code, 200, body)
	code, body = c.do("GET", "/api/v1/auth/sessions", nil)
	expect(t, "list sessions", code, 200, body)

	// Change password: other sessions end, this one stays.
	code, body = c.do("POST", "/api/v1/auth/password", map[string]any{"currentPassword": "nope", "newPassword": pw + "-2"})
	expect(t, "change password with wrong current", code, 400, body)
	code, body = c.do("POST", "/api/v1/auth/password", map[string]any{"currentPassword": pw, "newPassword": pw + "-2"})
	expect(t, "change password", code, 204, body)
	code, body = d2.do("GET", "/api/v1/auth/session", nil)
	expect(t, "other device after password change", code, 401, body)
	code, body = c.do("GET", "/api/v1/auth/session", nil)
	expect(t, "this device after password change", code, 200, body)

	// Wrong passwords lock the account; even the right one then fails.
	for i := range 5 {
		code, body = d2.do("POST", "/api/v1/auth/login", map[string]any{"email": "ada@example.com", "password": "wrong-" + pw})
		expect(t, "wrong password", code, 401, body)
		if i == 0 && body["code"] != "invalid_credentials" {
			t.Fatalf("code %v", body)
		}
	}
	code, body = d2.do("POST", "/api/v1/auth/login", map[string]any{"email": "ada@example.com", "password": pw + "-2"})
	expect(t, "login while locked", code, 401, body)
	code, body = d2.do("POST", "/api/v1/auth/login", map[string]any{"email": "nobody@example.com", "password": pw})
	expect(t, "unknown account", code, 401, body)

	// Sign out.
	code, body = c.do("POST", "/api/v1/auth/logout", nil)
	expect(t, "logout", code, 204, body)
	code, body = c.do("GET", "/api/v1/auth/session", nil)
	expect(t, "after logout", code, 401, body)

	// Audit trail.
	var n int
	if err := a.DB.QueryRow(t.Context(), `SELECT count(*) FROM audit_events WHERE action LIKE 'auth.%'`).Scan(&n); err != nil || n < 10 {
		t.Fatalf("auth audit events: %d %v", n, err)
	}
	var leaked int
	if err := a.DB.QueryRow(t.Context(), `SELECT count(*) FROM audit_events WHERE details::text LIKE '%glacier%'`).Scan(&leaked); err != nil || leaked != 0 {
		t.Fatalf("password in audit details: %d %v", leaked, err)
	}
}

func TestIntegrationInviteAndReset(t *testing.T) {
	a, srv := newAuthApp(t, nil)
	c := newClient(t, srv)
	const pw = "glacier-trumpet-velvet"
	code, body := c.do("POST", "/api/v1/auth/setup", map[string]any{"email": "ada@example.com", "displayName": "Ada", "password": pw})
	expect(t, "setup", code, 201, body)

	// Ada is the first user and therefore an administrator.
	code, body = c.do("POST", "/api/v1/users", map[string]any{"email": "grace@example.com", "displayName": "Grace"})
	expect(t, "invite", code, 201, body)
	link, _ := body["url"].(string)
	if !strings.HasPrefix(link, "http://localhost:8080/invite#token=") || body["emailed"] != false {
		t.Fatalf("invitation %v", body)
	}
	tok := link[strings.Index(link, "=")+1:]
	code, body = c.do("POST", "/api/v1/users", map[string]any{"email": "GRACE@example.com", "displayName": "Grace"})
	expect(t, "duplicate invite", code, 409, body)
	ctx := t.Context()

	g := newClient(t, srv)
	code, body = g.do("POST", "/api/v1/auth/login", map[string]any{"email": "grace@example.com", "password": pw})
	expect(t, "invited user cannot sign in", code, 401, body)
	code, body = g.do("POST", "/api/v1/auth/invite/lookup", map[string]any{"token": tok})
	expect(t, "lookup invite", code, 200, body)
	if body["email"] != "grace@example.com" {
		t.Fatalf("lookup %v", body)
	}
	code, body = g.do("POST", "/api/v1/auth/invite/accept", map[string]any{"token": tok, "displayName": "Grace Hopper", "password": pw})
	expect(t, "accept invite", code, 201, body)
	code, body = newClient(t, srv).do("POST", "/api/v1/auth/invite/accept", map[string]any{"token": tok, "displayName": "X", "password": pw})
	expect(t, "reuse invite", code, 400, body)
	if body["code"] != "invalid_token" {
		t.Fatalf("code %v", body)
	}

	// Grace has no administrative permissions.
	code, body = g.do("POST", "/api/v1/users", map[string]any{"email": "eve@example.com", "displayName": "Eve"})
	expect(t, "invite by non-admin", code, 403, body)

	// Reset Grace's password with an admin link; her sessions end.
	users, _ := a.Auth.ListUsers(ctx)
	var graceID = users[1].ID
	if users[1].Email != "grace@example.com" {
		graceID = users[0].ID
	}
	code, body = c.do("POST", "/api/v1/users/"+graceID.String()+"/password-reset-link", nil)
	expect(t, "reset link", code, 200, body)
	link = body["url"].(string)
	rtok := link[strings.Index(link, "=")+1:]
	code, body = newClient(t, srv).do("POST", "/api/v1/auth/password-reset/confirm", map[string]any{"token": rtok, "password": "short"})
	expect(t, "reset with short password", code, 422, body)
	if body["code"] != "password_too_short" || body["minLength"] != float64(12) {
		t.Fatalf("problem %v", body)
	}
	code, body = newClient(t, srv).do("POST", "/api/v1/auth/password-reset/confirm", map[string]any{"token": rtok, "password": "a whole new passphrase"})
	expect(t, "reset", code, 204, body)
	code, body = g.do("GET", "/api/v1/auth/session", nil)
	expect(t, "session after reset", code, 401, body)
	code, body = g.do("POST", "/api/v1/auth/login", map[string]any{"email": "grace@example.com", "password": "a whole new passphrase"})
	expect(t, "login after reset", code, 200, body)

	// Self-service reset always answers 202 (no mailer configured here).
	code, body = g.do("POST", "/api/v1/auth/password-reset", map[string]any{"email": "nobody@example.com"})
	expect(t, "reset request", code, 202, body)

	// Disabling ends sessions and blocks sign-in; admins cannot disable themselves.
	code, body = c.do("PATCH", "/api/v1/users/"+graceID.String(), map[string]any{"disabled": true})
	expect(t, "disable", code, 200, body)
	if body["status"] != "disabled" {
		t.Fatalf("status %v", body)
	}
	code, body = c.do("GET", "/api/v1/users", nil)
	expect(t, "list users", code, 200, body)
	code, body = g.do("GET", "/api/v1/auth/session", nil)
	expect(t, "session after disable", code, 401, body)
	code, body = g.do("POST", "/api/v1/auth/login", map[string]any{"email": "grace@example.com", "password": "a whole new passphrase"})
	expect(t, "login after disable", code, 401, body)
}

func TestIntegrationSessionIdleTimeout(t *testing.T) {
	a, srv := newAuthApp(t, nil)
	c := newClient(t, srv)
	code, body := c.do("POST", "/api/v1/auth/setup", map[string]any{"email": "ada@example.com", "displayName": "Ada", "password": "glacier-trumpet-velvet"})
	expect(t, "setup", code, 201, body)
	if _, err := a.DB.Exec(t.Context(), `UPDATE sessions SET last_seen_at = now() - interval '31 minutes'`); err != nil {
		t.Fatal(err)
	}
	code, body = c.do("GET", "/api/v1/auth/session", nil)
	expect(t, "idle session", code, 401, body)
	n, err := a.Auth.Purge(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var left int
	_ = a.DB.QueryRow(t.Context(), `SELECT count(*) FROM sessions`).Scan(&left)
	if left != 0 {
		t.Fatalf("sessions left after purge: %d (purged %d)", left, n)
	}
}
