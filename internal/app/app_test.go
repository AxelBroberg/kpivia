package app

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/AxelBroberg/kpivia/internal/platform/config"
)

func TestRoutes(t *testing.T) {
	a, err := New(config.Default(), slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	h := a.Handler()

	tests := []struct {
		path   string
		status int
		ctype  string
	}{
		{"/healthz", http.StatusOK, "application/json"},
		{"/readyz", http.StatusOK, "application/json"},
		{"/api/v1/version", http.StatusOK, "application/json"},
		{"/api/v1/unknown", http.StatusNotFound, "application/problem+json"},
		{"/", http.StatusOK, "text/html"},
		{"/collections/1", http.StatusOK, "text/html"},
	}
	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tt.path, nil))
			if rec.Code != tt.status {
				t.Fatalf("status = %d, want %d", rec.Code, tt.status)
			}
			if !strings.HasPrefix(rec.Header().Get("Content-Type"), tt.ctype) {
				t.Errorf("Content-Type = %q, want %q", rec.Header().Get("Content-Type"), tt.ctype)
			}
			for _, hdr := range []string{"Content-Security-Policy", "X-Content-Type-Options", "X-Request-Id"} {
				if rec.Header().Get(hdr) == "" {
					t.Errorf("missing %s", hdr)
				}
			}
		})
	}
}
