# ADR-0026: Input tables in the semantic layer

- Status: Accepted
- Date: 2026-12-16

## Context

ADR-0021 keeps input rows in Kpivia's database and readable only through the
input-table API. Dashboards could therefore show entered data in editable
tables but not chart it, and ADR-0007's row and column policies, which live in
the semantic compiler, had no way to apply to it. We want entered data
(forecasts, budgets, approval flags) to feed models, metrics and charts under
the same governance as every other source.

## Decision

- **A table is published explicitly into an uploads data source.** A person with
  `manage` on the table and `datasources.manage` names an uploads data source
  and a table name (`PUT /api/v1/input-tables/{id}/publication`). Kpivia mirrors
  the rows into that table, so models, policies, lineage and dashboards treat
  it like any uploaded table. We reuse the uploads machinery (staged CSV,
  DuckDB, atomic replace, version bump) instead of building a connector to
  Kpivia's own database: no database role with access to Kpivia's metadata is
  ever handed to the semantic layer, and queries never touch `input_rows`.
- **The copy is refreshed after changes.** Every row or column change bumps a
  counter in the same transaction; a worker compares it with the last
  published value every 20 seconds and rewrites the table. Freshness is
  therefore seconds, not real time, and a failure is recorded on the
  publication (`error`, `pending`) and retried.
- **What reaches the semantic layer is limited.** Restricted and personal
  columns are never published. Only tables whose read scope is `all` can be
  published, and a published table keeps it, because the copy cannot honour
  "own rows only". Row and column policies on models over the copy are the
  controls for who sees what, as for any source. Rows keep their id and last
  change time in `_id` and `_updated_at`.
- **Erasure and deletion carry over.** Personal columns are not in the copy;
  erased or deleted rows disappear at the next refresh; deleting or
  unpublishing the table drops the copy. Publication and unpublication are
  audited.
- **The input package still cannot import data source code.** It defines a
  `Publisher` interface; `internal/app` implements it with the uploads
  service.

## Consequences

- Needs a build with DuckDB (the uploads requirement) and an uploads data
  source; without them publishing is refused with a clear error.
- A copy of non-personal, non-restricted values exists on disk in the uploads
  directory; it is covered by the same backup and deletion rules as uploads.
- At most 200,000 rows per table are published.
- Models over the copy are ordinary models; renaming or dropping the
  published table breaks them like any other source change (lineage shows it).
