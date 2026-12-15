// Package telemetry sets up OpenTelemetry tracing and metrics for Kpivia.
//
// Privacy by default: no telemetry leaves the host unless an operator enables
// an exporter. With the default configuration the SDK still creates spans, so
// that log records and problem responses carry trace IDs for correlation,
// but nothing is exported, and metrics are only collected when a reader (the
// Prometheus endpoint or an OTLP exporter) is configured.
//
// Kpivia-specific switches are KPIVIA_TELEMETRY_* and KPIVIA_METRICS_ADDR
// (see internal/platform/config). Everything else uses the standard OTEL_*
// variables, read by the OpenTelemetry SDK and exporters: endpoint, headers,
// TLS, timeouts, protocol, sampler and resource attributes. See
// docs/operations/observability.md.
//
// Other modules get instrumentation through the providers:
//
//	tracer := tel.TracerProvider().Tracer("github.com/AxelBroberg/kpivia/internal/query")
//	meter := tel.MeterProvider().Meter("github.com/AxelBroberg/kpivia/internal/query")
//
// For database tracing with pgx, pass the providers to the pgx tracer, for
// example github.com/exaring/otelpgx:
//
//	poolCfg.ConnConfig.Tracer = otelpgx.NewTracer(
//		otelpgx.WithTracerProvider(tel.TracerProvider()),
//		otelpgx.WithMeterProvider(tel.MeterProvider()),
//		otelpgx.WithTrimSQLInSpanName(),
//	)
//
// New also installs the providers as the OpenTelemetry globals, so
// instrumentation libraries that fall back to otel.GetTracerProvider work too.
package telemetry

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strings"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetricgrpc"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetrichttp"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	otelprom "go.opentelemetry.io/otel/exporters/prometheus"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/propagation"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"

	"github.com/AxelBroberg/kpivia/internal/platform/buildinfo"
	"github.com/AxelBroberg/kpivia/internal/platform/config"
)

// ServiceName is the default service.name resource attribute. OTEL_SERVICE_NAME
// overrides it.
const ServiceName = "kpivia"

// OTLP transport protocols, as named by OTEL_EXPORTER_OTLP_PROTOCOL.
const (
	ProtocolGRPC         = "grpc"
	ProtocolHTTPProtobuf = "http/protobuf"
)

// Telemetry owns the tracer and meter providers of the process.
type Telemetry struct {
	cfg     config.Telemetry
	logger  *slog.Logger
	tp      *sdktrace.TracerProvider
	mp      *sdkmetric.MeterProvider
	metrics http.Handler // Prometheus handler; nil when KPIVIA_METRICS_ADDR is unset
}

// Option customises New.
type Option func(*options)

type options struct {
	lookup     config.LookupFunc
	processors []sdktrace.SpanProcessor
	readers    []sdkmetric.Reader
}

// WithLookupEnv sets the function used to read OTEL_* variables that Kpivia
// interprets itself (the OTLP protocol). The default is os.LookupEnv.
func WithLookupEnv(f config.LookupFunc) Option {
	return func(o *options) { o.lookup = f }
}

// WithSpanProcessor registers an additional span processor, for example a
// tracetest.SpanRecorder in tests.
func WithSpanProcessor(sp sdktrace.SpanProcessor) Option {
	return func(o *options) { o.processors = append(o.processors, sp) }
}

// WithMetricReader registers an additional metric reader, for example a
// sdkmetric.ManualReader in tests.
func WithMetricReader(r sdkmetric.Reader) Option {
	return func(o *options) { o.readers = append(o.readers, r) }
}

// New builds the tracer and meter providers described by cfg and installs
// them, together with the W3C trace context propagator and an error handler
// that logs to logger, as the OpenTelemetry globals. Call Shutdown to flush
// and release them.
func New(ctx context.Context, cfg config.Telemetry, logger *slog.Logger, opts ...Option) (*Telemetry, error) {
	o := options{lookup: os.LookupEnv}
	for _, opt := range opts {
		opt(&o)
	}

	res, err := newResource(ctx)
	if err != nil {
		return nil, err
	}

	t := &Telemetry{cfg: cfg, logger: logger}
	ok := false
	defer func() {
		if !ok {
			_ = t.Shutdown(context.WithoutCancel(ctx))
		}
	}()

	tpOpts := []sdktrace.TracerProviderOption{sdktrace.WithResource(res)}
	if cfg.TracesExporter == config.ExporterOTLP {
		exp, err := newTraceExporter(ctx, o.lookup)
		if err != nil {
			return nil, err
		}
		tpOpts = append(tpOpts, sdktrace.WithBatcher(exp))
	}
	for _, sp := range o.processors {
		tpOpts = append(tpOpts, sdktrace.WithSpanProcessor(sp))
	}
	t.tp = sdktrace.NewTracerProvider(tpOpts...)

	mpOpts := []sdkmetric.Option{sdkmetric.WithResource(res)}
	if cfg.MetricsExporter == config.ExporterOTLP {
		exp, err := newMetricExporter(ctx, o.lookup)
		if err != nil {
			return nil, err
		}
		mpOpts = append(mpOpts, sdkmetric.WithReader(sdkmetric.NewPeriodicReader(exp)))
	}
	if cfg.MetricsAddr != "" {
		reader, handler, err := newPrometheus()
		if err != nil {
			return nil, err
		}
		mpOpts = append(mpOpts, sdkmetric.WithReader(reader))
		t.metrics = handler
	}
	for _, r := range o.readers {
		mpOpts = append(mpOpts, sdkmetric.WithReader(r))
	}
	t.mp = sdkmetric.NewMeterProvider(mpOpts...)

	otel.SetTracerProvider(t.tp)
	otel.SetMeterProvider(t.mp)
	otel.SetTextMapPropagator(propagation.TraceContext{})
	otel.SetErrorHandler(otel.ErrorHandlerFunc(func(err error) {
		logger.Warn("opentelemetry error", slog.Any("error", err))
	}))

	logger.Info("telemetry configured",
		slog.String("traces_exporter", string(cfg.TracesExporter)),
		slog.String("metrics_exporter", string(cfg.MetricsExporter)),
		slog.String("metrics_addr", cfg.MetricsAddr),
	)
	ok = true
	return t, nil
}

