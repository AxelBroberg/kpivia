# Extracts

Extracts are scheduled copies of source data in embedded DuckDB (ADR-0010). This page documents the storage layer; refresh, routing and sizing guidance are added with the issues that deliver them (#135, #137, #140).

Extracts need the cgo build with DuckDB. Builds without it report `extracts require a cgo build with DuckDB; queries run live` and every query runs live.

## Definitions

An extract definition names a source table (`schema.table`, optional column list and a read-only filter predicate) or a semantic model, a refresh strategy (`full`, `append` by watermark column, or `upsert` by key columns with a lookback window), a schedule (five-field cron in an IANA time zone, at least 5 minutes apart, optional maintenance window), a maximum staleness, optional row and byte limits and an idle retention period. Definitions are managed in **Extracts** in the sidebar or through `/api/v1/extracts`.

| Permission        | Built-in roles         | Allows                                                                            |
| ----------------- | ---------------------- | --------------------------------------------------------------------------------- |
| `extracts.read`   | Analyst, Editor, Admin | see extracts (and their freshness) of data sources you can view                   |
| `extracts.manage` | Admin                  | create, change, pause, refresh and delete extracts of data sources you **manage** |

Both the permission and the matching access to the data source are required. Extracts of data sources you cannot view are invisible (404). Every change creates a new definition version (`extract_definition_versions`) and an audit event (`extract.create`, `.update`, `.pause`, `.resume`, `.refresh.request`, `.delete`, `.mode.set`). A table extract's filter is raw source SQL that runs read-only at refresh, which is why only managers of the data source can set it.

Each data source and each semantic model has a **mode**: `live` (default, always query the source), `extract` (only use a fresh extract) or `auto` (use an extract when it is fresh enough and covers the query, otherwise go live). Raw SQL always runs live. Query routing arrives with #137; until then the mode is stored only. "Refresh now" queues a refresh job (see below).

## Refresh

A periodic job (every minute, on the worker role) finds extracts whose schedule is due and enqueues one refresh job per extract on the shared River queue; "Refresh now" does the same immediately. A refresh:

1. reads the extract query from the data source through its connector, as Arrow batches, with the connector's read-only session (`SELECT <columns> FROM <table> [WHERE (<filter>)]`, or the model's table or SQL) and loads it into a **staging** generation (every identifier is quoted through the source's dialect);
2. validates it: the column list matches, the row limit and byte limit hold, and the row count did not shrink by more than `KPIVIA_EXTRACTS_MAX_SHRINK_PERCENT` against the serving generation (a broken filter or an emptied source must not replace good data);
3. promotes it atomically. A failed, cancelled or timed-out refresh discards the staging generation and the previous generation keeps serving.

**Strategies.** `full` (default) reads the whole source every time. The incremental strategies read only what changed since the serving generation, so a large source is read once and then in small steps:

- `append` reads rows whose watermark column is greater than the largest value already stored and adds them. Use it for tables that only grow (an event log, an auto-increment id).
- `upsert` re-reads rows whose watermark column is at least the stored maximum minus `lookbackSeconds` (for an integer watermark, minus that many units) and replaces the stored rows with the same `keyColumns`. Use it for tables whose rows change; the lookback catches updates that arrive late.

The new generation is built on disk from the serving one plus the delta, so the source sees one small query. The watermark column must be an integer, a date or a timestamp, and must be one of the extracted columns. Rows deleted at the source stay in the extract until the next full load, so set `fullRefreshEverySeconds` (for example a week) to rebuild periodically. A refresh runs as a **full load instead, recorded as `extract.refresh.full_forced` with the reason**, when there is no serving generation yet, the definition changed (query, columns, filter, strategy, watermark or keys), the source columns changed, data was erased at the source, the periodic full refresh is due, or incremental refreshes failed twice in a row. The shrink guard does not apply to deltas; the row limit applies to the total.

Failures are recorded on the extract (status `failed`, a short safe reason, the number of consecutive failures; the details are in the server log) and retried with a growing delay (5 minutes, doubling, at most 6 hours). A refresh whose worker died is marked failed after 10 minutes and retried.

**Source protection.** Refreshes use the source's own connection pool and concurrency limit, so they queue behind and compete fairly with live queries. At most `KPIVIA_EXTRACTS_MAX_CONCURRENT_PER_SOURCE` (default 1) refreshes read one data source at a time across all processes; others wait and retry. `KPIVIA_EXTRACTS_MAX_ROWS_PER_SECOND` throttles reading. The source's _live_ row limit and statement timeout do not apply to the bulk read, but `KPIVIA_EXTRACTS_REFRESH_TIMEOUT` does. A maintenance window (daily, local `HH:MM` to `HH:MM`, may wrap midnight) delays scheduled refreshes until it opens; a manual refresh ignores it. Refresh times are spread by a small per-extract jitter.

**Cancellation and progress.** `POST /api/v1/extracts/{id}/cancel` (or the Cancel button) stops a running refresh within a few seconds. `progressRows` on the extract shows rows loaded so far while it runs.

Column types: integers become `BIGINT`, floats `DOUBLE`, decimals `DECIMAL(p,s)`, timestamps `TIMESTAMP` (the UTC wall clock), dates `DATE`, times `TIME`, binary `BLOB`, everything else (text, JSON) `VARCHAR`. The data lives in one table, `data`, per generation.

Extracts of semantic models copy the model's source relation (its table, or its SQL, which already needed the raw SQL permission to save).

Audit events: `extract.refresh.request`, `.success`, `.fail` (reason code only), `.cancel.request`, `.cancel`.

## Query routing

Each data source and each model has a mode: `live` (the default), `extract` or `auto`.

- `extract` answers a query from the extract whenever one covers it, however old it is; the result says so.
- `auto` does the same only while the extract is younger than its maximum staleness, and never for partial extracts (those with a filter); otherwise the query runs on the source.
- A mode set on a model wins over the data source's mode.

Only semantic queries are routed. Raw SQL always runs live. A query runs live, even in `extract` mode, when it reads more than one model, when the model has a raw SQL expression in a dimension or measure, when a metric reads another model, or when the extract lacks a column the model uses. This is deliberate: the planner would rather be slow than wrong. Set `KPIVIA_LOG_LEVEL=debug` to see why a query was not served from an extract.

The planner compiles the query for DuckDB with the caller's row and column policies, exactly as it does for a live source; the extract stores unfiltered rows and the compiler is still the only place where policies are enforced. The result cache key contains the generation, so a refresh never serves older cached rows. `QueryResult.freshness` carries the mode, extract, generation, refresh time and maximum staleness, and the audit event of every query records `servedFrom` (`source` or `extract`) with the extract and generation.

Known differences from a live PostgreSQL source, checked by the differential tests in `internal/extract/route`: the average of a decimal column is a float (DuckDB) instead of a decimal, and sums of integers may be decimals. Values are equal; only the column type differs.

## Security, retention and erasure

- **Policies.** An extract holds unfiltered rows; row policies, column masks and denials are applied by the compiler when a query is answered, so changing a policy takes effect immediately without a refresh. A column that a deny policy without groups and exemptions covers is never extracted (the audit log records `extract.refresh.columns_excluded`); administrators can still read it on the source because their queries run there.
- **Retention.** `idleRetentionDays` on an extract destroys its data and pauses it when no query used it for that long. `KPIVIA_EXTRACTS_MAX_AGE` (default 90 days) retires any generation that old, even in use, so an extract whose refreshes keep failing does not serve stale personal data forever; the next successful refresh creates a new one. Retired generations are destroyed after `KPIVIA_EXTRACTS_GRACE`.
- **Purge.** `POST /api/v1/extracts/{extractId}/purge` destroys all generations immediately and pauses the extract.
- **Erasure.** `POST /api/v1/extracts/erase` propagates an erasure at the source; see the runbook in [gdpr.md](../compliance/gdpr.md). The threat model is in [threat-model.md](../threat-model.md).

## Storage

Each refresh builds a new generation, a single DuckDB file `<uuid>.duckdb` in `KPIVIA_EXTRACTS_DIR` (directory mode `0700`, files `0600`, opened through `os.Root`). A generation becomes visible only when it is promoted, which is one atomic Postgres update, and it is never modified afterwards. The previous generation is retired and destroyed after `KPIVIA_EXTRACTS_GRACE`: first its wrapped key is deleted (cryptographic erasure), then the files. A periodic sweep also abandons staging generations nobody promoted and removes orphaned files.

The directory must be on a local volume (single replica) or a shared ReadWriteMany volume. Do not put it on a network file system without working file locking.

## Deployment

Extracts are off until `KPIVIA_EXTRACTS_DIR` points at a writable directory. The root filesystem of the image and Helm chart is read-only, so the directory must be a volume.

**Compose.** Add an override file next to `docker-compose.yml` (for example `extracts.yml`) and start with `docker compose -f docker-compose.yml -f extracts.yml up -d`:

```yaml
services:
  kpivia:
    environment:
      KPIVIA_EXTRACTS_DIR: /var/lib/kpivia-extracts
    volumes:
      - extracts:/var/lib/kpivia-extracts
volumes:
  extracts:
```

The server runs as uid 65532. A new named volume is created with the ownership of the mount point in the image; if the directory is not writable the server refuses to start with an `extracts:` error, so check `docker compose logs kpivia`. `kpivia extracts check` verifies encryption. Back the volume up only if you accept that backups hold extract data past an erasure (see [encryption](#encryption)); extracts can always be rebuilt from the source, so most installs do not back them up.

**Helm.** Enable `data.persistence` and set the directory with `extraEnv`:

```yaml
data:
  persistence: { enabled: true, size: 50Gi }
extraEnv:
  KPIVIA_EXTRACTS_DIR: /var/lib/kpivia/extracts
```

With one replica a ReadWriteOnce claim is enough. If you run `web` and `worker` as separate Deployments (below), they read and write the same files, so use a ReadWriteMany claim with working file locking, or keep to a single pod with both roles.

**Roles.** The `worker` role builds extracts and the `web` role reads them to answer queries. Both need the volume. With `KPIVIA_ROLES=web,worker` (the default) in one process there is nothing to share. When you split roles, mount the same shared volume in both and size `KPIVIA_EXTRACTS_MEMORY_LIMIT_MB` and `KPIVIA_EXTRACTS_THREADS` against the container limits, because a refresh can use that much memory next to normal job load.

## Metrics

With `KPIVIA_METRICS_ADDR` set, `/metrics` exposes (names as Prometheus shows them; labels never carry extract names, ids or data):

| Metric                                    | Labels                                       | Meaning                                                                                                          |
| ----------------------------------------- | -------------------------------------------- | ---------------------------------------------------------------------------------------------------------------- |
| `kpivia_extract_refresh_total`            | `outcome` = `success`, `failed`, `cancelled` | Finished refreshes. Alert on a rising `failed` rate.                                                             |
| `kpivia_extract_refresh_duration_seconds` | `outcome`                                    | Refresh duration histogram.                                                                                      |
| `kpivia_extract_refresh_rows_total`       |                                              | Rows loaded by successful refreshes.                                                                             |
| `kpivia_extract_refresh_bytes_total`      |                                              | Bytes written by successful refreshes.                                                                           |
| `kpivia_extract_route_total`              | `served_from` = `extract`, `live`            | Semantic queries considered for an extract and where they were answered. The share of `extract` is the hit rate. |

Per extract status, the last error and the next refresh are on the Extracts page and in `GET /api/v1/extracts`; the audit log has every refresh, promote, retire and erasure.

## Sizing

- **Disk.** A generation is typically 20 to 50 percent of the source's size, because DuckDB compresses columns. During a refresh the old and the new generation exist together, and a retired one lingers for `KPIVIA_EXTRACTS_GRACE`, so plan for about 2.5 times the extract's size per extract and set `KPIVIA_EXTRACTS_QUOTA_MB` accordingly. Incremental refreshes still write a complete new generation.
- **Memory.** DuckDB uses up to `KPIVIA_EXTRACTS_MEMORY_LIMIT_MB` per build or read instance and spills to `<dir>/tmp`. Keep the container limit at least that plus the usual Kpivia footprint.
- **CPU.** A refresh uses up to `KPIVIA_EXTRACTS_THREADS` threads; the source's own load is bounded by `KPIVIA_EXTRACTS_MAX_CONCURRENT_PER_SOURCE` and `KPIVIA_EXTRACTS_MAX_ROWS_PER_SECOND`.
- **Frequency.** Refresh no more often than the source data changes and than users need. Use incremental strategies for large append-only or upsert tables.

## When not to use extracts

- Data must be current to the second, or users must see their own writes immediately. Use live mode (extracts are as old as their last refresh; the freshness badge says how old).
- Small, fast sources: a live query is already quick and avoids storing a copy.
- Tables so large that one refresh does not finish within `KPIVIA_EXTRACTS_REFRESH_TIMEOUT` or the extract size limit. Narrow the extract with columns and a filter, or use an incremental strategy.
- Data that policy forbids copying outside the source. Row policies and masks still apply to extracts, but the unfiltered rows are stored on the Kpivia volume.
- Queries that span several models, or models with expression dimensions, are answered live even when extracts exist.

## Settings

| Variable                                    | Default                                                  | Meaning                                                                                                                                             |
| ------------------------------------------- | -------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------- |
| `KPIVIA_EXTRACTS_DIR`                       | unset                                                    | Absolute path of the generation files. Unset disables extracts.                                                                                     |
| `KPIVIA_EXTRACTS_QUOTA_MB`                  | `10240`                                                  | Size limit of all live generations together, staging reservations included.                                                                         |
| `KPIVIA_EXTRACTS_MAX_EXTRACT_MB`            | `2048`                                                   | Size limit of one extract's generations together (serving, building and in grace).                                                                  |
| `KPIVIA_EXTRACTS_MEMORY_LIMIT_MB`           | `1024`                                                   | DuckDB memory limit per build or read instance. Spills go to `<dir>/tmp`.                                                                           |
| `KPIVIA_EXTRACTS_THREADS`                   | `4`                                                      | DuckDB threads per instance.                                                                                                                        |
| `KPIVIA_EXTRACTS_MIN_FREE_MB`               | `1024`                                                   | Free disk space that must remain after a reservation.                                                                                               |
| `KPIVIA_EXTRACTS_GRACE`                     | `10m`                                                    | How long a retired generation stays readable.                                                                                                       |
| `KPIVIA_EXTRACTS_MAX_AGE`                   | `2160h`                                                  | Retires a generation older than this even while it is used, so stale personal data does not serve forever when refreshes keep failing (0 disables). |
| `KPIVIA_EXTRACTS_REFRESH_TIMEOUT`           | `2h`                                                     | Bounds one refresh (also replaces the source's statement timeout for the bulk read).                                                                |
| `KPIVIA_EXTRACTS_MAX_CONCURRENT_PER_SOURCE` | `1`                                                      | Refreshes reading one data source at the same time, across all processes.                                                                           |
| `KPIVIA_EXTRACTS_MAX_ROWS_PER_SECOND`       | `0`                                                      | Throttle for reading from a source. `0` is unlimited.                                                                                               |
| `KPIVIA_EXTRACTS_MAX_SHRINK_PERCENT`        | `50`                                                     | Fail a refresh whose rows dropped by more than this against the serving generation. `100` disables the check.                                       |
| `KPIVIA_EXTRACTS_ENCRYPTION`                | `required`                                               | `required`, `mbedtls` or `volume`; see below.                                                                                                       |
| `KPIVIA_EXTRACTS_EXTENSION_DIR`             | unset (image: `/usr/local/lib/kpivia/duckdb-extensions`) | Directory of bundled DuckDB extensions. Nothing is downloaded at runtime.                                                                           |

A refresh is refused before it starts when its estimated size does not fit a quota or the free-disk guard. DuckDB instances are locked down after attaching the generation: no external file or network access, no configuration or extension changes.

## Encryption

Every generation has its own random 256-bit key, wrapped by the key ring (`KPIVIA_ENCRYPTION_KEYS`) and bound to the generation id. Modes:

- `required`: native DuckDB encryption using OpenSSL, provided by the `httpfs` extension. The container image bundles `httpfs` for its DuckDB version and sets `KPIVIA_EXTRACTS_EXTENSION_DIR`, so Compose, Helm and air-gapped installs need no extra step. For other installs place `<dir>/<duckdb version>/<platform>/httpfs.duckdb_extension` in the extension directory. The server refuses to start if it cannot be loaded, naming the directory. Check a deployment with `kpivia extracts check`.
- `mbedtls`: native encryption with DuckDB's built-in mbedTLS, which DuckDB does not consider hardened against side channels. Choose it explicitly if you cannot install `httpfs`.
- `volume`: files are not encrypted by Kpivia. Use only on an encrypted volume. Retirement deletes the files but there is no cryptographic erasure, so volume snapshots and backups keep the data until they expire.

Extract contents and keys are never logged. Audit events (`extract.generation.create`, `.promote`, `.retire`, `.abort`, `.destroy`) carry ids and sizes only.
