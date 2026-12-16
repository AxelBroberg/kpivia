// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package api_test

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/AxelBroberg/kpivia/internal/api"
	"github.com/AxelBroberg/kpivia/internal/authz"
	"github.com/AxelBroberg/kpivia/internal/platform/health"
	"github.com/AxelBroberg/kpivia/internal/platform/mail"
)

type fakeMailer struct {
	sent []mail.Message
	err  error
}

func (f *fakeMailer) Send(_ context.Context, m mail.Message) error {
	f.sent = append(f.sent, m)
	return f.err
}

func postTestEmail(t *testing.T, m mail.Sender, body string) int {
	t.Helper()
	logger := slog.New(slog.DiscardHandler)
	mux := http.NewServeMux()
	chk := fakeChecker{signedIn: true, perms: map[authz.Permission]bool{authz.SettingsManage: true}}
	api.Register(mux, api.NewServer(api.Deps{Logger: logger, Readiness: health.NewRegistry(logger, 0), Authz: chk, Mailer: m}))
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/mail/test", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec.Code
}

func TestSendTestEmail(t *testing.T) {
	f := &fakeMailer{}
	if got := postTestEmail(t, f, `{"to":"a@example.com"}`); got != http.StatusNoContent || len(f.sent) != 1 || f.sent[0].To != "a@example.com" {
		t.Fatalf("got %d, sent %v", got, f.sent)
	}
	if got := postTestEmail(t, nil, `{"to":"a@example.com"}`); got != http.StatusServiceUnavailable {
		t.Fatalf("unconfigured: %d", got)
	}
	if got := postTestEmail(t, f, `{"to":"not an address"}`); got != http.StatusBadRequest {
		t.Fatalf("bad address: %d", got)
	}
	if got := postTestEmail(t, &fakeMailer{err: errors.New("boom")}, `{"to":"a@example.com"}`); got != http.StatusBadGateway {
		t.Fatalf("smtp failure: %d", got)
	}
}

func TestThirdPartyNotices(t *testing.T) {
	logger := slog.New(slog.DiscardHandler)
	mux := http.NewServeMux()
	api.Register(mux, api.NewServer(api.Deps{Logger: logger, Readiness: health.NewRegistry(logger, 0), Authz: fakeChecker{signedIn: true}}))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/notices", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Third-party notices") || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/plain") {
		t.Fatalf("got %d %q", rec.Code, rec.Header().Get("Content-Type"))
	}
}
