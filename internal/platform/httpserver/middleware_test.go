// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package httpserver

import (
	"bytes"
	"crypto/tls"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/AxelBroberg/kpivia/internal/platform/logging"
	"github.com/AxelBroberg/kpivia/internal/platform/problem"
	"github.com/AxelBroberg/kpivia/internal/platform/requestid"
)

var discard = slog.New(slog.DiscardHandler)

func TestChainOrder(t *testing.T) {
	var order []string
	mw := func(name string) Middleware {
		return func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				order = append(order, name)
				next.ServeHTTP(w, r)
			})
		}
	}
	h := Chain(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { order = append(order, "h") }), mw("a"), mw("b"))
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
	if got := strings.Join(order, ","); got != "a,b,h" {
		t.Errorf("order = %s, want a,b,h", got)
	}
}

func TestRequestID(t *testing.T) {
	var seen string
	h := RequestID(discard)(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		seen = requestid.FromContext(r.Context())
		if logging.FromContext(r.Context()) == slog.Default() {
			t.Error("request logger not set")
		}
	}))

	tests := []struct {
		name     string
		incoming string
		reuse    bool
	}{
		{"generated when absent", "", false},
		{"reused when valid", "abc-123_X.y", true},
		{"replaced when invalid", "bad id\nwith newline", false},
		{"replaced when too long", strings.Repeat("a", 129), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			if tt.incoming != "" {
				req.Header.Set(requestid.Header, tt.incoming)
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)

			got := rec.Header().Get(requestid.Header)
			if got != seen {
				t.Errorf("header %q != context %q", got, seen)
			}
			if tt.reuse && got != tt.incoming {
				t.Errorf("got %q, want incoming %q", got, tt.incoming)
			}
			if !tt.reuse && (got == tt.incoming || len(got) != 32) {
				t.Errorf("got %q, want a fresh 32-char ID", got)
			}
		})
	}
}

func TestRecover(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, nil))
	h := Chain(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("kaboom secret") }),
		RequestID(logger), Recover())

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/x", nil))

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != problem.ContentType {
		t.Errorf("content type = %q", ct)
	}
	var p problem.Details
	if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
		t.Fatal(err)
	}
	if p.Status != 500 || p.Title != "Internal Server Error" || p.Type != "about:blank" {
		t.Errorf("problem = %+v", p)
	}
	if p.RequestID == "" || p.RequestID != rec.Header().Get(requestid.Header) {
		t.Errorf("problem request ID %q does not match header", p.RequestID)
	}
	if strings.Contains(rec.Body.String(), "kaboom") {
		t.Error("panic value leaked to client")
	}
	if !strings.Contains(logs.String(), "kaboom secret") || !strings.Contains(logs.String(), p.RequestID) {
		t.Errorf("panic not logged with request ID: %s", logs.String())
	}
}

func TestRecoverRepanicsAbortHandler(t *testing.T) {
	h := Recover()(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) }))
	defer func() {
		if p := recover(); p != http.ErrAbortHandler { //nolint:errorlint // identity check
			t.Errorf("recovered %v, want http.ErrAbortHandler", p)
		}
	}()
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
}

func TestSecurityHeaders(t *testing.T) {
	ok := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})
	want := map[string]string{
		"X-Content-Type-Options":  "nosniff",
		"X-Frame-Options":         "DENY",
		"Referrer-Policy":         "no-referrer",
		"Content-Security-Policy": ContentSecurityPolicy,
	}

	rec := httptest.NewRecorder()
	SecurityHeaders(SecurityHeaderOptions{})(ok).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	for k, v := range want {
		if got := rec.Header().Get(k); got != v {
			t.Errorf("%s = %q, want %q", k, got, v)
		}
	}
	for _, directive := range []string{"frame-ancestors 'none'", "object-src 'none'", "script-src 'self'"} {
		if !strings.Contains(rec.Header().Get("Content-Security-Policy"), directive) {
			t.Errorf("CSP lacks %q", directive)
		}
	}
	if strings.Contains(ContentSecurityPolicy, "unsafe-") {
		t.Error("CSP must not contain unsafe-* sources")
	}
	if rec.Header().Get("Strict-Transport-Security") != "" {
		t.Error("HSTS must not be sent over plain HTTP")
	}

	rec = httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.TLS = &tls.ConnectionState{}
	SecurityHeaders(SecurityHeaderOptions{})(ok).ServeHTTP(rec, req)
	if !strings.HasPrefix(rec.Header().Get("Strict-Transport-Security"), "max-age=") {
		t.Error("HSTS missing on TLS request")
	}

	rec = httptest.NewRecorder()
	SecurityHeaders(SecurityHeaderOptions{HSTS: true})(ok).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Header().Get("Strict-Transport-Security") == "" {
		t.Error("HSTS missing when forced")
	}
}

