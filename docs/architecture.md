# Kpivia architecture

This document describes the target architecture of Kpivia. Decisions with lasting impact are recorded as ADRs in [`docs/adr`](adr/). Security and compliance design lives in [`security-compliance.md`](security-compliance.md); delivery order lives in [`roadmap.md`](roadmap.md).

## 1. Goals

| Goal                             | What it means in practice                                                                                                                                                                         |
| -------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **Capable**                      | Feature parity with modern BI tools: many connectors, a governed semantic layer, visual query builder, SQL IDE, rich charts, interactive dashboards, sharing, embedding, scheduling, alerts, API. |
| **Fast**                         | p95 < 150 ms for metadata API calls; dashboards render first tile < 1 s on a warm cache; queries are cancellable and streamed.                                                                    |
| **Easy**                         | Business users can answer questions without SQL. One-command install. Sensible defaults everywhere.                                                                                               |
| **Secure & compliant**           | Secure by default, auditable, least privilege, encryption everywhere; maps cleanly to ISO/IEC 27001:2022 Annex A, NIS2 Art. 21, GDPR and the EU Cyber Resilience Act.                             |
| **Self-hosted, lean to operate** | A single stateless binary plus PostgreSQL. No phone-home, no mandatory cloud services. Scales horizontally when needed.                                                                           |

Non-goals (for now): being an ETL/ELT tool, a data warehouse, or a notebook environment.

## 2. System overview

```
                         ┌───────────────────────────── Kpivia server (Go, stateless, N replicas) ─────────────────────────────┐
 Browser (React SPA) ──► │  HTTP edge: TLS, security headers, rate limiting, CSRF, session/token auth                       │
 API clients / CLI  ──► │  REST API (OpenAPI 3.1)  ·  SSE for query progress  ·  embed endpoints (signed JWT)              │
 Embedded iframes   ──► │                                                                                                  │
                         │  ┌──────────────┐ ┌───────────────┐ ┌──────────────┐ ┌──────────────┐ ┌──────────────────────┐ │
                         │  │ Identity &   │ │ Content       │ │ Semantic     │ │ Query engine │ │ Scheduler & workers  │ │
                         │  │ access (RBAC,│ │ (collections, │ │ layer (models│ │ (planner,    │ │ (River jobs: reports,│ │
                         │  │ OIDC, SAML,  │ │ questions,    │ │ metrics,     │ │ dialects,    │ │ alerts, schema sync, │ │
                         │  │ SCIM, MFA)   │ │ dashboards)   │ │ compiler)    │ │ cache, pool) │ │ cache refresh)       │ │
                         │  └──────────────┘ └───────────────┘ └──────────────┘ └──────┬───────┘ └──────────────────────┘ │
                         │  Audit log · Crypto service (envelope encryption) · Observability (OpenTelemetry)  │              │
                         └─────────────┬──────────────────────────────────────────────────────────────────────┼─────────────┘
                                       │                                                                      │
                          PostgreSQL (metadata, jobs, sessions, audit)          Customer data sources (read-only credentials)
                          Object store / volume (exports, cached Parquet)        Postgres · MySQL · SQL Server · ClickHouse · Snowflake
                          Renderer (headless Chromium, sandboxed) for PDF/PNG    BigQuery · Databricks · Trino · Oracle · DuckDB/files …
```

### Deployment units

| Unit                                     | Required | Purpose                                                                                               |
| ---------------------------------------- | -------- | ----------------------------------------------------------------------------------------------------- |
| `kpivia` server                          | yes      | One Go binary: API, embedded SPA, workers. Run 1..N replicas; roles selectable (`--role=web,worker`). |
| PostgreSQL ≥ 16 (18 recommended)         | yes      | Metadata, job queue (River), sessions, audit log.                                                     |
| `kpivia-renderer`                        | optional | Headless Chromium sidecar for PDF/PNG exports and scheduled report images. Network-isolated.          |
| Object storage (S3-compatible) or volume | optional | Large exports, Parquet result cache, uploaded files. Defaults to a local volume.                      |

No Redis, Kafka or Elasticsearch is required. Postgres handles queueing (River), full-text search (`tsvector` + `pg_trgm`), sessions and pub/sub (`LISTEN/NOTIFY`). This keeps the attack surface and operational burden small, which matters for NIS2 asset management and for small self-hosting teams.

## 3. Technology choices

See ADR-0001 for the full reasoning.

### Backend: Go

- **Go 1.26**, standard `net/http` routing with an OpenAPI-first contract (`oapi-codegen` strict server) so frontend, CLI and third parties share one schema.
- **pgx + sqlc** for type-safe metadata access; **goose** for versioned migrations.
- **River** (Postgres-backed) for background jobs and schedules: transactional enqueue, retries, uniqueness, cron.
- **DuckDB (embedded)** for CSV/Parquet/Excel uploads, cross-source joins, post-processing (pivots, totals) and the Parquet result cache.
- **Apache Arrow** as the in-process columnar result format; results are streamed to the client as compact columnar JSON (Arrow IPC for large exports and API consumers).
- **OpenTelemetry** traces, metrics and logs; `slog` structured logging; Prometheus endpoint.

