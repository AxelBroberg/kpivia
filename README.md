# Kpivia

Kpivia is a modern, self-hosted business intelligence platform: connect your databases, model your metrics once, explore with a visual query builder or SQL, and share fast, interactive dashboards. Built secure-by-default for organisations that must meet ISO/IEC 27001, NIS2 and GDPR.

> Status: early development. See [docs/roadmap.md](docs/roadmap.md).

## Documentation

- [Installation](docs/operations/install.md) (Docker Compose, verifying release signatures)
- [Architecture](docs/architecture.md)
- [Security and compliance design](docs/security-compliance.md) (ISO/IEC 27001, NIS2, GDPR, CRA)
- [Roadmap](docs/roadmap.md)
- [Operations: metadata database](docs/operations/database.md)
- [Operations: audit log](docs/operations/audit.md)
- [Operations: roles and permissions](docs/operations/permissions.md)
- [Architecture decision records](docs/adr/)
- [Contributing](CONTRIBUTING.md) · [Security policy](SECURITY.md)

## Stack at a glance

Go modular monolith · PostgreSQL (only required dependency) · embedded DuckDB + Apache Arrow · React 19 + TypeScript + Vite · TanStack Router/Query · Tailwind + shadcn/ui · Apache ECharts · OpenAPI 3.1 · OpenTelemetry · distroless signed images with SBOM.

## Development

### Prerequisites

- Go 1.26 or newer (`go.mod` pins the toolchain; with `GOTOOLCHAIN=auto`, the default, an older `go` downloads it)
- Node.js 26 LTS (see `.nvmrc`; 22.12 or newer works) and pnpm 12 (`npm install -g pnpm@12`; the exact version is pinned by `packageManager` in `web/package.json`)
- GNU Make and Bash
- PostgreSQL 16+ for `make dev` (it expects `postgres://kpivia:kpivia@localhost:5432/kpivia` without TLS; override with `KPIVIA_DATABASE_URL`), and Docker for `make test-integration`

Development tools (oapi-codegen, sqlc, golangci-lint, air) are pinned in `tools/go.mod` and run through `go tool`; nothing needs a global install.

### Common tasks

```sh
make dev        # Go server with live reload on :8080 + Vite on http://localhost:5173
make build      # web UI, then bin/kpivia with the UI embedded
make test       # go test -race ./... and Vitest
make test-integration  # Go tests including integration tests (PostgreSQL 18 via Testcontainers; needs Docker)
make lint       # go vet, golangci-lint, tsc, ESLint, Prettier check
make lint-api   # lint api/openapi.yaml with Redocly CLI (Docker)
make generate   # regenerate Go server and TypeScript client from api/openapi.yaml, and sqlc queries
make fmt        # format Go and web sources
make docker     # container image kpivia:dev
make compose-up # kpivia:dev + PostgreSQL via deploy/compose (http://127.0.0.1:8080)
```

Component stories live next to the components: `pnpm -C web storybook` serves them on http://localhost:6006 (with the accessibility panel), `pnpm -C web build-storybook` builds a static copy into `web/storybook-static`.

Open http://localhost:5173 during development; Vite proxies `/api`, `/healthz` and `/readyz` to the Go server. `go build ./...` and `go run ./cmd/kpivia serve` work without building the UI: the binary then serves a placeholder page. Release binaries are built with `-tags embedui`, which embeds `web/dist`.

### Layout

| Path | Contents |
|---|---|
| `cmd/kpivia` | CLI entry point (`serve`, `migrate`, `version`) |
| `api/openapi.yaml` | HTTP API contract, the source of truth (ADR-0006) |
| `internal/api` | Handlers implementing the generated strict server (`internal/api/gen`) |
| `internal/app` | Composition root: wires modules, routes and readiness checks |
| `internal/platform` | Config, logging, HTTP server and middleware, health, problem details |
| `internal/auth` | Local accounts (Argon2id), sessions, CSRF, invites, password resets; `CurrentUser(ctx)` |
| `internal/crypto` | Envelope encryption (AES-256-GCM) of secrets stored in the database, key rotation |
| `internal/platform/database` | PostgreSQL pool, migrations runner; sqlc queries in `queries/` (config in `sqlc.yaml`) |
| `internal/testutil/pgtest` | Integration test harness: PostgreSQL in Docker, one fresh database per test |
| `migrations` | goose SQL migrations, embedded in the binary |
| `internal/webui` | Serves the embedded SPA with client-side routing fallback |
| `web` | React SPA (Vite, TanStack Router and Query, Tailwind CSS, shadcn/ui) |
| `tools` | Pinned Go development tools |
| `deploy/compose` | Docker Compose stack (Kpivia + PostgreSQL) |

### Configuration

The server is configured only through `KPIVIA_*` environment variables; see `internal/platform/config/config.go` for the full list and defaults. `KPIVIA_DATABASE_URL` is required; see [docs/operations/database.md](docs/operations/database.md). It listens on `127.0.0.1:8080` by default; set `KPIVIA_HTTP_ADDR=:8080` to accept external connections. Set `KPIVIA_TLS_CERT_FILE` and `KPIVIA_TLS_KEY_FILE` to terminate TLS in the server.

Sign-in, sessions, invites and password resets are described in [docs/operations/authentication.md](docs/operations/authentication.md); set `KPIVIA_PUBLIC_URL` to the address users reach Kpivia at. Automated provisioning from Entra ID and other identity providers is covered in [docs/operations/scim.md](docs/operations/scim.md).

`serve` also requires an encryption keyring in `KPIVIA_ENCRYPTION_KEYS` or `KPIVIA_ENCRYPTION_KEYS_FILE`; create one with `kpivia keys generate`. See [docs/operations/encryption.md](docs/operations/encryption.md).

Telemetry is off by default: nothing leaves the host until you enable an OpenTelemetry exporter (`KPIVIA_TELEMETRY_TRACES_EXPORTER=otlp`) or the Prometheus endpoint (`KPIVIA_METRICS_ADDR`). See [docs/operations/observability.md](docs/operations/observability.md).

## License

Kpivia is licensed under the [GNU Affero General Public License v3.0](LICENSE). The software is provided without warranty and without liability, as set out in sections 15 and 16 of that licence. Licences of bundled third-party software are in [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).

The directories `ee/` and `web/src/ee/` (Business and Enterprise edition features) are the only exception: they are under the separate Kpivia Commercial License (currently a draft pending legal review, see `ee/LICENSE`) and are not covered by the AGPL. `make build-community` builds a pure AGPL-3.0-only binary without them. See [ADR-0039](docs/adr/0039-open-core-model.md).
