// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	"github.com/AxelBroberg/kpivia/internal/platform/config"
	"github.com/AxelBroberg/kpivia/internal/platform/logging"
	"github.com/AxelBroberg/kpivia/internal/platform/problem"
	"github.com/AxelBroberg/kpivia/internal/platform/requestid"
	"github.com/AxelBroberg/kpivia/internal/platform/telemetry"
)

// TestTelemetry checks the observability wiring end to end: one span per
// request named after the route, trace IDs in logs and problem responses,
// and the HTTP server duration histogram on the metrics endpoint.
func TestRunWithMetricsServer(t *testing.T) {
	cfg := config.Default()
	cfg.HTTP.Addr = "127.0.0.1:0"
	cfg.Telemetry.MetricsAddr = "127.0.0.1:0"
	a, err := New(cfg, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- a.Run(ctx) }()
	time.Sleep(100 * time.Millisecond)
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Run: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Run did not return")
	}
}

func TestTelemetry(t *testing.T) {
	var logs bytes.Buffer
	logger := logging.New(&logs, config.Log{Level: slog.LevelInfo, Format: config.LogFormatJSON})
	cfg := config.Default()
	cfg.Telemetry.MetricsAddr = "127.0.0.1:0"
	spans := tracetest.NewSpanRecorder()
	a, err := New(cfg, logger, WithTelemetryOptions(telemetry.WithSpanProcessor(spans)))
	if err != nil {
		t.Fatal(err)
	}
	h := a.Handler()

	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/api/v1/version?q=secret", nil))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/unknown", nil))

	ended := spans.Ended()
	if len(ended) != 2 {
		t.Fatalf("got %d spans, want 2", len(ended))
	}
	if ended[0].Name() != "GET /api/v1/version" || ended[1].Name() != "GET /api/" {
		t.Errorf("span names = %q, %q", ended[0].Name(), ended[1].Name())
	}

	// problem+json carries the trace ID next to the request ID.
	var p problem.Details
	if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
		t.Fatal(err)
	}
	if p.TraceID != ended[1].SpanContext().TraceID().String() || p.RequestID != rec.Header().Get(requestid.Header) {
		t.Errorf("problem = %+v, want trace %s", p, ended[1].SpanContext().TraceID())
	}

	// Access log records carry the trace and span IDs of the request span.
	found := 0
	for line := range strings.SplitSeq(strings.TrimSpace(logs.String()), "\n") {
		var r map[string]any
		if err := json.Unmarshal([]byte(line), &r); err != nil {
			t.Fatal(err)
		}
		if r["msg"] != "http request" {
			continue
		}
		found++
		traceID := ended[found-1].SpanContext().TraceID().String()
		if r["trace_id"] != traceID || r["span_id"] == nil {
			t.Errorf("access log %v, want trace_id %s", r, traceID)
		}
	}
	if found != 2 {
		t.Errorf("found %d access log records, want 2", found)
	}
	if strings.Contains(logs.String(), "secret") {
		t.Error("query string leaked into logs")
	}

	mrec := httptest.NewRecorder()
	a.Telemetry.MetricsHandler().ServeHTTP(mrec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	body := mrec.Body.String()
	for _, want := range []string{
		`http_server_request_duration_seconds_bucket{`,
		`http_route="/api/v1/version"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("metrics lack %s", want)
		}
	}
}
