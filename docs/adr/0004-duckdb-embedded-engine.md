# ADR-0004: Embedded DuckDB for files, blending and result cache

- Status: Accepted
- Date: 2026-12-15

## Decision

Embed DuckDB in the server for: uploaded CSV/Excel/Parquet, post-processing (pivots, totals), cross-source blending, and the Parquet result cache. Query results move internally as Apache Arrow.

## Consequences

Analytical speed without another service. DuckDB is linked via cgo, so builds need a C toolchain; release images are built in CI with pinned toolchains.
