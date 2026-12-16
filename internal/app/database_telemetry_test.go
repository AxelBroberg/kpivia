// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	"github.com/AxelBroberg/kpivia/internal/platform/config"
	"github.com/AxelBroberg/kpivia/internal/platform/database"
	"github.com/AxelBroberg/kpivia/internal/platform/telemetry"
	"github.com/AxelBroberg/kpivia/internal/testutil/pgtest"
)

// TestIntegrationDatabaseTracing checks that queries made while serving a
// request are traced as children of the HTTP server span (HTTP -> DB), that
// query spans carry the statement but not its arguments, that health probes
// stay untraced, and that pool metrics reach the meter provider.
func TestIntegrationDatabaseTracing(t *testing.T) {
	db := pgtest.New(t)
	logger := slog.New(slog.DiscardHandler)
	cfg := config.Default()

	spans := tracetest.NewSpanRecorder()
	reader := sdkmetric.NewManualReader()
	tel, err := telemetry.New(t.Context(), cfg.Telemetry, logger,
		telemetry.WithSpanProcessor(spans), telemetry.WithMetricReader(reader))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tel.Shutdown(context.Background()) })

	pool, err := database.Connect(t.Context(), db.Config(), logger,
		database.WithTelemetry(tel.TracerProvider(), tel.MeterProvider()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if n := len(spans.Ended()); n != 0 {
		t.Fatalf("connecting outside a request created %d spans, want 0", n)
	}

	// Health probes are not traced, and neither are their database pings.
	a, err := New(cfg, logger, WithTelemetry(tel), WithDatabase(pool))
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	a.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("readyz = %d %s", rec.Code, rec.Body)
	}
	if n := len(spans.Ended()); n != 0 {
		t.Fatalf("readyz created %d spans, want 0", n)
	}

	// A handler that queries the database, behind the production HTTP
	// instrumentation: the query span is a child of the server span.
	mux := http.NewServeMux()
	mux.HandleFunc("GET /query", func(w http.ResponseWriter, r *http.Request) {
		var one int
		if err := pool.QueryRow(r.Context(), "SELECT $1::int", 1).Scan(&one); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
	})
	h := tel.HTTPMiddleware()(telemetry.RouteMiddleware(mux))
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/query", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /query = %d %s", rec.Code, rec.Body)
	}

	var httpSpan, query sdktrace.ReadOnlySpan
	for _, s := range spans.Ended() {
		switch s.Name() {
		case "GET /query":
			httpSpan = s
		case "SELECT":
			query = s
		}
	}
	if httpSpan == nil || query == nil {
		names := []string{}
		for _, s := range spans.Ended() {
			names = append(names, s.Name())
		}
		t.Fatalf("want HTTP and SELECT spans, got %q", names)
	}
	if query.InstrumentationScope().Name != "github.com/exaring/otelpgx" {
		t.Errorf("query span scope = %q", query.InstrumentationScope().Name)
	}
	if query.SpanContext().TraceID() != httpSpan.SpanContext().TraceID() ||
		query.Parent().SpanID() != httpSpan.SpanContext().SpanID() {
		t.Errorf("query span is not a child of the HTTP span")
	}
	// The statement is recorded with placeholders; arguments are not.
	attrs := map[string]string{}
	for _, kv := range query.Attributes() {
		attrs[string(kv.Key)] = kv.Value.String()
	}
	if attrs["db.query.text"] != "SELECT $1::int" {
		t.Errorf("db.query.text = %q", attrs["db.query.text"])
	}
	if _, ok := attrs["pgx.query.parameters"]; ok {
		t.Error("query arguments must not be recorded")
	}

	var rm metricdata.ResourceMetrics
	if err := reader.Collect(t.Context(), &rm); err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, sm := range rm.ScopeMetrics {
		if sm.Scope.Name != "github.com/exaring/otelpgx" {
			continue
		}
		for _, m := range sm.Metrics {
			names = append(names, m.Name)
		}
	}
	if len(names) == 0 {
		t.Error("no otelpgx metrics recorded")
	}
	t.Logf("otelpgx metrics: %v", names)
}