Why Go: a single static binary, low memory, excellent concurrency for fanning out queries and cancelling them, strong standard library for crypto/TLS, mature drivers for every major database, and a security toolchain (`govulncheck`, `gosec`) that fits supply-chain requirements.

### Frontend: React + TypeScript

- **React 19 + TypeScript (strict)**, built with **Vite**.
- **TanStack Router** (type-safe routes, search-param state for shareable URLs) and **TanStack Query** (server cache).
- **Tailwind CSS v4 + shadcn/ui (Radix primitives)** for an accessible, themeable design system (WCAG 2.2 AA).
- **Apache ECharts 6** for visualisations (canvas/SVG, large datasets, rich chart catalogue); **TanStack Table + virtualisation** for tables and pivots.
- **CodeMirror 6** SQL editor with schema-aware autocomplete, formatting and dialect highlighting.
- **dnd-kit + react-grid-layout** for the dashboard canvas.
- **i18next** (English and Swedish first), **Vitest**, **Testing Library**, **Playwright** E2E, **Storybook** for components.
- Typed API client generated from the OpenAPI spec (`openapi-typescript` + `openapi-fetch`).

The SPA is embedded into the Go binary with `go:embed`, served with strict CSP and immutable cache headers.

## 4. Backend module layout

```
cmd/kpivia/                 main: serve, migrate, admin CLI
internal/
  platform/                 config, logging, telemetry, http server, errors, health
  crypto/                   envelope encryption, key rotation, hashing (argon2id)
  identity/                 users, groups, sessions, MFA (TOTP, WebAuthn), OIDC, SAML, SCIM, API tokens
  authz/                    roles, permissions, policy evaluation, data permissions, row/column policies
  audit/                    append-only hash-chained audit log, SIEM export
  datasource/               connector SDK, driver registry, connection pools, schema sync
    connectors/{postgres,mysql,mssql,clickhouse,snowflake,bigquery,...}
  semantic/                 model definitions, validation, metric graph, SQL compiler, dialects
  query/                    query planning, execution, cancellation, limits, result cache
  content/                  collections, questions, dashboards, versions, search
  sharing/                  shares, public links, signed embeds
  schedule/                 subscriptions, alerts, report delivery (email, Slack, Teams, webhook)
  export/                   CSV, XLSX, Parquet, PDF/PNG (via renderer)
  ai/                       optional NL→query assistant (disabled by default)
api/openapi.yaml            source of truth for the HTTP API
migrations/                 goose SQL migrations
web/                        React SPA
deploy/                     docker compose, Helm chart, example configs
```

Modules communicate through Go interfaces inside one process (a modular monolith). Boundaries are enforced with package visibility and `depguard`. Extracting a module into its own service later (for example the query engine) is possible without changing the API.

## 5. Core domain

### 5.1 Data sources and connectors

A connector implements a small SDK interface (`internal/datasource`):

```go
type Connector interface {
    Info() Info                                                  // kind, dialect name, capabilities, options
    Open(ctx context.Context, cfg Config, env Env) (Conn, error) // env.Dialer enforces egress policy and SSH tunnels
}
type Conn interface {
    Ping(ctx context.Context) error
    Introspect(ctx context.Context, scope Scope) (*Schema, error) // tables, columns, PKs, FKs
    Query(ctx context.Context, q Query) (ResultStream, error)      // streaming Arrow record batches, cancellable
    Close() error
}
```

`Info.Dialect` names the `semantic.Dialect` used to compile SQL for the source. `datasource.Source` wraps every connection with the per-source limits, and `internal/datasource/conformance` is the suite every connector must pass.

- Credentials are encrypted at rest (see security doc), never returned by the API, and validated with a "test connection" flow.
- Each source has its own bounded connection pool, statement timeout, max rows and max concurrent queries.
- Connections are read-only by default (read-only transactions / session settings where the engine supports it); Kpivia warns when credentials have write privileges.
- SSH tunnels and TLS (with CA pinning) are first-class connection options.
- Schema sync runs as a background job and stores table/column metadata, inferred semantic types (email, country, currency, PII) and FK relationships.

Initial connectors: PostgreSQL (and compatibles: Redshift, Supabase, Neon, TimescaleDB), MySQL/MariaDB, SQL Server/Azure SQL, ClickHouse, SQLite, DuckDB/MotherDuck, file uploads (CSV, Parquet, Excel). Later: Snowflake, BigQuery, Databricks, Trino/Starburst, Oracle, Athena, Google Sheets, generic REST/JSON.

