// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

// bearer calls the API with an API token and no cookies.
func bearer(t *testing.T, base, token, method, path, body string) (int, http.Header, []byte) {
	t.Helper()
	var rd io.Reader
	if body != "" {
		rd = strings.NewReader(body)
	}
	req, _ := http.NewRequestWithContext(t.Context(), method, base+path, rd)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, resp.Header, b
}

func TestIntegrationAPITokens(t *testing.T) {
	a, srv := newAuthApp(t, nil)
	admin := newClient(t, srv)
	code, body := admin.do("POST", "/api/v1/auth/setup", map[string]any{"email": "ada@example.com", "displayName": "Ada Lovelace", "password": "glacier-trumpet-velvet"})
	expect(t, "setup", code, 201, body)

	// A personal token: shown once, acts as the admin.
	code, body = admin.do("POST", "/api/v1/tokens", map[string]any{"name": "CI export"})
	expect(t, "create token", code, 201, body)
	secret, _ := body["token"].(string)
	if !strings.HasPrefix(secret, "kpv_") || !strings.HasPrefix(secret, body["prefix"].(string)) {
		t.Fatalf("token %q prefix %v", secret, body["prefix"])
	}
	exp, _ := time.Parse(time.RFC3339, body["expiresAt"].(string))
	if d := time.Until(exp); d < 89*24*time.Hour || d > 91*24*time.Hour {
		t.Fatalf("default expiry in %v, want 90 days", d)
	}
	tokenID := body["id"].(string)
	var stored int
	if err := a.DB.QueryRow(t.Context(), `SELECT count(*) FROM api_tokens WHERE token_hash = sha256($1::bytea)`, []byte(secret)).Scan(&stored); err != nil || stored != 1 {
		t.Fatalf("token not stored as SHA-256: %d %v", stored, err)
	}
	var plain int
	_ = a.DB.QueryRow(t.Context(), `SELECT count(*) FROM api_tokens WHERE position($1 in encode(token_hash, 'escape')) > 0 OR prefix = $1`, secret).Scan(&plain)
	if plain != 0 {
		t.Fatal("token secret stored in plain text")
	}

	code, _, b := bearer(t, srv.URL, secret, "GET", "/api/v1/users", "")
	if code != 200 || !strings.Contains(string(b), "ada@example.com") {
		t.Fatalf("users with token: %d %s", code, b)
	}
	// No CSRF token needed for bearer requests, but tokens cannot mint tokens.
	code, _, b = bearer(t, srv.URL, secret, "POST", "/api/v1/tokens", `{"name":"child"}`)
	if code != 403 || !strings.Contains(string(b), "session_required") {
		t.Fatalf("token creating a token: %d %s", code, b)
	}

	// Lists never contain secrets.
	code, _, b = bearer(t, srv.URL, secret, "GET", "/api/v1/tokens", "")
	if code != 200 || strings.Contains(string(b), secret) || !strings.Contains(string(b), "CI export") {
		t.Fatalf("list tokens: %d %s", code, b)
	}

	// Scopes narrow the owner's permissions.
	code, body = admin.do("POST", "/api/v1/tokens", map[string]any{"name": "read only", "scopes": []string{"content.read"}})
	expect(t, "create scoped token", code, 201, body)
	scoped := body["token"].(string)
	code, _, b = bearer(t, srv.URL, scoped, "GET", "/api/v1/users", "")
	if code != 403 {
		t.Fatalf("scoped token on users: %d %s", code, b)
	}
	code, body = admin.do("POST", "/api/v1/tokens", map[string]any{"name": "bad", "scopes": []string{"everything"}})
	expect(t, "unknown scope", code, 422, body)
	code, body = admin.do("POST", "/api/v1/tokens", map[string]any{"name": "forever", "expiresAt": time.Now().AddDate(5, 0, 0).Format(time.RFC3339)})
	expect(t, "expiry beyond maximum", code, 422, body)

	// Invalid tokens are a 401 with a Bearer challenge, never a fallback.
	code, hdr, _ := bearer(t, srv.URL, "kpv_not-a-real-token", "GET", "/api/v1/auth/session", "")
	if code != 401 || !strings.Contains(hdr.Get("WWW-Authenticate"), "invalid_token") {
		t.Fatalf("invalid token: %d %v", code, hdr)
	}

	// Revoked tokens stop working at once.
	code, body = admin.do("DELETE", "/api/v1/tokens/"+tokenID, nil)
	expect(t, "revoke", code, 204, body)
	if code, _, _ := bearer(t, srv.URL, secret, "GET", "/api/v1/users", ""); code != 401 {
		t.Fatalf("revoked token: %d", code)
	}

	// Service accounts: no roles by default, tokens only, disabled → 401.
	code, body = admin.do("POST", "/api/v1/service-accounts", map[string]any{"name": "Nightly ETL"})
	expect(t, "create service account", code, 201, body)
	saID := body["id"].(string)
	code, body = admin.do("POST", "/api/v1/service-accounts/"+saID+"/tokens", map[string]any{"name": "etl"})
	expect(t, "service account token", code, 201, body)
	saToken := body["token"].(string)
	code, _, b = bearer(t, srv.URL, saToken, "GET", "/api/v1/auth/session", "")
	if code != 200 || !strings.Contains(string(b), `"service_account"`) || !strings.Contains(string(b), `"api_token"`) {
		t.Fatalf("service account session: %d %s", code, b)
	}
	if code, _, _ := bearer(t, srv.URL, saToken, "GET", "/api/v1/users", ""); code != 403 {
		t.Fatalf("service account without roles on users: %d", code)
	}
	code, body = admin.do("POST", "/api/v1/auth/login", map[string]any{"email": "sa-" + saID + "@service-accounts.invalid", "password": "anything-at-all"})
	expect(t, "service account password sign-in", code, 401, body)
	var listed int
	_ = a.DB.QueryRow(t.Context(), `SELECT count(*) FROM users WHERE kind = 'service_account'`).Scan(&listed)
	if listed != 1 {
		t.Fatalf("service accounts: %d", listed)
	}

	code, body = admin.do("PATCH", "/api/v1/service-accounts/"+saID, map[string]any{"disabled": true})
	expect(t, "disable service account", code, 200, body)
	if code, _, _ := bearer(t, srv.URL, saToken, "GET", "/api/v1/auth/session", ""); code != 401 {
		t.Fatalf("token of disabled service account: %d", code)
	}
	code, body = admin.do("PATCH", "/api/v1/service-accounts/"+saID, map[string]any{"disabled": false})
	expect(t, "enable service account", code, 200, body)
	if body["disabled"] != false {
		t.Fatalf("enabled service account: %v", body)
	}
	code, body = admin.do("DELETE", "/api/v1/service-accounts/"+saID, nil)
	expect(t, "delete service account", code, 204, body)
	if code, _, _ := bearer(t, srv.URL, saToken, "GET", "/api/v1/auth/session", ""); code != 401 {
		t.Fatalf("token of deleted service account: %d", code)
	}

	// Lists show a token's scopes.
	_, _, b = bearer(t, srv.URL, scoped, "GET", "/api/v1/tokens", "")
	var list []map[string]any
	_ = json.Unmarshal(b, &list)
	if len(list) != 1 || list[0]["scopes"] == nil {
		t.Fatalf("token list: %s", b)
	}

	for _, action := range []string{"auth.token.create", "auth.token.use", "auth.token.revoke", "auth.service_account.create", "auth.service_account.delete"} {
		var n int
		if err := a.DB.QueryRow(t.Context(), `SELECT count(*) FROM audit_events WHERE action = $1`, action).Scan(&n); err != nil || n == 0 {
			t.Errorf("no %s audit event (%v)", action, err)
		}
	}
	var leaked int
	_ = a.DB.QueryRow(t.Context(), `SELECT count(*) FROM audit_events WHERE details::text LIKE '%kpv_%'`).Scan(&leaked)
	if leaked != 0 {
		t.Fatal("token secret in the audit log")
	}
}
