# ADR-0013: Spreadsheet engine: formulas and steps compiled over the semantic compiler

- Status: Accepted
- Date: 2026-12-16

## Context

Epic #152 gives non-SQL users a spreadsheet-like way to do complicated,
many-step analysis: formulas, summing, filtering and thresholding by group,
and creating groups from thresholds. It has to stay fast on large data, so the
work belongs in the database (or DuckDB), not in the browser or the server's
memory. It also must never be a way around row and column policies (ADR-0007).

## Decision

- **Base, then steps.** A `GridQuery` (`POST /api/v1/grid/query`) is a
  semantic base query plus an ordered list of named steps. The base is
  compiled by `semantic.Compile` with the caller's policies, so every row a
  step sees is already policy-filtered and masked. The step compiler gets the
  compiled base SQL and only wraps it (`WITH base AS (...), step_1 AS (...)
  SELECT ...`). It has no access to raw tables, so it cannot read what the
  compiler would not return.
- **Steps are the history.** Each step has a stable id, can be disabled,
  edited and reordered, and runs on the columns the previous step left.
  Sequential steps compile to one statement where the dialect allows it.
  Saving an analysis stores the step list (a content item, ADR-0009).
- **Formulas are Excel-style text**, parsed to a typed AST by our own parser
  (no `eval`, no SQL fragments from users). Columns are written bare or in
  `[brackets]`; text literals use double quotes; values never reach SQL text,
  only bound parameters. Types are inferred, and errors name what was found
  and what was expected, with a position and often a suggested fix.
- **Groups are first-class, in three forms that share one compiler:**
  - *By group*: `SUM(x BY g)` keeps the rows and computes the aggregate over
    the group (window function); a `group` step collapses rows to one per
    group, with optional subtotals and a grand total.
    `SUMIFS`/`COUNTIFS`/`AVERAGEIFS` are aggregates with conditions.
  - *Filtering by group*: the `keepGroups` step ("keep regions whose total is
    above X") compiles to a group-aggregate predicate, the HAVING case, without
    collapsing the rows. A `filter` after a `group` step filters grouped rows.
  - *Into groups*: the `bucket` step makes a group column by equal width,
    custom edges, quantiles, conditions (IFS tiers), chosen values, date
    parts or fiscal periods, or top-N-and-Other. It is an ordinary column, so
    everything above works on it. Thresholding against a group (below the
    group average, top N per group, share of group) is a formula or the
    `topN` step.
  - The structured step specs are sugar over formulas, so the UI needs no
    formula text; the result reports the equivalent formula per column.
- **Pivots run on the server.** The `pivot` step has two bounded phases in
  the caller's permission context: a distinct query for the column keys (at
  most `maxColumns`, default 50, hard cap 200; the rest are counted, not
  expanded), then one statement of conditional aggregates (`FILTER` or
  `CASE WHEN`), with row/column totals and "show as percent / difference"
  computed by window functions over the pivoted rows. Column keys are bound
  parameters, never SQL text. `GridResult.pivot` maps result columns to value
  and key so the UI can draw grouped headers without re-deriving them.
- **Pushdown first.** Functions compile through the `semantic.Dialect`
  interface (extended with the expression helpers formulas need). A function a
  source lacks falls back to DuckDB over the compiled base result, reported in
  `plan.fallbackSteps`; the fallback never re-reads the source with different
  permissions. Window semantics (NULL ordering, frames) must be identical in
  all dialects, checked by conformance tests.
- **Small discoverable library.** Functions carry metadata (signature, args,
  examples, category, kind) served at `/api/v1/grid/functions` and used for
  autocomplete, inline help and the plain-language `explanation`.
- **Safety bounds.** Limits on steps, formula size, expression depth, bucket
  and value counts, and the same row cap, statement timeout and cache rules as
  other queries. Parser and compiler are fuzzed.
- **Compliance.** Endpoints need `query.builder`. Running a grid is audited
  like other queries; promoting a group to a semantic dimension needs
  `models.manage` and is audited. The query cache key includes the step list
  and the policy context (ADR-0008).

## Consequences

- A row-level grid (no aggregation in the base) needs a `rows` mode in the
  semantic compiler; until it exists the base is a grouped query at the
  finest grain wanted.
- Quantile buckets and top-N-and-Other need a pre-aggregation inside the same
  statement; they are bounded by the row cap of the base.
- The grid UI (M2) builds against the OpenAPI schemas alone; the endpoints
  answer 501 until the engine lands.