// TracerProvider returns the tracer provider. Use it to create tracers and
// to configure instrumentation libraries (HTTP clients, pgx).
func (t *Telemetry) TracerProvider() trace.TracerProvider { return t.tp }

// MeterProvider returns the meter provider.
func (t *Telemetry) MeterProvider() metric.MeterProvider { return t.mp }

// Shutdown flushes pending spans and metrics and stops the exporters. It
// respects ctx's deadline and is safe to call more than once.
func (t *Telemetry) Shutdown(ctx context.Context) error {
	var errs []error
	if t.tp != nil {
		if err := t.tp.Shutdown(ctx); err != nil {
			errs = append(errs, fmt.Errorf("tracer provider: %w", err))
		}
	}
	if t.mp != nil {
		if err := t.mp.Shutdown(ctx); err != nil && !errors.Is(err, sdkmetric.ErrReaderShutdown) {
			errs = append(errs, fmt.Errorf("meter provider: %w", err))
		}
	}
	return errors.Join(errs...)
}

// newResource describes this process: service.name=kpivia and the build
// version, overridable with OTEL_SERVICE_NAME and OTEL_RESOURCE_ATTRIBUTES.
func newResource(ctx context.Context) (*resource.Resource, error) {
	res, err := resource.New(ctx,
		resource.WithTelemetrySDK(),
		resource.WithAttributes(
			attribute.String("service.name", ServiceName),
			attribute.String("service.version", buildinfo.Get().Version),
		),
		resource.WithFromEnv(), // last, so that the environment wins
	)
	if err != nil {
		return nil, fmt.Errorf("telemetry resource: %w", err)
	}
	return res, nil
}

// protocol returns the OTLP protocol for signal ("TRACES" or "METRICS"),
// following the OTEL_EXPORTER_OTLP_{SIGNAL_}PROTOCOL precedence. The default
// is http/protobuf, as in the OpenTelemetry specification.
func protocol(lookup config.LookupFunc, signal string) (string, error) {
	for _, key := range []string{"OTEL_EXPORTER_OTLP_" + signal + "_PROTOCOL", "OTEL_EXPORTER_OTLP_PROTOCOL"} {
		v, ok := lookup(key)
		if v = strings.TrimSpace(v); !ok || v == "" {
			continue
		}
		switch v {
		case ProtocolGRPC, ProtocolHTTPProtobuf:
			return v, nil
		default:
			return "", fmt.Errorf("%s: unsupported OTLP protocol %q (use %q or %q)", key, v, ProtocolGRPC, ProtocolHTTPProtobuf)
		}
	}
	return ProtocolHTTPProtobuf, nil
}

// newTraceExporter creates an OTLP span exporter. Endpoint, headers, TLS,
// compression and timeout come from the OTEL_EXPORTER_OTLP_* variables.
// Creating an exporter does not connect; failures surface when exporting.
func newTraceExporter(ctx context.Context, lookup config.LookupFunc) (sdktrace.SpanExporter, error) {
	p, err := protocol(lookup, "TRACES")
	if err != nil {
		return nil, err
	}
	var exp sdktrace.SpanExporter
	if p == ProtocolGRPC {
		exp, err = otlptracegrpc.New(ctx)
	} else {
		exp, err = otlptracehttp.New(ctx)
	}
	if err != nil {
		return nil, fmt.Errorf("otlp trace exporter (%s): %w", p, err)
	}
	return exp, nil
}

// newMetricExporter creates an OTLP metric exporter; see newTraceExporter.
func newMetricExporter(ctx context.Context, lookup config.LookupFunc) (sdkmetric.Exporter, error) {
	p, err := protocol(lookup, "METRICS")
	if err != nil {
		return nil, err
	}
	var exp sdkmetric.Exporter
	if p == ProtocolGRPC {
		exp, err = otlpmetricgrpc.New(ctx)
	} else {
		exp, err = otlpmetrichttp.New(ctx)
	}
	if err != nil {
		return nil, fmt.Errorf("otlp metric exporter (%s): %w", p, err)
	}
	return exp, nil
}

// newPrometheus returns a metric reader that exposes OpenTelemetry metrics in
// the Prometheus format, plus the HTTP handler serving them. A private
// registry is used (not prometheus.DefaultRegisterer) together with the Go
// runtime and process collectors.
func newPrometheus() (sdkmetric.Reader, http.Handler, error) {
	reg := prometheus.NewRegistry()
	if err := reg.Register(collectors.NewGoCollector()); err != nil {
		return nil, nil, fmt.Errorf("prometheus go collector: %w", err)
	}
	if err := reg.Register(collectors.NewProcessCollector(collectors.ProcessCollectorOpts{})); err != nil {
		return nil, nil, fmt.Errorf("prometheus process collector: %w", err)
	}
	exp, err := otelprom.New(otelprom.WithRegisterer(reg))
	if err != nil {
		return nil, nil, fmt.Errorf("prometheus exporter: %w", err)
	}
	h := promhttp.HandlerFor(reg, promhttp.HandlerOpts{
		Registry:          reg, // promhttp_* metrics about the handler itself
		EnableOpenMetrics: true,
	})
	return exp, h, nil
}
