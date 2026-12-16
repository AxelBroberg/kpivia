// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package api_test

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/AxelBroberg/kpivia/internal/api"
	"github.com/AxelBroberg/kpivia/internal/platform/health"
	"github.com/AxelBroberg/kpivia/internal/platform/problem"
)

func newHandler(t *testing.T) (http.Handler, *health.Registry) {
	t.Helper()
	logger := slog.New(slog.DiscardHandler)
	reg := health.NewRegistry(logger, 0)
	mux := http.NewServeMux()
	api.Register(mux, api.NewServer(api.Deps{Logger: logger, Readiness: reg}))
	return mux, reg
}

func get(t *testing.T, h http.Handler, path string, into any) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	if into != nil {
		if err := json.Unmarshal(rec.Body.Bytes(), into); err != nil {
			t.Fatalf("GET %s: decode %q: %v", path, rec.Body.String(), err)
		}
	}
	return rec
}

func TestHealthz(t *testing.T) {
	h, reg := newHandler(t)
	// Liveness must not depend on readiness checks.
	reg.Register("broken", func(context.Context) error { return errors.New("down") })

	var body struct{ Status string }
	rec := get(t, h, "/healthz", &body)
	if rec.Code != http.StatusOK || body.Status != "ok" {
		t.Fatalf("got %d %+v", rec.Code, body)
	}
}

type readiness struct {
	Status string `json:"status"`
	Checks []struct {
		Name   string `json:"name"`
		Status string `json:"status"`
	} `json:"checks"`
}

func TestReadyzOK(t *testing.T) {
	h, reg := newHandler(t)
	reg.Register("database", func(context.Context) error { return nil })

	var body readiness
	rec := get(t, h, "/readyz", &body)
	if rec.Code != http.StatusOK || body.Status != "ok" {
		t.Fatalf("got %d %+v", rec.Code, body)
	}
	if len(body.Checks) != 1 || body.Checks[0].Name != "database" || body.Checks[0].Status != "ok" {
		t.Errorf("checks = %+v", body.Checks)
	}
}

func TestReadyzNoChecks(t *testing.T) {
	h, _ := newHandler(t)
	rec := get(t, h, "/readyz", nil)
	if rec.Code != http.StatusOK || rec.Body.String() != "{\"checks\":[],\"status\":\"ok\"}\n" {
		t.Fatalf("got %d %q", rec.Code, rec.Body.String())
	}
}

func TestReadyzUnavailable(t *testing.T) {
	h, reg := newHandler(t)
	reg.Register("database", func(context.Context) error { return errors.New("dial tcp 10.0.0.5:5432: refused") })

	var body readiness
	rec := get(t, h, "/readyz", &body)
	if rec.Code != http.StatusServiceUnavailable || body.Status != "unavailable" {
		t.Fatalf("got %d %+v", rec.Code, body)
	}
	if body.Checks[0].Status != "unavailable" {
		t.Errorf("checks = %+v", body.Checks)
	}
	if got := rec.Body.String(); strings.Contains(got, "10.0.0.5") {
		t.Errorf("check error leaked: %s", got)
	}
}

func TestVersion(t *testing.T) {
	h, _ := newHandler(t)
	var body struct{ Version, Commit, BuildTime string }
	rec := get(t, h, "/api/v1/version", &body)
	if rec.Code != http.StatusOK || body.Version == "" || body.Commit == "" || body.BuildTime == "" {
		t.Fatalf("got %d %+v", rec.Code, body)
	}
}

func TestUnknownAPIPathIsProblem(t *testing.T) {
	h, _ := newHandler(t)
	var p problem.Details
	rec := get(t, h, "/api/v1/nope", &p)
	if rec.Code != http.StatusNotFound || rec.Header().Get("Content-Type") != problem.ContentType || p.Status != 404 {
		t.Fatalf("got %d %q %+v", rec.Code, rec.Header().Get("Content-Type"), p)
	}
}
