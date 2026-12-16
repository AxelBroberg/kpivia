// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package sso

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/AxelBroberg/kpivia/internal/datasource/netguard"
)

func TestMapClaims(t *testing.T) {
	claims := map[string]any{
		"sub": "u1", "email": " Ada@Example.com ", "email_verified": true, "name": "Ada Lovelace",
		"groups": []any{"a", "b", "a", 7, ""}, "amr": []any{"pwd", "OTP"},
		"realm_access":              map[string]any{"roles": []any{"x"}},
		"https://example.com/roles": "solo",
	}
	id, err := MapClaims("email", "name", "groups", false, claims)
	if err != nil {
		t.Fatal(err)
	}
	if id.Subject != "u1" || id.Email != "Ada@Example.com" || !id.EmailVerified || id.Name != "Ada Lovelace" ||
		!slices.Equal(id.Groups, []string{"a", "b"}) || !id.MFAAsserted {
		t.Fatalf("%+v", id)
	}
	if id, _ = MapClaims("email", "name", "realm_access.roles", false, claims); !slices.Equal(id.Groups, []string{"x"}) {
		t.Fatalf("nested path: %v", id.Groups)
	}
	if id, _ = MapClaims("email", "name", "https://example.com/roles", false, claims); !slices.Equal(id.Groups, []string{"solo"}) {
		t.Fatalf("URL claim name: %v", id.Groups)
	}
	if id, _ = MapClaims("email", "name", "missing.path", false, claims); len(id.Groups) != 0 {
		t.Fatalf("missing: %v", id.Groups)
	}

	for what, c := range map[string]map[string]any{
		"no sub": {"email": "a@b.c"}, "numeric sub": {"sub": 5}, "empty sub": {"sub": ""}, "long sub": {"sub": strings.Repeat("x", 256)},
	} {
		if _, err := MapClaims("email", "name", "groups", false, c); err == nil {
			t.Errorf("%s accepted", what)
		}
	}
	// email_verified is only true for a boolean true or the string "true".
	for v, want := range map[any]bool{true: true, "true": true, "TRUE": true, false: false, "false": false, "yes": false, 1: false, nil: false} {
		got, _ := MapClaims("email", "name", "groups", false, map[string]any{"sub": "s", "email_verified": v})
		if got.EmailVerified != want {
			t.Errorf("email_verified %v: %v", v, got.EmailVerified)
		}
	}
	// email_verified describes the "email" claim only: for another email
	// claim the address is verified only when the provider is trusted.
	custom := map[string]any{"sub": "s", "upn": "a@b.c", "email": "other@b.c", "email_verified": true}
	if got, _ := MapClaims("upn", "name", "groups", false, custom); got.Email != "a@b.c" || got.EmailVerified {
		t.Errorf("custom email claim without trust: %+v", got)
	}
	if got, _ := MapClaims("upn", "name", "groups", true, custom); !got.EmailVerified {
		t.Errorf("custom email claim with trust: %+v", got)
	}
	if got, _ := MapClaims("upn", "name", "groups", true, map[string]any{"sub": "s", "upn": "a@b.c"}); !got.EmailVerified {
		t.Errorf("trusted custom claim: %+v", got)
	}
	if got, _ := MapClaims("email", "name", "groups", true, map[string]any{"sub": "s", "email": "a@b.c", "email_verified": false}); got.EmailVerified {
		t.Errorf("trust must not override an unverified standard claim: %+v", got)
	}
	// amr: only multi-factor methods count.
	for amr, want := range map[string]bool{"mfa": true, "otp": true, "hwk": true, "pwd": false, "sms": false} {
		got, _ := MapClaims("email", "name", "groups", false, map[string]any{"sub": "s", "amr": []any{"pwd", amr}})
		if got.MFAAsserted != want {
			t.Errorf("amr %s: %v", amr, got.MFAAsserted)
		}
	}
	// Bounded input.
	many := make([]any, 2000)
	for i := range many {
		many[i] = strings.Repeat("g", 10) + string(rune('a'+i%26)) + strings.Repeat("h", i%7) + url.QueryEscape(strings.Repeat("z", i%50))
	}
	if got, _ := MapClaims("email", "name", "groups", false, map[string]any{"sub": "s", "groups": many}); len(got.Groups) > maxGroups {
		t.Fatalf("%d groups", len(got.Groups))
	}
	if got, _ := MapClaims("email", "name", "groups", false, map[string]any{"sub": "s", "groups": []any{strings.Repeat("x", 300)}}); len(got.Groups) != 0 {
		t.Fatal("oversized group accepted")
	}
}

