// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package telemetry

import (
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"

	"github.com/AxelBroberg/kpivia/internal/platform/config"
)

var discard = slog.New(slog.DiscardHandler)

type testKey struct{}

func noEnv(string) (string, bool) { return "", false }

func newTestTelemetry(t *testing.T, cfg config.Telemetry) (*Telemetry, *tracetest.SpanRecorder) {
	t.Helper()
	rec := tracetest.NewSpanRecorder()
	tel, err := New(context.Background(), cfg, discard, WithLookupEnv(noEnv), WithSpanProcessor(rec))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tel.Shutdown(context.Background()) })
	return tel, rec
}

// testHandler mimics the production layout: instrumentation outermost, a
// middleware that copies the request, and RouteMiddleware around the mux.
func testHandler(tel *Telemetry, inner http.HandlerFunc) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/items/{id}", inner)
	mux.HandleFunc("GET /healthz", inner)
	copyCtx := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), testKey{}, 1)))
		})
	}
	return tel.HTTPMiddleware()(copyCtx(RouteMiddleware(mux)))
}

func TestHTTPSpanNamedByRoute(t *testing.T) {
	tel, rec := newTestTelemetry(t, config.Telemetry{})
	var seenQuery string
	var seenSpan trace.SpanContext
	h := testHandler(tel, func(w http.ResponseWriter, r *http.Request) {
		seenQuery = r.URL.RawQuery
		seenSpan = trace.SpanContextFromContext(r.Context())
		w.WriteHeader(http.StatusNoContent)
	})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/items/42?email=alice@example.com", nil)
	req.Header.Set("Authorization", "Bearer secret-token")
	req.Header.Set("Cookie", "session=secret-cookie")
	h.ServeHTTP(httptest.NewRecorder(), req)

	if seenQuery != "email=alice@example.com" {
		t.Errorf("handler saw query %q, want it restored", seenQuery)
	}
	spans := rec.Ended()
	if len(spans) != 1 {
		t.Fatalf("got %d spans, want 1", len(spans))
	}
	s := spans[0]
	if s.Name() != "GET /api/v1/items/{id}" {
		t.Errorf("span name = %q", s.Name())
	}
	if s.SpanKind() != trace.SpanKindServer || s.SpanContext().TraceID() != seenSpan.TraceID() {
		t.Errorf("kind %v, trace %s; handler saw %s", s.SpanKind(), s.SpanContext().TraceID(), seenSpan.TraceID())
	}
	attrs := map[string]string{}
	for _, kv := range s.Attributes() {
		attrs[string(kv.Key)] = kv.Value.String()
	}
	if attrs["http.route"] != "/api/v1/items/{id}" {
		t.Errorf("http.route = %q", attrs["http.route"])
	}
	if _, ok := attrs["url.query"]; ok {
		t.Errorf("url.query recorded: %v", attrs)
	}
	for k, v := range attrs {
		for _, secret := range []string{"alice@example.com", "secret-token", "secret-cookie"} {
			if strings.Contains(v, secret) {
				t.Errorf("attribute %s leaks %q", k, secret)
			}
		}
	}
}

func TestHTTPUnmatchedRouteUsesMethodOnly(t *testing.T) {
	tel, rec := newTestTelemetry(t, config.Telemetry{})
	h := testHandler(tel, func(http.ResponseWriter, *http.Request) {})
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/nope/secret?x=1", nil))
	spans := rec.Ended()
	if len(spans) != 1 || spans[0].Name() != "GET" {
		t.Fatalf("spans = %v", spans)
	}
}

func TestHTTPHealthProbesNotTraced(t *testing.T) {
	tel, rec := newTestTelemetry(t, config.Telemetry{})
	h := testHandler(tel, func(http.ResponseWriter, *http.Request) {})
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if n := len(rec.Ended()); n != 0 {
		t.Errorf("got %d spans for /healthz, want 0", n)
	}
}

func TestHTTPIncomingTraceContext(t *testing.T) {
	const parent = "00-0af7651916cd43dd8448eb211c80319c-b7ad6b7169203331-01"
	remoteTrace := "0af7651916cd43dd8448eb211c80319c"

	run := func(t *testing.T, trust bool) sdktrace.ReadOnlySpan {
		tel, rec := newTestTelemetry(t, config.Telemetry{TrustTraceContext: trust})
		h := testHandler(tel, func(http.ResponseWriter, *http.Request) {})
		req := httptest.NewRequest(http.MethodGet, "/api/v1/items/1", nil)
		req.Header.Set("Traceparent", parent)
		h.ServeHTTP(httptest.NewRecorder(), req)
		return rec.Ended()[0]
	}

	t.Run("untrusted by default", func(t *testing.T) {
		s := run(t, false)
		if s.SpanContext().TraceID().String() == remoteTrace || s.Parent().IsValid() {
			t.Error("incoming trace context must not become the parent")
		}
		if len(s.Links()) != 1 || s.Links()[0].SpanContext.TraceID().String() != remoteTrace {
			t.Errorf("want a link to the remote span, got %v", s.Links())
		}
	})
	t.Run("trusted", func(t *testing.T) {
		s := run(t, true)
		if s.SpanContext().TraceID().String() != remoteTrace {
			t.Errorf("trace ID = %s, want %s", s.SpanContext().TraceID(), remoteTrace)
		}
	})
}

