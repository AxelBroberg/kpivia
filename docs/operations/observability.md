# Observability

Kpivia uses [OpenTelemetry](https://opentelemetry.io/) for traces and metrics, structured JSON logs (`log/slog`) for logging, and can expose metrics to Prometheus. The code lives in `internal/platform/telemetry`.

## Privacy by default

Kpivia does not phone home. With the default configuration **no telemetry leaves the host**:

| Signal                    | Default                                                                                       | Enable with                              |
| ------------------------- | --------------------------------------------------------------------------------------------- | ---------------------------------------- |
| Traces                    | Spans are created in process (so logs and error responses carry trace IDs) but never exported | `KPIVIA_TELEMETRY_TRACES_EXPORTER=otlp`  |
| Metrics (push)            | Off                                                                                           | `KPIVIA_TELEMETRY_METRICS_EXPORTER=otlp` |
| Metrics (Prometheus pull) | Off: no listener is opened                                                                    | `KPIVIA_METRICS_ADDR=host:port`          |
| Logs                      | Written to stderr only                                                                        | Collect stderr with your log shipper     |

Telemetry is operational data about the server. It never contains query results. Span attributes and metric labels contain HTTP method, route pattern, status code, URL path, and the client address and user agent; query strings, request bodies and headers other than `User-Agent` are never recorded.

## Configuration

Kpivia-specific switches (see `internal/platform/config/config.go`):

| Variable                               | Default          | Description                                                                                                                                                                                                                                                                  |
| -------------------------------------- | ---------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `KPIVIA_TELEMETRY_TRACES_EXPORTER`     | `none`           | `none` or `otlp`                                                                                                                                                                                                                                                             |
| `KPIVIA_TELEMETRY_METRICS_EXPORTER`    | `none`           | `none` or `otlp` (periodic push)                                                                                                                                                                                                                                             |
| `KPIVIA_TELEMETRY_TRUST_TRACE_CONTEXT` | `false`          | Continue traces from an incoming W3C `traceparent` header. Enable only when a trusted reverse proxy or gateway sits in front of Kpivia. When off, an incoming trace context is attached as a span _link_, so clients cannot inject spans into your traces or force sampling. |
| `KPIVIA_METRICS_ADDR`                  | unset (disabled) | Listen address of the Prometheus endpoint, for example `127.0.0.1:9464` or `:9464` in a container. Must differ from `KPIVIA_HTTP_ADDR`.                                                                                                                                      |

Everything else uses the standard [OpenTelemetry environment variables](https://opentelemetry.io/docs/specs/otel/configuration/sdk-environment-variables/), read by the OpenTelemetry Go SDK and exporters. The most useful ones:

| Variable                                                                                                    | Purpose                                                                                                                                                                               |
| ----------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `OTEL_EXPORTER_OTLP_ENDPOINT`                                                                               | Collector base URL. Defaults: `http://localhost:4318` (HTTP), `localhost:4317` (gRPC). Per-signal variants `OTEL_EXPORTER_OTLP_TRACES_ENDPOINT` / `..._METRICS_ENDPOINT` override it. |
| `OTEL_EXPORTER_OTLP_PROTOCOL`                                                                               | `http/protobuf` (default) or `grpc`; per-signal `OTEL_EXPORTER_OTLP_TRACES_PROTOCOL` / `..._METRICS_PROTOCOL`. `http/json` is not supported by the Go SDK and is rejected at startup. |
| `OTEL_EXPORTER_OTLP_HEADERS`                                                                                | Extra headers, for example authentication for a hosted backend: `authorization=Bearer%20<token>`.                                                                                     |
| `OTEL_EXPORTER_OTLP_CERTIFICATE`, `..._CLIENT_CERTIFICATE`, `..._CLIENT_KEY`, `OTEL_EXPORTER_OTLP_INSECURE` | TLS to the collector (mTLS supported).                                                                                                                                                |
| `OTEL_EXPORTER_OTLP_TIMEOUT`, `OTEL_EXPORTER_OTLP_COMPRESSION`                                              | Export timeout (ms) and `gzip` compression.                                                                                                                                           |
| `OTEL_TRACES_SAMPLER`, `OTEL_TRACES_SAMPLER_ARG`                                                            | Sampling, for example `parentbased_traceidratio` with `0.1`. Default: `parentbased_always_on`.                                                                                        |
| `OTEL_METRIC_EXPORT_INTERVAL`                                                                               | OTLP metric push interval in ms (default 60000).                                                                                                                                      |
| `OTEL_SERVICE_NAME`                                                                                         | Overrides `service.name` (default `kpivia`).                                                                                                                                          |
| `OTEL_RESOURCE_ATTRIBUTES`                                                                                  | Extra resource attributes, for example `deployment.environment.name=prod,service.instance.id=kpivia-1`.                                                                               |

`OTEL_TRACES_EXPORTER` and `OTEL_METRICS_EXPORTER` are deliberately **not** used: their specified default is `otlp`, which would export without an explicit opt-in. Use the `KPIVIA_TELEMETRY_*` switches instead.

Every span and metric carries the resource attributes `service.name=kpivia`, `service.version` (the build version, see `kpivia version`) and the `telemetry.sdk.*` attributes.

### Example: OpenTelemetry Collector

```sh
KPIVIA_TELEMETRY_TRACES_EXPORTER=otlp \
KPIVIA_TELEMETRY_METRICS_EXPORTER=otlp \
OTEL_EXPORTER_OTLP_ENDPOINT=http://otel-collector:4318 \
OTEL_RESOURCE_ATTRIBUTES=deployment.environment.name=prod \
kpivia serve
```

Spans are sent in batches; on shutdown (SIGTERM) Kpivia stops accepting requests, then flushes pending spans and metrics for up to 10 seconds.

## Traces

- **HTTP server**: every request except the `/healthz` and `/readyz` probes gets a server span. The span is named `{method} {route}` after the matched route pattern, for example `GET /api/v1/version`; requests that match no route are named after the method only. Full URLs never appear in span names.
- **Correlation**: log records written while a span is active carry `trace_id` and `span_id`; every `application/problem+json` error response carries `traceId` next to `requestId`. Ask users to report both.
- **Propagation**: W3C Trace Context (`traceparent`). Baggage is not propagated.
- **Database**: the database layer adds client spans for queries (see "Instrumenting modules" below), so one trace spans HTTP request to SQL statement.

## Metrics

The OpenTelemetry HTTP instrumentation records `http.server.request.duration` (Prometheus: `http_server_request_duration_seconds`, a histogram) with the labels `http_route`, `http_request_method`, `http_response_status_code`, `url_scheme` and the protocol version. Health probes are not counted.

The Prometheus endpoint additionally exposes Go runtime (`go_*`) and process (`process_*`) metrics, and `target_info` with the resource attributes.

### Prometheus endpoint

`/metrics` is served on its own listener, `KPIVIA_METRICS_ADDR`, never on the public port, so that operational data is not exposed to users of the application. It is **disabled by default**: opening an extra listener is an explicit choice, just like exposing the main port. Recommended values:

- Bare metal / VM: `KPIVIA_METRICS_ADDR=127.0.0.1:9464` (scraped by a local agent).
- Container: `KPIVIA_METRICS_ADDR=:9464`, and do not publish port 9464 outside the cluster or compose network.

9464 is the conventional port of the OpenTelemetry Prometheus exporter. The endpoint has no authentication; restrict it with network policy or a firewall.

```yaml
# prometheus.yml
scrape_configs:
  - job_name: kpivia
    static_configs:
      - targets: ["kpivia:9464"]
```

## Logs

Logs are JSON on stderr by default (`KPIVIA_LOG_FORMAT=json`), one record per line, with `request_id` on every request-scoped record and `trace_id`/`span_id` when a span is active. The access log records method, path (without query string), status, size and duration. Ship them with your usual log collector (Vector, Fluent Bit, Promtail, the OpenTelemetry Collector `filelog` receiver).

Exporting logs over OTLP is planned; it is not part of the baseline because the OpenTelemetry Go log exporters are not yet stable.

## Instrumenting modules

`app.App.Telemetry` (`*telemetry.Telemetry`) exposes the tracer and meter providers. They are also installed as the OpenTelemetry globals, but prefer passing them explicitly.

```go
tracer := a.Telemetry.TracerProvider().Tracer("github.com/AxelBroberg/kpivia/internal/query")
ctx, span := tracer.Start(ctx, "query.execute")
defer span.End()
```

The metadata database pool is instrumented with [`github.com/exaring/otelpgx`](https://github.com/exaring/otelpgx) (`database.WithTelemetry` in `internal/platform/database`, wired in `cmd/kpivia`). Queries, batches, connects and pool acquires made while handling a request become child spans of the HTTP span, so a trace runs from the request to PostgreSQL. Span names are the SQL operation (`SELECT`, `INSERT`); the parameterised statement is recorded as `db.query.text`. The meter provider also receives query durations and pool statistics (`pgxpool.*`: connections acquired, idle, waits). Database work outside a request (startup, migrations, background jobs without a span) creates no spans.

Statements carry parameters as placeholders, so bound values (which can be personal data) are not recorded; do not enable options that record query arguments.

Rules for new instrumentation:

- Name spans after operations or templates, never after user input (no raw SQL with literals, no URLs with query strings, no e-mail addresses).
- Keep metric label values low-cardinality: route patterns and status codes, never IDs or user names.
- Do not record credentials, tokens, cookies or query results in attributes or events.
