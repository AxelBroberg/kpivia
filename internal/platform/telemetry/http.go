// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package telemetry

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"time"

	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel/propagation"
)

// untracedPaths are not traced or measured: orchestrator probes would
// otherwise dominate traces and request metrics.
var untracedPaths = map[string]bool{
	"/healthz": true,
	"/readyz":  true,
}

// HTTPMiddleware returns middleware that creates a server span and records
// the OpenTelemetry HTTP server metrics (http.server.request.duration, ...)
// for every request except health probes.
//
// Install it outermost, so that the request ID, access log and panic
// recovery middleware run inside the span, and wrap the router with
// RouteMiddleware so that spans are named "{method} {route}" after the
// matched pattern. Before routing, the span is named after the method only:
// URLs never appear in span names.
//
// The query string is hidden from the instrumentation, so url.query is
// never recorded (filter values can be personal data). No request or
// response headers are recorded besides User-Agent.
//
// Unless KPIVIA_TELEMETRY_TRUST_TRACE_CONTEXT is set, an incoming W3C
// traceparent does not become the parent of the server span; it is only
// linked, so clients cannot inject spans into Kpivia's traces or force
// sampling.
func (t *Telemetry) HTTPMiddleware() func(http.Handler) http.Handler {
	opts := []otelhttp.Option{
		otelhttp.WithTracerProvider(t.tp),
		otelhttp.WithMeterProvider(t.mp),
		otelhttp.WithPropagators(propagation.TraceContext{}),
		otelhttp.WithRouteTracking(),
		otelhttp.WithFilter(func(r *http.Request) bool { return !untracedPaths[r.URL.Path] }),
	}
	if !t.cfg.TrustTraceContext {
		opts = append(opts, otelhttp.WithPublicEndpointFn(func(*http.Request) bool { return true }))
	}
	return func(next http.Handler) http.Handler {
		instrumented := otelhttp.NewHandler(restoreQuery(next), "http.server", opts...)
		return hideQuery(instrumented)
	}
}

// RouteMiddleware names the server span created by HTTPMiddleware after the
// route pattern matched by mux and adds the http.route attribute to the span
// and the HTTP metrics. Wrap the http.ServeMux directly with it.
func RouteMiddleware(mux http.Handler) http.Handler {
	return otelhttp.RouteMiddleware(mux)
}

type queryKey struct{}

// hideQuery passes on a copy of r without the query string and keeps the
// original query in the context for restoreQuery.
func hideQuery(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.RawQuery == "" && !r.URL.ForceQuery {
			next.ServeHTTP(w, r)
			return
		}
		u := *r.URL
		u.RawQuery, u.ForceQuery = "", false
		r2 := r.WithContext(context.WithValue(r.Context(), queryKey{}, *r.URL))
		r2.URL = &u
		next.ServeHTTP(w, r2)
	})
}

// restoreQuery undoes hideQuery for the application handlers.
func restoreQuery(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if orig, ok := r.Context().Value(queryKey{}).(url.URL); ok {
			u := orig
			r2 := new(http.Request)
			*r2 = *r
			r2.URL = &u
			r = r2
		}
		next.ServeHTTP(w, r)
	})
}

// MetricsHandler returns the Prometheus handler, or nil when the metrics
// endpoint is disabled (KPIVIA_METRICS_ADDR unset).
func (t *Telemetry) MetricsHandler() http.Handler { return t.metrics }

// MetricsPath is the path of the Prometheus endpoint on KPIVIA_METRICS_ADDR.
const MetricsPath = "/metrics"

// ServeMetrics serves the Prometheus endpoint on KPIVIA_METRICS_ADDR until
// ctx is cancelled. It returns immediately when the endpoint is disabled.
func (t *Telemetry) ServeMetrics(ctx context.Context) error {
	if t.metrics == nil {
		return nil
	}
	ln, err := (&net.ListenConfig{}).Listen(ctx, "tcp", t.cfg.MetricsAddr)
	if err != nil {
		return fmt.Errorf("metrics: listen on %s: %w", t.cfg.MetricsAddr, err)
	}
	return t.serveMetrics(ctx, ln)
}

func (t *Telemetry) serveMetrics(ctx context.Context, ln net.Listener) error {
	mux := http.NewServeMux()
	mux.Handle("GET "+MetricsPath, t.metrics)
	srv := &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    16 << 10,
		ErrorLog:          slog.NewLogLogger(t.logger.Handler(), slog.LevelWarn),
	}

	errc := make(chan error, 1)
	go func() {
		t.logger.InfoContext(ctx, "metrics server listening",
			slog.String("addr", ln.Addr().String()), slog.String("path", MetricsPath))
		errc <- srv.Serve(ln)
	}()
	select {
	case err := <-errc:
		return fmt.Errorf("metrics server: %w", err)
	case <-ctx.Done():
	}

	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		_ = srv.Close()
		return fmt.Errorf("metrics server shutdown: %w", err)
	}
	if err := <-errc; err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("metrics server: %w", err)
	}
	return nil
}
