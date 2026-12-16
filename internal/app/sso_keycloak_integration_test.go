// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"context"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"

	"github.com/AxelBroberg/kpivia/internal/testutil/pgtest"
)

// keycloakImage is pinned to a release; bump it deliberately.
const keycloakImage = "quay.io/keycloak/keycloak:26.4.0"

// requireKeycloakEnv makes an unavailable image a failure instead of a skip.
// CI sets it, so the real-provider test cannot silently stop running there.
const requireKeycloakEnv = "KPIVIA_REQUIRE_KEYCLOAK"

// startKeycloak starts Keycloak with the test realm and returns its issuer.
func startKeycloak(t *testing.T) string {
	t.Helper()
	realm, err := filepath.Abs(filepath.Join("..", "auth", "testdata", "keycloak-realm.json"))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Minute)
	defer cancel()
	c, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: testcontainers.ContainerRequest{
			Image:        keycloakImage,
			ExposedPorts: []string{"8080/tcp"},
			Cmd:          []string{"start-dev", "--import-realm"},
			Env: map[string]string{
				"KC_BOOTSTRAP_ADMIN_USERNAME": "admin", "KC_BOOTSTRAP_ADMIN_PASSWORD": "admin",
				"KC_HEALTH_ENABLED": "true",
			},
			Files: []testcontainers.ContainerFile{{
				HostFilePath: realm, ContainerFilePath: "/opt/keycloak/data/import/kpivia-realm.json", FileMode: 0o644,
			}},
			WaitingFor: wait.ForHTTP("/realms/kpivia/.well-known/openid-configuration").WithPort("8080/tcp").
				WithStartupTimeout(3 * time.Minute),
		},
		Started: true,
	})
	if err != nil {
		msg := err.Error()
		unavailable := regexp.MustCompile(`(?i)pull|manifest|quay\.io|no such host|i/o timeout|denied|unauthori[sz]ed|proxy|connection refused|tls`).MatchString(msg)
		if unavailable && os.Getenv(requireKeycloakEnv) == "" {
			t.Skipf("Keycloak image %s is not available here (set %s=1 to make this a failure): %v", keycloakImage, requireKeycloakEnv, err)
		}
		t.Fatalf("start Keycloak: %v", err)
	}
	testcontainers.CleanupContainer(t, c)
	port, err := c.MappedPort(ctx, "8080/tcp")
	if err != nil {
		t.Fatal(err)
	}
	// Keycloak derives the issuer from the request's host, and plain http
	// is accepted for localhost only.
	return fmt.Sprintf("http://localhost:%s/realms/kpivia", port.Port())
}

var formAction = regexp.MustCompile(`<form[^>]*id="kc-form-login"[^>]*action="([^"]+)"`)

