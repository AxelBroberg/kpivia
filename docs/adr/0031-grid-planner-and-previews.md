# ADR-0031: Grid planning: extract routing, sampled previews and cancellation

- Status: Accepted
- Date: 2026-12-17

## Context

The analysis grid (ADR-0013) compiles every edit into one statement over the semantic base query and runs it at the source. On large data two things hurt: every edit waits for the full computation, and an edit made while the previous one is still running leaves that statement running too. Extracts (ADR-0010) already exist for fast reads, but only the semantic query endpoint used them.

## Decision

**Where a grid query runs.** The same router that serves semantic queries (`internal/extract/route`) is asked about the grid's base query. When a fresh extract covers it, the base is compiled against the extract with the DuckDB dialect and every step is compiled for DuckDB over it; the request carries the router's `Route` so the query engine opens the extract read-only. Policies are compiled into the base exactly as for a live source, so there is still one enforcement point. Otherwise the query runs at the source as before. The result reports `servedFrom` (`live` or `extract`), and `explain` reports `duckdb` or `database` as the execution. A mixed plan (some steps in the database, the rest in DuckDB) is not built: a base that no extract covers runs entirely at the source.

**Sampled previews.** `GridQuery.preview` runs the steps on a sample of the base. The sample is taken after the base is compiled, so row and column policies have already applied, and it is a CTE between the base and the first step. DuckDB (extracts) uses a seeded reservoir sample of 100,000 rows, which is unbiased; other dialects take the first 100,000 rows the source returns, which is cheap but not random. Dialects that cannot limit a subquery without ORDER BY (SQL Server, Oracle) answer exactly. A preview result says `approximate`, has no `totalRows`, and the UI labels it. The UI asks for the preview and the exact result at the same time and shows whichever has arrived, preferring the exact one.

**Cancellation.** The client passes an abort signal for every grid request; a newer edit aborts the older request, the server's request context is cancelled, and the query engine cancels the statement at the source. `TestRequestCancelStopsStatementAtSource` pins that chain on the engine.

**Cost warnings.** A static check over the formulas (`grid.CostWarnings`) returns advice for steps that are likely to be slow on a large base: window functions with no `BY` (one partition holding every row), top/bottom N over everything, and functions that sort or self-join (`MEDIAN`, `XLOOKUP`, `COUNTD`, `NTILE`). It never blocks a query.

## Consequences

Edits over an extract answer from a sample in a few hundred milliseconds even at 10 million rows; against a live source the preview helps only as much as the source can return its first rows quickly. A preview on a live source can be unrepresentative, which is why it is labelled and replaced. An approximate number never reaches a saved analysis, an export or a schedule: only the interactive grid sets `preview`. `BenchmarkPreviewVersusExact` (`KPIVIA_BENCH_ROWS=10000000`) tracks the numbers.

## Alternatives considered

- *Random sampling at every source.* No portable syntax; `TABLESAMPLE` does not apply to subqueries, so it would mean a different rewrite per dialect.
- *Server-side debouncing.* Does not help the user, who still waits for the exact result.
- *Splitting plans between database and DuckDB.* Needs moving intermediate results across engines; deferred until a case needs it.