func TestDesiredRoles(t *testing.T) {
	m := []GroupRole{{"a", "viewer"}, {"b", "editor"}, {"c", "viewer"}, {"d", "analyst"}}
	if got := DesiredRoles(m, []string{"c", "a", "b", "zzz"}); !slices.Equal(got, []string{"editor", "viewer"}) {
		t.Fatalf("%v", got)
	}
	if got := DesiredRoles(m, []string{"A"}); len(got) != 0 {
		t.Fatalf("matching must be exact: %v", got)
	}
	if got := DesiredRoles(nil, []string{"a"}); len(got) != 0 {
		t.Fatalf("%v", got)
	}
}

func TestSafeRedirect(t *testing.T) {
	for in, want := range map[string]string{
		"/dashboards?x=1#y": "/dashboards?x=1#y", "/": "/", "": "/", "dashboards": "/", "//evil.com": "/", "/\\evil.com": "/",
		"https://evil.com": "/", "http:evil": "/", "/a\nb": "/", "/\t/evil.com": "/", "\\\\evil": "/", "/" + strings.Repeat("a", 3000): "/",
	} {
		if got := SafeRedirect(in); got != want {
			t.Errorf("SafeRedirect(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestStateHandling(t *testing.T) {
	a, err := newSecret()
	if err != nil {
		t.Fatal(err)
	}
	b, _ := newSecret()
	if a == b || len(a) < 43 {
		t.Fatalf("secrets %q %q", a, b)
	}
	if !sameState(a, a) || sameState(a, b) || sameState("", "") || sameState(a, "") || sameState("", a) || sameState(a, a+"x") {
		t.Fatal("state comparison")
	}
	if sameState(strings.Repeat("x", 200), strings.Repeat("x", 200)) {
		t.Fatal("oversized state accepted")
	}
	if !sameNonce(a, a) || sameNonce(a, b) || sameNonce("", "") || sameNonce(a, "") {
		t.Fatal("nonce comparison")
	}
	if string(hashState(a)) == a || len(hashState(a)) != 32 || string(hashState(a)) == string(hashState(b)) {
		t.Fatal("state hash")
	}
}

func TestValidateIssuerURL(t *testing.T) {
	ok := []string{"https://idp.example.com", "https://idp.example.com/realms/x", "http://localhost:8080/realms/x", "http://127.0.0.1:9000", "http://[::1]:9000"}
	bad := []string{"", "idp.example.com", "http://idp.example.com", "ftp://x", "https://user:pw@idp.example.com", "https://idp.example.com/?a=1",
		"https://idp.example.com/#frag", "https:///path", "javascript:alert(1)", "http://localhost.evil.com"}
	for _, u := range ok {
		if err := ValidateIssuerURL(u); err != nil {
			t.Errorf("%q: %v", u, err)
		}
	}
	for _, u := range bad {
		if err := ValidateIssuerURL(u); err == nil {
			t.Errorf("%q accepted", u)
		}
	}
}

func TestHTTPClientLimits(t *testing.T) {
	big := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		// No Content-Length: the limit must hold while streaming.
		w.Header().Set("Transfer-Encoding", "chunked")
		for range 3 {
			_, _ = w.Write([]byte(strings.Repeat("x", 512<<10)))
			w.(http.Flusher).Flush()
		}
	}))
	defer big.Close()
	c := newHTTPClient(loopback)
	resp, err := c.Get(big.URL) //nolint:noctx // test
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	buf := make([]byte, 4<<20)
	var n int
	var rerr error
	for rerr == nil {
		var m int
		m, rerr = resp.Body.Read(buf[n:])
		n += m
	}
	if rerr == nil || n > maxResponseBytes || !strings.Contains(rerr.Error(), "too large") {
		t.Fatalf("read %d bytes, err %v", n, rerr)
	}

	// Redirects to plain http on another host, and to link-local addresses,
	// are refused; so are non-https requests to other hosts.
	redir := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://idp.example.com/steal", http.StatusFound)
	}))
	defer redir.Close()
	if resp, err := c.Get(redir.URL); err == nil { //nolint:noctx // test
		_ = resp.Body.Close()
		t.Fatal("redirect to plain http followed")
	}
	if resp, err := c.Get("http://idp.example.com/"); err == nil { //nolint:noctx // test
		_ = resp.Body.Close()
		t.Fatal("plain http to a remote host allowed")
	}
	if resp, err := c.Get("https://169.254.169.254/latest/meta-data"); err == nil { //nolint:noctx // test
		_ = resp.Body.Close()
		t.Fatal("metadata address reachable")
	}
}

