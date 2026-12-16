// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/AxelBroberg/kpivia/internal/platform/config"
	"github.com/AxelBroberg/kpivia/internal/sso/ssotest"
)

const (
	embedTenant   = "0b5a6b0c-3d9e-4b8e-9a39-1f4b6b8f2a11"
	embedAudience = "api://bi.example.com/7c1f2b0e-5c43-4f36-8a2a-3b2f6d6e9c10"
	embedOID      = "9f1c2a3b-4d5e-4f60-8a71-b2c3d4e5f607"
)

type embedEnv struct {
	*ssoEnv
	idp *ssotest.Provider
}

// newEmbedEnv starts an app with embedding configured and one Entra-shaped
// provider that provisions people with the viewer role.
func newEmbedEnv(t *testing.T, over map[string]any) *embedEnv {
	t.Helper()
	a, srv := newAuthApp(t, func(c *config.Config) {
		c.HTTP.EmbedFrameAncestors = []string{"https://contoso.sharepoint.com"}
		c.Embed.MicrosoftAudiences = []string{embedAudience}
	})
	idp := ssotest.NewEntra(t, embedTenant)
	admin := newClient(t, srv)
	code, body := admin.do("POST", "/api/v1/auth/setup", map[string]any{"email": "ada@example.com", "displayName": "Ada", "password": ssoPW})
	expect(t, "setup", code, 201, body)
	e := &embedEnv{ssoEnv: &ssoEnv{t: t, a: a, srv: srv, idp: idp, admin: admin}, idp: idp}
	b := map[string]any{
		"name": "Entra", "issuerUrl": idp.URL, "clientId": idp.ClientID, "clientSecret": idp.Secret,
		"enabled": true, "jitProvisioning": true, "defaultRole": "viewer",
		"groupRoleMappings": []map[string]string{{"group": "analysts-oid", "role": "analyst"}},
	}
	for k, v := range over {
		b[k] = v
	}
	code, body = admin.do("POST", "/api/v1/settings/sso/providers", b)
	expect(t, "create provider", code, 201, body)
	e.provider = body["id"].(string)
	return e
}

// claims are those of a valid delegated v2.0 access token for the person.
func (e *embedEnv) claims(email string, over map[string]any) map[string]any {
	now := time.Now()
	c := map[string]any{
		"iss": e.idp.URL, "aud": embedAudience, "tid": embedTenant, "oid": embedOID, "ver": "2.0",
		"sub": "pairwise-for-teams", "scp": "access_as_user", "name": "Grace Hopper",
		"preferred_username": email, "email": email, "xms_edov": true,
		"iat": now.Unix(), "nbf": now.Unix(), "exp": now.Add(time.Hour).Unix(),
	}
	for k, v := range over {
		if v == nil {
			delete(c, k)
		} else {
			c[k] = v
		}
	}
	return c
}

func (e *embedEnv) exchange(token string, hdr ...string) (int, map[string]any) {
	e.t.Helper()
	return newClient(e.t, e.srv).do("POST", "/api/v1/embed/microsoft/session", map[string]any{"accessToken": token}, hdr...)
}

