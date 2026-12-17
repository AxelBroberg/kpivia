// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/AxelBroberg/kpivia/internal/authz"
	"github.com/AxelBroberg/kpivia/internal/scim"
	"github.com/AxelBroberg/kpivia/internal/sso/ssotest"
)

// scimClient is what an identity provider sends: bearer token, SCIM media type.
type scimClient struct {
	t     *testing.T
	base  string
	token string
}

func (c scimClient) do(method, path, body string, hdr ...string) (int, http.Header, map[string]any) {
	c.t.Helper()
	var rd io.Reader
	if body != "" {
		rd = strings.NewReader(body)
	}
	req, _ := http.NewRequestWithContext(c.t.Context(), method, c.base+"/scim/v2"+path, rd)
	if body != "" {
		req.Header.Set("Content-Type", "application/scim+json")
	}
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	for i := 0; i+1 < len(hdr); i += 2 {
		req.Header.Set(hdr[i], hdr[i+1])
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, _ := io.ReadAll(resp.Body)
	var m map[string]any
	_ = jsonUnmarshal(raw, &m)
	return resp.StatusCode, resp.Header, m
}

func (c scimClient) expect(what, method, path, body string, want int, hdr ...string) (http.Header, map[string]any) {
	c.t.Helper()
	code, h, m := c.do(method, path, body, hdr...)
	if code != want {
		c.t.Fatalf("%s: status %d, want %d (%v)", what, code, want, m)
	}
	if want != http.StatusNoContent && !strings.HasPrefix(h.Get("Content-Type"), "application/scim+json") {
		c.t.Fatalf("%s: content type %q", what, h.Get("Content-Type"))
	}
	if want >= 400 {
		if m["status"] != fmt.Sprint(want) || len(m["schemas"].([]any)) != 1 || m["schemas"].([]any)[0] != "urn:ietf:params:scim:api:messages:2.0:Error" {
			c.t.Fatalf("%s: not a SCIM error: %v", what, m)
		}
	}
	return h, m
}

type scimEnv struct {
	*ssoEnv
	scim scimClient
}

// newSCIMEnv starts the app with an administrator (ada), a provider, and SCIM
// enabled with a fresh token.
func newSCIMEnv(t *testing.T) *scimEnv {
	t.Helper()
	e := &scimEnv{ssoEnv: newSSOEnv(t)}
	// The authorisation test presents many wrong tokens from one address.
	e.a.SCIM.SetAuthFailureLimit(1 << 20)
	code, body := e.admin.do("PUT", "/api/v1/settings/scim", map[string]any{"enabled": true, "allowAdminGroups": false, "providerId": e.provider})
	expect(t, "enable scim", code, 200, body)
	code, body = e.admin.do("POST", "/api/v1/settings/scim/token", nil)
	expect(t, "create scim token", code, 201, body)
	e.scim = scimClient{t: t, base: e.srv.URL, token: body["token"].(string)}
	return e
}

func (e *scimEnv) createUser(userName, ext string) string {
	e.t.Helper()
	body := fmt.Sprintf(`{"schemas":["urn:ietf:params:scim:schemas:core:2.0:User"],"userName":%q,"externalId":%q,"displayName":"Person %s","active":true}`, userName, ext, ext)
	_, m := e.scim.expect("create "+userName, "POST", "/Users", body, 201)
	return m["id"].(string)
}

func (e *scimEnv) createGroup(name string, members ...string) string {
	e.t.Helper()
	ms := make([]string, len(members))
	for i, m := range members {
		ms[i] = fmt.Sprintf(`{"value":%q}`, m)
	}
	body := fmt.Sprintf(`{"schemas":["urn:ietf:params:scim:schemas:core:2.0:Group"],"displayName":%q,"members":[%s]}`, name, strings.Join(ms, ","))
	_, m := e.scim.expect("create group "+name, "POST", "/Groups", body, 201)
	return m["id"].(string)
}

func memberIDs(m map[string]any) []string {
	var out []string
	list, _ := m["members"].([]any)
	for _, x := range list {
		out = append(out, x.(map[string]any)["value"].(string))
	}
	slices.Sort(out)
	return out
}

func TestIntegrationSCIMAdmin(t *testing.T) {
	e := newSSOEnv(t)

	// Off by default, no token.
	code, body := e.admin.do("GET", "/api/v1/settings/scim", nil)
	expect(t, "get", code, 200, body)
	if body["enabled"] != false || body["token"] != nil || body["allowAdminGroups"] != false || body["baseUrl"] != publicBase+"/scim/v2" {
		t.Fatalf("defaults %v", body)
	}

	// The token is shown once, stored as SHA-256 and never returned again.
	code, body = e.admin.do("POST", "/api/v1/settings/scim/token", nil)
	expect(t, "create token", code, 201, body)
	secret := body["token"].(string)
	if !strings.HasPrefix(secret, scim.TokenPrefix) || !strings.HasPrefix(secret, body["prefix"].(string)) || len(secret) < 40 {
		t.Fatalf("token %q", secret)
	}
	if n := e.count(`SELECT count(*) FROM scim_settings WHERE token_hash = sha256($1::bytea)`, []byte(secret)); n != 1 {
		t.Fatal("token not stored as SHA-256")
	}
	if n := e.count(`SELECT count(*) FROM scim_settings WHERE token_prefix = $1 AND position($2 in token_prefix) > 0`, body["prefix"], secret); n != 0 {
		t.Fatal("secret stored in the clear")
	}
	code, body = e.admin.do("GET", "/api/v1/settings/scim", nil)
	expect(t, "get after token", code, 200, body)
	tok := body["token"].(map[string]any)
	if tok["prefix"] == "" || tok["lastUsedAt"] != nil || strings.Contains(fmt.Sprint(body), secret) {
		t.Fatalf("settings %v", body)
	}

	// Validation and permissions.
	code, body = e.admin.do("PUT", "/api/v1/settings/scim", map[string]any{"enabled": true, "allowAdminGroups": false, "providerId": "01940000-0000-7000-8000-0000000000ff"})
	expect(t, "unknown provider", code, 422, body)
	code, body = e.admin.do("PUT", "/api/v1/settings/scim", map[string]any{"enabled": true, "allowAdminGroups": true, "providerId": e.provider})
	expect(t, "update", code, 200, body)
	if body["enabled"] != true || body["allowAdminGroups"] != true || body["providerId"] != e.provider {
		t.Fatalf("update %v", body)
	}

	// An API token cannot mint a SCIM token.
	code, body = e.admin.do("POST", "/api/v1/tokens", map[string]any{"name": "ci"})
	expect(t, "api token", code, 201, body)
	apiToken := body["token"].(string)
	code, _, raw := bearer(t, e.srv.URL, apiToken, "POST", "/api/v1/settings/scim/token", "")
	if code != http.StatusForbidden || !strings.Contains(string(raw), "session_required") {
		t.Fatalf("api token created a scim token: %d %s", code, raw)
	}

	// Ordinary users cannot touch any of it.
	e.localUser("grace@example.com")
	grace := newClient(t, e.srv)
	code, body = grace.do("POST", "/api/v1/auth/login", map[string]any{"email": "grace@example.com", "password": ssoPW})
	expect(t, "grace login", code, 200, body)
	for _, r := range [][2]string{{"GET", "/api/v1/settings/scim"}, {"PUT", "/api/v1/settings/scim"}, {"POST", "/api/v1/settings/scim/token"}, {"DELETE", "/api/v1/settings/scim/token"}} {
		code, body = grace.do(r[0], r[1], map[string]any{"enabled": true, "allowAdminGroups": false})
		expect(t, "grace "+r[0]+" "+r[1], code, 403, body)
	}
	anon := newClient(t, e.srv)
	code, body = anon.do("GET", "/api/v1/settings/scim", nil)
	expect(t, "anonymous", code, 401, body)

	// Rotation: the old token stops working at once.
	oldToken := secret
	code, body = e.admin.do("POST", "/api/v1/settings/scim/token", nil)
	expect(t, "rotate", code, 201, body)
	newToken := body["token"].(string)
	if newToken == oldToken {
		t.Fatal("rotation kept the token")
	}
	(scimClient{t: t, base: e.srv.URL, token: oldToken}).expect("old token", "GET", "/Users", "", 401)
	(scimClient{t: t, base: e.srv.URL, token: newToken}).expect("new token", "GET", "/Users", "", 200)

	// Revocation.
	code, body = e.admin.do("DELETE", "/api/v1/settings/scim/token", nil)
	expect(t, "revoke", code, 204, body)
	(scimClient{t: t, base: e.srv.URL, token: newToken}).expect("revoked token", "GET", "/Users", "", 401)
	code, body = e.admin.do("DELETE", "/api/v1/settings/scim/token", nil)
	expect(t, "revoke again", code, 404, body)

	for _, a := range []string{"scim.settings.update", "scim.token.create", "scim.token.revoke", "scim.token.use"} {
		if e.audited(a, "success") == 0 {
			t.Errorf("no %s audit event", a)
		}
	}
	// Tokens never reach the audit log.
	for _, s := range []string{secret, oldToken, newToken} {
		if n := e.count(`SELECT count(*) FROM audit_events WHERE details::text LIKE '%'||$1||'%' OR actor_id LIKE '%'||$1||'%'`, s); n != 0 {
			t.Fatal("a SCIM token appears in the audit log")
		}
	}
}

var scimPathVar = regexp.MustCompile(`\{[^}]+\}`)

// TestIntegrationSCIMAuthorisation is the authorisation test of every SCIM
// operation: only the SCIM bearer token opens them, and only while SCIM is on.
func TestIntegrationSCIMAuthorisation(t *testing.T) {
	e := newSCIMEnv(t)
	handler := scim.NewHandler(e.a.SCIM)
	patterns := handler.Patterns()
	if len(patterns) < 17 {
		t.Fatalf("%d patterns", len(patterns))
	}

	// A browser session of the administrator and an API token are not SCIM tokens.
	code, body := e.admin.do("POST", "/api/v1/tokens", map[string]any{"name": "ci"})
	expect(t, "api token", code, 201, body)
	apiToken := body["token"].(string)
	sessionCookies := e.admin.http.Jar
	var cookie string
	u, _ := url.Parse(e.srv.URL)
	for _, c := range sessionCookies.Cookies(u) {
		cookie += c.Name + "=" + c.Value + "; "
	}
	if cookie == "" {
		t.Fatal("no session cookie")
	}

	do := func(p string, hdr ...string) int {
		method, path, _ := strings.Cut(p, " ")
		path = scimPathVar.ReplaceAllString(strings.TrimPrefix(path, "/scim/v2"), "01940000-0000-7000-8000-0000000000ff")
		c := scimClient{t: t, base: e.srv.URL}
		code, _, _ := c.do(method, path, `{"displayName":"x","userName":"x@example.com","Operations":[{"op":"add","path":"displayName","value":"x"}]}`, hdr...)
		return code
	}
	for _, p := range patterns {
		if got := do(p); got != 401 {
			t.Errorf("%s without token: %d", p, got)
		}
		if got := do(p, "Authorization", "Bearer "+scim.TokenPrefix+"not-the-token"); got != 401 {
			t.Errorf("%s wrong token: %d", p, got)
		}
		if got := do(p, "Cookie", cookie, "X-CSRF-Token", "x"); got != 401 {
			t.Errorf("%s session cookie: %d", p, got)
		}
		if got := do(p, "Authorization", "Bearer "+apiToken); got != 401 {
			t.Errorf("%s API token: %d", p, got)
		}
		if got := do(p, "Authorization", "Bearer "+e.scim.token, "Cookie", "x=y"); got == 401 || got == 403 {
			t.Errorf("%s valid token: %d", p, got)
		}
	}
	// The SCIM token opens nothing else.
	for _, p := range []string{"/api/v1/auth/session", "/api/v1/users", "/api/v1/settings/scim"} {
		code, _, _ := bearer(t, e.srv.URL, e.scim.token, "GET", p, "")
		if code != 401 {
			t.Errorf("SCIM token on %s: %d", p, code)
		}
	}

	// Disabled: a valid token is refused with 403, a wrong one still with 401.
	code, body = e.admin.do("PUT", "/api/v1/settings/scim", map[string]any{"enabled": false, "allowAdminGroups": false})
	expect(t, "disable", code, 200, body)
	for _, p := range patterns {
		if got := do(p, "Authorization", "Bearer "+e.scim.token); got != 403 {
			t.Errorf("%s while disabled: %d", p, got)
		}
		if got := do(p, "Authorization", "Bearer "+scim.TokenPrefix+"not-the-token"); got != 401 {
			t.Errorf("%s while disabled, wrong token: %d", p, got)
		}
	}
	e.scim.expect("disabled message", "GET", "/Users", "", 403)
}

func TestIntegrationSCIMDiscovery(t *testing.T) {
	e := newSCIMEnv(t)
	_, m := e.scim.expect("config", "GET", "/ServiceProviderConfig", "", 200)
	if m["patch"].(map[string]any)["supported"] != true || m["bulk"].(map[string]any)["supported"] != false || m["filter"].(map[string]any)["supported"] != true {
		t.Fatalf("config %v", m)
	}
	if schemes := m["authenticationSchemes"].([]any); len(schemes) != 1 || schemes[0].(map[string]any)["type"] != "oauthbearertoken" {
		t.Fatalf("schemes %v", m["authenticationSchemes"])
	}
	_, m = e.scim.expect("resource types", "GET", "/ResourceTypes", "", 200)
	if m["totalResults"] != float64(2) {
		t.Fatalf("resource types %v", m)
	}
	e.scim.expect("resource type", "GET", "/ResourceTypes/User", "", 200)
	e.scim.expect("unknown resource type", "GET", "/ResourceTypes/Nope", "", 404)
	_, m = e.scim.expect("schemas", "GET", "/Schemas", "", 200)
	if m["totalResults"] != float64(2) {
		t.Fatalf("schemas %v", m)
	}
	_, m = e.scim.expect("user schema", "GET", "/Schemas/urn:ietf:params:scim:schemas:core:2.0:User", "", 200)
	if m["name"] != "User" {
		t.Fatalf("schema %v", m)
	}
	e.scim.expect("unknown schema", "GET", "/Schemas/urn:nope", "", 404)
	e.scim.expect("bulk is not supported", "POST", "/Bulk", `{}`, 404)
}

func TestIntegrationSCIMUsers(t *testing.T) {
	e := newSCIMEnv(t)
	c := e.scim

	// Create: 201, Location, ETag, SCIM media type; active without a password.
	h, m := c.expect("create", "POST", "/Users", `{"schemas":["urn:ietf:params:scim:schemas:core:2.0:User"],
		"USERNAME":"Ben@Example.com","ExternalId":"entra-ben","name":{"givenName":"Ben","familyName":"Carter"},
		"emails":[{"value":"ben@example.com","type":"work","primary":true}],"active":true}`, 201)
	id := m["id"].(string)
	if h.Get("Location") != publicBase+"/scim/v2/Users/"+id || !strings.HasPrefix(h.Get("ETag"), `W/"`) || m["meta"].(map[string]any)["location"] != h.Get("Location") {
		t.Fatalf("headers %v meta %v", h, m["meta"])
	}
	if m["userName"] != "ben@example.com" || m["displayName"] != "Ben Carter" || m["active"] != true || m["externalId"] != "entra-ben" || m["meta"].(map[string]any)["resourceType"] != "User" {
		t.Fatalf("user %v", m)
	}
	if e.count(`SELECT count(*) FROM users WHERE id = $1 AND password_hash IS NULL AND status = 'active' AND kind = 'user'`, id) != 1 {
		t.Fatal("not an active user without a password")
	}
	if len(e.roles("ben@example.com")) != 0 {
		t.Fatal("SCIM assigned a role")
	}

	// Duplicates: 409 uniqueness (also case-insensitive userName, and externalId).
	for what, body := range map[string]string{
		"userName":   `{"userName":"BEN@example.com"}`,
		"externalId": `{"userName":"other@example.com","externalId":"entra-ben"}`,
		"existing":   `{"userName":"ada@example.com"}`,
	} {
		_, em := c.expect("duplicate "+what, "POST", "/Users", body, 409)
		if em["scimType"] != "uniqueness" {
			t.Fatalf("%s: %v", what, em)
		}
	}
	// Validation.
	_, em := c.expect("no userName", "POST", "/Users", `{"displayName":"x"}`, 400)
	if em["scimType"] != "invalidValue" {
		t.Fatalf("%v", em)
	}
	c.expect("bad userName", "POST", "/Users", `{"userName":"not an email"}`, 400)
	c.expect("bad json", "POST", "/Users", `{"userName":`, 400)
	c.expect("wrong media type", "POST", "/Users", `{"userName":"a@example.com"}`, 415, "Content-Type", "text/plain")
	c.expect("unknown id", "GET", "/Users/01940000-0000-7000-8000-0000000000ff", "", 404)
	c.expect("malformed id", "GET", "/Users/nope", "", 404)

	// Filters and paging.
	e.createUser("cy@example.com", "ext-cy")
	e.createUser("di@example.com", "ext-di")
	_, m = c.expect("filter userName", "GET", "/Users?filter="+url.QueryEscape(`userName eq "BEN@example.com"`), "", 200)
	if m["totalResults"] != float64(1) || m["Resources"].([]any)[0].(map[string]any)["id"] != id {
		t.Fatalf("filter %v", m)
	}
	_, m = c.expect("filter externalId", "GET", "/Users?filter="+url.QueryEscape(`externalId eq "ext-cy"`), "", 200)
	if m["totalResults"] != float64(1) || m["Resources"].([]any)[0].(map[string]any)["userName"] != "cy@example.com" {
		t.Fatalf("filter %v", m)
	}
	_, m = c.expect("filter none", "GET", "/Users?filter="+url.QueryEscape(`userName eq "nobody@example.com"`), "", 200)
	if m["totalResults"] != float64(0) || len(m["Resources"].([]any)) != 0 {
		t.Fatalf("filter none %v", m)
	}
	_, m = c.expect("filter complex", "GET", "/Users?filter="+url.QueryEscape(`userName sw "d" or externalId eq "ext-cy"`), "", 200)
	if m["totalResults"] != float64(2) {
		t.Fatalf("complex filter %v", m)
	}
	c.expect("bad filter", "GET", "/Users?filter="+url.QueryEscape(`userName equals "x"`), "", 400)
	_, m = c.expect("page 1", "GET", "/Users?startIndex=1&count=2", "", 200)
	if m["totalResults"] != float64(4) || len(m["Resources"].([]any)) != 2 || m["itemsPerPage"] != float64(2) || m["startIndex"] != float64(1) {
		t.Fatalf("page 1 %v", m)
	}
	_, m = c.expect("page 2", "GET", "/Users?startIndex=3&count=2", "", 200)
	if len(m["Resources"].([]any)) != 2 || m["startIndex"] != float64(3) {
		t.Fatalf("page 2 %v", m)
	}
	_, m = c.expect("count 0", "GET", "/Users?count=0", "", 200)
	if m["totalResults"] != float64(4) || len(m["Resources"].([]any)) != 0 {
		t.Fatalf("count 0 %v", m)
	}

	// Service accounts do not exist for SCIM.
	code, body := e.admin.do("POST", "/api/v1/service-accounts", map[string]any{"name": "Nightly ETL"})
	expect(t, "service account", code, 201, body)
	saID := body["id"].(string)
	c.expect("service account GET", "GET", "/Users/"+saID, "", 404)
	c.expect("service account PATCH", "PATCH", "/Users/"+saID, `{"Operations":[{"op":"replace","path":"active","value":false}]}`, 404)
	c.expect("service account DELETE", "DELETE", "/Users/"+saID, "", 404)
	_, m = c.expect("service accounts not listed", "GET", "/Users?filter="+url.QueryEscape(`userName co "service-accounts"`), "", 200)
	if m["totalResults"] != float64(0) {
		t.Fatalf("service account listed %v", m)
	}
	if n := e.count(`SELECT count(*) FROM users WHERE id = $1 AND status = 'active'`, saID); n != 1 {
		t.Fatal("service account changed")
	}

	// PATCH: attributes (Entra forms), If-Match, ETag changes.
	h, _ = c.expect("get", "GET", "/Users/"+id, "", 200)
	etag := h.Get("ETag")
	_, _ = c.expect("stale if-match", "PATCH", "/Users/"+id, `{"Operations":[{"op":"Replace","path":"displayName","value":"X"}]}`, 412, "If-Match", `W/"1"`)
	h, m = c.expect("patch", "PATCH", "/Users/"+id, `{"schemas":["urn:ietf:params:scim:api:messages:2.0:PatchOp"],"Operations":[
		{"op":"Replace","path":"displayName","value":"Benjamin Carter"},
		{"op":"Replace","path":"externalId","value":"entra-ben-2"},
		{"op":"Replace","path":"phoneNumbers[type eq \"work\"].value","value":"+46 70 000 00 00"},
		{"op":"Add","path":"urn:ietf:params:scim:schemas:extension:enterprise:2.0:User:manager","value":"x"}]}`, 200, "If-Match", etag)
	if m["displayName"] != "Benjamin Carter" || m["externalId"] != "entra-ben-2" || h.Get("ETag") == etag {
		t.Fatalf("patch %v %v", m, h)
	}
	_, m = c.expect("patch userName", "PATCH", "/Users/"+id, `{"Operations":[{"op":"Replace","path":"userName","value":"benjamin@example.com"}]}`, 200)
	if m["userName"] != "benjamin@example.com" {
		t.Fatalf("rename %v", m)
	}
	c.expect("patch to a taken userName", "PATCH", "/Users/"+id, `{"Operations":[{"op":"Replace","path":"userName","value":"cy@example.com"}]}`, 409)
	c.expect("patch bad boolean", "PATCH", "/Users/"+id, `{"Operations":[{"op":"Replace","path":"active","value":"perhaps"}]}`, 400)
	c.expect("patch no operations", "PATCH", "/Users/"+id, `{"Operations":[]}`, 400)
	c.expect("patch bad op", "PATCH", "/Users/"+id, `{"Operations":[{"op":"move","path":"displayName"}]}`, 400)

	// PUT replaces.
	_, m = c.expect("put", "PUT", "/Users/"+id, `{"schemas":["urn:ietf:params:scim:schemas:core:2.0:User"],"userName":"ben@example.com","displayName":"Ben C","externalId":"entra-ben","active":true}`, 200)
	if m["userName"] != "ben@example.com" || m["displayName"] != "Ben C" {
		t.Fatalf("put %v", m)
	}

	// Sign in through the identity provider: the email is not verified by the
	// provider but SCIM vouches for it, and it links to the provisioned user.
	b := newBrowser(t, e.srv, e.idp)
	e.idp.SetUser(ssotest.User{Subject: "ben-sub", Email: "ben@example.com", Unverified: true, Name: "Ben"})
	if loc := b.login(e.provider, "/"); loc != "/" {
		t.Fatalf("sign-in redirect %q", loc)
	}
	if e.count(`SELECT count(*) FROM sso_identities WHERE user_id = $1 AND subject = 'ben-sub'`, id) != 1 || e.count(`SELECT count(*) FROM users WHERE email = 'ben@example.com'`) != 1 {
		t.Fatal("the sign-in did not link to the provisioned user")
	}
	if got := e.roles("ben@example.com"); !slices.Equal(got, []string{"viewer"}) {
		t.Fatalf("roles after first sign-in %v", got)
	}
	ben := b.api()
	code, body = ben.do("GET", "/api/v1/auth/session", nil)
	expect(t, "ben session", code, 200, body)
	// ... and has an API token.
	code, body = ben.do("POST", "/api/v1/tokens", map[string]any{"name": "ben's"})
	expect(t, "ben token", code, 201, body)
	benToken := body["token"].(string)
	if code, _, _ = bearer(t, e.srv.URL, benToken, "GET", "/api/v1/auth/session", ""); code != 200 {
		t.Fatalf("ben's api token: %d", code)
	}

	// Deactivation (Entra sends the string "False"): the session dies at once,
	// API tokens are revoked, and signing in fails.
	_, m = c.expect("deactivate", "PATCH", "/Users/"+id, `{"Operations":[{"op":"Replace","path":"active","value":"False"}]}`, 200)
	if m["active"] != false {
		t.Fatalf("deactivate %v", m)
	}
	code, body = ben.do("GET", "/api/v1/auth/session", nil)
	expect(t, "ben session after deactivation", code, 401, body)
	if code, _, _ = bearer(t, e.srv.URL, benToken, "GET", "/api/v1/auth/session", ""); code != 401 {
		t.Fatalf("ben's api token after deactivation: %d", code)
	}
	if e.count(`SELECT count(*) FROM sessions WHERE user_id = $1`, id) != 0 || e.count(`SELECT count(*) FROM api_tokens WHERE user_id = $1 AND revoked_at IS NULL`, id) != 0 {
		t.Fatal("sessions or tokens survive deactivation")
	}
	loc := newBrowser(t, e.srv, e.idp).login(e.provider, "/")
	if !strings.HasPrefix(loc, "/login?ssoError=") {
		t.Fatalf("a deactivated user signed in: %q", loc)
	}
	if e.auditReason("account_disabled") != 1 {
		t.Fatalf("the refused sign-in was audited %d times", e.auditReason("account_disabled"))
	}

	// Reactivate with the path-less form.
	_, m = c.expect("reactivate", "PATCH", "/Users/"+id, `{"Operations":[{"op":"Replace","value":{"active":true}}]}`, 200)
	if m["active"] != true {
		t.Fatalf("reactivate %v", m)
	}
	if loc := newBrowser(t, e.srv, e.idp).login(e.provider, "/"); loc != "/" {
		t.Fatalf("a reactivated user cannot sign in: %q", loc)
	}

	// DELETE deprovisions: deactivated, never deleted.
	c.expect("delete", "DELETE", "/Users/"+id, "", 204)
	c.expect("delete again", "DELETE", "/Users/"+id, "", 204)
	_, m = c.expect("get after delete", "GET", "/Users/"+id, "", 200)
	if m["active"] != false {
		t.Fatalf("after delete %v", m)
	}
	if e.count(`SELECT count(*) FROM users WHERE id = $1 AND status = 'disabled'`, id) != 1 || e.count(`SELECT count(*) FROM sso_identities WHERE user_id = $1`, id) != 1 {
		t.Fatal("user deleted or unlinked")
	}
	loc = newBrowser(t, e.srv, e.idp).login(e.provider, "/")
	if !strings.HasPrefix(loc, "/login?ssoError=") {
		t.Fatalf("a deprovisioned user signed in: %q", loc)
	}

	// The trail: SCIM events are attributed to the token, never to a person.
	for _, a := range []string{"scim.user.create", "user.update", "user.disable", "user.enable"} {
		if n := e.count(`SELECT count(*) FROM audit_events WHERE action = $1 AND actor_type = 'api_token'`, a); n == 0 {
			t.Errorf("no %s audit event by the SCIM token", a)
		}
	}
	if n := e.count(`SELECT count(*) FROM audit_events WHERE action = 'auth.sso.link' AND details::jsonb->>'via_scim' = 'true'`); n != 1 {
		t.Errorf("link via SCIM audited %d times", n)
	}
	// Token use is audited at most hourly.
	if n := e.count(`SELECT count(*) FROM audit_events WHERE action = 'scim.token.use'`); n != 1 {
		t.Errorf("token use audited %d times", n)
	}
}

// Without the provider binding, SCIM does not vouch for an address the
// provider does not verify.
func TestIntegrationSCIMNeedsProviderBinding(t *testing.T) {
	e := newSCIMEnv(t)
	id := e.createUser("eve@example.com", "ext-eve")
	code, body := e.admin.do("PUT", "/api/v1/settings/scim", map[string]any{"enabled": true, "allowAdminGroups": false, "providerId": nil})
	expect(t, "unbind", code, 200, body)
	e.idp.SetUser(ssotest.User{Subject: "eve-sub", Email: "eve@example.com", Unverified: true})
	loc := newBrowser(t, e.srv, e.idp).login(e.provider, "/")
	if !strings.HasPrefix(loc, "/login?ssoError=") || e.count(`SELECT count(*) FROM sso_identities WHERE user_id = $1`, id) != 0 {
		t.Fatalf("linked without binding: %q", loc)
	}
	// A person SCIM did not provision is never linked on an unverified address.
	e.localUser("frank@example.com")
	code, body = e.admin.do("PUT", "/api/v1/settings/scim", map[string]any{"enabled": true, "allowAdminGroups": false, "providerId": e.provider})
	expect(t, "bind", code, 200, body)
	e.idp.SetUser(ssotest.User{Subject: "frank-sub", Email: "frank@example.com", Unverified: true})
	loc = newBrowser(t, e.srv, e.idp).login(e.provider, "/")
	if !strings.HasPrefix(loc, "/login?ssoError=") {
		t.Fatalf("linked a local user on an unverified address: %q", loc)
	}
	// And with SCIM off, the binding does nothing either.
	code, body = e.admin.do("PUT", "/api/v1/settings/scim", map[string]any{"enabled": false, "allowAdminGroups": false, "providerId": e.provider})
	expect(t, "disable", code, 200, body)
	e.idp.SetUser(ssotest.User{Subject: "eve-sub", Email: "eve@example.com", Unverified: true})
	loc = newBrowser(t, e.srv, e.idp).login(e.provider, "/")
	if !strings.HasPrefix(loc, "/login?ssoError=") {
		t.Fatalf("linked while SCIM is off: %q", loc)
	}
}

func TestIntegrationSCIMAdoptsLocalUsers(t *testing.T) {
	e := newSCIMEnv(t)
	e.localUser("hana@example.com")
	// The identity provider finds an existing person by userName and manages them.
	_, m := e.scim.expect("find", "GET", "/Users?filter="+url.QueryEscape(`userName eq "hana@example.com"`), "", 200)
	if m["totalResults"] != float64(1) {
		t.Fatalf("find %v", m)
	}
	id := m["Resources"].([]any)[0].(map[string]any)["id"].(string)
	_, m = e.scim.expect("link external id", "PATCH", "/Users/"+id, `{"Operations":[{"op":"Replace","path":"externalId","value":"entra-hana"}]}`, 200)
	if m["externalId"] != "entra-hana" || e.audited("scim.user.adopt", "success") != 1 {
		t.Fatalf("adopt %v", m)
	}

	// Administrators cannot be adopted, renamed or deactivated by SCIM.
	_, m = e.scim.expect("find admin", "GET", "/Users?filter="+url.QueryEscape(`userName eq "ada@example.com"`), "", 200)
	adaID := m["Resources"].([]any)[0].(map[string]any)["id"].(string)
	for what, body := range map[string]string{
		"deactivate": `{"Operations":[{"op":"Replace","path":"active","value":false}]}`,
		"rename":     `{"Operations":[{"op":"Replace","path":"userName","value":"mallory@example.com"}]}`,
		"externalId": `{"Operations":[{"op":"Replace","path":"externalId","value":"x"}]}`,
	} {
		e.scim.expect("admin "+what, "PATCH", "/Users/"+adaID, body, 403)
	}
	e.scim.expect("admin delete", "DELETE", "/Users/"+adaID, "", 403)
	if e.count(`SELECT count(*) FROM users WHERE email = 'ada@example.com' AND status = 'active'`) != 1 || e.count(`SELECT count(*) FROM scim_users WHERE user_id = $1`, adaID) != 0 {
		t.Fatal("the administrator was touched")
	}
}

func TestIntegrationSCIMGroups(t *testing.T) {
	e := newSCIMEnv(t)
	c := e.scim
	u1, u2, u3 := e.createUser("one@example.com", "e1"), e.createUser("two@example.com", "e2"), e.createUser("three@example.com", "e3")

	// Create with members; 201 and Location.
	h, m := c.expect("create group", "POST", "/Groups", fmt.Sprintf(`{"schemas":["urn:ietf:params:scim:schemas:core:2.0:Group"],"displayName":"Analysts","externalId":"g-analysts","members":[{"value":%q},{"value":%q}]}`, u1, u2), 201)
	gid := m["id"].(string)
	if h.Get("Location") != publicBase+"/scim/v2/Groups/"+gid || m["displayName"] != "Analysts" || !slices.Equal(memberIDs(m), sortedStrings(u1, u2)) {
		t.Fatalf("group %v %v", h, m)
	}
	if e.count(`SELECT count(*) FROM groups WHERE id = $1 AND source = 'scim' AND external_id = 'g-analysts'`, gid) != 1 {
		t.Fatal("group not marked as SCIM")
	}
	for what, body := range map[string]string{
		"name":       `{"displayName":"analysts"}`,
		"externalId": `{"displayName":"Other","externalId":"g-analysts"}`,
	} {
		_, em := c.expect("duplicate "+what, "POST", "/Groups", body, 409)
		if em["scimType"] != "uniqueness" {
			t.Fatalf("%v", em)
		}
	}
	c.expect("no name", "POST", "/Groups", `{}`, 400)
	c.expect("unknown member", "POST", "/Groups", `{"displayName":"Ghosts","members":[{"value":"01940000-0000-7000-8000-0000000000ff"}]}`, 400)
	c.expect("member not an id", "POST", "/Groups", `{"displayName":"Ghosts","members":[{"value":"nope"}]}`, 400)
	if e.count(`SELECT count(*) FROM groups WHERE name = 'Ghosts'`) != 0 {
		t.Fatal("a failed create left a group")
	}

	// Filters.
	_, m = c.expect("filter displayName", "GET", "/Groups?filter="+url.QueryEscape(`displayName eq "ANALYSTS"`), "", 200)
	if m["totalResults"] != float64(1) || len(m["Resources"].([]any)[0].(map[string]any)["members"].([]any)) != 2 {
		t.Fatalf("filter %v", m)
	}
	_, m = c.expect("exclude members", "GET", "/Groups?excludedAttributes=members", "", 200)
	if _, has := m["Resources"].([]any)[0].(map[string]any)["members"]; has {
		t.Fatalf("members not excluded %v", m)
	}
	// The user shows its groups.
	_, m = c.expect("user groups", "GET", "/Users/"+u1, "", 200)
	if gs := m["groups"].([]any); len(gs) != 1 || gs[0].(map[string]any)["display"] != "Analysts" {
		t.Fatalf("user groups %v", m["groups"])
	}

	// Membership drives access at once: give the group a role.
	code, body := e.admin.do("POST", "/api/v1/roles/analyst/assignments", map[string]any{"type": "group", "id": gid})
	expect(t, "assign role", code, 204, body)
	hasPermission := func(user, perm string) bool {
		var n int
		err := e.a.DB.QueryRow(t.Context(), `SELECT count(*) FROM role_assignments a JOIN roles r ON r.id = a.role_id
			JOIN group_members m ON m.group_id = a.principal_id WHERE a.principal_type = 'group' AND m.user_id = $1 AND r.key = $2`, user, perm).Scan(&n)
		if err != nil {
			t.Fatal(err)
		}
		return n > 0
	}
	if !hasPermission(u1, "analyst") || hasPermission(u3, "analyst") {
		t.Fatal("membership does not carry the role")
	}

	// PATCH (Entra): add, remove by path filter, remove by value, replace.
	_, m = c.expect("add member", "PATCH", "/Groups/"+gid, fmt.Sprintf(`{"schemas":["urn:ietf:params:scim:api:messages:2.0:PatchOp"],"Operations":[{"op":"Add","path":"members","value":[{"value":%q}]}]}`, u3), 200)
	if !slices.Equal(memberIDs(m), sortedStrings(u1, u2, u3)) || !hasPermission(u3, "analyst") {
		t.Fatalf("add %v", m)
	}
	_, m = c.expect("remove member by filter", "PATCH", "/Groups/"+gid, fmt.Sprintf(`{"Operations":[{"op":"Remove","path":"members[value eq \"%s\"]"}]}`, u2), 200)
	if !slices.Equal(memberIDs(m), sortedStrings(u1, u3)) || hasPermission(u2, "analyst") {
		t.Fatalf("remove %v", m)
	}
	_, m = c.expect("remove by value", "PATCH", "/Groups/"+gid, fmt.Sprintf(`{"Operations":[{"op":"remove","path":"members","value":[{"value":%q}]}]}`, u3), 200)
	if !slices.Equal(memberIDs(m), sortedStrings(u1)) {
		t.Fatalf("remove by value %v", m)
	}
	_, m = c.expect("replace members and rename", "PATCH", "/Groups/"+gid, fmt.Sprintf(`{"Operations":[{"op":"replace","path":"members","value":[{"value":%q},{"value":%q}]},{"op":"replace","path":"displayName","value":"Data analysts"}]}`, u2, u3), 200)
	if !slices.Equal(memberIDs(m), sortedStrings(u2, u3)) || m["displayName"] != "Data analysts" {
		t.Fatalf("replace %v", m)
	}
	c.expect("add unknown member", "PATCH", "/Groups/"+gid, `{"Operations":[{"op":"add","path":"members","value":[{"value":"01940000-0000-7000-8000-0000000000ff"}]}]}`, 400)
	_, m = c.expect("unchanged after a failed patch", "GET", "/Groups/"+gid, "", 200)
	if !slices.Equal(memberIDs(m), sortedStrings(u2, u3)) {
		t.Fatalf("a failed patch changed members %v", m)
	}

	// PUT replaces everything, members included.
	_, m = c.expect("put", "PUT", "/Groups/"+gid, fmt.Sprintf(`{"displayName":"Analysts","externalId":"g-analysts","members":[{"value":%q}]}`, u1), 200)
	if !slices.Equal(memberIDs(m), sortedStrings(u1)) || m["displayName"] != "Analysts" {
		t.Fatalf("put %v", m)
	}

	// Administrator-made groups are invisible and immutable.
	code, body = e.admin.do("POST", "/api/v1/groups", map[string]any{"name": "Finance"})
	expect(t, "local group", code, 201, body)
	localID := body["id"].(string)
	_, m = c.expect("local group not listed", "GET", "/Groups?filter="+url.QueryEscape(`displayName eq "Finance"`), "", 200)
	if m["totalResults"] != float64(0) {
		t.Fatalf("local group listed %v", m)
	}
	c.expect("local group GET", "GET", "/Groups/"+localID, "", 404)
	c.expect("local group PATCH", "PATCH", "/Groups/"+localID, fmt.Sprintf(`{"Operations":[{"op":"add","path":"members","value":[{"value":%q}]}]}`, u1), 404)
	c.expect("local group PUT", "PUT", "/Groups/"+localID, `{"displayName":"Finance"}`, 404)
	c.expect("local group DELETE", "DELETE", "/Groups/"+localID, "", 404)
	_, em := c.expect("name clash with a local group", "POST", "/Groups", `{"displayName":"finance"}`, 409)
	if em["scimType"] != "uniqueness" {
		t.Fatalf("%v", em)
	}
	if e.count(`SELECT count(*) FROM groups WHERE id = $1 AND name = 'Finance'`, localID) != 1 || e.count(`SELECT count(*) FROM group_members WHERE group_id = $1`, localID) != 0 {
		t.Fatal("a local group was touched")
	}

	// Service accounts cannot be members.
	code, body = e.admin.do("POST", "/api/v1/service-accounts", map[string]any{"name": "Robot"})
	expect(t, "service account", code, 201, body)
	c.expect("service account member", "PATCH", "/Groups/"+gid, fmt.Sprintf(`{"Operations":[{"op":"add","path":"members","value":[{"value":%q}]}]}`, body["id"]), 400)

	// Delete removes the group and its role assignment; people stay.
	c.expect("delete group", "DELETE", "/Groups/"+gid, "", 204)
	c.expect("get deleted group", "GET", "/Groups/"+gid, "", 404)
	if e.count(`SELECT count(*) FROM users WHERE id = $1`, u1) != 1 || e.count(`SELECT count(*) FROM role_assignments WHERE principal_id = $1`, gid) != 0 {
		t.Fatal("delete left assignments or removed people")
	}
	for _, a := range []string{"group.create", "group.member.add", "group.member.remove", "group.update", "group.delete"} {
		if n := e.count(`SELECT count(*) FROM audit_events WHERE action = $1 AND actor_type = 'api_token'`, a); n == 0 {
			t.Errorf("no %s audit event by the SCIM token", a)
		}
	}
}

func sortedStrings(s ...string) []string {
	slices.Sort(s)
	return s
}

func TestIntegrationSCIMNoPrivilegeEscalation(t *testing.T) {
	e := newSCIMEnv(t)
	c := e.scim
	u1 := e.createUser("one@example.com", "e1")
	gid := e.createGroup("Ops")

	// An administrator gives the group the Admin role. SCIM may no longer add
	// people to it, unless the administrator says so.
	code, body := e.admin.do("POST", "/api/v1/roles/admin/assignments", map[string]any{"type": "group", "id": gid})
	expect(t, "assign admin", code, 204, body)
	add := fmt.Sprintf(`{"Operations":[{"op":"add","path":"members","value":[{"value":%q}]}]}`, u1)
	c.expect("add to admin group", "PATCH", "/Groups/"+gid, add, 403)
	c.expect("put into admin group", "PUT", "/Groups/"+gid, fmt.Sprintf(`{"displayName":"Ops","members":[{"value":%q}]}`, u1), 403)
	if e.count(`SELECT count(*) FROM group_members WHERE group_id = $1`, gid) != 0 {
		t.Fatal("a member joined a privileged group")
	}
	// A custom role with administrative permissions counts too.
	code, body = e.admin.do("POST", "/api/v1/roles", map[string]any{"key": "useradmin", "name": "User admin", "permissions": []string{"users.manage"}})
	expect(t, "custom role", code, 201, body)
	gid2 := e.createGroup("Helpdesk")
	code, body = e.admin.do("POST", "/api/v1/roles/useradmin/assignments", map[string]any{"type": "group", "id": gid2})
	expect(t, "assign custom role", code, 204, body)
	c.expect("add to custom privileged group", "PATCH", "/Groups/"+gid2, add, 403)
	// A role with no privileged permissions is fine.
	gid3 := e.createGroup("Readers")
	code, body = e.admin.do("POST", "/api/v1/roles/viewer/assignments", map[string]any{"type": "group", "id": gid3})
	expect(t, "assign viewer", code, 204, body)
	c.expect("add to viewer group", "PATCH", "/Groups/"+gid3, add, 200)

	// SCIM cannot assign roles at all: no role attribute does anything.
	c.expect("roles attribute", "PATCH", "/Users/"+u1, `{"Operations":[{"op":"add","path":"roles","value":[{"value":"admin"}]},{"op":"add","path":"entitlements","value":[{"value":"admin"}]}]}`, 200)
	c.expect("roles on create", "POST", "/Users", `{"userName":"two@example.com","roles":[{"value":"admin"}],"groups":[{"value":"`+gid+`"}]}`, 201)
	if e.count(`SELECT count(*) FROM role_assignments a JOIN users u ON u.id = a.principal_id WHERE u.email IN ('one@example.com', 'two@example.com') AND a.principal_type = 'user'`) != 0 {
		t.Fatal("SCIM assigned a role")
	}

	// With the setting on, an administrator has decided: it works.
	code, body = e.admin.do("PUT", "/api/v1/settings/scim", map[string]any{"enabled": true, "allowAdminGroups": true, "providerId": e.provider})
	expect(t, "allow admin groups", code, 200, body)
	c.expect("add to admin group when allowed", "PATCH", "/Groups/"+gid, add, 200)
}

func TestIntegrationSCIMLastAdmin(t *testing.T) {
	e := newSCIMEnv(t)
	c := e.scim
	code, body := e.admin.do("PUT", "/api/v1/settings/scim", map[string]any{"enabled": true, "allowAdminGroups": true, "providerId": e.provider})
	expect(t, "allow admin groups", code, 200, body)

	// Bob becomes an administrator through a group, and Ada stops being one.
	bob := e.createUser("bob@example.com", "e-bob")
	gid := e.createGroup("Admins", bob)
	code, body = e.admin.do("POST", "/api/v1/roles/admin/assignments", map[string]any{"type": "group", "id": gid})
	expect(t, "assign admin group", code, 204, body)
	var adaID string
	if err := e.a.DB.QueryRow(t.Context(), `SELECT id FROM users WHERE email = 'ada@example.com'`).Scan(&adaID); err != nil {
		t.Fatal(err)
	}
	code, body = e.admin.do("DELETE", "/api/v1/roles/admin/assignments/user/"+adaID, nil)
	expect(t, "ada steps down", code, 204, body)

	// Bob is the last active administrator: SCIM cannot remove or disable him.
	for what, fn := range map[string]func(){
		"deactivate": func() {
			c.expect("deactivate", "PATCH", "/Users/"+bob, `{"Operations":[{"op":"Replace","path":"active","value":"False"}]}`, 403)
		},
		"delete": func() { c.expect("delete", "DELETE", "/Users/"+bob, "", 403) },
		"remove from group": func() {
			c.expect("remove from group", "PATCH", "/Groups/"+gid, fmt.Sprintf(`{"Operations":[{"op":"Remove","path":"members[value eq \"%s\"]"}]}`, bob), 403)
		},
		"replace members": func() {
			c.expect("empty the group", "PUT", "/Groups/"+gid, `{"displayName":"Admins","members":[]}`, 403)
		},
		"delete group": func() { c.expect("delete group", "DELETE", "/Groups/"+gid, "", 403) },
	} {
		fn()
		var status string
		if err := e.a.DB.QueryRow(t.Context(), `SELECT status FROM users WHERE id = $1`, bob).Scan(&status); err != nil || status != "active" {
			t.Fatalf("%s: bob is %q (%v)", what, status, err)
		}
		if e.count(`SELECT count(*) FROM group_members WHERE group_id = $1 AND user_id = $2`, gid, bob) != 1 || e.count(`SELECT count(*) FROM groups WHERE id = $1`, gid) != 1 {
			t.Fatalf("%s changed the group", what)
		}
	}
	_, m := c.expect("bob still active", "GET", "/Users/"+bob, "", 200)
	if m["active"] != true {
		t.Fatalf("bob %v", m)
	}

	// With another administrator around, deactivating him is fine.
	if err := e.a.AuthzService.AssignRole(t.Context(), "admin", authz.UserPrincipal(uuid.MustParse(adaID))); err != nil {
		t.Fatal(err)
	}
	_, m = c.expect("deactivate bob", "PATCH", "/Users/"+bob, `{"Operations":[{"op":"Replace","path":"active","value":false}]}`, 200)
	if m["active"] != false {
		t.Fatalf("bob %v", m)
	}
}

func jsonUnmarshal(raw []byte, v any) error { return json.Unmarshal(raw, v) }

func TestIntegrationSCIMTokenExpiry(t *testing.T) {
	e := newSCIMEnv(t)
	c := e.scim

	// The default is a year; the settings show the expiry.
	code, body := e.admin.do("GET", "/api/v1/settings/scim", nil)
	expect(t, "get", code, 200, body)
	if body["token"].(map[string]any)["expiresAt"] == nil {
		t.Fatalf("no expiry in settings: %v", body)
	}
	if e.count(`SELECT count(*) FROM scim_settings WHERE token_expires_at BETWEEN now() + interval '364 days' AND now() + interval '366 days'`) != 1 {
		t.Fatal("default expiry is not 365 days")
	}

	// Rotation with a chosen lifetime; out-of-range values are refused.
	for _, days := range []int{-1, 731, 1000} {
		code, body = e.admin.do("POST", "/api/v1/settings/scim/token", map[string]any{"expiresInDays": days})
		expect(t, fmt.Sprintf("days %d", days), code, 422, body)
	}
	code, body = e.admin.do("POST", "/api/v1/settings/scim/token", map[string]any{"expiresInDays": 30})
	expect(t, "30 days", code, 201, body)
	c.token = body["token"].(string)
	if body["expiresAt"] == nil || e.count(`SELECT count(*) FROM scim_settings WHERE token_expires_at BETWEEN now() + interval '29 days' AND now() + interval '31 days'`) != 1 {
		t.Fatalf("expiry %v", body)
	}
	code, body = e.admin.do("POST", "/api/v1/settings/scim/token", map[string]any{"expiresInDays": 730})
	expect(t, "730 days", code, 201, body)
	c.token = body["token"].(string)
	c.expect("works", "GET", "/Users", "", 200)

	// Past its expiry the token gets 401 and one audit event an hour.
	if _, err := e.a.DB.Exec(t.Context(), `UPDATE scim_settings SET token_expires_at = now() - interval '1 minute'`); err != nil {
		t.Fatal(err)
	}
	for range 3 {
		c.expect("expired", "GET", "/Users", "", 401)
	}
	if n := e.audited("scim.token.expired", "failure"); n != 1 {
		t.Fatalf("%d expiry audit events, want 1 (hourly)", n)
	}
	// Rotating gives a working token again.
	code, body = e.admin.do("POST", "/api/v1/settings/scim/token", nil)
	expect(t, "rotate", code, 201, body)
	c.token = body["token"].(string)
	c.expect("new token works", "GET", "/Users", "", 200)
}

func TestIntegrationSCIMRespectsAdminDisable(t *testing.T) {
	e := newSCIMEnv(t)
	c := e.scim
	active := func(id string) any {
		_, m := c.expect("get", "GET", "/Users/"+id, "", 200)
		return m["active"]
	}

	// An administrator disables a provisioned person: SCIM cannot re-enable.
	admin := e.createUser("dana@example.com", "e-dana")
	code, body := e.admin.do("PATCH", "/api/v1/users/"+admin, map[string]any{"disabled": true})
	expect(t, "admin disables", code, 200, body)
	if e.count(`SELECT count(*) FROM users WHERE id = $1 AND status = 'disabled' AND disabled_by = 'admin'`, admin) != 1 {
		t.Fatal("disabled_by not admin")
	}
	for what, req := range map[string][2]string{
		"patch": {"PATCH", `{"Operations":[{"op":"Replace","path":"active","value":true}]}`},
		"put":   {"PUT", `{"schemas":["urn:ietf:params:scim:schemas:core:2.0:User"],"userName":"dana@example.com","displayName":"Dana","active":true}`},
	} {
		_, m := c.expect(what, req[0], "/Users/"+admin, req[1], 200)
		if m["active"] != false {
			t.Fatalf("%s re-enabled an administrator-disabled person: %v", what, m)
		}
	}
	if active(admin) != false {
		t.Fatal("person is active")
	}
	if e.audited("scim.user.enable_refused", "denied") != 2 {
		t.Fatalf("enable_refused events: %d", e.audited("scim.user.enable_refused", "denied"))
	}
	// An administrator can re-enable, which clears the marker; then SCIM may
	// disable and re-enable.
	code, body = e.admin.do("PATCH", "/api/v1/users/"+admin, map[string]any{"disabled": false})
	expect(t, "admin enables", code, 200, body)
	if e.count(`SELECT count(*) FROM users WHERE id = $1 AND status <> 'disabled' AND disabled_by IS NULL`, admin) != 1 {
		t.Fatal("marker not cleared")
	}

	// SCIM-initiated disables stay re-enableable by SCIM.
	scimOff := `{"Operations":[{"op":"Replace","path":"active","value":false}]}`
	scimOn := `{"Operations":[{"op":"Replace","path":"active","value":true}]}`
	c.expect("scim disable", "PATCH", "/Users/"+admin, scimOff, 200)
	if e.count(`SELECT count(*) FROM users WHERE id = $1 AND disabled_by = 'scim'`, admin) != 1 {
		t.Fatal("disabled_by not scim")
	}
	_, m := c.expect("scim enable", "PATCH", "/Users/"+admin, scimOn, 200)
	if m["active"] != true || e.count(`SELECT count(*) FROM users WHERE id = $1 AND disabled_by IS NULL AND status = 'active'`, admin) != 1 {
		t.Fatalf("SCIM could not re-enable its own disable: %v", m)
	}
}
