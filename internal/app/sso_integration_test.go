// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/AxelBroberg/kpivia/internal/authz"
	"github.com/AxelBroberg/kpivia/internal/platform/config"
	"github.com/AxelBroberg/kpivia/internal/sso/samltest"
	"github.com/AxelBroberg/kpivia/internal/sso/ssotest"
)

// publicBase is KPIVIA_PUBLIC_URL of the test apps; the fake provider sends
// browsers there, and the tests point them at the httptest server instead.
const publicBase = "http://localhost:8080"

const ssoPW = "glacier-trumpet-velvet"

// browser follows the single sign-on redirects by hand, like a person's
// browser with its own cookie jar.
type browser struct {
	t   *testing.T
	srv *httptest.Server
	idp *ssotest.Provider
	h   *http.Client
}

func newBrowser(t *testing.T, srv *httptest.Server, idp *ssotest.Provider) *browser {
	jar, _ := cookiejar.New(nil)
	return &browser{t: t, srv: srv, idp: idp, h: &http.Client{
		Jar:           jar,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

func (b *browser) get(rawurl string) *http.Response {
	b.t.Helper()
	req, _ := http.NewRequestWithContext(b.t.Context(), http.MethodGet, rawurl, nil)
	resp, err := b.h.Do(req)
	if err != nil {
		b.t.Fatal(err)
	}
	_ = resp.Body.Close()
	return resp
}

// begin starts a sign-in and lets the provider approve it; it returns the
// callback URL (on the test server) the browser would be sent to, or the
// /login location if the start already failed.
func (b *browser) begin(providerID, redirect string) string {
	b.t.Helper()
	start := b.get(b.srv.URL + "/api/v1/auth/sso/" + providerID + "/start?redirect=" + url.QueryEscape(redirect))
	if start.StatusCode != http.StatusFound {
		b.t.Fatalf("start: status %d", start.StatusCode)
	}
	loc := start.Header.Get("Location")
	if strings.HasPrefix(loc, "/login") {
		return loc
	}
	if !strings.HasPrefix(loc, b.idp.URL+"/authorize?") {
		b.t.Fatalf("start redirects to %q", loc)
	}
	// The provider has no cookies of ours: ask it without the jar.
	req, _ := http.NewRequestWithContext(b.t.Context(), http.MethodGet, loc, nil)
	resp, err := (&http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}).Do(req)
	if err != nil {
		b.t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusFound {
		b.t.Fatalf("authorize: status %d", resp.StatusCode)
	}
	cb := resp.Header.Get("Location")
	if !strings.HasPrefix(cb, publicBase+"/api/v1/auth/sso/callback?") {
		b.t.Fatalf("provider redirects to %q", cb)
	}
	return b.srv.URL + strings.TrimPrefix(cb, publicBase)
}

// callback visits the callback URL and returns where it redirects.
func (b *browser) callback(cb string) string {
	b.t.Helper()
	resp := b.get(cb)
	if resp.StatusCode != http.StatusFound {
		b.t.Fatalf("callback: status %d", resp.StatusCode)
	}
	return resp.Header.Get("Location")
}

func (b *browser) login(providerID, redirect string) string {
	b.t.Helper()
	cb := b.begin(providerID, redirect)
	if strings.HasPrefix(cb, "/login") {
		return cb
	}
	return b.callback(cb)
}

func (b *browser) api() *client { return &client{t: b.t, base: b.srv.URL, http: b.h} }

type ssoEnv struct {
	t     *testing.T
	a     *App
	srv   *httptest.Server
	idp   *ssotest.Provider
	admin *client
	// provider is the id of the provider created by newSSOEnv.
	provider string
}

func newSSOEnv(t *testing.T) *ssoEnv {
	t.Helper()
	a, srv := newAuthApp(t, nil)
	idp := ssotest.New(t)
	idp.RegisterRedirect(publicBase + "/api/v1/auth/sso/callback")
	admin := newClient(t, srv)
	code, body := admin.do("POST", "/api/v1/auth/setup", map[string]any{"email": "ada@example.com", "displayName": "Ada", "password": ssoPW})
	expect(t, "setup", code, 201, body)
	e := &ssoEnv{t: t, a: a, srv: srv, idp: idp, admin: admin}
	e.provider = e.createProvider(map[string]any{})
	return e
}

// providerBody returns the settings of the standard test provider with
// overrides applied.
func (e *ssoEnv) providerBody(over map[string]any) map[string]any {
	b := map[string]any{
		"name": "Test IdP", "issuerUrl": e.idp.URL, "clientId": e.idp.ClientID, "clientSecret": e.idp.Secret,
		"enabled": true, "jitProvisioning": true, "defaultRole": "viewer",
		"groupRoleMappings": []map[string]string{{"group": "analysts", "role": "analyst"}, {"group": "editors", "role": "editor"}},
	}
	for k, v := range over {
		b[k] = v
	}
	return b
}

func (e *ssoEnv) createProvider(over map[string]any) string {
	e.t.Helper()
	code, body := e.admin.do("POST", "/api/v1/settings/sso/providers", e.providerBody(over))
	expect(e.t, "create provider", code, 201, body)
	return body["id"].(string)
}

func (e *ssoEnv) updateProvider(over map[string]any) {
	e.t.Helper()
	b := e.providerBody(over)
	delete(b, "clientSecret") // keep the stored one
	code, body := e.admin.do("PUT", "/api/v1/settings/sso/providers/"+e.provider, b)
	expect(e.t, "update provider", code, 200, body)
}

func (e *ssoEnv) roles(email string) []string {
	e.t.Helper()
	rows, err := e.a.DB.Query(e.t.Context(), `SELECT r.key FROM role_assignments a JOIN roles r ON r.id = a.role_id
		JOIN users u ON u.id = a.principal_id WHERE a.principal_type = 'user' AND u.email = $1 ORDER BY r.key`, email)
	if err != nil {
		e.t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var k string
		_ = rows.Scan(&k)
		out = append(out, k)
	}
	return out
}

func (e *ssoEnv) count(query string, args ...any) int {
	e.t.Helper()
	var n int
	if err := e.a.DB.QueryRow(e.t.Context(), query, args...).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}

func (e *ssoEnv) audited(action, outcome string) int {
	return e.count(`SELECT count(*) FROM audit_events WHERE action = $1 AND outcome = $2`, action, outcome)
}

func (e *ssoEnv) auditReason(reason string) int {
	return e.count(`SELECT count(*) FROM audit_events WHERE action = 'auth.sso.login' AND outcome = 'failure' AND details::jsonb->>'reason' = $1`, reason)
}

func (e *ssoEnv) localUser(email string) {
	e.t.Helper()
	code, body := e.admin.do("POST", "/api/v1/users", map[string]any{"email": email, "displayName": "Local"})
	expect(e.t, "invite", code, 201, body)
	link := body["url"].(string)
	tok := link[strings.Index(link, "=")+1:]
	c := newClient(e.t, e.srv)
	code, body = c.do("POST", "/api/v1/auth/invite/accept", map[string]any{"token": tok, "displayName": "Local", "password": ssoPW})
	expect(e.t, "accept", code, 201, body)
}

func TestIntegrationSSOProviderAdmin(t *testing.T) {
	e := newSSOEnv(t)
	ctx := t.Context()

	code, body := e.admin.do("GET", "/api/v1/settings/sso/providers/"+e.provider, nil)
	expect(t, "get", code, 200, body)
	if body["secretSet"] != true || body["callbackUrl"] != publicBase+"/api/v1/auth/sso/callback" {
		t.Fatalf("provider %v", body)
	}
	if _, leaked := body["clientSecret"]; leaked {
		t.Fatal("client secret returned")
	}
	// The secret is encrypted at rest and registered for key rotation.
	var raw []byte
	if err := e.a.DB.QueryRow(ctx, `SELECT client_secret FROM oidc_providers WHERE id = $1`, e.provider).Scan(&raw); err != nil || strings.Contains(string(raw), e.idp.Secret) || len(raw) == 0 {
		t.Fatalf("secret stored in clear or missing: %v", err)
	}
	found := false
	for _, f := range EncryptedFields() {
		found = found || (f.Table == "oidc_providers" && f.Column == "client_secret")
	}
	if !found {
		t.Fatal("oidc_providers.client_secret is not registered for key rotation")
	}

	// Validation.
	for what, over := range map[string]map[string]any{
		"http issuer":       {"issuerUrl": "http://idp.example.com"},
		"issuer with query": {"issuerUrl": "https://idp.example.com/?x=1"},
		"unknown role":      {"defaultRole": "nope"},
		"admin as default":  {"defaultRole": "admin"},
		"unknown mapping":   {"groupRoleMappings": []map[string]string{{"group": "g", "role": "nope"}}},
		"blank name":        {"name": "  "},
		"scope with space":  {"scopes": []string{"a b"}},
	} {
		code, body = e.admin.do("POST", "/api/v1/settings/sso/providers", e.providerBody(over))
		if code != 422 {
			t.Errorf("%s: status %d %v", what, code, body)
		}
	}
	code, body = e.admin.do("POST", "/api/v1/settings/sso/providers", e.providerBody(nil))
	expect(t, "duplicate name", code, 409, body)

	// Discovery test: the saved provider, an unsaved issuer, and failures.
	code, body = e.admin.do("POST", "/api/v1/settings/sso/providers/"+e.provider+"/test", nil)
	expect(t, "test saved", code, 200, body)
	if body["ok"] != true || body["pkce"] != true {
		t.Fatalf("test %v", body)
	}
	code, body = e.admin.do("POST", "/api/v1/settings/sso/providers/test", map[string]any{"issuerUrl": e.idp.URL + "/nothing-here"})
	expect(t, "test wrong path", code, 200, body)
	if body["ok"] != false || body["code"] != "invalid_response" {
		t.Fatalf("test %v", body)
	}
	code, body = e.admin.do("POST", "/api/v1/settings/sso/providers/test", map[string]any{"issuerUrl": "http://127.0.0.1:1"})
	expect(t, "test refused", code, 200, body)
	if body["ok"] != false || body["code"] != "unreachable" {
		t.Fatalf("test %v", body)
	}
	code, body = e.admin.do("POST", "/api/v1/settings/sso/providers/test", map[string]any{"issuerUrl": "http://metadata.example.com"})
	expect(t, "test insecure", code, 200, body)
	if body["code"] != "invalid_url" {
		t.Fatalf("test %v", body)
	}
	// Link-local (cloud metadata) addresses are never dialled.
	code, body = e.admin.do("POST", "/api/v1/settings/sso/providers/test", map[string]any{"issuerUrl": "https://169.254.169.254/"})
	expect(t, "test metadata", code, 200, body)
	if body["ok"] != false || body["code"] != "unreachable" {
		t.Fatalf("test %v", body)
	}

	// Keeping the secret on update; replacing it changes the ciphertext.
	e.updateProvider(map[string]any{"name": "Renamed"})
	var raw2 []byte
	_ = e.a.DB.QueryRow(ctx, `SELECT client_secret FROM oidc_providers WHERE id = $1`, e.provider).Scan(&raw2)
	if string(raw2) != string(raw) {
		t.Fatal("update without clientSecret changed the stored secret")
	}
	code, body = e.admin.do("PUT", "/api/v1/settings/sso/providers/"+e.provider, e.providerBody(map[string]any{"name": "Renamed", "clientSecret": "another-secret"}))
	expect(t, "update secret", code, 200, body)
	_ = e.a.DB.QueryRow(ctx, `SELECT client_secret FROM oidc_providers WHERE id = $1`, e.provider).Scan(&raw2)
	if string(raw2) == string(raw) {
		t.Fatal("secret not replaced")
	}

	// Non-administrators cannot manage providers, but see the public list.
	e.localUser("grace@example.com")
	grace := newClient(t, e.srv)
	code, body = grace.do("POST", "/api/v1/auth/login", map[string]any{"email": "grace@example.com", "password": ssoPW})
	expect(t, "grace login", code, 200, body)
	code, body = grace.do("GET", "/api/v1/settings/sso/providers", nil)
	expect(t, "list as user", code, 403, body)
	code, body = grace.do("POST", "/api/v1/settings/sso/providers/"+e.provider+"/test", nil)
	expect(t, "test as user", code, 403, body)
	anon := newClient(t, e.srv)
	code, body = anon.do("GET", "/api/v1/auth/sso/providers", nil)
	expect(t, "public list", code, 200, body)
	items := body["items"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["name"] != "Renamed" || len(items[0].(map[string]any)) != 3 || items[0].(map[string]any)["kind"] != "oidc" || body["enforced"] != false {
		t.Fatalf("public list %v", body)
	}

	// Disabled providers vanish from the list; deleting removes identities.
	e.updateProvider(map[string]any{"name": "Renamed", "enabled": false})
	code, body = anon.do("GET", "/api/v1/auth/sso/providers", nil)
	expect(t, "public list disabled", code, 200, body)
	if len(body["items"].([]any)) != 0 {
		t.Fatalf("disabled provider listed %v", body)
	}
	code, body = e.admin.do("DELETE", "/api/v1/settings/sso/providers/"+e.provider, nil)
	expect(t, "delete", code, 204, body)
	code, body = e.admin.do("GET", "/api/v1/settings/sso/providers/"+e.provider, nil)
	expect(t, "get deleted", code, 404, body)

	for _, a := range []string{"auth.sso.provider.create", "auth.sso.provider.update", "auth.sso.provider.delete"} {
		if e.audited(a, "success") == 0 {
			t.Errorf("no %s audit event", a)
		}
	}
	if n := e.count(`SELECT count(*) FROM audit_events WHERE details::text LIKE '%'||$1||'%' OR details::text LIKE '%another-secret%'`, e.idp.Secret); n != 0 {
		t.Fatalf("client secret in audit details: %d", n)
	}
}

func TestIntegrationSSOLogin(t *testing.T) {
	e := newSSOEnv(t)
	b := newBrowser(t, e.srv, e.idp)

	// JIT: a first sign-in creates an account with the default role.
	e.idp.SetUser(ssotest.User{Subject: "bob-sub", Email: "Bob@Example.com", Name: "Bob Builder"})
	if loc := b.login(e.provider, "/dashboards"); loc != "/dashboards" {
		t.Fatalf("redirect %q", loc)
	}
	c := b.api()
	code, body := c.do("GET", "/api/v1/auth/session", nil)
	expect(t, "session", code, 200, body)
	if body["authMethod"] != "oidc" || body["user"].(map[string]any)["email"] != "bob@example.com" || body["user"].(map[string]any)["hasPassword"] != false {
		t.Fatalf("session %v", body)
	}
	if got := e.roles("bob@example.com"); !slices.Equal(got, []string{"viewer"}) {
		t.Fatalf("roles %v", got)
	}
	if e.audited("auth.sso.provision", "success") != 1 || e.audited("auth.sso.login", "success") != 1 {
		t.Fatal("provision/login not audited")
	}
	// Bob never became an administrator (not the first user).
	code, body = c.do("GET", "/api/v1/settings/sso", nil)
	expect(t, "bob settings", code, 403, body)

	// The second sign-in reuses the identity: no new user, no new provision.
	if loc := b.login(e.provider, "//evil.example.com"); loc != "/" {
		t.Fatalf("open redirect: %q", loc)
	}
	if e.count(`SELECT count(*) FROM users WHERE email = 'bob@example.com'`) != 1 || e.audited("auth.sso.provision", "success") != 1 {
		t.Fatal("second sign-in created another user")
	}
	if loc := b.login(e.provider, `/\evil.example.com`); loc != "/" {
		t.Fatalf("backslash redirect: %q", loc)
	}
	// Bob has no password and cannot use the password form.
	code, body = newClient(t, e.srv).do("POST", "/api/v1/auth/login", map[string]any{"email": "bob@example.com", "password": ssoPW})
	expect(t, "password login for sso user", code, 401, body)

	// No tokens, codes or claims in the audit log.
	for _, needle := range []string{"id_token", "access_token", "Bob Builder", "bob-sub", e.idp.Secret} {
		if n := e.count(`SELECT count(*) FROM audit_events WHERE details::text LIKE '%'||$1||'%'`, needle); n != 0 {
			t.Errorf("%q appears in %d audit events", needle, n)
		}
	}
}

func TestIntegrationSSOAccountLinking(t *testing.T) {
	e := newSSOEnv(t)
	e.localUser("grace@example.com")
	b := newBrowser(t, e.srv, e.idp)

	// An unverified email is never linked to the existing account.
	e.idp.SetUser(ssotest.User{Subject: "grace-sub", Email: "grace@example.com", Unverified: true})
	if loc := b.login(e.provider, "/"); loc != "/login?ssoError=email_unverified" {
		t.Fatalf("unverified: %q", loc)
	}
	e.updateProvider(map[string]any{"requireEmailVerified": false})
	if loc := b.login(e.provider, "/"); loc != "/login?ssoError=email_unverified" {
		t.Fatalf("unverified, not required: %q", loc)
	}
	if e.count(`SELECT count(*) FROM sso_identities`) != 0 {
		t.Fatal("identity created for an unverified address")
	}
	if e.auditReason("email_unverified") != 2 {
		t.Fatal("refusals not audited")
	}

	// With requireEmailVerified off, a new person may still be provisioned.
	e.idp.SetUser(ssotest.User{Subject: "carol-sub", Email: "carol@example.com", Unverified: true})
	if loc := b.login(e.provider, "/"); loc != "/" {
		t.Fatalf("provision with unverified email: %q", loc)
	}
	e.updateProvider(map[string]any{"requireEmailVerified": true})
	e.idp.SetUser(ssotest.User{Subject: "dave-sub", Email: "dave@example.com", Unverified: true})
	if loc := b.login(e.provider, "/"); loc != "/login?ssoError=email_unverified" {
		t.Fatalf("unverified, required: %q", loc)
	}

	// A verified email links to the existing local account (which keeps
	// its password).
	e.idp.SetUser(ssotest.User{Subject: "grace-sub", Email: "grace@example.com"})
	if loc := b.login(e.provider, "/"); loc != "/" {
		t.Fatalf("link: %q", loc)
	}
	if e.audited("auth.sso.link", "success") != 1 || e.count(`SELECT count(*) FROM sso_identities WHERE subject = 'grace-sub'`) != 1 {
		t.Fatal("link not recorded")
	}
	if got := e.roles("grace@example.com"); len(got) != 0 {
		// Linking grants nothing by itself; the default role is for new people.
		t.Fatalf("linked user got roles %v", got)
	}
	code, body := newClient(t, e.srv).do("POST", "/api/v1/auth/login", map[string]any{"email": "grace@example.com", "password": ssoPW})
	expect(t, "password login still works", code, 200, body)

	// The identity is what counts afterwards: a changed email does not matter.
	e.idp.SetUser(ssotest.User{Subject: "grace-sub", Email: "other@example.com", Unverified: true})
	if loc := b.login(e.provider, "/"); loc != "/" {
		t.Fatalf("known identity: %q", loc)
	}

	// JIT off: unknown people are refused.
	e.updateProvider(map[string]any{"jitProvisioning": false})
	e.idp.SetUser(ssotest.User{Subject: "erin-sub", Email: "erin@example.com"})
	if loc := b.login(e.provider, "/"); loc != "/login?ssoError=no_account" {
		t.Fatalf("jit off: %q", loc)
	}
	if e.count(`SELECT count(*) FROM users WHERE email = 'erin@example.com'`) != 0 {
		t.Fatal("user created with JIT off")
	}
	// No email at all.
	e.idp.SetUser(ssotest.User{Subject: "nomail-sub"})
	if loc := b.login(e.provider, "/"); loc != "/login?ssoError=no_email" {
		t.Fatalf("no email: %q", loc)
	}

	// Disabled users cannot sign in, linked or not.
	if _, err := e.a.DB.Exec(t.Context(), `UPDATE users SET status = 'disabled' WHERE email = 'grace@example.com'`); err != nil {
		t.Fatal(err)
	}
	e.idp.SetUser(ssotest.User{Subject: "grace-sub", Email: "grace@example.com"})
	if loc := b.login(e.provider, "/"); loc != "/login?ssoError=account_disabled" {
		t.Fatalf("disabled (linked): %q", loc)
	}
	if _, err := e.a.DB.Exec(t.Context(), `UPDATE users SET status = 'disabled' WHERE email = 'carol@example.com'`); err != nil {
		t.Fatal(err)
	}
	e.idp.SetUser(ssotest.User{Subject: "carol-sub", Email: "carol@example.com", Unverified: true})
	if loc := b.login(e.provider, "/"); loc != "/login?ssoError=account_disabled" {
		t.Fatalf("disabled (identity): %q", loc)
	}
	// Invited accounts are activated by a verified email.
	code, body = e.admin.do("POST", "/api/v1/users", map[string]any{"email": "ivan@example.com", "displayName": "Ivan"})
	expect(t, "invite", code, 201, body)
	e.idp.SetUser(ssotest.User{Subject: "ivan-sub", Email: "ivan@example.com"})
	if loc := b.login(e.provider, "/"); loc != "/" {
		t.Fatalf("invited: %q", loc)
	}
	if e.count(`SELECT count(*) FROM users WHERE email = 'ivan@example.com' AND status = 'active'`) != 1 {
		t.Fatal("invited user not activated")
	}
}

func TestIntegrationSSOBadTokens(t *testing.T) {
	e := newSSOEnv(t)
	b := newBrowser(t, e.srv, e.idp)
	e.idp.SetUser(ssotest.User{Subject: "mallory-sub", Email: "mallory@example.com"})
	for fault, want := range map[ssotest.Fault]string{
		ssotest.WrongNonce: "token_invalid", ssotest.WrongAudience: "token_invalid", ssotest.WrongIssuer: "token_invalid",
		ssotest.Expired: "token_invalid", ssotest.WrongSignature: "token_invalid", ssotest.NoIDToken: "token_invalid",
	} {
		e.idp.SetFault(fault)
		if loc := b.login(e.provider, "/"); loc != "/login?ssoError="+want {
			t.Errorf("%s: %q", fault, loc)
		}
	}
	e.idp.SetFault(ssotest.NoFault)
	if e.count(`SELECT count(*) FROM users WHERE email = 'mallory@example.com'`) != 0 || e.count(`SELECT count(*) FROM sessions`) != 1 {
		t.Fatal("a bad token created a user or session")
	}
	if e.auditReason("token_invalid") != 6 {
		t.Fatalf("failures audited %d times", e.auditReason("token_invalid"))
	}

	// A wrong client secret fails at the token endpoint.
	code, body := e.admin.do("PUT", "/api/v1/settings/sso/providers/"+e.provider, e.providerBody(map[string]any{"clientSecret": "wrong"}))
	expect(t, "wrong secret", code, 200, body)
	if loc := b.login(e.provider, "/"); loc != "/login?ssoError=exchange_failed" {
		t.Fatalf("wrong secret: %q", loc)
	}
	code, body = e.admin.do("PUT", "/api/v1/settings/sso/providers/"+e.provider, e.providerBody(nil))
	expect(t, "restore secret", code, 200, body)

	// State handling: tampered, replayed, from another browser, no cookie.
	cb := b.begin(e.provider, "/")
	u, _ := url.Parse(cb)
	q := u.Query()
	q.Set("state", q.Get("state")+"x")
	tampered := *u
	tampered.RawQuery = q.Encode()
	if loc := b.callback(tampered.String()); loc != "/login?ssoError=invalid_state" {
		t.Fatalf("tampered state: %q", loc)
	}
	// Any callback clears the cookie, so the login has to be started again.
	if loc := b.callback(cb); loc != "/login?ssoError=invalid_state" {
		t.Fatalf("after tampering: %q", loc)
	}
	cb = b.begin(e.provider, "/")
	// A callback without the cookie of the browser that started the login
	// (another browser) fails and leaves the login untouched.
	if loc := newBrowser(t, e.srv, e.idp).callback(cb); loc != "/login?ssoError=invalid_state" {
		t.Fatalf("other browser: %q", loc)
	}
	calls := e.idp.TokenCalls()
	if loc := b.callback(cb); loc != "/" {
		t.Fatalf("genuine callback: %q", loc)
	}
	if e.idp.TokenCalls() != calls+1 {
		t.Fatal("token endpoint not called")
	}
	// A login is single use.
	if loc := b.callback(cb); loc != "/login?ssoError=invalid_state" {
		t.Fatalf("replay: %q", loc)
	}
	// An error from the provider ends the login; its text is not echoed.
	cb = b.begin(e.provider, "/")
	u, _ = url.Parse(cb)
	q = u.Query()
	q.Del("code")
	q.Set("error", "access_denied")
	q.Set("error_description", "secret-detail")
	u.RawQuery = q.Encode()
	if loc := b.callback(u.String()); loc != "/login?ssoError=idp_error" {
		t.Fatalf("idp error: %q", loc)
	}
	// Unknown and disabled providers.
	if loc := b.login("01940000-0000-7000-8000-0000000000ff", "/"); loc != "/login?ssoError=sso_unavailable" {
		t.Fatalf("unknown provider: %q", loc)
	}
	e.updateProvider(map[string]any{"enabled": false})
	if loc := b.login(e.provider, "/"); loc != "/login?ssoError=sso_unavailable" {
		t.Fatalf("disabled provider: %q", loc)
	}
	// The state cookie is HttpOnly, SameSite=Lax and cleared by the callback.
	e.updateProvider(map[string]any{"enabled": true})
	resp := b.get(b.srv.URL + "/api/v1/auth/sso/" + e.provider + "/start")
	var ck *http.Cookie
	for _, c := range resp.Cookies() {
		if strings.HasSuffix(c.Name, "kpivia_sso") {
			ck = c
		}
	}
	if ck == nil || !ck.HttpOnly || ck.SameSite != http.SameSiteLaxMode || ck.Path != "/" || ck.MaxAge <= 0 {
		t.Fatalf("state cookie %+v", ck)
	}
}

func TestIntegrationSSORoleSync(t *testing.T) {
	e := newSSOEnv(t)
	b := newBrowser(t, e.srv, e.idp)
	const email = "sam@example.com"
	signIn := func(groups ...string) {
		t.Helper()
		e.idp.SetUser(ssotest.User{Subject: "sam-sub", Email: email, Groups: groups})
		if loc := b.login(e.provider, "/"); loc != "/" {
			t.Fatalf("sign-in: %q", loc)
		}
	}
	signIn("analysts")
	if got := e.roles(email); !slices.Equal(got, []string{"analyst", "viewer"}) {
		t.Fatalf("after analysts: %v", got)
	}
	signIn("analysts", "editors", "unmapped")
	if got := e.roles(email); !slices.Equal(got, []string{"analyst", "editor", "viewer"}) {
		t.Fatalf("after editors: %v", got)
	}
	// A role assigned by hand is not tracked, so leaving the group keeps it.
	var id string
	_ = e.a.DB.QueryRow(t.Context(), `SELECT id::text FROM users WHERE email = $1`, email).Scan(&id)
	code, body := e.admin.do("POST", "/api/v1/roles/auditor/assignments", map[string]any{"type": "user", "id": id})
	expect(t, "manual assignment", code, 204, body)

	signIn("editors")
	if got := e.roles(email); !slices.Equal(got, []string{"auditor", "editor", "viewer"}) {
		t.Fatalf("after leaving analysts: %v", got)
	}
	signIn()
	if got := e.roles(email); !slices.Equal(got, []string{"auditor", "viewer"}) {
		t.Fatalf("after leaving all groups: %v", got)
	}
	// A mapped role that was also assigned by hand survives losing the group.
	code, body = e.admin.do("POST", "/api/v1/roles/analyst/assignments", map[string]any{"type": "user", "id": id})
	expect(t, "manual analyst", code, 204, body)
	signIn("analysts")
	signIn()
	if got := e.roles(email); !slices.Equal(got, []string{"analyst", "auditor", "viewer"}) {
		t.Fatalf("manual analyst lost: %v", got)
	}
	if e.audited("auth.sso.roles.sync", "success") < 4 {
		t.Fatal("role sync not audited")
	}
	// The provider's group-to-admin mapping is explicit; without it nobody
	// becomes an administrator through SSO.
	signIn("admins", "admin")
	if got := e.roles(email); slices.Contains(got, "admin") {
		t.Fatalf("admin granted without a mapping: %v", got)
	}
	// Nested claim paths work (Keycloak realm roles).
	e.updateProvider(map[string]any{"groupsClaim": "realm_access.roles",
		"groupRoleMappings": []map[string]string{{"group": "bi-editors", "role": "editor"}}})
	e.idp.SetUser(ssotest.User{Subject: "sam-sub", Email: email, Extra: map[string]any{"realm_access": map[string]any{"roles": []string{"bi-editors"}}}})
	if loc := b.login(e.provider, "/"); loc != "/" {
		t.Fatal(loc)
	}
	if got := e.roles(email); !slices.Contains(got, "editor") {
		t.Fatalf("nested claim: %v", got)
	}
}

func TestIntegrationSSOEnforcementAndBreakGlass(t *testing.T) {
	e := newSSOEnv(t)
	e.localUser("grace@example.com")
	code, body := e.admin.do("GET", "/api/v1/settings/sso", nil)
	expect(t, "settings", code, 200, body)
	if body["enforce"] != false || body["available"] != true || body["callbackUrl"] != publicBase+"/api/v1/auth/sso/callback" {
		t.Fatalf("settings %v", body)
	}
	code, body = e.admin.do("PUT", "/api/v1/settings/sso", map[string]any{"enforce": true, "breakGlassEmails": []string{"not-an-email"}})
	expect(t, "bad break-glass", code, 422, body)
	code, body = e.admin.do("PUT", "/api/v1/settings/sso", map[string]any{"enforce": true, "breakGlassEmails": []string{" Ada@Example.com "}})
	expect(t, "enforce", code, 200, body)
	if body["enforce"] != true || len(body["breakGlassEmails"].([]any)) != 1 || body["breakGlassEmails"].([]any)[0] != "ada@example.com" {
		t.Fatalf("enforced %v", body)
	}

	anon := newClient(t, e.srv)
	code, body = anon.do("GET", "/api/v1/auth/sso/providers", nil)
	expect(t, "public list", code, 200, body)
	if body["enforced"] != true {
		t.Fatalf("list %v", body)
	}
	// Passwords are refused for everybody else, with the right password or not.
	for _, pw := range []string{ssoPW, "wrong"} {
		code, body = newClient(t, e.srv).do("POST", "/api/v1/auth/login", map[string]any{"email": "grace@example.com", "password": pw})
		expect(t, "enforced login", code, 403, body)
		if body["code"] != "sso_enforced" {
			t.Fatalf("login %v", body)
		}
	}
	code, body = newClient(t, e.srv).do("POST", "/api/v1/auth/login", map[string]any{"email": "nobody@example.com", "password": "x"})
	expect(t, "enforced login, unknown", code, 403, body)
	if e.audited("auth.login", "failure") < 3 {
		t.Fatal("refusals not audited")
	}
	// Break-glass: the listed administrator still signs in, and it is audited.
	ada := newClient(t, e.srv)
	code, body = ada.do("POST", "/api/v1/auth/login", map[string]any{"email": "ADA@example.com", "password": ssoPW})
	expect(t, "break-glass login", code, 200, body)
	if e.audited("auth.sso.break_glass", "success") != 1 {
		t.Fatal("break-glass use not audited")
	}
	// Invites cannot be accepted with a password either.
	code, body = e.admin.do("POST", "/api/v1/users", map[string]any{"email": "newbie@example.com", "displayName": "Newbie"})
	expect(t, "invite", code, 201, body)
	link := body["url"].(string)
	code, body = newClient(t, e.srv).do("POST", "/api/v1/auth/invite/accept", map[string]any{"token": link[strings.Index(link, "=")+1:], "displayName": "Newbie", "password": ssoPW})
	expect(t, "enforced accept", code, 403, body)

	// SSO sign-in is unaffected.
	b := newBrowser(t, e.srv, e.idp)
	e.idp.SetUser(ssotest.User{Subject: "grace-sub", Email: "grace@example.com"})
	if loc := b.login(e.provider, "/"); loc != "/" {
		t.Fatalf("sso under enforcement: %q", loc)
	}
	// Enforcing needs a working provider.
	e.updateProvider(map[string]any{"enabled": false})
	code, body = ada.do("PUT", "/api/v1/settings/sso", map[string]any{"enforce": true, "breakGlassEmails": []string{}})
	expect(t, "enforce without provider", code, 422, body)
	code, body = ada.do("PUT", "/api/v1/settings/sso", map[string]any{"enforce": false, "breakGlassEmails": []string{}})
	expect(t, "relax", code, 200, body)
	code, body = newClient(t, e.srv).do("POST", "/api/v1/auth/login", map[string]any{"email": "grace@example.com", "password": ssoPW})
	expect(t, "login after relaxing", code, 200, body)
	if e.audited("auth.settings.update", "success") < 2 {
		t.Fatal("settings changes not audited")
	}
}

func TestIntegrationSSOMFAPolicy(t *testing.T) {
	e := newSSOEnv(t)
	code, body := e.admin.do("PUT", "/api/v1/settings/mfa", map[string]any{"required": "all"})
	expect(t, "mfa policy", code, 200, body)

	// The provider asserts a second factor: nothing more is asked.
	b := newBrowser(t, e.srv, e.idp)
	e.idp.SetUser(ssotest.User{Subject: "amy-sub", Email: "amy@example.com", AMR: []string{"pwd", "mfa"}})
	if loc := b.login(e.provider, "/"); loc != "/" {
		t.Fatalf("amr: %q", loc)
	}
	c := b.api()
	code, body = c.do("GET", "/api/v1/auth/session", nil)
	expect(t, "session", code, 200, body)
	if body["mfaEnrolmentRequired"] != false || body["authMethod"] != "oidc" {
		t.Fatalf("session %v", body)
	}
	code, body = c.do("GET", "/api/v1/collections", nil)
	expect(t, "app access", code, 200, body)

	// No amr, policy requires MFA, nothing enrolled: enrolment only.
	b = newBrowser(t, e.srv, e.idp)
	e.idp.SetUser(ssotest.User{Subject: "ned-sub", Email: "ned@example.com", AMR: []string{"pwd"}})
	if loc := b.login(e.provider, "/"); loc != "/" {
		t.Fatalf("no amr: %q", loc)
	}
	c = b.api()
	code, body = c.do("GET", "/api/v1/auth/session", nil)
	expect(t, "session", code, 200, body)
	if body["mfaEnrolmentRequired"] != true || body["authMethod"] != "oidc" {
		t.Fatalf("session %v", body)
	}
	code, body = c.do("GET", "/api/v1/collections", nil)
	expect(t, "restricted", code, 403, body)
	if body["code"] != "mfa_enrolment_required" {
		t.Fatalf("restricted %v", body)
	}
	// Enrolling lifts the restriction; the session stays an OIDC session.
	code, body = c.do("POST", "/api/v1/auth/mfa/totp/start", nil)
	expect(t, "totp start", code, 200, body)
	secret := body["secret"].(string)
	code, body = c.do("POST", "/api/v1/auth/mfa/totp/confirm", map[string]any{"code": totpNow(t, secret, 0)})
	expect(t, "totp confirm", code, 200, body)
	code, body = c.do("GET", "/api/v1/auth/session", nil)
	expect(t, "session", code, 200, body)
	if body["mfaEnrolmentRequired"] != false || body["authMethod"] != "oidc" {
		t.Fatalf("session after enrolment %v", body)
	}
	code, body = c.do("GET", "/api/v1/collections", nil)
	expect(t, "after enrolment", code, 200, body)

	// Next time, without amr, the second factor is asked for, after the
	// redirect and before any session exists.
	b = newBrowser(t, e.srv, e.idp)
	loc := b.login(e.provider, "/dashboards")
	if !strings.HasPrefix(loc, "/login#mfa=") {
		t.Fatalf("expected an MFA step, got %q", loc)
	}
	frag, _ := url.ParseQuery(strings.TrimPrefix(loc, "/login#"))
	if !strings.Contains(frag.Get("methods"), "totp") || frag.Get("redirect") != "/dashboards" || frag.Get("mfa") == "" {
		t.Fatalf("fragment %v", frag)
	}
	c = b.api()
	code, body = c.do("GET", "/api/v1/auth/session", nil)
	expect(t, "no session yet", code, 401, body)
	code, body = c.do("POST", "/api/v1/auth/mfa/verify", map[string]any{"challengeToken": frag.Get("mfa"), "method": "totp", "code": "000000"})
	expect(t, "wrong code", code, 401, body)
	code, body = c.do("POST", "/api/v1/auth/mfa/verify", map[string]any{"challengeToken": frag.Get("mfa"), "method": "totp", "code": totpNow(t, secret, 1)})
	expect(t, "verify", code, 200, body)
	if body["authMethod"] != "oidc" {
		t.Fatalf("verified session %v", body)
	}
	code, body = c.do("GET", "/api/v1/collections", nil)
	expect(t, "after verify", code, 200, body)
}

// An account that holds privileged permissions is never linked by email
// unless the provider's address is verified and an administrator allowed it
// for the provider.
func TestIntegrationSSOPrivilegedLinking(t *testing.T) {
	e := newSSOEnv(t)
	b := newBrowser(t, e.srv, e.idp)

	// Ada is the administrator created by set-up.
	e.idp.SetUser(ssotest.User{Subject: "ada-sub", Email: "ada@example.com"})
	if loc := b.login(e.provider, "/"); loc != "/login?ssoError=privileged_account" {
		t.Fatalf("admin linked by email: %q", loc)
	}
	// So is anyone whose role merely manages groups.
	e.localUser("gil@example.com")
	code, body := e.admin.do("POST", "/api/v1/roles", map[string]any{"key": "grouper", "name": "Grouper", "permissions": []string{"groups.manage"}})
	expect(t, "create role", code, 201, body)
	var gil uuid.UUID
	if err := e.a.DB.QueryRow(t.Context(), `SELECT id FROM users WHERE email = 'gil@example.com'`).Scan(&gil); err != nil {
		t.Fatal(err)
	}
	if err := e.a.AuthzService.AssignRole(t.Context(), "grouper", authz.UserPrincipal(gil)); err != nil {
		t.Fatal(err)
	}
	e.idp.SetUser(ssotest.User{Subject: "gil-sub", Email: "gil@example.com"})
	if loc := b.login(e.provider, "/"); loc != "/login?ssoError=privileged_account" {
		t.Fatalf("groups.manage holder linked by email: %q", loc)
	}
	if e.count(`SELECT count(*) FROM sso_identities`) != 0 || e.auditReason("privileged_account") != 2 {
		t.Fatal("identity created, or refusals not audited")
	}

	// Allowing it is not enough when the address is unverified.
	e.updateProvider(map[string]any{"allowPrivilegedLinking": true, "requireEmailVerified": false})
	e.idp.SetUser(ssotest.User{Subject: "ada-sub", Email: "ada@example.com", Unverified: true})
	if loc := b.login(e.provider, "/"); loc != "/login?ssoError=privileged_account" {
		t.Fatalf("unverified admin: %q", loc)
	}
	// Verified and allowed: linked.
	e.idp.SetUser(ssotest.User{Subject: "ada-sub", Email: "ada@example.com"})
	if loc := b.login(e.provider, "/"); loc != "/" {
		t.Fatalf("allowed admin link: %q", loc)
	}
	if e.count(`SELECT count(*) FROM sso_identities WHERE subject = 'ada-sub'`) != 1 || e.audited("auth.sso.link", "success") != 1 {
		t.Fatal("link not recorded")
	}
	code, body = e.admin.do("GET", "/api/v1/settings/sso/providers", nil)
	expect(t, "list", code, 200, body)
}

// A custom email claim is not covered by email_verified.
func TestIntegrationSSOCustomEmailClaim(t *testing.T) {
	e := newSSOEnv(t)
	e.localUser("hank@example.com")
	e.updateProvider(map[string]any{"emailClaim": "upn"})
	b := newBrowser(t, e.srv, e.idp)
	e.idp.SetUser(ssotest.User{Subject: "hank-sub", Email: "attacker@example.com", Extra: map[string]any{"upn": "hank@example.com"}})
	if loc := b.login(e.provider, "/"); loc != "/login?ssoError=email_unverified" {
		t.Fatalf("custom claim without trust: %q", loc)
	}
	e.updateProvider(map[string]any{"emailClaim": "upn", "trustEmail": true})
	if loc := b.login(e.provider, "/"); loc != "/" {
		t.Fatalf("custom claim with trust: %q", loc)
	}
	if e.count(`SELECT count(*) FROM sso_identities i JOIN users u ON u.id = i.user_id WHERE u.email = 'hank@example.com'`) != 1 {
		t.Fatal("not linked to hank")
	}
}

// Anyone with an enrolled second factor is challenged unless the provider
// asserted one, even when the MFA policy is off.
func TestIntegrationSSOEnrolledFactorChallenged(t *testing.T) {
	e := newSSOEnv(t)
	e.localUser("ivy@example.com")
	pw := newClient(t, e.srv)
	code, body := pw.do("POST", "/api/v1/auth/login", map[string]any{"email": "ivy@example.com", "password": ssoPW})
	expect(t, "password login", code, 200, body)
	code, body = pw.do("POST", "/api/v1/auth/mfa/totp/start", nil)
	expect(t, "totp start", code, 200, body)
	secret := body["secret"].(string)
	code, body = pw.do("POST", "/api/v1/auth/mfa/totp/confirm", map[string]any{"code": totpNow(t, secret, 0)})
	expect(t, "totp confirm", code, 200, body)
	code, body = e.admin.do("GET", "/api/v1/settings/mfa", nil)
	expect(t, "policy", code, 200, body)
	if body["required"] != "off" {
		t.Fatalf("policy %v", body)
	}

	// No amr: a challenge instead of a session, on the linking sign-in and
	// on later ones.
	for range 2 {
		b := newBrowser(t, e.srv, e.idp)
		e.idp.SetUser(ssotest.User{Subject: "ivy-sub", Email: "ivy@example.com", AMR: []string{"pwd"}})
		if loc := b.login(e.provider, "/"); !strings.HasPrefix(loc, "/login#mfa=") {
			t.Fatalf("expected an MFA step, got %q", loc)
		}
		code, body = b.api().do("GET", "/api/v1/auth/session", nil)
		expect(t, "no session yet", code, 401, body)
	}
	// The provider asserts a second factor: no challenge.
	b := newBrowser(t, e.srv, e.idp)
	e.idp.SetUser(ssotest.User{Subject: "ivy-sub", Email: "ivy@example.com", AMR: []string{"pwd", "mfa"}})
	if loc := b.login(e.provider, "/"); loc != "/" {
		t.Fatalf("asserted: %q", loc)
	}
}

// TestIntegrationSSOEgressDefaultBlocksPrivateIdP shows that without
// KPIVIA_SSO_EGRESS_ALLOW an identity provider on loopback (or any private
// address) is not fetched, for OIDC discovery and SAML metadata alike, with
// the same generic code as any other unreachable address.
func TestIntegrationSSOEgressDefaultBlocksPrivateIdP(t *testing.T) {
	_, srv := newAuthApp(t, func(c *config.Config) { c.SSO.EgressAllow = nil })
	idp := ssotest.New(t)
	admin := newClient(t, srv)
	code, body := admin.do("POST", "/api/v1/auth/setup", map[string]any{"email": "ada@example.com", "displayName": "Ada", "password": ssoPW})
	expect(t, "setup", code, 201, body)

	code, body = admin.do("POST", "/api/v1/settings/sso/providers/test", map[string]any{"issuerUrl": idp.URL})
	expect(t, "oidc discovery", code, 200, body)
	if body["ok"] != false || body["code"] != "unreachable" {
		t.Fatalf("loopback IdP was reachable by default: %v", body)
	}
	saml := samltest.New(t)
	code, body = admin.do("POST", "/api/v1/settings/saml/metadata/import", map[string]any{"metadataUrl": saml.URL + "/metadata"})
	expect(t, "saml metadata", code, 200, body)
	if body["ok"] != false || body["code"] != "unreachable" {
		t.Fatalf("metadata fetch: %v", body)
	}
}

// TestIntegrationSSOEgressOptInAllowsPrivateIdP is the other half: with the
// range allowed the same IdP is reached.
func TestIntegrationSSOEgressOptInAllowsPrivateIdP(t *testing.T) {
	_, srv := newAuthApp(t, func(c *config.Config) { c.SSO.EgressAllow = []string{"127.0.0.0/8"} })
	idp := ssotest.New(t)
	admin := newClient(t, srv)
	code, body := admin.do("POST", "/api/v1/auth/setup", map[string]any{"email": "ada@example.com", "displayName": "Ada", "password": ssoPW})
	expect(t, "setup", code, 201, body)
	code, body = admin.do("POST", "/api/v1/settings/sso/providers/test", map[string]any{"issuerUrl": idp.URL})
	expect(t, "oidc discovery", code, 200, body)
	if body["ok"] != true {
		t.Fatalf("allowed loopback IdP not reached: %v", body)
	}
	saml := samltest.New(t)
	code, body = admin.do("POST", "/api/v1/settings/saml/metadata/import", map[string]any{"metadataUrl": saml.URL + "/metadata"})
	expect(t, "saml metadata", code, 200, body)
	if body["ok"] != true {
		t.Fatalf("allowed loopback SAML metadata not fetched: %v", body)
	}
}