func TestMetricsEndpoint(t *testing.T) {
	tel, _ := newTestTelemetry(t, config.Telemetry{MetricsAddr: "127.0.0.1:0"})
	if tel.MetricsHandler() == nil {
		t.Fatal("metrics handler is nil")
	}
	h := testHandler(tel, func(http.ResponseWriter, *http.Request) {})
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/api/v1/items/7", nil))

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- tel.serveMetrics(ctx, ln) }()

	resp, err := http.Get("http://" + ln.Addr().String() + MetricsPath)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", resp.StatusCode)
	}
	text := string(body)
	for _, want := range []string{
		"http_server_request_duration_seconds_bucket",
		`http_route="/api/v1/items/{id}"`,
		"go_goroutines",
		`service_name="kpivia"`,
	} {
		if !strings.Contains(text, want) {
			t.Errorf("metrics lack %s", want)
		}
	}

	resp, err = http.Get("http://" + ln.Addr().String() + "/other")
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("/other status = %d, want 404", resp.StatusCode)
	}

	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("serveMetrics: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("metrics server did not stop")
	}
}

func TestMetricsDisabledByDefault(t *testing.T) {
	tel, _ := newTestTelemetry(t, config.Telemetry{})
	if tel.MetricsHandler() != nil {
		t.Error("metrics handler must be nil when KPIVIA_METRICS_ADDR is unset")
	}
	if err := tel.ServeMetrics(context.Background()); err != nil {
		t.Errorf("ServeMetrics: %v", err)
	}
}

func TestProtocol(t *testing.T) {
	env := func(m map[string]string) config.LookupFunc {
		return func(k string) (string, bool) { v, ok := m[k]; return v, ok }
	}
	tests := []struct {
		env     map[string]string
		want    string
		wantErr bool
	}{
		{nil, ProtocolHTTPProtobuf, false},
		{map[string]string{"OTEL_EXPORTER_OTLP_PROTOCOL": "grpc"}, ProtocolGRPC, false},
		{map[string]string{"OTEL_EXPORTER_OTLP_PROTOCOL": "grpc", "OTEL_EXPORTER_OTLP_TRACES_PROTOCOL": "http/protobuf"}, ProtocolHTTPProtobuf, false},
		{map[string]string{"OTEL_EXPORTER_OTLP_PROTOCOL": "http/json"}, "", true},
	}
	for _, tt := range tests {
		got, err := protocol(env(tt.env), "TRACES")
		if (err != nil) != tt.wantErr || got != tt.want {
			t.Errorf("protocol(%v) = %q, %v; want %q (error %v)", tt.env, got, err, tt.want, tt.wantErr)
		}
	}
}

func TestOTLPExporters(t *testing.T) {
	// Exporters connect lazily, so New succeeds without a collector. Point
	// them at a closed port and a short timeout so Shutdown returns quickly.
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:1")
	t.Setenv("OTEL_EXPORTER_OTLP_TIMEOUT", "100")
	for _, p := range []string{ProtocolGRPC, ProtocolHTTPProtobuf} {
		t.Run(p, func(t *testing.T) {
			lookup := func(k string) (string, bool) {
				if k == "OTEL_EXPORTER_OTLP_PROTOCOL" {
					return p, true
				}
				return "", false
			}
			tel, err := New(context.Background(), config.Telemetry{
				TracesExporter:  config.ExporterOTLP,
				MetricsExporter: config.ExporterOTLP,
			}, discard, WithLookupEnv(lookup))
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_ = tel.Shutdown(ctx) // export to the closed port fails; must not hang
		})
	}

	bad := func(k string) (string, bool) { return "http/json", k == "OTEL_EXPORTER_OTLP_PROTOCOL" }
	if _, err := New(context.Background(), config.Telemetry{TracesExporter: config.ExporterOTLP}, discard, WithLookupEnv(bad)); err == nil {
		t.Error("want error for unsupported protocol")
	}
}

func TestResource(t *testing.T) {
	t.Setenv("OTEL_RESOURCE_ATTRIBUTES", "deployment.environment.name=test")
	res, err := newResource(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, kv := range res.Attributes() {
		got[string(kv.Key)] = kv.Value.String()
	}
	if got["service.name"] != ServiceName || got["service.version"] == "" || got["deployment.environment.name"] != "test" {
		t.Errorf("resource = %v", got)
	}

	t.Setenv("OTEL_SERVICE_NAME", "kpivia-eu")
	res, err = newResource(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, kv := range res.Attributes() {
		if kv.Key == "service.name" && kv.Value.String() != "kpivia-eu" {
			t.Errorf("OTEL_SERVICE_NAME not applied: %s", kv.Value.String())
		}
	}
}