func TestAccessLog(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, nil))
	h := Chain(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTeapot)
		_, _ = w.Write([]byte("hi"))
	}), RequestID(logger), AccessLog())

	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/p?email=a@b.c", nil))

	var rec map[string]any
	if err := json.Unmarshal(logs.Bytes(), &rec); err != nil {
		t.Fatalf("log %q: %v", logs.String(), err)
	}
	if rec["status"] != float64(418) || rec["bytes"] != float64(2) || rec["path"] != "/p" || rec["request_id"] == nil {
		t.Errorf("record = %v", rec)
	}
	if strings.Contains(logs.String(), "a@b.c") {
		t.Error("query string must not be logged")
	}
}

func TestSecurityHeadersEmbedFrameAncestors(t *testing.T) {
	ok := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})
	ancestors := []string{"https://contoso.sharepoint.com", "https://teams.microsoft.com"}
	h := SecurityHeaders(SecurityHeaderOptions{EmbedFrameAncestors: ancestors})(ok)
	get := func(path string) http.Header {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		return rec.Header()
	}

	// Allow-listed ancestors may frame the embed routes only.
	for _, path := range []string{"/embed", "/embed/dashboards/1", "/embed/"} {
		hdr := get(path)
		csp := hdr.Get("Content-Security-Policy")
		if !strings.Contains(csp, "frame-ancestors https://contoso.sharepoint.com https://teams.microsoft.com") ||
			strings.Contains(csp, "'none'; frame") || strings.Count(csp, "frame-ancestors") != 1 {
			t.Errorf("%s: CSP = %q", path, csp)
		}
		if hdr.Get("X-Frame-Options") != "" {
			t.Errorf("%s: X-Frame-Options must be absent on embed routes", path)
		}
		// Nothing else is relaxed.
		for _, d := range []string{"default-src 'self'", "script-src 'self'", "style-src 'self'", "object-src 'none'", "connect-src 'self'"} {
			if !strings.Contains(csp, d) {
				t.Errorf("%s: CSP lacks %q", path, d)
			}
		}
		if strings.Contains(csp, "*;") || strings.Contains(csp, "unsafe-") {
			t.Errorf("%s: CSP relaxed: %q", path, csp)
		}
	}

	// Every other route keeps frame-ancestors 'none', including look-alikes.
	for _, path := range []string{"/", "/dashboards/1", "/api/v1/auth/session", "/embedded", "/embed-x/1", "/x/embed/1", "/EMBED/1"} {
		hdr := get(path)
		if hdr.Get("Content-Security-Policy") != ContentSecurityPolicy || hdr.Get("X-Frame-Options") != "DENY" {
			t.Errorf("%s must not be frameable: CSP=%q XFO=%q", path, hdr.Get("Content-Security-Policy"), hdr.Get("X-Frame-Options"))
		}
	}

	// Without an allow-list the embed routes are as closed as the rest.
	rec := httptest.NewRecorder()
	SecurityHeaders(SecurityHeaderOptions{})(ok).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/embed/dashboards/1", nil))
	if rec.Header().Get("Content-Security-Policy") != ContentSecurityPolicy || rec.Header().Get("X-Frame-Options") != "DENY" {
		t.Error("embed route frameable without an allow-list")
	}
}