// as calls the API with an embed session as a bearer token.
func (e *embedEnv) as(token, method, path string, body any) (int, map[string]any) {
	e.t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, _ := http.NewRequestWithContext(e.t.Context(), method, e.srv.URL+path, rd)
	req.Header.Set("Authorization", "Bearer "+token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	var m map[string]any
	b, _ := io.ReadAll(resp.Body)
	_ = json.Unmarshal(b, &m)
	return resp.StatusCode, m
}

func TestIntegrationEmbedExchange(t *testing.T) {
	e := newEmbedEnv(t, nil)

	code, body := newClient(t, e.srv).do("GET", "/api/v1/embed/config", nil)
	expect(t, "config", code, 200, body)
	if body["microsoft"] != true || len(body["hostOrigins"].([]any)) != 1 {
		t.Fatalf("config = %v", body)
	}

	// A valid token: the person is provisioned and gets a scoped session.
	code, body = e.exchange(e.idp.SignClaims(e.claims("grace@example.com", nil), ssotest.NoFault))
	expect(t, "exchange", code, 200, body)
	tok := body["token"].(string)
	if len(tok) < 20 || tok[:4] != "kpv_" || body["displayName"] != "Grace Hopper" {
		t.Fatalf("session = %v", body)
	}
	scopes := body["scopes"].([]any)
	if len(scopes) != 3 {
		t.Fatalf("scopes = %v", scopes)
	}
	if roles := e.roles("grace@example.com"); !slices.Equal(roles, []string{"viewer"}) {
		t.Errorf("roles = %v", roles)
	}
	if n := e.count(`SELECT count(*) FROM api_tokens WHERE kind = 'embed' AND token_hash = sha256($1::bytea)`, []byte(tok)); n != 1 {
		t.Errorf("embed token rows = %d", n)
	}
	if n := e.count(`SELECT count(*) FROM api_tokens WHERE kind = 'embed' AND expires_at > now() + interval '16 minutes'`); n != 0 {
		t.Error("embed session lives longer than 15 minutes")
	}
	if e.audited("auth.embed.session.create", "success") != 1 {
		t.Error("session creation not audited")
	}

	// The session acts as the viewer, never as the administrator.
	code, body = e.as(tok, "GET", "/api/v1/auth/session", nil)
	expect(t, "session", code, 200, body)
	if u, _ := body["user"].(map[string]any); u["email"] != "grace@example.com" {
		t.Fatalf("session user = %v", body)
	}
	// It can read content...
	code, body = e.as(tok, "GET", "/api/v1/collections", nil)
	expect(t, "read content", code, 200, body)
	// ...and nothing else: no creating, no admin, no minting tokens.
	for _, c := range []struct{ method, path string }{
		{"POST", "/api/v1/dashboards"}, {"GET", "/api/v1/users"}, {"GET", "/api/v1/settings/sso/providers"},
		{"POST", "/api/v1/tokens"}, {"GET", "/api/v1/audit/events"}, {"POST", "/api/v1/embed/microsoft/session"},
	} {
		code, body = e.as(tok, c.method, c.path, map[string]any{"name": "x", "accessToken": "x"})
		if code != 403 && code != 401 && code != 400 && code != 422 {
			t.Errorf("%s %s with an embed session: %d %v", c.method, c.path, code, body)
		}
		if code == 200 || code == 201 {
			t.Errorf("%s %s succeeded with an embed session", c.method, c.path)
		}
	}
	code, body = e.as(tok, "POST", "/api/v1/dashboards", map[string]any{"name": "x"})
	expect(t, "create dashboard", code, 403, body)
	code, body = e.as(tok, "POST", "/api/v1/tokens", map[string]any{"name": "x"})
	if code != 403 {
		t.Errorf("embed session minted a token: %d %v", code, body)
	}

	// Embed sessions are not in the person's token list.
	if n := e.count(`SELECT count(*) FROM api_tokens WHERE kind = 'api'`); n != 0 {
		t.Errorf("api tokens = %d", n)
	}

	// Stale cookies and a missing CSRF header do not matter: the token is the credential.
	c := newClient(t, e.srv)
	code, body = c.do("POST", "/api/v1/auth/login", map[string]any{"email": "ada@example.com", "password": ssoPW})
	expect(t, "admin login", code, 200, body)
	c.csrf = ""
	code, body = c.do("POST", "/api/v1/embed/microsoft/session", map[string]any{"accessToken": e.idp.SignClaims(e.claims("grace@example.com", nil), ssotest.NoFault)})
	expect(t, "exchange with a session cookie", code, 200, body)
	if code, body = e.as(body["token"].(string), "GET", "/api/v1/auth/session", nil); code != 200 || body["user"].(map[string]any)["email"] != "grace@example.com" {
		t.Errorf("session cookie leaked into the embed session: %v", body)
	}

	// A disabled person's session stops working.
	var userID string
	if err := e.a.DB.QueryRow(t.Context(), `SELECT id FROM users WHERE email = 'grace@example.com'`).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	code, body = e.admin.do("PATCH", "/api/v1/users/"+userID, map[string]any{"disabled": true})
	expect(t, "disable", code, 200, body)
	if code, _ = e.as(tok, "GET", "/api/v1/auth/session", nil); code != 401 {
		t.Errorf("disabled user's embed session: %d", code)
	}
	code, body = e.exchange(e.idp.SignClaims(e.claims("grace@example.com", nil), ssotest.NoFault))
	expect(t, "exchange for disabled user", code, 401, body)
}

func TestIntegrationEmbedBadTokens(t *testing.T) {
	e := newEmbedEnv(t, nil)
	sign := func(over map[string]any, f ssotest.Fault) string {
		return e.idp.SignClaims(e.claims("grace@example.com", over), f)
	}
	past := time.Now().Add(-2 * time.Hour)
	bad := map[string]string{
		"wrong audience":     sign(map[string]any{"aud": "api://someone-else"}, ""),
		"other tenant":       sign(map[string]any{"tid": "11111111-2222-4333-8444-555555555555"}, ""),
		"no tenant":          sign(map[string]any{"tid": nil}, ""),
		"v1 token":           sign(map[string]any{"ver": "1.0"}, ""),
		"no scope":           sign(map[string]any{"scp": nil}, ""),
		"other scope":        sign(map[string]any{"scp": "user_impersonation"}, ""),
		"app only":           sign(map[string]any{"scp": nil, "roles": []string{"Kpivia.Read"}, "idtyp": "app"}, ""),
		"no oid":             sign(map[string]any{"oid": nil}, ""),
		"oid not a guid":     sign(map[string]any{"oid": "admin"}, ""),
		"expired":            sign(map[string]any{"iat": past.Unix(), "nbf": past.Unix(), "exp": past.Add(time.Hour).Unix()}, ""),
		"not yet valid":      sign(map[string]any{"nbf": time.Now().Add(time.Hour).Unix(), "exp": time.Now().Add(2 * time.Hour).Unix()}, ""),
		"wrong signature":    sign(nil, ssotest.WrongSignature),
		"unknown issuer":     sign(map[string]any{"iss": "https://login.microsoftonline.com/" + embedTenant + "/v2.0"}, ""),
		"no email":           sign(map[string]any{"email": nil, "preferred_username": "no-at-sign"}, ""),
		"not a jwt":          "not-a-token",
		"empty":              "",
		"alg none":           b64json(map[string]any{"alg": "none"}) + "." + b64json(map[string]any{"iss": e.idp.URL}) + ".",
		"too long":           string(bytes.Repeat([]byte("a"), 20000)),
		"issuer but no keys": b64json(map[string]any{"alg": "RS256"}) + "." + b64json(map[string]any{"iss": e.idp.URL}) + ".c2ln",
	}
	for name, tok := range bad {
		code, body := e.exchange(tok)
		if code != 401 && code != 400 {
			t.Errorf("%s: status %d (%v), want 401", name, code, body)
		}
		if s, _ := body["token"].(string); s != "" {
			t.Errorf("%s: got a session", name)
		}
	}
	if n := e.count(`SELECT count(*) FROM api_tokens`); n != 0 {
		t.Errorf("%d tokens minted from bad tokens", n)
	}
	if n := e.count(`SELECT count(*) FROM users WHERE email = 'grace@example.com'`); n != 0 {
		t.Error("a bad token provisioned a user")
	}
	if e.audited("auth.embed.session.failed", "failure") < 10 {
		t.Error("failures not audited")
	}
	// The audit log names reasons, never tokens.
	if n := e.count(`SELECT count(*) FROM audit_events WHERE action = 'auth.embed.session.failed' AND details::text LIKE '%eyJ%'`); n != 0 {
		t.Error("token material in the audit log")
	}

	// Disabled provider: the tenant is no longer allowed.
	code, body := e.admin.do("GET", "/api/v1/settings/sso/providers/"+e.provider, nil)
	expect(t, "get provider", code, 200, body)
	body["enabled"] = false
	delete(body, "id")
	code, body2 := e.admin.do("PUT", "/api/v1/settings/sso/providers/"+e.provider, body)
	expect(t, "disable provider", code, 200, body2)
	if code, _ = e.exchange(sign(nil, "")); code != 401 {
		t.Errorf("exchange through a disabled provider: %d", code)
	}
}

func b64json(v any) string {
	b, _ := json.Marshal(v)
	return base64URL(b)
}

func TestIntegrationEmbedLinkingAndRoles(t *testing.T) {
	e := newEmbedEnv(t, map[string]any{"jitProvisioning": false})
	local := "grace@example.com"
	e.localUser(local)

	// Nobody vouches for the address (no xms_edov, no SCIM): no linking.
	code, body := e.exchange(e.idp.SignClaims(e.claims(local, map[string]any{"xms_edov": nil}), ssotest.NoFault))
	expect(t, "unverified email", code, 401, body)
	// Another person's address in a token of the same tenant is not enough either way.
	code, body = e.exchange(e.idp.SignClaims(e.claims("nobody@example.com", nil), ssotest.NoFault))
	expect(t, "no account and no JIT", code, 401, body)

	// Verified by the domain owner: linked to the existing account.
	code, body = e.exchange(e.idp.SignClaims(e.claims(local, map[string]any{"groups": []string{"analysts-oid"}}), ssotest.NoFault))
	expect(t, "linked", code, 200, body)
	if roles := e.roles(local); !slices.Equal(roles, []string{"analyst"}) {
		t.Errorf("roles after group mapping = %v", roles)
	}
	subject := "entra:" + embedTenant + ":" + embedOID
	if n := e.count(`SELECT count(*) FROM sso_identities WHERE subject = $1`, subject); n != 1 {
		t.Errorf("identity rows = %d", n)
	}

	// Identity is pinned to the object ID: a different person with the same email
	// claim (changed in the directory) does not take over the account.
	other := "0d6e7f80-91a2-4b3c-8d4e-5f6071829304"
	code, body = e.exchange(e.idp.SignClaims(e.claims(local, map[string]any{"oid": other, "xms_edov": nil}), ssotest.NoFault))
	expect(t, "other oid, unverified", code, 401, body)

	// A token without groups (or with the overage reference) leaves roles alone.
	code, body = e.exchange(e.idp.SignClaims(e.claims(local, nil), ssotest.NoFault))
	expect(t, "no groups claim", code, 200, body)
	code, body = e.exchange(e.idp.SignClaims(e.claims(local, map[string]any{
		"_claim_names":   map[string]string{"groups": "src1"},
		"_claim_sources": map[string]any{"src1": map[string]string{"endpoint": "https://graph.windows.net/x/users/y/getMemberObjects"}},
	}), ssotest.NoFault))
	expect(t, "groups overage", code, 200, body)
	if roles := e.roles(local); !slices.Equal(roles, []string{"analyst"}) {
		t.Errorf("roles lost without a groups claim: %v", roles)
	}
	// An explicit groups claim without the mapped group removes the synced role.
	code, body = e.exchange(e.idp.SignClaims(e.claims(local, map[string]any{"groups": []string{"other"}}), ssotest.NoFault))
	expect(t, "other groups", code, 200, body)
	if roles := e.roles(local); slices.Contains(roles, "analyst") {
		t.Errorf("synced role kept after leaving the group: %v", roles)
	}
}

func TestIntegrationEmbedDisabledWithoutConfig(t *testing.T) {
	_, srv := newAuthApp(t, nil)
	c := newClient(t, srv)
	code, body := c.do("GET", "/api/v1/embed/config", nil)
	expect(t, "config", code, 200, body)
	if body["microsoft"] != false {
		t.Fatalf("config = %v", body)
	}
	code, body = c.do("POST", "/api/v1/embed/microsoft/session", map[string]any{"accessToken": "x"})
	expect(t, "exchange unconfigured", code, 422, body)
}

func base64URL(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }
