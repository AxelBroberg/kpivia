// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/AxelBroberg/kpivia/internal/platform/config"
	"github.com/AxelBroberg/kpivia/internal/testutil/pgtest"
)

func TestMain(m *testing.M) { pgtest.Main(m) }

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

func TestIntegrationDatabaseReadiness(t *testing.T) {
	db := pgtest.New(t)
	a, err := New(config.Default(), slog.New(slog.DiscardHandler), WithDatabase(db.Pool))
	if err != nil {
		t.Fatal(err)
	}
	ready := func() (int, string) {
		rec := httptest.NewRecorder()
		a.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))
		return rec.Code, rec.Body.String()
	}
	if code, body := ready(); code != http.StatusOK || !strings.Contains(body, `"database"`) {
		t.Fatalf("readyz = %d %s", code, body)
	}
	db.Pool.Close()
	if code, _ := ready(); code != http.StatusServiceUnavailable {
		t.Errorf("readyz with closed pool = %d, want 503", code)
	}
}

func TestIntegrationAuditExportWiring(t *testing.T) {
	db := pgtest.New(t)
	cfg := config.Default()
	cfg.AuditExport.WebhookURL = "http://siem.example.com/hook" // plain HTTP to a remote host
	cfg.AuditExport.WebhookSecret = strings.Repeat("s", 32)
	if _, err := New(cfg, slog.New(slog.DiscardHandler), WithDatabase(db.Pool)); err == nil || !strings.Contains(err.Error(), "https") {
		t.Fatalf("insecure webhook accepted: %v", err)
	}
	cfg.AuditExport.WebhookURL = "https://siem.example.com/hook"
	cfg.AuditExport.SyslogAddr = "udp://127.0.0.1:514"
	a, err := New(cfg, slog.New(slog.DiscardHandler), WithDatabase(db.Pool))
	if err != nil {
		t.Fatal(err)
	}
	if a.auditExporter == nil {
		t.Error("exporter not created")
	}
}