### 5.2 Semantic layer

The semantic layer is the heart of Kpivia: define business logic once and reuse it everywhere (query builder, dashboards, API, AI assistant).

- **Models** wrap a table or SQL query and declare **dimensions** (with types, time grains, formats), **measures/metrics** (aggregations, ratios, derived and cumulative metrics, period-over-period), **joins** (with cardinality to prevent fan-out) and **segments** (reusable filters).
- Definitions are stored in Postgres and are also serialisable to YAML for **content-as-code** (git sync, code review, CI validation via `kpivia validate`).
- The **compiler** turns a semantic query (`metrics × dimensions × filters × time grain`) into dialect-specific SQL, handling join paths, symmetric aggregates/fan-out protection, time zones and NULL semantics.
- **Governance hooks** live here: row-level policies (e.g. `region = {{user.attributes.region}}`), column masking for PII-tagged fields, certified metrics, ownership and lineage.
- Import adapters for dbt (manifest + MetricFlow semantic models) so teams with existing models are not locked out.

Plain tables are implicitly modelled, so the query builder works on day one and gets better as models are curated.

### 5.3 Query engine

1. A request arrives as either a semantic query (from the builder) or raw SQL (from the SQL editor, if the user has that permission).
2. **Authorisation**: data permissions are checked; row/column policies are injected into the compiled SQL (raw SQL is wrapped/restricted per policy, or denied when policies cannot be guaranteed).
3. **Cache lookup**: key = hash(normalised SQL, source, policy context). Cache tiers: in-memory LRU → Parquet on volume/S3; TTL per model or dashboard; invalidation hooks.
4. **Execution** on the source pool with timeout and cancellation (client disconnect or user cancel propagates via `context`).
5. **Post-processing** in DuckDB where needed (pivots, totals, cross-source joins, blending).
6. **Streaming** results back via SSE/chunked responses; progress and row counts reported.
7. Every execution is recorded (who, source, query hash, duration, rows, outcome) for audit and usage analytics.

Concurrency limits and fair queuing per user and per source protect both Kpivia and the customer databases.

### 5.4 Content

- **Collections** (folders with permissions), **questions** (saved queries + visualisation settings), **dashboards** (tabs, grid layout, text/markdown cards, filters, cross-filtering, drill-down and drill-through, click behaviours), **models** and **metrics**.
- Every save creates a **version**; diff and restore are supported.
- **Search** over all content using Postgres full-text and trigram search, permission-filtered.
- **Verified/certified** badges and ownership for governance.

### 5.5 Sharing, embedding, delivery

- Share with users/groups (view/edit/admin), public links (off by default, expiring, optional password, admin-controlled), and **signed embedding** (JWT with locked parameters and row-level attributes).
- **Subscriptions** (scheduled reports) and **alerts** (threshold, change, missing data) delivered via email (SMTP), Slack, Microsoft Teams and webhooks, with PDF/PNG/CSV/XLSX attachments.
- Export controls per role (who can download, max rows, watermarking) because exports are a primary data-exfiltration channel.

### 5.6 AI assistant (optional)

Off by default. When enabled, administrators choose the provider (self-hosted model such as Ollama/vLLM, or an API provider). The assistant works through the semantic layer, never sees data rows unless explicitly allowed, and every prompt/response is audit-logged. Supports: natural language → question, explain a query, summarise a dashboard.

## 6. Multi-tenancy

Single-organisation by default. Optional **workspaces** provide hard separation (separate content, sources, users) within one installation, enforced by a `workspace_id` on every row plus Postgres row-level security as defence in depth.

## 7. Performance targets

| Area                                  | Target                                                                    |
| ------------------------------------- | ------------------------------------------------------------------------- |
| API (metadata)                        | p95 < 150 ms at 200 req/s per replica                                     |
| Dashboard load (warm cache, 12 tiles) | first tile < 1 s, all tiles < 2 s                                         |
| Query builder → SQL compile           | < 20 ms                                                                   |
| SPA initial load                      | < 250 KB gzip critical JS, route-level code splitting, LCP < 1.5 s        |
| Result rendering                      | 100k-row tables virtualised at 60 fps; charts downsample above 50k points |

Performance budgets are enforced in CI (bundle size check, Go benchmarks, k6 smoke tests).

## 8. Quality and delivery

- Trunk-based development: short-lived branches, PRs to `main`, required CI, squash merges, Conventional Commits, automated releases (release-please) with signed tags.
- Test pyramid: unit (Go `testing`, Vitest), integration with **Testcontainers** against real databases for every connector, contract tests on the OpenAPI spec, Playwright E2E, accessibility checks (axe).
- Supply chain: see the security doc (SBOM, signing, provenance, dependency and secret scanning).
