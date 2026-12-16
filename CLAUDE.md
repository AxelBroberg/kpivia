# Kpivia: notes for coding agents

Kpivia is a self-hosted BI platform (AGPL-3.0-only). Read `docs/architecture.md`, `docs/security-compliance.md`, `docs/roadmap.md` and `docs/adr/` before significant changes; new lasting decisions get a new ADR.

## Workflow

- Every change traces to an issue. Branch from latest `main`: `feat/<issue>-<short-name>` (`fix/`, `docs/`, `chore/`). Small PRs, squash merge, Conventional Commits (CI checks the PR title).
- PRs follow `.github/pull_request_template.md` (incl. security checklist) and say `Closes #N`.
- Required checks: `ci-ok`, `security-ok`, CodeQL. Never skip, disable or weaken a test or security check; fix the root cause (for OSV/govulncheck findings, upgrade the dependency).

## Keeping a branch current

Generated files (`internal/api/gen/*.gen.go`, sqlc `models.gen.go`, `web/src/api/schema.gen.ts`, `go.sum`, `web/pnpm-lock.yaml`) conflict constantly between parallel PRs. Never resolve them by hand: run `scripts/sync-main.sh` (merges `origin/main`, takes main's copy of generated files, runs `make generate`, tidies, commits). Source-file conflicts stop the script for you to resolve. Merge main instead of rebasing PR branches; PRs are squash-merged. Merge your PR as soon as it is green (use `gh api repos/AxelBroberg/kpivia/pulls/N/ccr/auto_merge -X PUT -f merge_method=squash` right after pushing if the repository allows auto-merge) so main does not move under it again.

## Commands

- `make dev` (server + Vite), `make build`, `make test`, `make test-integration` (Docker, Testcontainers Postgres 18), `make lint`, `make lint-api`, `make generate` (must leave no diff), `make docker`, `make compose-up`.
- Web: `cd web && pnpm typecheck && pnpm lint && pnpm test && pnpm build`; `pnpm storybook`; iPad/touch tests: `pnpm test:e2e` after a build (see `web/e2e/README.md`).
- Go 1.26.12 (`go` directive; CI uses GOTOOLCHAIN=local). Dev tools are pinned in `tools/go.mod` and run via `go tool -modfile=tools/go.mod <tool>`.

## Conventions

- API is OpenAPI-first: edit `api/openapi.yaml`, run `make generate`, implement `gen.StrictServerInterface` in `internal/api/<tag>.go`, wire dependencies in `internal/app/app.go` via options. Errors are RFC 9457 problem+json (`internal/platform/problem`). Each endpoint declares `x-kpivia-permission` and has an authorisation test.
- Migrations: goose SQL in `migrations/`, named `YYYYMMDDHHMMSS_name.sql` (UTC) so parallel branches don't collide. sqlc queries live next to the owning package. IDs are UUIDv7.
- Config only via `KPIVIA_*` env vars in `internal/platform/config/config.go` (struct, defaults, Load, Validate, doc table). Secure defaults.
- Logging: `logging.FromContext(ctx)`. Never log secrets, tokens, passwords, query parameters or personal data. Telemetry exports nothing unless configured.
- Security-relevant actions emit audit events through `internal/audit`. Stored secrets go through `internal/crypto`.
- Frontend: React 19 + TanStack Router/Query + Tailwind v4 + shadcn/ui (`web/src/components/ui`), i18n strings in `web/src/i18n` (English and Swedish), strict CSP (no inline scripts or styles), axe tests for new screens, initial JS budget 250 KiB gzip.
- Module boundaries are enforced by `depguard` in `.golangci.yml`; `internal/platform/**` must not import feature modules.