var loopback = []netip.Prefix{netip.MustParsePrefix("127.0.0.0/8"), netip.MustParsePrefix("::1/128")}

func TestHTTPClientEgressPolicy(t *testing.T) {
	idp := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("ok")) }))
	defer idp.Close()

	get := func(c *http.Client, u string) error {
		resp, err := c.Get(u) //nolint:noctx // test
		if err == nil {
			_ = resp.Body.Close()
		}
		return err
	}
	// The default refuses a loopback identity provider.
	if err := get(newHTTPClient(nil), idp.URL); err == nil || !errors.Is(err, netguard.ErrDenied) {
		t.Errorf("default policy reached loopback: %v", err)
	}
	// Opting in allows exactly the listed range.
	if err := get(newHTTPClient(loopback), idp.URL); err != nil {
		t.Errorf("opt-in refused loopback: %v", err)
	}
	other := []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")}
	if err := get(newHTTPClient(other), idp.URL); err == nil {
		t.Error("allowing 10.0.0.0/8 opened loopback")
	}
	// Link-local and metadata addresses stay refused whatever is allowed.
	all := []netip.Prefix{netip.MustParsePrefix("0.0.0.0/0"), netip.MustParsePrefix("::/0")}
	if err := get(newHTTPClient(all), "https://169.254.169.254/"); err == nil || !errors.Is(err, netguard.ErrDenied) {
		t.Errorf("metadata address reachable: %v", err)
	}
}

func TestEgressPolicyRanges(t *testing.T) {
	p := EgressPolicy(nil)
	for _, a := range []string{"127.0.0.1", "::1", "10.1.2.3", "172.16.0.1", "172.31.255.255", "192.168.1.1", "fd12::1", "169.254.169.254", "100.64.0.1", "::ffff:10.0.0.1"} {
		if p.Permits(netip.MustParseAddr(a)) {
			t.Errorf("%s permitted by default", a)
		}
	}
	for _, a := range []string{"8.8.8.8", "93.184.216.34", "2606:4700::1111"} {
		if !p.Permits(netip.MustParseAddr(a)) {
			t.Errorf("%s refused", a)
		}
	}
	q := EgressPolicy([]netip.Prefix{netip.MustParsePrefix("10.5.0.0/16")})
	if !q.Permits(netip.MustParseAddr("10.5.1.1")) || q.Permits(netip.MustParseAddr("10.6.0.1")) {
		t.Error("allow list not honoured")
	}
}
