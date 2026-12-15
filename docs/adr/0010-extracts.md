# ADR-0010: Extracts: scheduled copies of source data in embedded DuckDB

- Status: Accepted
- Date: 2026-12-15

## Context

Dashboards over slow or busy sources (OLTP databases, remote warehouses) are limited by the source. The result cache (ADR-0008) helps repeated queries but not the first one, and not queries with new parameters. Tableau's Hyper extracts and Power BI import mode solve this by copying data into a local columnar engine on a schedule. Kpivia already embeds DuckDB (ADR-0004), runs jobs on River, and enforces policies in the semantic compiler (ADR-0007), so most of the pieces exist. An extract is also a second copy of possibly personal data, so security and GDPR parity are requirements, not follow-ups.

## Decision

**What an extract is.** A definition (source table or semantic model, selected columns, optional filter, refresh strategy, schedule, limits, retention) plus a series of immutable *generations*: one DuckDB file per generation under `KPIVIA_EXTRACTS_DIR`. A generation is built in staging, validated, and promoted by moving a pointer in Postgres. Readers only open promoted generations read-only, so any replica sharing the volume can serve them while a worker builds the next one. Retired generations are deleted after a short grace period.

**Modes.** Per data source and per model: `live`, `extract`, or `auto` (use the extract when it covers the query and is fresher than the configured maximum staleness, otherwise go live). Raw SQL always runs live, since it cannot be rewritten safely; exposing an extract as a queryable DuckDB source for the SQL editor is a later option and subject to the same `semantic.Restricts` check as raw SQL.

**Routing.** The planner in `internal/query` asks the semantic compiler to compile against the extract tables with the DuckDB dialect. Row and column policies are applied by the compiler exactly as on a live source, so there is still one enforcement point. The extract stores unfiltered rows (columns that are denied for everyone can be excluded at extraction time); per-policy extracts were rejected as combinatorially large. The cache key includes the generation id, so entries never cross generations. `QueryResult` gets an optional `freshness` object (`mode`, `refreshedAt`, `generation`, `maxStalenessSeconds`) and the UI always shows when data came from an extract and how old it is.

**Refresh.** River jobs in `internal/platform/jobs`, sharing the schedule registry with scheduled reports and the cache refresh and materialisation of #52. Strategies: full replace; incremental append by watermark column; incremental upsert by key with a lookback window; and a periodic full refresh to catch deletes. A failed or cancelled refresh leaves the previous generation serving. Schema drift at the source forces a full refresh.

**Source protection.** Refresh reads through the source connector as Arrow batches using a read-only connection, the source's statement timeout and concurrency limits, one concurrent refresh per source by default, optional rate limits, maintenance windows and jitter. Incremental refresh keeps the load small.

**Resource limits.** Global and per-extract byte quotas, row limits, DuckDB `memory_limit`, thread count and temp directory settings, and a free-disk guard that refuses a refresh before it starts.

**Security and GDPR.** Each generation has its own data key, wrapped by `internal/crypto`, and uses DuckDB's native database encryption (if the pinned DuckDB version does not support it, Kpivia fails closed unless an administrator explicitly accepts volume-level encryption). Destroying the key when a generation is retired is cryptographic erasure, which also covers SSD wear levelling and backups of the volume. Files live under an `os.Root`, mode 0600. Everything is audited: definition changes, refreshes, promotions, retirements, deletions and every query's `servedFrom`. Idle and absolute retention limits delete extracts nobody uses. Erasure of a data subject at the source triggers a forced full refresh of affected extracts through a hook the GDPR toolkit (#57) calls. A differential test suite proves that, for every policy type, a query returns the same rows from a fresh extract as from the live source.

**Deployment.** Extracts need the cgo build with DuckDB. Builds without it report that clearly and fall back to `live`. In v1 the extracts directory is a local volume (single replica) or a shared ReadWriteMany volume; object storage can follow.

## Alternatives considered

- *Only query-result materialisation (#52).* Complementary and cheaper, but it only helps queries someone anticipated. Extracts are table-level and serve ad hoc exploration. #52 keeps cache warming and gets a `Materialiser` interface that reuses the extract store.
- *Materialised views at the source.* Needs write access to customer databases and is not portable.
- *A separate columnar service (ClickHouse).* Violates ADR-0002 (Postgres is the only required service).
- *Parquet files queried through DuckDB.* Simpler files, but no indexes or zonemaps, and encryption and atomic updates are harder to get right.
- *Extract per policy context.* Strongest isolation, unacceptable storage and refresh cost.

## Consequences

Dashboards on slow sources become fast, and sources see one scheduled read instead of many live queries. Users see stale data by design, so freshness is always visible and `live` stays available. The servers need disk and memory for extracts, and extracts add a second copy of data that must be governed: it is encrypted per generation, deleted on schedule and erasable on request. Correctness depends on policy parity, which is why the differential test suite is part of the first delivery, not an afterthought.

## Amendment (issue #133): encryption modes

DuckDB 1.4 only writes natively encrypted files when its OpenSSL-backed crypto is loaded (the `httpfs` extension); the built-in mbedTLS is read-only unless `force_mbedtls_unsafe` is set, because it is not hardened against side channels. The store therefore has three modes, selected with `KPIVIA_EXTRACTS_ENCRYPTION`, and checks the chosen one at startup by writing an encrypted scratch database, so a misconfiguration stops the server instead of silently storing plaintext:

- `required` (default): native encryption with OpenSSL, provided by the `httpfs` extension. The container image bundles it (see below). Fails closed if it cannot be loaded.
- `mbedtls`: native encryption with the built-in mbedTLS. The administrator accepts the missing side-channel hardening. Cryptographic erasure still works.
- `volume`: no file encryption; the administrator accepts volume-level encryption. Erasure is by deleting the file only, so backups of the volume keep the data until they expire.

The generation row records the mode, and it is shown in the audit trail.

Air-gapped installs must not download extensions at runtime, so `httpfs` is bundled rather than installed on demand:

- The image build fetches `httpfs` for the target platform and the exact DuckDB version (`ARG DUCKDB_VERSION` in the Dockerfile, checked against the embedded engine by a test) into `/usr/local/lib/kpivia/duckdb-extensions` and sets `KPIVIA_EXTRACTS_EXTENSION_DIR` to it. DuckDB verifies the extension's signature when loading and unsigned extensions stay disabled; the build log prints its SHA-256. Compose and Helm use this image, so offline installs need no extra step.
- At runtime the extension directory is set explicitly, autoinstall and autoload are off, the custom extension repository is cleared, and the engine is locked down after attaching a generation. Startup loads only the bundled `httpfs` and, if it is missing, fails with a message naming the directory.
- CI installs `httpfs` in the integration job and tests the `required` path (encrypted write and read, no plaintext in the file, no access without or with a wrong key). The image smoke test runs `kpivia extracts check` against the built image with a read-only root file system.
- `mbedtls` and `volume` remain explicit opt-outs, with the caveats above.
