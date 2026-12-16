# ADR-0029: Documents

- Status: Accepted
- Date: 2026-12-16

## Context

Querying and presenting are spread over several content kinds: saved
questions, dashboards, analyses (spreadsheet-style grids) and paginated
reports (ADR-0028), plus the Explore view for ad-hoc work. Users move data
between them by hand, and each has its own editor. We want one authoring unit
in which a person writes queries, shapes the results into tables, charts and
cells, adds formulas and filters, and optionally prints the result.

## Decision

- **Content kind `document`** (ADR-0009): a JSON definition validated on
  save, with versions, diff, restore, collections and grants like the other
  kinds. It stores the design, never data or results. Running it uses the
  viewer's own data permissions and policies (ADR-0007), so a document never
  shares data on its own.
- **Definition (schemaVersion 1)** holds:
  - **queries**, one to many, each with an id and a name. A query is either a
    semantic query or SQL; it is stored opaque and compiled at run time.
    Queries that share dimensions are merged on **merge keys** at run time.
  - **reports**, one to many (shown as tabs). Each has a layout, `canvas`
    (free-form) or `print`, and holds blocks (tables, charts, cells), sections
    that group by a dimension, and report-level filters.
  - **variables**: named formulas that blocks and other formulas can use.
  - **input controls**: page filters and prompts mapped to query fields.
- **Print layout** reuses the paginated report definition of ADR-0028
  unchanged, embedded as the report's `print` object. The layout engine and
  PDF output of that ADR are not duplicated.
- **Formats** (number, date, colour, conditional) use the shared format model
  (viz `FormatOptions`) so a block looks the same wherever it appears.
- **Conversion, not migration of data.** Dashboards open as documents in
  Reading mode, and saved questions become one-query documents through
  conversion. The old kinds stay readable and are not changed; the database
  change is additive. Ids are kept through an alias later, so links survive.
- **Limits** keep a stored definition bounded: 20 queries, 30 reports, 300
  blocks per report, 100 variables, 50 controls, formulas of at most 2000
  characters, geometry between 0 and 100000, and the common definition size
  cap. Ids match `^[a-zA-Z0-9_-]{1,64}$` and are unique; references to
  queries, merge keys and section dimensions must resolve.
- **API and permissions** mirror the other kinds: generic create, get,
  update, delete, move, versions, restore, diff and access endpoints under
  `/documents`, each with an `x-kpivia-permission` and an authorisation test.
  Rendering, PDF and export endpoints come with later issues.
- **Explore is retired** once the document editor covers everything Explore
  does; until then both exist.

## Consequences

- One editor and one stored shape for exploring, analysing and presenting,
  so the number of content kinds users must learn goes down.
- Old kinds need conversion tooling and a long overlap period.
- The definition is validated structurally; queries and formulas are only
  checked when run, as for reports.
- Audit, search, version history and git sync follow the generic content
  path. Git sync of documents is added when the format is stable.

## Explore parity

Explore is retired only when every row below is "done". Status after the
query panel (issue #368, `Refs #368`):

| Explore capability | In the document editor | Status |
| --- | --- | --- |
| Visual query builder (metrics, group by, filters, sort, limit) | Query panel, same `QueryBuilder` component | done |
| Drill into a value | Same component, inside the panel | done |
| SQL editor with schema autocomplete, variables, format, snippets, history, cancel | Query panel, same `SqlWorkbench` | done |
| Result table with row limit, truncation, cached and error states | Same result pane (`Visualization`) | done |
| Chart type switch, number formats | Same result pane in the panel; blocks pick the chart by block kind, formats via the format panel | done in panel; per-block formats next PR |
| Freshness badge and extract refresh | Same result pane | done |
| Run without placing a block | Run in the panel | done |
| Save as question | Save the document (queries are stored in it) | done (by design) |
| Export CSV | Not yet in the editor | next PR |
| Open from a saved question | Conversion of a question into a one-query document | next PR |
| Use a result in a chart or table | Data panel, tap or drag; vertical table, column, bar, line, area and pie blocks | done; other block kinds stay placeholders |
| Page filters and prompts | Builder filters are stored in the query; document input controls | next PR |
| SQL variables in blocks | Blocks run the stored statement; `{{variables}}` need a value from controls | next PR |

Notes: a query set to refresh on open always asks the server again; other
queries reuse a result up to five minutes old in the browser (the server cache
still applies). Blocks run only with the viewer's own permissions.

Running stored queries: `POST /api/v1/documents/{id}/queries/{queryId}/run`
(permission `content.read`) loads the query from the saved definition on the
server and runs it as the caller, so a viewer without `query.builder` or
`query.sql` sees the document's data. The request cannot carry a query. The
caller still needs a view grant on the document and on the data source, and
semantic queries get the caller's row and column policies (ADR-0007). Raw SQL
is not subject to semantic policies, so saving a new or changed SQL query into
a document needs `query.sql`; only authors who could run the statement
themselves can put it in front of others. Edited, unsaved queries in the editor
use the ad hoc endpoints and so need `query.builder`; the editor hides Edit
queries without it (`GET /api/v1/permissions/mine`).