// keycloakLogin drives Keycloak's login form like a browser and returns the
// redirect it ends with (the callback URL at the registered redirect URI).
func keycloakLogin(t *testing.T, authURL, user, password string) string {
	t.Helper()
	jar, _ := cookiejar.New(nil)
	h := &http.Client{Jar: jar, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp := mustDo(t, h, http.MethodGet, authURL, nil)
	page, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	m := formAction.FindSubmatch(page)
	if resp.StatusCode != http.StatusOK || m == nil {
		t.Fatalf("login page: status %d, form found %v", resp.StatusCode, m != nil)
	}
	form := url.Values{"username": {user}, "password": {password}, "credentialId": {""}}
	req, _ := http.NewRequestWithContext(t.Context(), http.MethodPost, html.UnescapeString(string(m[1])), strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := h.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusFound {
		t.Fatalf("login: status %d", resp.StatusCode)
	}
	return resp.Header.Get("Location")
}

func mustDo(t *testing.T, h *http.Client, method, u string, body io.Reader) *http.Response {
	t.Helper()
	req, _ := http.NewRequestWithContext(t.Context(), method, u, body)
	resp, err := h.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	return resp
}

// TestIntegrationSSOKeycloak signs in against a real Keycloak: discovery,
// PKCE, signature verification with its keys, claims and group mapping.
func TestIntegrationSSOKeycloak(t *testing.T) {
	pgtest.Skip(t)
	issuer := startKeycloak(t)
	a, srv := newAuthApp(t, nil)
	_ = a
	admin := newClient(t, srv)
	code, body := admin.do("POST", "/api/v1/auth/setup", map[string]any{"email": "ada@example.com", "displayName": "Ada", "password": ssoPW})
	expect(t, "setup", code, 201, body)

	create := func(extra map[string]any) {
		t.Helper()
		b := map[string]any{
			"name": "Keycloak", "issuerUrl": issuer, "clientId": "kpivia", "clientSecret": "kpivia-test-client-secret",
			"enabled": true, "jitProvisioning": true, "defaultRole": "viewer",
			"groupRoleMappings": []map[string]string{{"group": "analysts", "role": "analyst"}},
		}
		for k, v := range extra {
			b[k] = v
		}
		code, body = admin.do("POST", "/api/v1/settings/sso/providers", b)
		expect(t, "create provider", code, 201, body)
	}
	create(nil)
	providerID := body["id"].(string)
	code, body = admin.do("POST", "/api/v1/settings/sso/providers/"+providerID+"/test", nil)
	expect(t, "discovery test", code, 200, body)
	if body["ok"] != true || body["pkce"] != true {
		t.Fatalf("discovery against Keycloak: %v", body)
	}

	// The same flow as in a browser, with Keycloak's login form in between.
	signIn := func(user, password string) (*browser, string) {
		t.Helper()
		b := newBrowser(t, srv, nil)
		start := b.get(srv.URL + "/api/v1/auth/sso/" + providerID + "/start?redirect=%2Fdashboards")
		loc := start.Header.Get("Location")
		if !strings.HasPrefix(loc, issuer+"/protocol/openid-connect/auth?") {
			t.Fatalf("start redirects to %q", loc)
		}
		for _, p := range []string{"code_challenge_method=S256", "code_challenge=", "state=", "nonce=", "response_type=code"} {
			if !strings.Contains(loc, p) {
				t.Fatalf("authorisation URL lacks %s: %s", p, loc)
			}
		}
		cb := keycloakLogin(t, loc, user, password)
		if !strings.HasPrefix(cb, publicBase+"/api/v1/auth/sso/callback?") {
			t.Fatalf("Keycloak redirects to %q", cb)
		}
		return b, b.callback(srv.URL + strings.TrimPrefix(cb, publicBase))
	}

	b, loc := signIn("alice", "alice-password-1")
	if loc != "/dashboards" {
		t.Fatalf("callback redirect %q", loc)
	}
	c := b.api()
	code, body = c.do("GET", "/api/v1/auth/session", nil)
	expect(t, "session", code, 200, body)
	user, _ := body["user"].(map[string]any)
	if body["authMethod"] != "oidc" || user["email"] != "alice@example.com" || user["displayName"] != "Alice Analyst" {
		t.Fatalf("session %v", body)
	}
	rows, err := a.DB.Query(t.Context(), `SELECT r.key FROM role_assignments x JOIN roles r ON r.id = x.role_id JOIN users u ON u.id = x.principal_id
		WHERE x.principal_type = 'user' AND u.email = 'alice@example.com' ORDER BY r.key`)
	if err != nil {
		t.Fatal(err)
	}
	var roles []string
	for rows.Next() {
		var k string
		_ = rows.Scan(&k)
		roles = append(roles, k)
	}
	rows.Close()
	if !slices.Equal(roles, []string{"analyst", "viewer"}) {
		t.Fatalf("roles from the groups claim: %v", roles)
	}

	// Bob's email is unverified at Keycloak: he is refused when the
	// provider requires verified emails (the default).
	if _, loc = signIn("bob", "bob-password-1"); loc != "/login?ssoError=email_unverified" {
		t.Fatalf("unverified email: %q", loc)
	}
}
