# ADR-0008: Query result cache partitioned by policy context

- Status: Accepted
- Date: 2026-12-15

## Context

Dashboards rerun the same queries constantly, and the warm-cache targets in
the architecture need results without a round trip to the data source. A
shared cache is also the easiest way to leak data: a result computed under one
user's row or column policies must never be served to someone whose policies
differ. ADR-0004 planned the Parquet tier on embedded DuckDB, but DuckDB needs
cgo, and macOS and Windows release binaries are built without it.

## Decision

- `internal/query/cache` keeps complete results in two tiers: an in-memory LRU
  of Arrow record batches bounded by bytes, and optionally Parquet files in a
  directory, written with arrow-go's `pqarrow` (pure Go, so every build has
  it). Both tiers expire entries after a TTL (`KPIVIA_QUERY_CACHE_*`).
- The key is SHA-256 over the data source, the policy context, the statement
  (only surrounding whitespace and trailing semicolons normalised), typed
  arguments and the row limit, with length-prefixed fields.
- The policy context is required. A caller that cannot describe exactly which
  policies shaped a result (raw SQL today) uses one unique to the principal,
  so nothing is shared. The semantic compiler will pass a canonical
  fingerprint of the applied policies, so users with identical policies share
  entries.
- Only results read to the end without error or cancellation are stored;
  truncated results are stored with their flag under their row limit.
- Changing or deleting a data source invalidates its entries; admins can
  inspect and purge the cache (`/api/v1/admin/query-cache`, audited). The disk
  tier lives under an `os.Root`, files are mode 0600.

## Consequences

Repeated queries are served without touching the source, and sharing is only
as wide as the policy context allows. Memory entries are per process: on other
replicas they live until their TTL, which bounds staleness after an
invalidation. Cached results may contain personal data; they are kept only for
the TTL (default 5 minutes) and the disk tier is off unless configured.
