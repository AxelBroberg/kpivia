// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"crypto/hmac"
	"crypto/sha1" //nolint:gosec // RFC 6238 test helper
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

func totpNow(t *testing.T, secretB32 string, offset int64) string {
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
	return fmt.Sprintf("%06d", (binary.BigEndian.Uint32(sum[o:o+4])&0x7fffffff)%1000000)
}

func TestIntegrationMFAOverHTTP(t *testing.T) {
	a, srv := newAuthApp(t, nil)
	const pw = "glacier-trumpet-velvet"
	ada := newClient(t, srv)
	code, body := ada.do("POST", "/api/v1/auth/setup", map[string]any{"email": "ada@example.com", "displayName": "Ada", "password": pw})
	expect(t, "setup", code, 201, body)

	// Authenticator app: start, confirm, recovery codes.
	code, body = ada.do("POST", "/api/v1/auth/mfa/totp/start", nil)
	expect(t, "start", code, 200, body)
	secret, _ := body["secret"].(string)
	if !strings.HasPrefix(body["uri"].(string), "otpauth://totp/") || secret == "" {
		t.Fatalf("enrolment %v", body)
	}
	var raw string
	if err := a.DB.QueryRow(t.Context(), `SELECT encode(secret, 'escape') FROM user_totp`).Scan(&raw); err != nil || strings.Contains(raw, secret) {
		t.Fatalf("secret stored in clear: %v", err)
	}
	code, body = ada.do("POST", "/api/v1/auth/mfa/totp/confirm", map[string]any{"code": "000000"})
	expect(t, "wrong confirm", code, 422, body)
	code, body = ada.do("POST", "/api/v1/auth/mfa/totp/confirm", map[string]any{"code": totpNow(t, secret, 0)})
	expect(t, "confirm", code, 200, body)
	recovery, _ := body["recoveryCodes"].([]any)
	if len(recovery) != 10 {
		t.Fatalf("recovery codes %v", body)
	}
	code, body = ada.do("GET", "/api/v1/auth/mfa", nil)
	expect(t, "status", code, 200, body)
	if body["totpEnabled"] != true || body["recoveryCodesRemaining"] != float64(10) {
		t.Fatalf("status %v", body)
	}

	// Sign in again: the password alone gives no session.
	d := newClient(t, srv)
	code, body = d.do("POST", "/api/v1/auth/login", map[string]any{"email": "ada@example.com", "password": pw})
	expect(t, "login", code, 200, body)
	if body["mfaRequired"] != true || body["csrfToken"] != nil || body["challengeToken"] == nil {
		t.Fatalf("login body %v", body)
	}
	methods := fmt.Sprint(body["methods"])
	if methods != "[totp recovery]" {
		t.Fatalf("methods %s", methods)
	}
	code, body2 := d.do("GET", "/api/v1/auth/session", nil)
	expect(t, "no session yet", code, 401, body2)
	tok := body["challengeToken"].(string)
	code, body = d.do("POST", "/api/v1/auth/mfa/verify", map[string]any{"challengeToken": tok, "method": "totp", "code": "111111"})
	expect(t, "wrong code", code, 401, body)
	if body["code"] != "invalid_mfa" {
		t.Fatalf("code %v", body)
	}
	code, body = d.do("POST", "/api/v1/auth/mfa/verify", map[string]any{"challengeToken": tok, "method": "recovery", "code": recovery[0]})
	expect(t, "recovery code", code, 200, body)
	if body["authMethod"] != "mfa" {
		t.Fatalf("session %v", body)
	}
	code, body = d.do("GET", "/api/v1/auth/session", nil)
	expect(t, "session", code, 200, body)
	code, body = newClient(t, srv).do("POST", "/api/v1/auth/mfa/verify", map[string]any{"challengeToken": tok, "method": "recovery", "code": recovery[0]})
	expect(t, "challenge reuse", code, 401, body)

	// Policy: everyone must enrol; a new user gets an enrolment-only session.
	code, body = d.do("PUT", "/api/v1/settings/mfa", map[string]any{"required": "sometimes"})
	expect(t, "invalid policy", code, 422, body)
	code, body = d.do("PUT", "/api/v1/settings/mfa", map[string]any{"required": "all"})
	expect(t, "set policy", code, 200, body)
	code, body = d.do("POST", "/api/v1/users", map[string]any{"email": "grace@example.com", "displayName": "Grace"})
	expect(t, "invite", code, 201, body)
	link := body["url"].(string)
	grace := newClient(t, srv)
	code, body = grace.do("POST", "/api/v1/auth/invite/accept", map[string]any{"token": link[strings.Index(link, "=")+1:], "displayName": "Grace", "password": pw})
	expect(t, "accept", code, 201, body)
	if body["mfaEnrolmentRequired"] != true {
		t.Fatalf("session %v", body)
	}
	for _, path := range []string{"/api/v1/tokens", "/api/v1/users", "/api/v1/auth/sessions", "/api/v1/datasources"} {
		code, body = grace.do("GET", path, nil)
		expect(t, "restricted "+path, code, 403, body)
		if body["code"] != "mfa_enrolment_required" {
			t.Fatalf("%s: %v", path, body)
		}
	}
	code, body = grace.do("GET", "/api/v1/auth/mfa", nil)
	expect(t, "status while restricted", code, 200, body)
	if body["enrolmentRequired"] != true {
		t.Fatalf("status %v", body)
	}
	code, body = grace.do("GET", "/api/v1/auth/session", nil)
	expect(t, "session while restricted", code, 200, body)
	code, body = grace.do("PUT", "/api/v1/settings/mfa", map[string]any{"required": "off"})
	expect(t, "restricted and unprivileged", code, 403, body)
	code, body = grace.do("POST", "/api/v1/auth/mfa/totp/start", nil)
	expect(t, "grace start", code, 200, body)
	code, body = grace.do("POST", "/api/v1/auth/mfa/totp/confirm", map[string]any{"code": totpNow(t, body["secret"].(string), 0)})
	expect(t, "grace confirm", code, 200, body)
	code, body = grace.do("GET", "/api/v1/tokens", nil)
	expect(t, "released after enrolment", code, 200, body)
	code, body = grace.do("DELETE", "/api/v1/users/"+uuidOf(t, a, "ada@example.com")+"/mfa", nil)
	expect(t, "reset needs users.manage", code, 403, body)

	// Admin resets Grace's MFA (lost device); her sessions end.
	code, body = d.do("GET", "/api/v1/users", nil)
	expect(t, "users", code, 200, body)
	code, body = d.do("DELETE", "/api/v1/users/"+uuidOf(t, a, "grace@example.com")+"/mfa", nil)
	expect(t, "reset", code, 204, body)
	code, body = grace.do("GET", "/api/v1/auth/session", nil)
	expect(t, "grace session ended", code, 401, body)
	code, body = d.do("DELETE", "/api/v1/users/"+uuidOf(t, a, "ada@example.com")+"/mfa", nil)
	expect(t, "reset own", code, 409, body)

	var actions []string
	rows, err := a.DB.Query(t.Context(), `SELECT DISTINCT action FROM audit_events WHERE action LIKE 'auth.mfa.%' OR action LIKE 'auth.settings.%'`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var s string
		_ = rows.Scan(&s)
		actions = append(actions, s)
	}
	rows.Close()
	for _, want := range []string{"auth.mfa.enrol", "auth.mfa.verify", "auth.mfa.recovery_used", "auth.mfa.reset", "auth.settings.update"} {
		if !slices.Contains(actions, want) {
			t.Errorf("no %s audit event (have %v)", want, actions)
		}
	}
	var leaked int
	if err := a.DB.QueryRow(t.Context(), `SELECT count(*) FROM audit_events WHERE details::text LIKE '%'||$1||'%' OR details::text LIKE '%'||$2||'%'`, secret, recovery[0]).Scan(&leaked); err != nil || leaked != 0 {
		t.Fatalf("secret or recovery code in audit details: %d %v", leaked, err)
	}
	found := false
	for _, f := range EncryptedFields() {
		found = found || (f.Table == "user_totp" && f.Column == "secret")
	}
	if !found {
		t.Fatal("user_totp.secret is not registered for key rotation")
	}
}

func uuidOf(t *testing.T, a *App, email string) string {
	t.Helper()
	var id string
	if err := a.DB.QueryRow(t.Context(), `SELECT id::text FROM users WHERE email = $1`, email).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}
