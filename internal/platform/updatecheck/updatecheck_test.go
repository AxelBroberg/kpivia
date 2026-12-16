// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package updatecheck

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestNewer(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"1.2.0", "1.1.9", true},
		{"v1.10.0", "1.9.0", true},
		{"1.0.0", "1.0.0", false},
		{"1.0.0", "1.0.0-rc.1", true},
		{"1.0.0-rc.1", "1.0.0", false},
		{"1.0.1", "dev", false},
		{"junk", "1.0.0", false},
	} {
		if got := Newer(c.a, c.b); got != c.want {
			t.Errorf("Newer(%q,%q)=%v want %v", c.a, c.b, got, c.want)
		}
	}
}

func check(t *testing.T, current, body string, code int) Status {
	t.Helper()
	var ua string
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ua = r.Header.Get("User-Agent")
		w.WriteHeader(code)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	c := New(true, srv.URL, current, slog.New(slog.NewTextHandler(io.Discard, nil)))
	c.client = srv.Client()
	c.Check(context.Background())
	if ua != "kpivia/"+current {
		t.Errorf("User-Agent = %q", ua)
	}
	return c.Status()
}

func TestCheck(t *testing.T) {
	st := check(t, "1.0.0", `{"tag_name":"v1.1.0","html_url":"https://github.com/x/y/releases/tag/v1.1.0","body":"### Security\n- fix","published_at":"2026-12-01T00:00:00Z"}`, 200)
	if !st.UpdateAvailable || !st.Security || st.Latest != "1.1.0" || st.ReleaseURL == "" || st.CheckedAt.IsZero() {
		t.Fatalf("%+v", st)
	}
	st = check(t, "1.1.0", `{"tag_name":"v1.1.0","html_url":"javascript:x","body":"features"}`, 200)
	if st.UpdateAvailable || st.Security || st.ReleaseURL != "" {
		t.Fatalf("%+v", st)
	}
	st = check(t, "dev", `{"tag_name":"v9.0.0"}`, 200)
	if st.UpdateAvailable {
		t.Fatalf("dev build must not report updates: %+v", st)
	}
	st = check(t, "1.0.0", `{}`, 500)
	if st.Error == "" || st.Latest != "" {
		t.Fatalf("%+v", st)
	}
	st = check(t, "1.0.0", `{"tag_name":"v2.0.0","prerelease":true}`, 200)
	if st.Error == "" || st.UpdateAvailable {
		t.Fatalf("%+v", st)
	}
}

func TestDisabledRunReturns(t *testing.T) {
	c := New(false, "https://x", "1.0.0", slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err := c.Run(context.Background()); err != nil || c.Status().Enabled {
		t.Fatal("disabled checker must not run")
	}
}
