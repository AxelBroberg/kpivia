// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/AxelBroberg/kpivia/internal/sso/samltest"
)

const samlACSPath = "/api/v1/auth/saml/acs"

// samlBrowser walks the SAML redirects by hand, like a person's browser
// with its own cookie jar.
type samlBrowser struct {
	t   *testing.T
	srv *httptest.Server
	idp *samltest.IDP
	h   *http.Client
}

func newSAMLBrowser(t *testing.T, srv *httptest.Server, idp *samltest.IDP) *samlBrowser {
	jar, _ := cookiejar.New(nil)
	return &samlBrowser{t: t, srv: srv, idp: idp, h: &http.Client{
		Jar:           jar,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

func (b *samlBrowser) api() *client { return &client{t: b.t, base: b.srv.URL, http: b.h} }

// begin starts a sign-in and lets the identity provider answer; it returns
// the form the provider's page would submit, or the /login location if the
// start already failed.
func (b *samlBrowser) begin(providerID, redirect string) (loginErr string, fields url.Values) {
	b.t.Helper()
	req, _ := http.NewRequestWithContext(b.t.Context(), http.MethodGet, b.srv.URL+"/api/v1/auth/saml/"+providerID+"/start?redirect="+url.QueryEscape(redirect), nil)
	start, err := b.h.Do(req)
	if err != nil {
		b.t.Fatal(err)
	}
	_ = start.Body.Close()
	if start.StatusCode != http.StatusFound {
		b.t.Fatalf("start: status %d", start.StatusCode)
	}
	loc := start.Header.Get("Location")
	if strings.HasPrefix(loc, "/login") {
		return loc, nil
	}
	if !strings.HasPrefix(loc, b.idp.SSOURL+"?") {
		b.t.Fatalf("start redirects to %q", loc)
	}
	// The provider has no cookies of ours: ask it without the jar.
	req, _ = http.NewRequestWithContext(b.t.Context(), http.MethodGet, loc, nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		b.t.Fatal(err)
	}
	page, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b.t.Fatalf("idp: status %d", resp.StatusCode)
	}
	action, fields := samltest.ParseForm(string(page))
	if action != publicBase+samlACSPath {
		b.t.Fatalf("idp posts to %q", action)
	}
	return "", fields
}

// post submits the form to the ACS (on the test server) and returns where
// the browser is redirected.
func (b *samlBrowser) post(fields url.Values) string {
	b.t.Helper()
	req, _ := http.NewRequestWithContext(b.t.Context(), http.MethodPost, b.srv.URL+samlACSPath, strings.NewReader(fields.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := b.h.Do(req)
	if err != nil {
		b.t.Fatal(err)
	}
	msg, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusFound {
		b.t.Fatalf("acs: status %d: %s", resp.StatusCode, msg)
	}
	return resp.Header.Get("Location")
}

func (b *samlBrowser) login(providerID, redirect string) string {
	b.t.Helper()
	loc, fields := b.begin(providerID, redirect)
	if loc != "" {
		return loc
	}
	return b.post(fields)
}

type samlEnv struct {
	*ssoEnv
	idp *samltest.IDP
}

func newSAMLEnv(t *testing.T) *samlEnv {
	t.Helper()
	a, srv := newAuthApp(t, nil)
	idp := samltest.New(t)
	idp.RegisterACS(publicBase + samlACSPath)
	admin := newClient(t, srv)
	code, body := admin.do("POST", "/api/v1/auth/setup", map[string]any{"email": "ada@example.com", "displayName": "Ada", "password": ssoPW})
	expect(t, "setup", code, 201, body)
	e := &samlEnv{ssoEnv: &ssoEnv{t: t, a: a, srv: srv, admin: admin}, idp: idp}
	e.provider = e.createSAML(nil)
	return e
}

func (e *samlEnv) body(over map[string]any) map[string]any {
	b := map[string]any{
		"name": "Test SAML", "idpEntityId": e.idp.EntityID, "ssoUrl": e.idp.SSOURL, "certificates": []string{e.idp.Cert()},
		"enabled": true, "jitProvisioning": true, "defaultRole": "viewer", "trustEmail": true,
		"groupRoleMappings": []map[string]string{{"group": "analysts", "role": "analyst"}, {"group": "editors", "role": "editor"}},
	}
	for k, v := range over {
		b[k] = v
	}
	return b
}

func (e *samlEnv) createSAML(over map[string]any) string {
	e.t.Helper()
	code, body := e.admin.do("POST", "/api/v1/settings/saml/providers", e.body(over))
	expect(e.t, "create saml provider", code, 201, body)
	return body["id"].(string)
}

func (e *samlEnv) update(over map[string]any) {
	e.t.Helper()
	code, body := e.admin.do("PUT", "/api/v1/settings/saml/providers/"+e.provider, e.body(over))
	expect(e.t, "update saml provider", code, 200, body)
}

func (e *samlEnv) failures(detail string) int {
	return e.count(`SELECT count(*) FROM audit_events WHERE action = 'auth.sso.login' AND outcome = 'failure' AND details::jsonb->>'detail' = $1 AND details::jsonb->>'method' = 'saml'`, detail)
}

func TestIntegrationSAMLProviderAdmin(t *testing.T) {
	e := newSAMLEnv(t)

	code, body := e.admin.do("GET", "/api/v1/settings/saml/providers/"+e.provider, nil)
	expect(t, "get", code, 200, body)
	certs := body["certificates"].([]any)
	if body["spEntityId"] != publicBase+"/api/v1/auth/saml/metadata" || body["acsUrl"] != publicBase+samlACSPath || len(certs) != 1 ||
		certs[0].(map[string]any)["fingerprint"] == "" || body["trustEmail"] != true || body["trustIdpMfa"] != false {
		t.Fatalf("provider %v", body)
	}
	code, body = e.admin.do("GET", "/api/v1/settings/sso", nil)
	expect(t, "settings", code, 200, body)
	if body["samlEntityId"] != publicBase+"/api/v1/auth/saml/metadata" || body["samlAcsUrl"] != publicBase+samlACSPath || body["available"] != true {
		t.Fatalf("settings %v", body)
	}

	// SP metadata is public XML naming the entity ID and the POST ACS.
	resp, err := http.Get(e.srv.URL + "/api/v1/auth/saml/metadata")
	if err != nil {
		t.Fatal(err)
	}
	md, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !strings.HasPrefix(resp.Header.Get("Content-Type"), "application/samlmetadata+xml") ||
		!strings.Contains(string(md), `entityID="`+publicBase+`/api/v1/auth/saml/metadata"`) ||
		!strings.Contains(string(md), `Location="`+publicBase+samlACSPath+`"`) || !strings.Contains(string(md), "HTTP-POST") ||
		!strings.Contains(string(md), `WantAssertionsSigned="true"`) {
		t.Fatalf("metadata %d %s", resp.StatusCode, md)
	}

	// Validation.
	expired := samltest.NewKeyValid(t, time.Now().Add(-48*time.Hour), time.Now().Add(-24*time.Hour))
	for what, over := range map[string]map[string]any{
		"http sso url":       {"ssoUrl": "http://idp.example.com/sso"},
		"sso url fragment":   {"ssoUrl": "https://idp.example.com/sso#x"},
		"no certificates":    {"certificates": []string{}},
		"garbage cert":       {"certificates": []string{"not a certificate"}},
		"expired cert":       {"certificates": []string{expired.PEM()}},
		"unknown role":       {"defaultRole": "nope"},
		"admin as default":   {"defaultRole": "admin"},
		"unknown mapping":    {"groupRoleMappings": []map[string]string{{"group": "g", "role": "nope"}}},
		"blank name":         {"name": "  "},
		"blank entity id":    {"idpEntityId": " "},
		"http metadata url":  {"metadataUrl": "http://metadata.example.com/m"},
		"too many certs":     {"certificates": manyCerts(t, 11)},
		"bad name id format": {"nameIdFormat": "transient"},
	} {
		code, body = e.admin.do("POST", "/api/v1/settings/saml/providers", e.body(over))
		if code != 422 && code != 400 {
			t.Errorf("%s: status %d %v", what, code, body)
		}
	}
	code, body = e.admin.do("POST", "/api/v1/settings/saml/providers", e.body(nil))
	expect(t, "duplicate name", code, 409, body)

	// Metadata import, by URL (fetched by the guarded client) and pasted.
	code, body = e.admin.do("POST", "/api/v1/settings/saml/metadata/import", map[string]any{"metadataUrl": e.idp.URL + "/metadata"})
	expect(t, "import url", code, 200, body)
	if body["ok"] != true || body["idpEntityId"] != e.idp.EntityID || body["ssoUrl"] != e.idp.SSOURL || len(body["certificates"].([]any)) != 1 || body["nameIdFormat"] != "persistent" {
		t.Fatalf("import %v", body)
	}
	code, body = e.admin.do("POST", "/api/v1/settings/saml/metadata/import", map[string]any{"metadataXml": e.idp.Metadata()})
	expect(t, "import xml", code, 200, body)
	if body["ok"] != true {
		t.Fatalf("import %v", body)
	}
	for what, req := range map[string]map[string]any{
		"doctype": {"metadataXml": `<!DOCTYPE x [<!ENTITY y "z">]>` + e.idp.Metadata()},
		"junk":    {"metadataXml": "<nope/>"},
		"both":    {"metadataXml": e.idp.Metadata(), "metadataUrl": e.idp.URL + "/metadata"},
		"neither": {},
	} {
		code, body = e.admin.do("POST", "/api/v1/settings/saml/metadata/import", req)
		expect(t, what, code, 200, body)
		if body["ok"] != false || body["code"] != "invalid_metadata" {
			t.Errorf("%s: %v", what, body)
		}
	}
	for what, c := range map[string]string{"http://metadata.example.com/m": "invalid_url", "http://127.0.0.1:1/m": "unreachable", "https://169.254.169.254/m": "unreachable", e.idp.URL + "/nothing": "unreachable"} {
		code, body = e.admin.do("POST", "/api/v1/settings/saml/metadata/import", map[string]any{"metadataUrl": what})
		expect(t, what, code, 200, body)
		if body["ok"] != false || body["code"] != c {
			t.Errorf("%s: %v", what, body)
		}
	}

	// Non-administrators cannot manage providers, but see the public list.
	e.localUser("grace@example.com")
	grace := newClient(t, e.srv)
	code, body = grace.do("POST", "/api/v1/auth/login", map[string]any{"email": "grace@example.com", "password": ssoPW})
	expect(t, "grace login", code, 200, body)
	for _, r := range [][2]string{{"GET", "/api/v1/settings/saml/providers"}, {"POST", "/api/v1/settings/saml/metadata/import"}, {"DELETE", "/api/v1/settings/saml/providers/" + e.provider}} {
		code, body = grace.do(r[0], r[1], map[string]any{"metadataXml": e.idp.Metadata()})
		expect(t, r[0]+" "+r[1]+" as user", code, 403, body)
	}
	anon := newClient(t, e.srv)
	code, body = anon.do("GET", "/api/v1/auth/sso/providers", nil)
	expect(t, "public list", code, 200, body)
	items := body["items"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["kind"] != "saml" || items[0].(map[string]any)["name"] != "Test SAML" || len(items[0].(map[string]any)) != 3 {
		t.Fatalf("public list %v", body)
	}

	// Update (certificate rotation), disable, delete.
	next := e.idp.AddKey(t)
	e.update(map[string]any{"certificates": []string{e.idp.Cert(), next.PEM()}})
	code, body = e.admin.do("GET", "/api/v1/settings/saml/providers/"+e.provider, nil)
	expect(t, "get", code, 200, body)
	if len(body["certificates"].([]any)) != 2 {
		t.Fatalf("certificates %v", body["certificates"])
	}
	e.update(map[string]any{"enabled": false})
	code, body = anon.do("GET", "/api/v1/auth/sso/providers", nil)
	expect(t, "public list disabled", code, 200, body)
	if len(body["items"].([]any)) != 0 {
		t.Fatalf("disabled provider listed %v", body)
	}
	code, body = e.admin.do("DELETE", "/api/v1/settings/saml/providers/"+e.provider, nil)
	expect(t, "delete", code, 204, body)
	code, body = e.admin.do("GET", "/api/v1/settings/saml/providers/"+e.provider, nil)
	expect(t, "get deleted", code, 404, body)
	for _, a := range []string{"auth.sso.provider.create", "auth.sso.provider.update", "auth.sso.provider.delete"} {
		if e.audited(a, "success") == 0 {
			t.Errorf("no %s audit event", a)
		}
	}
	// A SAML provider id is no OIDC provider and the other way round.
	code, body = e.admin.do("GET", "/api/v1/settings/sso/providers/"+e.provider, nil)
	expect(t, "oidc get of a saml id", code, 404, body)
}

func manyCerts(t *testing.T, n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = samltest.NewKey(t).PEM()
	}
	return out
}

func TestIntegrationSAMLLogin(t *testing.T) {
	e := newSAMLEnv(t)
	b := newSAMLBrowser(t, e.srv, e.idp)

	// JIT: a first sign-in creates an account with the default role.
	e.idp.SetUser(samltest.User{NameID: "bob-id", Email: "Bob@Example.com", Name: "Bob Builder"})
	if loc := b.login(e.provider, "/dashboards"); loc != "/dashboards" {
		t.Fatalf("redirect %q", loc)
	}
	req := e.idp.LastRequest()
	if req.Issuer != publicBase+"/api/v1/auth/saml/metadata" || req.ACS != publicBase+samlACSPath || req.Destination != e.idp.SSOURL || req.ID == "" {
		t.Fatalf("authn request %+v", req)
	}
	c := b.api()
	code, body := c.do("GET", "/api/v1/auth/session", nil)
	expect(t, "session", code, 200, body)
	if body["authMethod"] != "saml" || body["user"].(map[string]any)["email"] != "bob@example.com" || body["user"].(map[string]any)["hasPassword"] != false {
		t.Fatalf("session %v", body)
	}
	if got := e.roles("bob@example.com"); !slices.Equal(got, []string{"viewer"}) {
		t.Fatalf("roles %v", got)
	}
	if e.audited("auth.sso.provision", "success") != 1 || e.audited("auth.sso.login", "success") != 1 {
		t.Fatal("provision/login not audited")
	}
	code, body = c.do("GET", "/api/v1/settings/sso", nil)
	expect(t, "bob settings", code, 403, body)

	// The second sign-in reuses the identity; return paths stay same-site.
	if loc := b.login(e.provider, "//evil.example.com"); loc != "/" {
		t.Fatalf("open redirect: %q", loc)
	}
	if loc := b.login(e.provider, `/\evil.example.com`); loc != "/" {
		t.Fatalf("backslash redirect: %q", loc)
	}
	if loc := b.login(e.provider, "https://evil.example.com/"); loc != "/" {
		t.Fatalf("absolute redirect: %q", loc)
	}
	if e.count(`SELECT count(*) FROM users WHERE email = 'bob@example.com'`) != 1 || e.audited("auth.sso.provision", "success") != 1 {
		t.Fatal("second sign-in created another user")
	}
	code, body = newClient(t, e.srv).do("POST", "/api/v1/auth/login", map[string]any{"email": "bob@example.com", "password": ssoPW})
	expect(t, "password login for sso user", code, 401, body)

	// A response signed as a whole is as good as a signed assertion.
	e.idp.SetFault(samltest.ResponseSigned)
	if loc := b.login(e.provider, "/"); loc != "/" {
		t.Fatalf("signed response: %q", loc)
	}
	e.idp.SetFault(samltest.NoFault)

	// Nothing from the assertion in the audit log.
	for _, needle := range []string{"SAMLResponse", "Bob Builder", "bob-id", "bob@example.com"} {
		if n := e.count(`SELECT count(*) FROM audit_events WHERE details::text LIKE '%'||$1||'%'`, needle); n != 0 {
			t.Errorf("%q appears in %d audit events", needle, n)
		}
	}
	// Unknown and disabled providers.
	if loc := b.login("01940000-0000-7000-8000-0000000000ff", "/"); loc != "/login?ssoError=sso_unavailable" {
		t.Fatalf("unknown provider: %q", loc)
	}
	e.update(map[string]any{"enabled": false})
	if loc := b.login(e.provider, "/"); loc != "/login?ssoError=sso_unavailable" {
		t.Fatalf("disabled provider: %q", loc)
	}
	// Disabled between the start and the response.
	e.update(map[string]any{"enabled": true})
	_, fields := b.begin(e.provider, "/")
	e.update(map[string]any{"enabled": false})
	if loc := b.post(fields); loc != "/login?ssoError=sso_unavailable" {
		t.Fatalf("disabled mid-login: %q", loc)
	}
	e.update(map[string]any{"enabled": true})
	// An OIDC id does not start a SAML login.
	if loc := b.login(e.provider, "/"); loc != "/" {
		t.Fatalf("re-enabled: %q", loc)
	}
}

func TestIntegrationSAMLRejectsBadResponses(t *testing.T) {
	e := newSAMLEnv(t)
	b := newSAMLBrowser(t, e.srv, e.idp)
	e.idp.SetUser(samltest.User{NameID: "mallory-id", Email: "mallory@example.com"})
	for fault, detail := range map[samltest.Fault]string{
		samltest.Unsigned: "signature", samltest.WrongKey: "signature", samltest.Tampered: "signature", samltest.Wrapped: "malformed",
		samltest.WrongAudience: "audience", samltest.WrongIssuer: "issuer", samltest.Expired: "expired", samltest.NotYetValid: "not_yet_valid",
		samltest.WrongDest: "destination", samltest.WrongRecipient: "destination", samltest.WrongRequest: "in_response_to",
		samltest.Transient: "subject",
	} {
		e.idp.SetFault(fault)
		if loc := b.login(e.provider, "/"); loc != "/login?ssoError=token_invalid" {
			t.Errorf("%s: %q", fault, loc)
		}
		if e.failures(detail) == 0 {
			t.Errorf("%s: no audit event with detail %q", fault, detail)
		}
	}
	e.idp.SetFault(samltest.AuthnFailed)
	if loc := b.login(e.provider, "/"); loc != "/login?ssoError=idp_error" {
		t.Errorf("failed status: %q", loc)
	}
	e.idp.SetFault(samltest.NoFault)
	if e.count(`SELECT count(*) FROM users WHERE email = 'mallory@example.com'`) != 0 || e.count(`SELECT count(*) FROM sessions`) != 1 {
		t.Fatal("a bad response created a user or session")
	}
	e.idp.SetFault(samltest.NoFault)

	// A comment inside the NameID does not shorten it.
	e.idp.SetFault(samltest.CommentInName)
	e.idp.SetUser(samltest.User{NameID: "victim@example.com.attacker.example", Email: "victim@example.com"})
	if loc := b.login(e.provider, "/"); loc != "/" {
		t.Fatalf("comment in NameID: %q", loc)
	}
	var subject string
	if err := e.a.DB.QueryRow(t.Context(), `SELECT subject FROM sso_identities WHERE provider_id = $1`, e.provider).Scan(&subject); err != nil || subject != "victim@example.com.attacker.example" {
		t.Fatalf("identity subject %q, %v", subject, err)
	}
	e.idp.SetFault(samltest.NoFault)

	// A replayed assertion ID is refused even in a response to a new request.
	e.idp.SetUser(samltest.User{NameID: "rita-id", Email: "rita@example.com"})
	e.idp.SetFault(samltest.ReusedID)
	if loc := b.login(e.provider, "/"); loc != "/" {
		t.Fatalf("first use: %q", loc)
	}
	if loc := b.login(e.provider, "/"); loc != "/login?ssoError=token_invalid" {
		t.Fatalf("replay: %q", loc)
	}
	if e.failures("replay") != 1 {
		t.Fatal("replay not audited")
	}
	e.idp.SetFault(samltest.NoFault)

	// State handling: tampered RelayState, other browser, replayed POST, no
	// SAMLResponse, a response nobody asked for.
	loc, fields := b.begin(e.provider, "/")
	if loc != "" {
		t.Fatal(loc)
	}
	bad := url.Values{"SAMLResponse": fields["SAMLResponse"], "RelayState": {fields.Get("RelayState") + "x"}}
	if got := b.post(bad); got != "/login?ssoError=invalid_state" {
		t.Fatalf("tampered relay state: %q", got)
	}
	// Any POST clears the cookie, so the login has to be started again.
	if got := b.post(fields); got != "/login?ssoError=invalid_state" {
		t.Fatalf("after tampering: %q", got)
	}
	_, fields = b.begin(e.provider, "/")
	if got := newSAMLBrowser(t, e.srv, e.idp).post(fields); got != "/login?ssoError=invalid_state" {
		t.Fatalf("other browser: %q", got)
	}
	if got := b.post(fields); got != "/" {
		t.Fatalf("genuine response: %q", got)
	}
	if got := b.post(fields); got != "/login?ssoError=invalid_state" {
		t.Fatalf("replayed post: %q", got)
	}
	_, fields = b.begin(e.provider, "/")
	if got := b.post(url.Values{"RelayState": fields["RelayState"]}); got != "/login?ssoError=idp_error" {
		t.Fatalf("no response: %q", got)
	}
	if got := b.post(url.Values{"SAMLResponse": {"bm90IHhtbA=="}, "RelayState": {"nonsense"}}); got != "/login?ssoError=invalid_state" {
		t.Fatalf("unsolicited: %q", got)
	}
	_, fields = b.begin(e.provider, "/")
	fields.Set("SAMLResponse", "%%%not base64")
	if got := b.post(fields); got != "/login?ssoError=token_invalid" {
		t.Fatalf("bad base64: %q", got)
	}

	// The state cookie is HttpOnly and cleared by the ACS.
	req, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, e.srv.URL+"/api/v1/auth/saml/"+e.provider+"/start", nil)
	resp, err := b.h.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	var ck *http.Cookie
	for _, c := range resp.Cookies() {
		if strings.HasSuffix(c.Name, "kpivia_saml") {
			ck = c
		}
	}
	if ck == nil || !ck.HttpOnly || ck.Path != "/" || ck.MaxAge <= 0 {
		t.Fatalf("state cookie %+v", ck)
	}
}

func TestIntegrationSAMLCertificateRotation(t *testing.T) {
	e := newSAMLEnv(t)
	b := newSAMLBrowser(t, e.srv, e.idp)
	e.idp.SetUser(samltest.User{NameID: "rot-id", Email: "rot@example.com"})
	next := e.idp.AddKey(t)
	// The identity provider switches before Kpivia knows the new key.
	e.idp.Activate(1)
	if loc := b.login(e.provider, "/"); loc != "/login?ssoError=token_invalid" {
		t.Fatalf("unknown new key: %q", loc)
	}
	// Both configured: both work.
	e.update(map[string]any{"certificates": []string{samltestPEM(e.idp, 0), next.PEM()}})
	if loc := b.login(e.provider, "/"); loc != "/" {
		t.Fatalf("new key: %q", loc)
	}
	e.idp.Activate(0)
	if loc := b.login(e.provider, "/"); loc != "/" {
		t.Fatalf("old key: %q", loc)
	}
	// Old one retired.
	e.update(map[string]any{"certificates": []string{next.PEM()}})
	if loc := b.login(e.provider, "/"); loc != "/login?ssoError=token_invalid" {
		t.Fatalf("retired key: %q", loc)
	}
}

func samltestPEM(i *samltest.IDP, n int) string {
	i.Activate(n)
	return i.Cert()
}

func TestIntegrationSAMLAccountLinking(t *testing.T) {
	e := newSAMLEnv(t)
	e.localUser("grace@example.com")
	b := newSAMLBrowser(t, e.srv, e.idp)

	// An address the administrator does not vouch for never links.
	e.update(map[string]any{"trustEmail": false})
	e.idp.SetUser(samltest.User{NameID: "grace-id", Email: "grace@example.com"})
	if loc := b.login(e.provider, "/"); loc != "/login?ssoError=email_unverified" {
		t.Fatalf("untrusted: %q", loc)
	}
	if e.count(`SELECT count(*) FROM sso_identities`) != 0 {
		t.Fatal("identity created for an untrusted address")
	}
	if e.auditReason("email_unverified") != 1 {
		t.Fatal("refusal not audited")
	}
	// A new person can still be provisioned.
	e.idp.SetUser(samltest.User{NameID: "carol-id", Email: "carol@example.com"})
	if loc := b.login(e.provider, "/"); loc != "/" {
		t.Fatalf("provision with untrusted email: %q", loc)
	}
	// Trusted: the existing local account is linked and keeps its password.
	e.update(map[string]any{"trustEmail": true})
	e.idp.SetUser(samltest.User{NameID: "grace-id", Email: "grace@example.com"})
	if loc := b.login(e.provider, "/"); loc != "/" {
		t.Fatalf("link: %q", loc)
	}
	if e.audited("auth.sso.link", "success") != 1 || e.count(`SELECT count(*) FROM sso_identities WHERE subject = 'grace-id'`) != 1 {
		t.Fatal("link not recorded")
	}
	if got := e.roles("grace@example.com"); len(got) != 0 {
		t.Fatalf("linked user got roles %v", got)
	}
	code, body := newClient(t, e.srv).do("POST", "/api/v1/auth/login", map[string]any{"email": "grace@example.com", "password": ssoPW})
	expect(t, "password login still works", code, 200, body)
	// The identity is what counts afterwards, not the email.
	e.update(map[string]any{"trustEmail": false})
	e.idp.SetUser(samltest.User{NameID: "grace-id", Email: "other@example.com"})
	if loc := b.login(e.provider, "/"); loc != "/" {
		t.Fatalf("known identity: %q", loc)
	}
	// Another provider's subject with the same value is a different person.
	// JIT off, no email, disabled users, invited users.
	e.update(map[string]any{"trustEmail": true, "jitProvisioning": false})
	e.idp.SetUser(samltest.User{NameID: "erin-id", Email: "erin@example.com"})
	if loc := b.login(e.provider, "/"); loc != "/login?ssoError=no_account" {
		t.Fatalf("jit off: %q", loc)
	}
	e.idp.SetUser(samltest.User{NameID: "nomail-id", NoEmail: true})
	if loc := b.login(e.provider, "/"); loc != "/login?ssoError=no_email" {
		t.Fatalf("no email: %q", loc)
	}
	if _, err := e.a.DB.Exec(t.Context(), `UPDATE users SET status = 'disabled' WHERE email IN ('grace@example.com', 'carol@example.com')`); err != nil {
		t.Fatal(err)
	}
	for _, u := range []samltest.User{{NameID: "grace-id", Email: "grace@example.com"}, {NameID: "carol-id", Email: "carol@example.com"}} {
		e.idp.SetUser(u)
		if loc := b.login(e.provider, "/"); loc != "/login?ssoError=account_disabled" {
			t.Fatalf("disabled %s: %q", u.NameID, loc)
		}
	}
	code, body = e.admin.do("POST", "/api/v1/users", map[string]any{"email": "ivan@example.com", "displayName": "Ivan"})
	expect(t, "invite", code, 201, body)
	e.idp.SetUser(samltest.User{NameID: "ivan-id", Email: "ivan@example.com"})
	if loc := b.login(e.provider, "/"); loc != "/" {
		t.Fatalf("invited: %q", loc)
	}
	if e.count(`SELECT count(*) FROM users WHERE email = 'ivan@example.com' AND status = 'active'`) != 1 {
		t.Fatal("invited user not activated")
	}
	// Same NameID value at an OIDC-style second provider is a separate identity.
	other := e.createSAML(map[string]any{"name": "Second", "jitProvisioning": true})
	e.idp.SetUser(samltest.User{NameID: "grace-id", Email: "newgrace@example.com"})
	if loc := b.login(other, "/"); loc != "/" {
		t.Fatalf("second provider: %q", loc)
	}
	if e.count(`SELECT count(*) FROM users WHERE email = 'newgrace@example.com'`) != 1 {
		t.Fatal("subject collided across providers")
	}
}

func TestIntegrationSAMLRoleSync(t *testing.T) {
	e := newSAMLEnv(t)
	b := newSAMLBrowser(t, e.srv, e.idp)
	const email = "sam@example.com"
	signIn := func(groups ...string) {
		t.Helper()
		e.idp.SetUser(samltest.User{NameID: "sam-id", Email: email, Groups: groups})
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
	signIn("admins", "admin")
	if got := e.roles(email); slices.Contains(got, "admin") {
		t.Fatalf("admin granted without a mapping: %v", got)
	}
	if e.audited("auth.sso.roles.sync", "success") < 3 {
		t.Fatal("role sync not audited")
	}
	// Custom attribute names.
	e.update(map[string]any{"groupsAttribute": "memberOf", "groupRoleMappings": []map[string]string{{"group": "cn=bi", "role": "editor"}}})
	e.idp.SetUser(samltest.User{NameID: "sam-id", Email: email, Extra: []samltest.Attr{{Name: "memberOf", Values: []string{"cn=bi"}}}})
	if loc := b.login(e.provider, "/"); loc != "/" {
		t.Fatal(loc)
	}
	if got := e.roles(email); !slices.Contains(got, "editor") {
		t.Fatalf("custom attribute: %v", got)
	}
}

func TestIntegrationSAMLEnforcementAndBreakGlass(t *testing.T) {
	e := newSAMLEnv(t)
	e.localUser("grace@example.com")
	code, body := e.admin.do("PUT", "/api/v1/settings/sso", map[string]any{"enforce": true, "breakGlassEmails": []string{"ada@example.com"}})
	expect(t, "enforce with only a SAML provider", code, 200, body)

	anon := newClient(t, e.srv)
	code, body = anon.do("GET", "/api/v1/auth/sso/providers", nil)
	expect(t, "public list", code, 200, body)
	if body["enforced"] != true {
		t.Fatalf("list %v", body)
	}
	code, body = newClient(t, e.srv).do("POST", "/api/v1/auth/login", map[string]any{"email": "grace@example.com", "password": ssoPW})
	expect(t, "enforced login", code, 403, body)
	if body["code"] != "sso_enforced" {
		t.Fatalf("login %v", body)
	}
	ada := newClient(t, e.srv)
	code, body = ada.do("POST", "/api/v1/auth/login", map[string]any{"email": "ada@example.com", "password": ssoPW})
	expect(t, "break-glass login", code, 200, body)
	if e.audited("auth.sso.break_glass", "success") != 1 {
		t.Fatal("break-glass use not audited")
	}
	// SAML sign-in is unaffected.
	b := newSAMLBrowser(t, e.srv, e.idp)
	e.idp.SetUser(samltest.User{NameID: "grace-id", Email: "grace@example.com"})
	if loc := b.login(e.provider, "/"); loc != "/" {
		t.Fatalf("saml under enforcement: %q", loc)
	}
	// Enforcing needs an enabled provider.
	e.update(map[string]any{"enabled": false})
	code, body = ada.do("PUT", "/api/v1/settings/sso", map[string]any{"enforce": true, "breakGlassEmails": []string{}})
	expect(t, "enforce without provider", code, 422, body)
	code, body = ada.do("PUT", "/api/v1/settings/sso", map[string]any{"enforce": false, "breakGlassEmails": []string{}})
	expect(t, "relax", code, 200, body)
}

func TestIntegrationSAMLMFAPolicy(t *testing.T) {
	e := newSAMLEnv(t)
	trusted := e.createSAML(map[string]any{"name": "Trusted MFA", "trustIdpMfa": true})
	code, body := e.admin.do("PUT", "/api/v1/settings/mfa", map[string]any{"required": "all"})
	expect(t, "mfa policy", code, 200, body)

	// The identity provider claims multi-factor, but is not trusted for it:
	// Kpivia's own policy still applies.
	b := newSAMLBrowser(t, e.srv, e.idp)
	e.idp.SetUser(samltest.User{NameID: "amy-id", Email: "amy@example.com", AuthnContext: samltest.ClassMFA})
	if loc := b.login(e.provider, "/"); loc != "/" {
		t.Fatalf("untrusted mfa: %q", loc)
	}
	c := b.api()
	code, body = c.do("GET", "/api/v1/auth/session", nil)
	expect(t, "session", code, 200, body)
	if body["mfaEnrolmentRequired"] != true || body["authMethod"] != "saml" {
		t.Fatalf("session %v", body)
	}
	code, body = c.do("GET", "/api/v1/collections", nil)
	expect(t, "restricted", code, 403, body)
	if body["code"] != "mfa_enrolment_required" {
		t.Fatalf("restricted %v", body)
	}

	// Trusted for MFA: a multi-factor context satisfies the policy, a
	// password-only one does not.
	b = newSAMLBrowser(t, e.srv, e.idp)
	e.idp.SetUser(samltest.User{NameID: "ben-id", Email: "ben@example.com", AuthnContext: samltest.ClassMFA})
	if loc := b.login(trusted, "/"); loc != "/" {
		t.Fatalf("trusted mfa: %q", loc)
	}
	c = b.api()
	code, body = c.do("GET", "/api/v1/auth/session", nil)
	expect(t, "session", code, 200, body)
	if body["mfaEnrolmentRequired"] != false || body["authMethod"] != "saml" {
		t.Fatalf("session %v", body)
	}
	code, body = c.do("GET", "/api/v1/collections", nil)
	expect(t, "app access", code, 200, body)
	b = newSAMLBrowser(t, e.srv, e.idp)
	e.idp.SetUser(samltest.User{NameID: "cat-id", Email: "cat@example.com"})
	b.login(trusted, "/")
	c = b.api()
	code, body = c.do("GET", "/api/v1/auth/session", nil)
	expect(t, "session", code, 200, body)
	if body["mfaEnrolmentRequired"] != true {
		t.Fatalf("password-only context satisfied the policy: %v", body)
	}

	// Amy enrols a factor; the next password-only SAML sign-in asks for it
	// before any session exists, and the session stays a SAML session.
	amy := newSAMLBrowser(t, e.srv, e.idp)
	e.idp.SetUser(samltest.User{NameID: "amy-id", Email: "amy@example.com"})
	amy.login(e.provider, "/")
	c = amy.api()
	code, body = c.do("GET", "/api/v1/auth/session", nil)
	expect(t, "amy session", code, 200, body)
	code, body = c.do("POST", "/api/v1/auth/mfa/totp/start", nil)
	expect(t, "totp start", code, 200, body)
	secret := body["secret"].(string)
	code, body = c.do("POST", "/api/v1/auth/mfa/totp/confirm", map[string]any{"code": totpNow(t, secret, 0)})
	expect(t, "totp confirm", code, 200, body)

	b = newSAMLBrowser(t, e.srv, e.idp)
	loc := b.login(e.provider, "/dashboards")
	if !strings.HasPrefix(loc, "/login#mfa=") {
		t.Fatalf("expected an MFA step, got %q", loc)
	}
	frag, _ := url.ParseQuery(strings.TrimPrefix(loc, "/login#"))
	if !strings.Contains(frag.Get("methods"), "totp") || frag.Get("redirect") != "/dashboards" {
		t.Fatalf("fragment %v", frag)
	}
	c = b.api()
	code, body = c.do("GET", "/api/v1/auth/session", nil)
	expect(t, "no session yet", code, 401, body)
	code, body = c.do("POST", "/api/v1/auth/mfa/verify", map[string]any{"challengeToken": frag.Get("mfa"), "method": "totp", "code": totpNow(t, secret, 1)})
	expect(t, "verify", code, 200, body)
	if body["authMethod"] != "saml" {
		t.Fatalf("verified session %v", body)
	}
	code, body = c.do("GET", "/api/v1/collections", nil)
	expect(t, "after verify", code, 200, body)
}

// Even with a trusted address, an account holding privileged permissions is
// only linked when the administrator allowed that for the provider.
func TestIntegrationSAMLPrivilegedLinking(t *testing.T) {
	e := newSAMLEnv(t)
	b := newSAMLBrowser(t, e.srv, e.idp)
	e.update(map[string]any{"trustEmail": true})
	e.idp.SetUser(samltest.User{NameID: "ada-id", Email: "ada@example.com"})
	if loc := b.login(e.provider, "/"); loc != "/login?ssoError=privileged_account" {
		t.Fatalf("admin linked: %q", loc)
	}
	if e.count(`SELECT count(*) FROM sso_identities`) != 0 || e.auditReason("privileged_account") != 1 {
		t.Fatal("identity created, or refusal not audited")
	}
	e.update(map[string]any{"trustEmail": false, "allowPrivilegedLinking": true})
	if loc := b.login(e.provider, "/"); loc != "/login?ssoError=privileged_account" {
		t.Fatalf("allowed but untrusted: %q", loc)
	}
	e.update(map[string]any{"trustEmail": true, "allowPrivilegedLinking": true})
	if loc := b.login(e.provider, "/"); loc != "/" {
		t.Fatalf("allowed and trusted: %q", loc)
	}
}
