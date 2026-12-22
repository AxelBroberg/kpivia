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
  - **variables**: named formulas that blocks and other formulas can use (see "Variables and formulas").
  - **input controls**: page filters and prompts mapped to query fields.
- **Print layout** reuses the layout engine and PDF output of ADR-0028
  unchanged; there is no second renderer. The report's `print` object holds
  the page setup of that ADR and the header and footer text, and the engine
  definitions are generated from the blocks when a document is exported (see
  "Print and PDF export").
- **Formats** (number, date, colour, conditional) use the shared format model
  (viz `FormatOptions`) so a block looks the same wherever it appears.
- **Conversion, not migration of data.** Dashboards open as documents in
  Reading mode, and saved questions become one-query documents through
  conversion. The old kinds stay readable and are not changed; the database
  change is additive. Ids are kept through an alias later, so links survive.
- **Sorting, ranking and sections** are additive fields of schemaVersion 1.
  A block may hold `sorts` (up to 10 `{field, dir}`, the first is the primary
  key) and a `ranking` (`{measure, n, order}`, Top or Bottom N, N from 1 to
  1000); both are applied in the browser to the block's result, after the
  section filter, so they never change the stored query and a truncated
  result is ranked only over the rows that were fetched. A ranking ranks
  groups by the sum of the measure and keeps every row of a kept group: a
  chart's categories, a cross table's rows, or the dimensions a table shows.
  With `by: rows` it ranks single result rows instead. Rankings saved before
  `by` existed rank by sum; a block whose rows are already one per group
  shows the same as before. The sum is not the real total of an average or a
  distinct count, as in cross table totals. The order `atLeast` keeps every
  group whose sum is at least `min`. With `others`, what a ranking leaves out
  is shown as one Others item (one row per cross table column or chart
  series), after the sorted rows. In Others a model's sum and count add up,
  min and max take the smallest and largest, and averages, distinct counts,
  metrics and variables are left empty; a SQL result carries no such
  knowledge, so its numbers are added up. A report's `sections`
  are `{id, dimension, queryId, break, sort}`: the section repeats the blocks
  whose `sectionId` names it once per distinct value of `dimension` in the
  query's result, each copy filtered to that value (blocks of another query
  are filtered when they have a column of the same name). Blocks in a section
  keep `x` and `y` relative to the band; blocks without `sectionId` are the
  page header above the bands. `break` starts each value on a new page when
  printed. Sections are flat (no nesting) and at most 10 per report.
- **Limits** keep a stored definition bounded: 20 queries, 30 reports, 10
  sections and 300 blocks per report, 100 variables, 50 controls, formulas of at most 2000
  characters, geometry between 0 and 100000, and the common definition size
  cap. Ids match `^[a-zA-Z0-9_-]{1,64}$` and are unique; references to
  queries, merge keys, sections (`queryId`, `sectionId`) must resolve, and
  sort and ranking shapes are checked. A section dimension and the fields
  named by sorts and rankings are result column names, which are only known
  when the query runs, so they are not checked against a result.
- **API and permissions** mirror the other kinds: generic create, get,
  update, delete, move, versions, restore, diff and access endpoints under
  `/documents`, each with an `x-kpivia-permission` and an authorisation test.
  PDF export is `POST /documents/{documentId}/export` (see "Print and PDF
  export"); other export formats come with later issues.
- **Explore is retired.** Its screens are gone from the navigation and its
  addresses (`/explore`, `/explore/builder`, `/explore/sql`) replace themselves
  with `/documents/new`. See "Explore parity" for what the editor covers and the
  gaps that remain.

## Consequences

- One editor and one stored shape for exploring, analysing and presenting,
  so the number of content kinds users must learn goes down.
- Old kinds need conversion tooling and a long overlap period.
- The definition is validated structurally; queries and formulas are only
  checked when run, as for reports.
- Audit, search, version history and git sync follow the generic content
  path. Git sync of documents is added when the format is stable.

## Explore parity

Explore was retired (issue #368, `Refs #368`) once the rows below were done
except the ones marked as a gap, which the product owner accepted. Status:

| Explore capability                                                                | In the document editor                                                                                                                                                                                                                                                            | Status                                                                   |
| --------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------ |
| Visual query builder (metrics, group by, filters, sort, limit)                    | Query panel (below); the semantic logic is in `lib/query-builder`                                                                                                                                                                                        | done                                                                     |
| Variables and formulas (calculated columns, aggregates)                           | Variables section of the data panel and dialog, fx formula bar, evaluated in the browser with the spreadsheet formula engine (see "Variables and formulas")                                                                                                                       | done                                                                     |
| Drill into a value                                                                | Drill hierarchies (below): tap a value in a table or chart, drill down to the next level, drill up from the path above the block                                                                                                                                                  | done (#368)                                                              |
| SQL editor with schema autocomplete, variables, format, snippets, history, cancel | Query panel, same `SqlWorkbench`                                                                                                                                                                                                                                                  | done                                                                     |
| Result table with row limit, truncation, cached and error states                  | Live result in the panel (`Visualization` table, summary with rows, time, cached or fresh)                                                                                                                                                                         | done                                                                     |
| Chart type switch, number formats                                                 | Same result pane in the panel; blocks pick the chart by block kind (Turn into or the chart type in the Format section), formats in the Format section (see "Block formats")                                                                                                                                                                                                                          | done (see "Block formats")                                               |
| Freshness badge and extract refresh                                               | Extract badge on the run summary, and a 44 px Refresh extract action next to it (the same hook and endpoint as before, so it is hidden once the server answers 403)                                                                                                                                                                                                                                  | done (#368)                                                              |
| Run without placing a block                                                       | Run in the panel                                                                                                                                                                                                                                                                  | done                                                                     |
| Save as question                                                                  | Save the document (queries are stored in it)                                                                                                                                                                                                                                      | done (by design)                                                         |
| Export CSV | A download button on each block (shown when the block is selected, always in Reading mode, 44 px): the rows the block shows, in its own columns, as a UTF-8 CSV with a byte order mark; cells are quoted and text starting with `=`, `+`, `-` or `@` is neutralised against spreadsheet formula injection. Made in the browser from the result the viewer loaded, so it holds only what they may see | done (#368) |
| Reading mode, open from a dashboard                                               | Reading / Design toggle, `?mode=read`, viewers get Reading only; "Convert to document" on dashboards (see "Reading mode" and "Converting dashboards and questions")                                                                                                               | done                                                                     |
| Open from a saved question                                                        | Query panel "Add saved question…" copies the query; `/documents/new?fromQuestion=<id>` makes a one-query document with a block of the matching kind; "Open as document" on the question page and on the The saved question is never changed        | done                                                                     |
| Use a result in a chart or table                                                  | Data panel, tap or drag; all table kinds, number cells and all chart kinds draw data                                                                                                                                                                                              | done                                                                     |
| Sort a result                                                                     | Column header menu (ascending, descending, clear; several keys in order) and the ribbon Analyse Sort panel; charts sort by category or value. Client-side, on the fetched rows: the stored query is not changed, so it does not replace a sort that must apply before a row limit | done, client-side only                                                   |
| Top / Bottom N                                                                    | Ranking by a measure on the block (Analyse Rank), client-side                                                                                                                                                                                                                     | done, client-side only                                                   |
| Group a result by a dimension and repeat a layout per value                       | Sections: drop a dimension on the page header, blocks in the band repeat per value, Break for print; Reading mode preview                                                                                                                                                         | done in the editor; PDF output of sections follows the print engine work |
| Page filters and prompts                                                          | Prompts (below): questions asked on open and on refresh, used as the value of a query filter; the Reading mode filter bar changes the answers. Page filters and input controls bound to blocks ("Page filters and input controls", below)                                                      | prompts and page filters done (#368)                                       |
| SQL variables in blocks                                                           | Declared on the stored query, bound as parameters by the server; answered through prompts (see "SQL variables")                                                                                                                                                                                                                                                                                      | done (#368)                                                              |

Gaps that remain after Explore was retired, kept here so they are not
forgotten (see also "Gaps against the classic tool"):

- A sort that must apply before a row limit (sorting is client-side).
- Saving a result as a separate saved question: the editor saves the document,
  and the former "Save as question" dialog has no screen any more. Existing
  questions keep working and open as documents.

Notes: a query set to refresh on open always asks the server again; other
queries reuse a result up to five minutes old in the browser (the server cache
still applies). Blocks run only with the viewer's own permissions.

SQL variables: a stored SQL query may contain `{{name}}` placeholders and
declares each one in `variables` on the query object: `{name, type, default,
prompt}` with a type of text, number, date or boolean, a default of that type
and optionally the id of a prompt of the same type that takes one value. The
declaration, not the viewer, decides the type. Saving checks that every
placeholder is declared and every declaration is used (at most 50 per query),
that a variable has a default or a prompt, and that a placeholder does not sit
inside a string, quoted name, dollar-quoted string or comment, where a value
could not be a parameter. At run time (the run endpoint and PDF export share
`storedQueryRequest`) the viewer sends only prompt answers; the server checks
them like any prompt answer, takes the answer or else the default, and
replaces each placeholder with the parameter marker of the data source's
dialect through `semantic.BindParams`, the mechanism compiled semantic queries
use. Values travel as arguments of the query request (text, integer or
decimal numbers, true or false, dates), never as text in the statement, and
they are part of the result cache key. A variable without answer or default is
a 400 and nothing runs; unknown prompts are a 400 as for other queries and
unknown fields are ignored. A statement still cannot be drilled. Because a
default or prompt link changes which rows a viewer sees, changing the
variables of a stored statement needs `query.sql`, like changing the
statement. The portable form of git sync keeps the variables unchanged. In the
editor the query panel lists the detected variables with type, default and an
"Ask when opening" choice that binds a prompt (or makes one); the data
preview of an edited statement runs ad hoc with the defaults written out as
escaped literals, since the ad hoc endpoint takes only text, and only for
authors with `query.sql`; saved statements are always bound by the server.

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

## Print and PDF export

Status: done for PDF (issue #368). A document report prints to PDF through the
paginated report engine of ADR-0028 (`internal/report/layout` and
`internal/report/pdf`); no second renderer was written.

- **Endpoint.** `POST /api/v1/documents/{documentId}/export` takes
  `{reportId, format: "pdf", prompts?}` and returns the PDF. The server loads
  the STORED document, runs its stored queries as the caller (the same
  `storedQueryRequest` path as `runDocumentQuery`: view grant on the document
  and the data source, ADR-0007 policies for semantic queries, prompt answers
  bound as typed filters) and maps the stored report onto engine definitions.
  The request cannot carry a query, a definition or a layout, and unknown
  fields are ignored. The declared permission is `content.read`; the handler
  also requires `export.download`, as the report PDF does, because printing is a
  download. Limits: at most 10,000 rows per query (more is a 422, never a
  partial print), the engine's page cap (5,000) and subreport cap (1,000),
  and the query engine's concurrency limit (429 when busy), which every
  query of the export passes through. Every export is audited as
  `content.export` with the format, the report id and the page count, never
  data. Any report tab can be exported; a `canvas` tab prints with the default
  page.
- **Print object.** `print.page` is the engine's page setup (`size` A3, A4, A5,
  Letter or Legal, `orientation`, `margins` in mm, 0 to 100, default 15),
  `print.header.text` and `print.footer.text` are one line each (at most 500
  characters, `{page}` and `{pages}` stand for the page number and count; the
  footer defaults to `{page} / {pages}`). It is validated when the document is
  saved (`internal/content/document_print.go`) and edited from the ribbon's
  Page setup dialog. The datasets, groups and bands of ADR-0028 are not stored
  in it: they are generated.
- **Mapping** (`content.BuildPrint`, pure, with tests that lay the result out
  and render the PDF).
  - One dataset per stored query: each generated definition names the query
    that feeds it (`{"documentQuery": id}`; the engine never runs it, the
    caller's results are passed in) and every definition passes the report
    validator.
  - The engine's main dataset is one flat row set, so the report itself is a
    page of the main definition and each BLOCK is a subreport element of the
    engine, laid out as bands that flow across pages. Blocks without a section
    go in the report header band; blocks are ordered top to bottom and then left
    to right, and blocks beside each other are stacked, not placed side by side
    (the x offset and width are kept).
  - A section is the engine's group over the distinct values of its dimension,
    sorted as the section says, with a page break before each value when `break`
    is set; its blocks follow the group header band (which shows the value) and
    are filtered to that value. A report can print one section (blocks in two
    sections are refused with 422); a section over a merged dimension is
    refused.
  - Table blocks print their columns as titles plus one detail band per row;
    block sorts and rankings are applied. Cell blocks are text elements; a number
    cell is the engine's sum summary over the rows of its query. Formula cells
    print their text, as on screen.
- **Charts.** The engine has no chart primitive, and none was added. Column,
  bar and line charts (area is drawn as a line) with one category and one or
  more measures are drawn as vector graphics made of the engine's existing box,
  line and text elements (gridlines, axes, bars or polylines, legend),
  deterministically and without scripts, up to 40 categories. A pie or donut
  chart with one category and one measure (up to 12 slices, no negative value,
  a total above zero) prints as a share bar: the engine has no filled sector
  or polygon primitive (its line element is a single straight segment), so the
  slices are the segments of one proportional stacked bar made of box elements,
  with a legend of swatch, category and percentage (one decimal). It is a
  deliberate approximation, not a round pie. Every other chart (combined,
  scatter, waterfall), a pie with a series breakout, several measures, more
  than 12 slices, a negative value or a total of zero or less, and a chart with
  more categories print as their data table with a visible note.
  Follow-ups: a round pie (needs a filled sector or polygon in the engine),
  series breakouts and stacked bars, and the remaining chart kinds.
- **What does not print.** Items that are computed in the browser: variables
  (`v:`), merged dimensions (`m:`) and columns of another query (`q:`) are
  left out of a table with a visible note; report filters and input controls
  are not applied (prompts are); drill state; of a block's format only number
  formats, alignment and hidden columns print (see "Block formats"); a cross table with more
  than 12 column keys prints as a plain list with a note; more than one section per report; Fonts are the PDF core fonts of ADR-0028 (Windows-1252), so text outside
  western European languages is not supported yet.
- **Tables print as on screen.** Column titles repeat on every page a table
  continues on. A cross table shades every other row, shows a dash where there
  is no data and sizes columns by their content. A horizontal table (its first
  50 records) and a form (its first record) print one line per field; records
  that do not fit the page continue in groups below.
  Conditional rules colour cells as on screen, in the light palette: threshold
  colours with their status icon (ZapfDingbats), colour scales and data bars.
  The colour logic is ported from `web/src/viz/conditional.ts`, so a change
  there must be made in `document_print_conditional.go` too.
- **Client.** One "Export" button (44 px, shown with `export.download`) opens
  a window for PDF, Excel or CSV. It starts on the open tab with its page
  setup, so downloading is one press. The preview is the server's own page
  layout of the same request (`export/preview`, first 20 pages). The server
  exports the SAVED document, so unsaved changes are saved first. Page settings
  changed in the window apply to that file only, unless the person saves them
  as the tabs' page setup, which scheduled PDFs also use. A tab with no blocks
  is refused.
- **Data export.** `xlsx` writes one sheet per table or chart of the chosen
  tabs and `csv` exactly one, with every row (up to 100,000 per query, else
  refused), ranked and sorted as shown and cross tables pivoted. It runs the
  stored queries as the caller and is audited like the PDF. Columns computed in
  the browser are named in a Notes sheet, not silently dropped.
- **Engine fix.** Landscape pages were written as portrait by the PDF output
  (fpdf swaps the size for a landscape page); the size is now given in portrait
  and the page keeps its shape.

## Reading mode

Reading is the document as a viewer sees it. Status: done (issue #368).

- **Who gets it.** The page has a Reading / Design toggle for people who hold
  `content.create` (`GET /api/v1/permissions/mine`); everyone else gets Reading
  only, with no Design button, ribbon, panels, formula bar, Save or Share. This
  only hides controls: the server still checks every save against the
  document's own grant, so a person with `content.create` but a view grant sees
  Design and is refused on Save. The page waits for the permissions before it
  opens, so viewers never see editing controls flash.
- **By address.** `/documents/<id>?mode=read` opens in Reading for anyone, so a
  document can be linked or embedded in Reading; the toggle keeps the address
  in step (Design removes `mode`, other parameters such as `p.<id>` stay).
- **What it shows.** Report tabs, Refresh document, the filter bar (one 44 px
  button per prompt with its current answer, opening the prompts dialog, and
  one per page filter that has an input control, opening the page filter dialog) and
  the pages themselves, over the whole window (`fixed inset-0`, below dialogs
  and menus) with a Full screen button (Fullscreen API) and a way back to the
  document list. No ribbon, panels, formula bar, selection chrome, drag or
  resize. A document whose prompts are all optional opens straight onto its
  data in Reading (Design still asks first, as before).
- **Code.** `reading-mode.ts` (mode in the address, `useCanEdit`, full screen),
  `reading-bar.tsx`, and the toggle in `editor.tsx`.

## Converting dashboards and questions

Status: done (issue #368). The old kinds stay; conversion always creates a NEW
document and never changes the source.

- **Dashboard.** "Convert to document" on the dashboard page (shown to people
  with `content.create`) loads the questions the cards use, converts in the
  browser and creates the document through the ordinary
  `POST /api/v1/documents`, so there is no new server surface and that
  endpoint's permission, validation and `query.sql` rule apply. It then opens
  the new document in Reading (`?mode=read`). The converter is a pure function
  (`web/src/components/document/from-dashboard.ts`) loaded on click, so it adds
  nothing to the entry chunk. A converted example is a golden fixture
  (`internal/content/testdata/document_from_dashboard.json`) that the web test
  regenerates and compares, and that the Go validator accepts
  (`TestValidateDocumentFromDashboard`).
- **Mapping.**
  - Each tab becomes a report (`canvas`), cards are laid out from the 12-column
    grid (80 px per column, 40 px per row, 8 px gutter, on the 8 px canvas
    grid) ordered by row then column.
  - A question card becomes a copy of the question's query plus one block of the
    kind its chart type gives (as "Open as document"), with the card title (or
    the question name) as a heading cell above it. Cards that show the same
    question share one query. SQL cards take all the columns the statement
    returns.
  - A text card becomes a blank cell holding its title and text.
  - A dashboard filter (ADR-0023) becomes an optional prompt (`multi` for `in`,
    `not_in` and `between`) with its default, and a prompt filter
    `{field, op, prompt}` is added to every converted query whose model the
    filter maps; a filter no converted query can use is not converted.
- **`query.sql` rule.** Saving SQL into a document needs `query.sql`. Without it
  SQL-backed cards are skipped; semantic cards convert. Skipped cards are
  reported in a toast and in a note cell at the bottom of the report they were
  on, so nothing disappears silently.
- **Saved question.** "Open as document" on the question page (and
  `/documents/new?fromQuestion=<id>`) make a one-query document with
  one table or chart block, unchanged by this work.
- **Not mapped.** Input form and input table cards (no block writes to input
  tables yet); what-if parameters (ADR-0023: the document has no slider, and
  queries keep the question's own values); filter widgets are prompts, not page
  filter controls, so they are asked on open and from the filter bar; filter
  mappings for models no converted question uses; markdown in text cards is kept
  as plain text; the dashboard's tab order and card stacking are kept but not
  responsive reflow; per-card visualisation settings beyond the chart type
  (colours, axis choices) and card sizes that exceed the canvas grid; cards
  beyond the document's limit of 20 queries; ids are not aliased, so links to
  the dashboard still open the dashboard. Dashboard sharing and embedding
  (`/embed/dashboards/...`) are unchanged.

## Query panel

The "Edit queries..." dialog is a query panel in the manner of the query
panel of a classic enterprise BI tool, with our own naming and layout. It
fills the screen (full screen on a tablet) and has, for the selected query:

- **Objects** (left): the semantic models in a tree, one model or all, with a
  search over label, name and description. The models have no folders, so
  objects are grouped by role: Dimensions, Details (descriptive text such as a
  description, address or e-mail, by name), Time (date and time dimensions) and
  Measures. Each row has a tick box (in the result or not), an info button and
  an "Add as filter" button (both always visible on touch), and can be dragged.
- **Result objects**: ordered list of what the query returns. Drop objects
  from the tree, reorder by drag or with the arrows, set the time bucket of a
  date, remove. Dimensions come first and measures after them, as the engine
  returns its columns, so the order is kept within each kind.
- **Query filters**: drop an object to make a filter row with a condition
  and typed value editors (text, number, date, date and time, true or false;
  from and to for "between"; chips for lists). Conditions: is, is not, is one
  of, is none of, greater than, at least, less than, at most, between,
  contains, does not contain, starts with, ends with, is empty, is not empty
  (and "is not between" for numbers and dates). Top-level filters are stored in
  the query (`filters`), apply together (AND) and an incomplete one is
  ignored. Filters may be on measures (applied after aggregation).
- **Filter groups**: "Add an Any of group" and "Add an All of group" below the
  filters make a group (OR or AND, switchable with two 44 px buttons, nested
  up to three levels). A field is dragged into a group, or a filter is moved
  with its "Move to" list, which is the tap alternative. Top-level groups are
  stored in `where` and top-level filters stay in `filters`, so queries
  without groups are stored as before; the compiler applies both together
  and ANDs row policies outside the tree (ADR-0007), so a group cannot widen
  access. An Any of group is all on dimensions or all on measures. Prompts
  work inside groups; an unanswered optional prompt is dropped, and a group
  left empty goes with it.
- **Query properties**: maximum rows (1 to 10,000, the engine's cap), sort and
  "Distinct rows only" (`distinct`, `SELECT DISTINCT`). It applies to queries
  with dimensions only; the panel does not store it while the query has
  measures, and the compiler rejects the combination.
- **Live result**: the query runs by itself once it has stopped changing for
  400 ms, with its own row limit, and shows rows, time and cached or fresh.
  There is no separate preview or Run button. The result fills the same cache
  the blocks read. The top bar's Refresh re-runs every query of the document.
- **SQL** mode is unchanged (SQL editor with its own Run).

Layout (2026-12): objects are ticked on the left; "Show" and "Filter" bars sit
above the live result; query properties and filter groups are under
"Advanced"; queries are tabs with a "New query" menu (blank, saved question,
combine, merge dimensions).

The pure logic is `web/src/lib/query-panel.ts` (operator and type matrix,
filter and query round trip, tree); it builds on `lib/query-builder.ts`.
Drag and drop uses the pointer-event system of the editor (`dnd-context.ts`),
so it works with touch (long press).

## Prompts

A prompt is a question asked of the viewer when a document opens and each time
it is refreshed; the answer is the value of a query filter. This is an
additive part of schemaVersion 1 (no migration).

- **Definition.** `prompts` (at most 20) holds `{id, label, type, multi,
optional, default, values}`. `type` is `text`, `number`, `date` or `boolean`
  (a true or false prompt is never `multi`). `default` is one value, or a list
  of 1 to 1000 for a `multi` prompt. `values` is an optional list of values:
  `static` (up to 1000 `{value, label}` items), `query` (a column of one of the
  document's stored queries, run as the viewer like a block) or `field` (the
  distinct values of a semantic field, loaded through the semantic query
  endpoint and so only for people with `query.builder`; others type the
  value). Viewers get lists from `static` and `query`.
- **Binding.** A filter of a stored semantic query holds
  `{field, op, prompt: "<id>"}` instead of `values`. The operator must take a
  list (`in`, `not_in`, `between`) exactly when the prompt is `multi`;
  `is_null` and `not_null` take no prompt. The Go validator
  (`internal/content/document_prompts.go`) checks ids, uniqueness, types,
  limits, default and list shapes, that every reference resolves and that the
  operator fits. Stored SQL queries get no prompt substitution (there is no
  variable syntax in stored statements to bind to), and the filters of a
  `sql` query are ignored.
- **Run.** `POST /api/v1/documents/{id}/queries/{queryId}/run` takes
  `prompts: [{id, values}]`. The server reads the prompt definitions from the
  stored document, checks each answer (the prompt exists and is answered once,
  the values have the prompt's type, one value or 1 to 1000 for `multi`, text
  at most 1000 characters, dates as `YYYY-MM-DD` or RFC 3339, finite numbers)
  and rewrites the stored query's prompt filters into ordinary typed filters
  before compiling, so values are bound parameters exactly like dashboard
  filter values and are never built into SQL. An optional prompt with no (or
  an empty) answer drops its filters; a required prompt that the query uses
  and that has no answer is a 400 with the prompt's label. Answers are also
  checked for a SQL query, which ignores them. Authorisation is unchanged
  (`content.read`, data source and policies as the viewer).
- **Client.** A Prompts dialog (44 px targets) opens with the document and when
  "Refresh document" is pressed, with the last answers filled in. Controls by
  type: text, number and date inputs, a switch for true or false, chips for
  several values and a searchable pick list for a list of values. Optional
  prompts have a Skip state; the Run button is disabled until every required
  prompt has an answer. Blocks whose query uses a prompt wait for it. Answers
  are session state and are written to the address as `?p.<id>=value` (repeat
  for several values); a link that answers every required prompt opens
  without asking. They are never stored in the document. Unsaved queries run
  ad hoc with the answers already substituted (`applyPrompts`), and saved ones
  through the endpoint above, unless the prompts themselves are unsaved.
- **Authoring.** In design mode the ribbon's Prompts button opens a manager
  (label, type, several values, optional, list of values, default, delete;
  deleting a prompt also removes the filters that asked it), and a query
  filter's value source offers "Ask when opening (prompt)", which binds to a
  fitting prompt or makes one named after the field with the field's type.

- **Cascading.** A prompt may declare an optional, additive `dependsOn:
"<promptId>"` (one parent at most). The Go validator requires that the parent
  exists in the document, is not the prompt itself, that the chain of parents
  has no cycle, and that both prompts list a semantic `field` of the same
  model; anything else is rejected when the document is saved. The child's
  list is the distinct values of its field narrowed by the parent's current
  answer: the client adds one ordinary typed filter on the parent's field
  (`eq` for one value, `in` for several) to the same semantic query that
  already loads `field` lists. Nothing new is sent to the server: the values
  are bound parameters of the compiled query, and the query runs as the
  viewer, so permissions and row policies apply unchanged and a value such as
  `x'; DROP TABLE t;--` is only data. A viewer without the query builder gets
  the same narrowing from the saved document: the field-values endpoint takes
  an optional `promptId` (the child prompt) and repeated `parent` answers
  (at most 50, each at most 1000 characters). The server loads the saved
  document, requires that the prompt has `dependsOn` and lists the requested
  `field`, reads each answer by the parent's stored type (a value that does
  not fit is a 400) and builds the `eq` or `in` filter on the parent's stored
  field itself. The request never carries a field, an operator or a query,
  and the check that the document offers the field is unchanged. While the
  parent has no answer the list is not narrowed. When the parent's answer
  changes, values of the child's answer that the new list does not offer are
  cleared (and so cascade down a chain). The editor's "Depends on" select
  offers the prompts that list a field
  of the same model and do not already depend on the prompt; deleting a
  parent or changing a list so that it no longer qualifies drops the
  dependency.

Not done: a `query` list cannot itself use prompts, a cascade only works
between `field` lists of one model, and the choices of a `field` list are
capped at 1000 distinct values.

## Page filters and input controls

A page filter narrows the blocks of one report tab interactively, without
saving: a condition on a semantic field that is added (AND) to every stored
semantic query of the document that uses the same model. This closes the gap
"page filters and input controls bound to blocks".

- **Definition.** `reports[].pageFilters` (at most 20 per tab, ids unique in the
  whole document) holds `{id, field, op, type, value?, label?, control?}`.
  `field` is `model.field`. `op` is one of `eq`, `neq`, `in`, `not_in`, `gt`,
  `gte`, `lt`, `lte`, `between`, `contains`, `not_contains`, `starts_with`, and
  must fit `type` (`text`, `number`, `date`, `boolean`: for example `contains`
  only on text, `between` on numbers and dates). `value` is a list: one value,
  exactly two for `between`, 1 to 1000 for `in` and `not_in`, typed and limited
  as prompt values. `control` (`dropdown`, `multiselect`, `daterange`, `text`)
  makes the filter answerable by viewers and must fit the operator: `dropdown`
  one value, `multiselect` `in` or `not_in`, `daterange` `between` on dates,
  `text` one text value. Without a control the filter is fixed and `value` is
  its value; with one, `value` is the default.
- **Scope.** An optional, additive `scope` says where the filter applies:
  absent or `"report"` (the whole tab, as before) or `{sectionId}`, which
  limits it to the blocks inside that section of the same report. The validator
  refuses a `sectionId` that does not match the id pattern or that is not a
  section of that report, an object with any other key, and any other shape.
  Deleting a section in the editor deletes the filters scoped to it, so a
  document never stores a dangling scope. The caps above are unchanged.
- **Decision: new field, `controls` untouched.** The existing untyped
  `reports[].filters` and the top-level `controls` (type, mappings to named
  queries) have no operator, type or value limits and map per query, not per
  model, so they cannot be validated into something a server may apply. They
  stay as stored (the Dashboard conversion does not write them) and are not
  applied; `pageFilters` is the typed replacement.
- **Which queries.** A semantic query takes a filter when it uses a field of
  the filter's model (in measures, dimensions, filters or sorts). SQL queries
  and queries of other models are left alone, so one filter drives several
  blocks, and the semantic compiler still refuses a field the model does not
  have. A filter applies to the whole report tab unless its `scope` names a
  section (see "Scope" above): then it applies only to blocks inside that
  section.
- **Run endpoint.** `POST /documents/{id}/queries/{queryId}/run` takes
  `reportId` and `pageFilters: [{id, values}]`. The server reads the filters of
  that stored report (no `reportId`: none apply), checks each answer (the filter
  exists in that report, has a control, is answered once, the values fit its
  type, operator and the limits above; 400 otherwise) and adds `{field, op,
values}` of the stored definition to the stored query, after the prompt
  substitution and the drill, so everything is typed values of the semantic
  query under the viewer's own data policies (ADR-0007). A filter without an
  answer uses its stored value; one with neither is not applied. The client
  never names a field or an operator: unknown body fields are ignored as before.
  The request also takes an optional `sectionId`, the section of the block that
  asks for the run. It needs `reportId` and must be a section of that stored
  report (400 otherwise); a filter scoped to a section is applied only when
  `sectionId` is that section, and is left out of any other run. Answers to a
  filter of another section are still checked. The client sends `sectionId`
  only when a filter scoped to it applies to the query.
  `internal/api/document_pagefilters.go`; validation in
  `internal/content/document_pagefilters.go`.
- **Export.** `POST /documents/{id}/export` takes the same `pageFilters` for the
  printed tab and runs every query through the same code, so the PDF shows what
  the page showed. The server knows which blocks are in the printed section, so
  the request needs no `sectionId`: the queries of the blocks above the section
  run with the filters of the tab, those of the section (and the query that
  lists its values) also with the filters scoped to it.
- **Client.** In Design mode the formula bar row shows the tab's filters as chips
  and a "Filter" button; the dialog (lazy, `page-filters-dialog.tsx`) lists the
  dimensions of the models that the document's queries use (typed text when the
  caller cannot read the models), and per filter sets name, field, condition,
  input control, the value or default and, with "Applies to", the whole tab or
  one of its sections; a chip of a section-scoped filter says which ("Section
  2"). In Reading mode the same chips, for
  the filters that have a control, open a dialog where a viewer answers with the
  prompt controls (search list of distinct values from the model field when
  the caller may use the query builder, typed values otherwise, two date inputs
  for a range). Answers are session state and in the address as `f.<id>=value`
  (repeat the key for several values), never in the document; changing a
  filter's definition clears its answer. A saved query with unchanged filters
  runs through the endpoint above; with edited filters or queries it runs ad hoc
  with the conditions already in its filters, like prompts. The panel's data
  list and blocks share one result.
- **Values from a stored query.** A filter with a `dropdown` or `multiselect`
  control may name `valuesQueryId`, a stored query of the same document
  (semantic or SQL) whose first column lists the choices and whose optional
  second column is their label. It only supplies the choices; the filter still
  applies by `field` and `op`, to semantic queries only. The validator
  (`internal/content/document_pagefilters.go`) checks that the query exists in
  the document and that the control is a list. Saving needs nothing beyond what
  saving that query needs (`query.sql` for a statement, as above). At view time
  the client asks `POST /documents/{id}/page-filters/{filterId}/values` with
  `{reportId, search?}` (permission `content.read`, like the run endpoint). The
  server loads the SAVED document, finds the filter in the stored report and
  the query it names, and runs it through `storedQueryRequest` and the query
  engine as the caller, so the caller's data source grant, the row and column
  policies of ADR-0007 for a semantic query, read-only enforcement and the
  statement and row limits apply as for any stored query; raw SQL is not
  policed by data policies, exactly as with the run endpoint. The client sends
  no query, query ID or field; the query gets no prompt answers and no page
  filters. The response is `{values: [{value, label}], truncated}`: at most 1000
  distinct values (the query is asked for one more row to know), nulls dropped.
  `search` is a case-insensitive substring of the label or value, matched in Go
  over the returned values and never part of a statement. The editor's filter
  dialog has a "Values from query" select (None keeps the distinct values of
  the field); the dialog uses the endpoint only when the saved filter names the
  same query, and otherwise (unsaved or edited) lists the field's distinct
  values with a note. Removing a query clears the filters' reference to it.
  `internal/api/document_pagefilter_values.go`.
- **Not supported.** Page filters applied to SQL queries (a SQL query can only
  supply values), on fields of
  a joined model that the query does not otherwise use, on merged dimensions or
  measures, and OR groups between page filters; a number range control
  (`between` on numbers is fixed or typed in the editor only); cascading
  choices (the list of values ignores the other filters); applying a filter
  with a model the compiler cannot join to the query's model (the block shows
  the compiler's error).

## Variables and formulas

A variable is a named formula of the document that a block shows as a
calculated column (WebI "variable"). Additive part of schemaVersion 1.

- **Definition.** `variables` (at most 100) holds `{id, name, formula}`. The Go
  validator (`internal/content/document.go`) checks the id pattern and
  uniqueness, a name of 1 to 200 characters without `[` or `]`, with no
  leading or trailing space and unique ignoring case (formulas refer to a
  variable as `[Name]`), and a formula of at most 2000 characters. A formula
  is not parsed on the server: like block data it is only meaningful when run.
- **Items.** A block holds a variable as the assignment item `v:<id>`, next to
  plain, `m:` and `q:` items. The validator checks that a `v:` item names a
  variable of the document. A variable counts as a measure when placing it in
  a slot. Deleting a variable removes its items, sorts and rankings from every
  block.
- **Evaluation** (`web/src/components/document/variables.ts`, pure and tested).
  After a block's rows are fetched, joined and filtered by its section, each
  used variable is evaluated over those rows with the spreadsheet formula
  engine (`@/grid/formula`: tokenizer, parser and closures, no `eval` or
  `Function`, so the strict CSP holds). `[Revenue] / [Units]` works per row
  (columns by name or label, a variable by name, so variables can build on
  each other; cycles are reported). `SUM`, `AVG`, `MIN`, `MAX` and `COUNT`
  fold the whole result and give the same value on every row; a variable
  whose formula is one such call is an aggregate: a vertical table also shows
  it in a footer row and a number cell shows it once instead of summing the
  rows. The calculated column is named `v:<id>` and labelled with the
  variable's name, so sorts, ranking and charts work on it like on any column.
  Sorting and ranking run after evaluation.
- **Errors.** An invalid formula, an unknown column or a cycle is shown in the
  editor and above the block (`role="alert"`) and the column is empty; nothing
  throws. The formula bar and the dialog check a formula before it is stored.
- **Authoring.** The data panel has a Variables section (tap a variable to add
  it to the selected block, drag it to a table, chart, slot or the page; the
  slot menus list variables too). "Variables…" opens a dialog (44 px targets)
  to create, rename, edit and delete, with one-tap column and aggregate
  inserts. The fx bar below the ribbon edits the formula of a calculated
  column of the selected table, chart or number cell, or writes a new one
  ("Add column"); the pencil button of a calculated column in the properties
  panel jumps to it. Renaming a variable rewrites `[Old]` references in other
  variable formulas.
- **Not covered.** Variables are evaluated per block, not across the document;
  `BY`-style grouped formulas run over the block's rows only; a variable is
  always a measure for slots (a text result fits a table but not a chart
  category); formula cells (`kind: formula`) still hold text and are not
  evaluated; formulas are not checked on the server beyond length.

## Merged dimensions

A merged dimension joins the same dimension of two or more of the document's
queries, so that one block can show it next to measures of different queries
(WebI "merge dimensions"). This is an additive part of schemaVersion 1.

- **Definition.** `mergeKeys` (at most 20) holds `{name, fields: [{queryId,
field}]}`: a unique name and at most one column per query, from at least two
  different queries. The Go validator (`internal/content/document_merge.go`)
  checks the limits, that each query exists and, for a semantic query, that the
  field is one of its dimensions (`field`, or `field__grain` for a time grain);
  the columns of a SQL query are known only when it runs. Data types are
  compared in the client (only the same type group is offered: text, number,
  date or boolean). Removing a query or a dimension prunes the merged
  dimensions that depended on it, and the block items and sections that used
  them.
- **Items.** A block's assignment slots stay lists of strings. A plain string is
  a column of the block's own query (`block.queryId`, the primary one); `m:<name>`
  is a merged dimension and `q:<queryId>:<column>` a column of another query. A
  block with plain items only behaves exactly as before. The validator checks
  that `m:` and `q:` items and a section's `m:<name>` dimension refer to
  something that exists.
- **Join** (`web/src/components/document/merge.ts`, pure and tested). Each
  involved query runs as a block's query does today (saved endpoint or ad hoc,
  with prompt answers). The results are joined on the merged dimension values
  with a full outer join. Values are compared normalised: text trimmed and
  case-folded, numbers by value, dates by calendar day. Rows come in the first
  appearance order of the first query, then the keys only later queries have;
  a measure with no value for a key is null. A query that has several rows for
  one key (it has more dimensions than the merged one) has its measures summed
  per key and takes the first row for other values; a query with one row per
  key is used as returned, and a block that involves one query is never
  aggregated. At most 10,000 rows are read per query and kept in the join (the
  result is marked truncated); tables still draw at most 500 rows.
- **Shaping.** Sorts, ranking and prompts work on the joined result (the
  columns are named by their item). A section over a merged dimension lists the
  values of all its queries and filters each query through its mapped field; a
  query with no mapped field is not filtered. A section over a plain dimension
  also filters other queries through a merged dimension that includes it.
- **Authoring.** The data panel lists merged dimensions first (link icon, drag
  or tap), a "Merge dimensions…" dialog (also in the query panel) lists, renames
  and deletes them, offers one-tap suggestions for same-named dimensions of the
  same type and a form to pick one dimension per query. A slot chip for a merged
  dimension shows a link icon and a button that opens the list of its source
  queries. Dropping an object of a second query on a block is accepted only when
  the block has a merged dimension that covers that query; otherwise nothing
  changes and a message ("Merge a dimension with `<query>` first") offers
  "Merge dimensions…" in one tap. All controls are at least 44 px and nothing is
  hover only.

### Gaps against the classic tool

- **Prompts**: done, see "Prompts" below. Cascading prompts
  (a list narrowed by another prompt's answer) are done for `field` lists of one
  model. Not covered: prompts on SQL queries
  (statements take no prompt values) and prompts on report-level filters.
- **Combined queries** (union, intersection, minus): done, see "Combined queries"
  below. **Filters on the result of another query** (list membership): done, see
  "Filter on the result of another query" below. **Subqueries** (a comparison with the
  single value of another query, such as an average): done, see the same section.
- **Scope of analysis** (extra detail kept for drill down without a new query):
  none; a drill runs the stored query again with one more filter, see "Drill" below.
- **Merged dimensions**: done, see "Merged dimensions" below. Not covered: merging on
  several columns of one query, a merged dimension over different data types, and
  server-side joins (the join is done in the client, capped at 10,000 rows per query).
- **Sample preview size** is a view setting and is not stored.

## Combined queries

A combined query is a stored document query of kind `combine` that joins the
results of two other stored semantic queries of the same document with a set
operation (WebI "combined queries"). This is an additive part of schemaVersion 1.

- **Definition.** `{kind: "combine", op, left, right}` where `op` is `union`
  (distinct rows of both), `union_all` (every row), `intersect` (distinct rows
  of the left that the right also has) or `except` (distinct rows of the left
  that the right does not have), and `left` and `right` are ids of other queries
  of the document. It appears in the Data list like any query and blocks, prompts
  and merged dimensions can use it.
- **Validation at save** (`internal/content/document_combine.go`). Both operands
  must exist and be semantic queries (a SQL query is never an operand, so no SQL
  is accepted through a combination and `query.sql` rules are unchanged), must
  not lead back to the combined query (no cycles), and may themselves be
  combinations only up to depth 2 (a combination of combinations). The operands
  must select the same columns: the same result column names, each a dimension
  or a measure alike, in the same order, derived from their definitions (a time
  grain is part of the name, `field__grain`). Editing an operand re-validates
  every combination that uses it when the document is saved.
- **Run: set operations are done in the server, per operand, under the
  caller's policies.** The run endpoint (`POST /documents/{id}/queries/{queryId}/run`,
  same `x-kpivia-permission`) runs each operand through the ordinary stored-query
  path as the caller: the caller's data source access, ADR-0007 row and column
  policies, prompt answers, page filters and drill apply to each operand exactly
  as when it is run alone, and a refusal of either operand (403, 404, 400) is the
  answer to the whole combination. No SQL text is compiled across the operands
  and nothing runs with a service account, so the operands may be on different
  data sources and a combination never shows anyone a row they could not see
  through its operands. The PDF export runs combined queries through the same
  code.
- **Combining** (`internal/query/setop`, pure and tested). The two finished
  results are combined in memory. Rows keep the order of their first appearance
  (the left operand's rows, then the right's). Two rows are equal when each pair
  of cells is equal; a NULL equals a NULL, as in SQL set operations. Numbers
  (integer, decimal and float) compare by value, other values only within the
  same type (text exactly), and a run whose operands return different column
  counts or types, such as text against a number, is refused with 422 and not
  coerced. The result has the column names of the left operand. At most 10,000
  rows (the engine's cap) are returned; the result is marked `truncated` when
  more were produced or when an operand was itself cut short, in which case
  `intersect` and `except` may be incomplete. It is reported as cached only when
  every operand was.
- **Authoring.** The query panel's "Combine queries" entry (query designer) makes
  a combination: pick the operation and two of the document's semantic queries
  (queries with the same columns are offered for the second operand) and the
  shared columns are listed. All controls are at least 44 px and nothing is
  hover only.

## Filter on the result of another query

A filter of a stored semantic document query may take its values from the result of
another stored query of the same document (WebI "filter on query result", list
membership). This is an additive part of schemaVersion 1.

- **Definition.** In the `filters` list of a stored semantic query:
  `{field, op: "in_query" | "not_in_query", query: "<queryId>", column?: "<result column name>"}`.
  `column` defaults to the first column of the inner query. The shape may only
  stand in the flat `filters` list (not in `where` or a filter group), takes no
  `values` and no `prompt`, and a query has at most 5 of them.
- **Validation at save** (`internal/content/document_filterquery.go`). The inner
  query must exist, be an ordinary semantic query (never SQL and never a
  combined query), not be the query itself, not lead back to it (no cycles), and be
  at most 2 levels deep (a query filters on one that filters on another). `column`
  must be a column the inner query selects (names derived from its definition, as
  for combined queries). The semantic compiler does not know these operators.
- **Run: resolved in the server before compiling.** `storedQueryRequest`, which the
  run endpoint, combined queries and the PDF export share, runs the named inner query
  through the ordinary stored-query path as the caller: the caller's data source
  access, ADR-0007 row and column policies, prompt answers and page filters apply to
  it exactly as when it is run alone (a drill belongs to the outer query and is not
  passed on), and its refusal (403, 404, 400) is the answer to the outer query. The
  values of the column are de-duplicated in order of first appearance, NULLs are
  dropped (so `NOT IN` cannot be defeated by a NULL), and at most 1,000 distinct
  values are accepted: more, or an inner result the engine cut short, is a 422 with
  a message, never a silent cut. The filter is then replaced by an ordinary typed
  `in` or `not_in` filter `{field, op, values}` that goes through the usual compile
  with parameter binding; values stay plain typed values (text, number, boolean,
  date) and never become SQL. An empty inner result makes `in_query` match nothing
  (the compiler takes no empty list, so it becomes a never-true pair of conditions,
  `is_null` and `not_null` on the field) and `not_in_query` no filter. Columns of type
  `json`, binary or unknown cannot be used (422). At most 20 inner runs start from one
  outer query.
- **Security.** Only stored definitions decide which query, which column and which
  values: a request body cannot supply any of them. The inner query runs as the
  caller under their own access and data policies, so a viewer can only filter by
  values they could already read, and a filter never shows a row the outer query
  would not show them alone. The result size cap (1,000 values) bounds the
  parameters bound into one statement. `query.sql` rules are unchanged because
  SQL queries are never used.
- **Scalar subquery (comparison).** The same section covers a comparison with the one
  value another query produces, such as an average, a maximum or a date:
  `{field, op: "cmp_query", cmp: "eq" | "ne" | "gt" | "gte" | "lt" | "lte", query, column?}`.
  It follows every rule above (same document, ordinary semantic query only, no cycle,
  depth 2 shared with `in_query`, the same cap of 5 per query and 20 inner runs, top-level
  `filters` only, no `values` or `prompt`) and is resolved in `storedQueryRequest` before
  the compile, as the caller, by the same resolver. It becomes an ordinary typed filter
  `{field, op: cmp, values: [v]}` (`ne` is the compiler's `neq`); the semantic compiler is
  unchanged. The inner result must have exactly one row: no row makes the comparison match
  nothing (the same never-true pair as an empty `in_query`), a NULL matches nothing, and
  more than one row is a 422 "The query for a comparison returned more than one row",
  never a silent pick of one. The value is typed as for `in_query` (numbers, text, dates,
  booleans; `json` and unknown column types are a 422). The compiler refuses ordering
  comparisons only on boolean and `json` fields, so the resolver additionally allows
  `gt`, `gte`, `lt` and `lte` only for a number, date or time value (a text or boolean
  value is a 422); a value the field cannot take is refused by the compiler as for any
  filter. The client cannot supply a query id, a column or a value when running.
- **Authoring.** The query panel's filter editor offers "Value is in the result of
  query..." and "Value is not in the result of query...": pick one of the document's
  other semantic queries and, optionally, a column (default the first). The editor's
  ad hoc runs cannot resolve this server-side, so they run without the filter and say
  that it applies after saving (as for combined queries). All controls are at least
  44 px. For a comparison the same "Value of ..." select offers "Compare with the result
  of a query..." on `=`, `<>`, `>`, `>=`, `<` and `<=`; the operator select then lists only
  those operators, and the query and column selects follow. Ad hoc runs strip it with the
  same note.

## Drill

Drill is Web Intelligence style: the author defines hierarchies, the viewer
moves down and up through them on a block.

- **Hierarchies** are stored additively in the definition (`schemaVersion`
  stays 1): `hierarchies[{id, name, levels}]`, at most 20, each with 2 to 10
  distinct `model.field` levels, coarsest first (Region, Country, City). The
  validator checks ids, unique names, level count and shape; whether a level is
  a dimension is checked when a drill runs. The "Hierarchies" ribbon dialog
  edits them from the Dimensions list: a tap on Add, Up and Down buttons or
  dragging, all controls 44 px. It edits a draft and saves only when every
  hierarchy has two levels.
- **Drill state is the viewer's, per block, in memory.** Tapping a value of the
  level shown (a table cell, a cross table row label, a chart category mark)
  opens a bar above the block: "Drill down to `<level>`". The bar then shows the
  path as a breadcrumb (tap a crumb to go back to it), Drill up and Reset. The
  block's columns follow the level shown. Nothing is saved in the document.
- **The server still runs only stored queries.** The run request may carry
  `drill: {hierarchyId, values}`. The server finds the hierarchy in the saved
  document and the one level it groups by in the stored query, adds an equality
  filter per value (level i, i+1, ...) and groups by the level after the last
  value instead. The client names no field, operator or query, so a drill can
  only add equality filters and swap a dimension for the next level of a
  hierarchy of the document. The change is applied after prompt substitution
  and before the semantic compile, so the viewer's row and column policies and
  data source access apply as for any stored query. Values are text, finite
  numbers or booleans (at most 9, text up to 1000 characters). Refused with 400:
  unknown hierarchy, a query that groups by none or more than one level, no
  level below, a level already grouped, a bad value, a SQL query.
  `content.read` on the document is enough; there is an authorisation test.
- **Limits.** A block drills only when the document is saved and the query and
  hierarchies are unchanged (the server runs what is saved), when it has one
  query (no merged dimensions) and is not in a section. Levels are plain
  dimensions: a time grain cannot be filtered with equality, so Year, Quarter,
  Month needs those as dimensions of the model, not grains of one field. The
  first hierarchy the query meets is used. Chart marks are pointer and touch
  only; a table of the same query is the keyboard route. The result is capped
  by the query's own row limit.

## Block formats

The Format section of the right panel edits the format of the selected block
with the shared format panels (`web/src/components/format`), not a second
format system. The panels are loaded on demand (a lazy chunk, not in the entry
bundle) and their strings live in the lazy `documents` and `format` sections
(English and Swedish).

- **Stored in the block.** `block.format` is an additive object of the
  document definition (`schemaVersion` stays 1). Its keys are the same names
  as the shared `VizSettings`: `format` (viz `FormatOptions` by result column
  name), `columnStyle`, `striped`, `density`, `totalsRow`, `conditional`,
  `seriesColors`, `valueAxis`, `categoryAxis`, `legendPosition`, `showLegend`,
  `showValues` and `stack`. A block without a format looks as before.
  Changing the type of a block (table to chart) clears its format.
- **Validated in `internal/content/document_format.go`.** Unknown keys and wrong
  types are refused. Limits: 16 KiB per block format, 64 columns with a number
  format or a column style, 20 conditional rules, 32 series colours. Enums
  (number style, date granularity, alignment, density, legend position, stack,
  rule kind, operator and status), a three-letter currency code, decimals from
  0 to 10, a column width from 1 to 2000, prefix and suffix up to 16 characters,
  patterns up to 100, colours as `#rrggbb` and finite numbers are checked. Which
  columns exist is not checked: that depends on the query and the viewer's
  permissions (ADR-0007). The client applies the same limits before saving.
- **Where it applies.** The same `BlockData` component draws a block in Design
  and in Reading mode, so both show the format. Undo and redo use the document
  history; edits of one block's format less than 1.5 seconds apart are one
  step, and Reset formatting is a step of its own. A reader without edit
  rights sees the format and no panel.
- **Done.**
  - Vertical tables: number format of a numeric column (preset, decimals,
    currency, prefix, suffix, Excel-style pattern, with a live preview from real
    values, percent and compact presets), a date format (granularity) of a
    date column, alignment, width, wrapping, bold and hidden columns, striped
    rows (on unless switched off, as before), a totals row of sums, and
    conditional rules (colour by condition with a status icon and text, colour
    scale, data bars) through the existing rules editor.
  - Horizontal and form tables: number and date formats, conditional rules,
    hidden columns and striping. Cross tables: the format of the measure and of
    the row and column keys, and conditional rules (colour by condition with a
    status icon and text, colour scale, data bars) on the measure cells, stored
    in `format.conditional` with the same shape, validation and cap of 20 rules
    as vertical tables, evaluated by the same `createCellStyler`; the Format
    section offers them with the measure as the only column and without
    "Colour the whole row". Row totals are not coloured.
  - Charts: the chart type among the kinds that keep the assigned data (the
    same Turn into operation as the select in the panel), series colours, axis
    titles, axis range, log scale, gridlines, legend position and visibility,
    value labels, the number format of a value column, and stacking for
    column, bar and area charts.
  - Chart conditional rules: threshold rules on a plotted measure (the same rule
    shape and rules editor as tables, with the measure as the only column) colour
    the marks of column, bar, line, area and combined charts (per bar or marker)
    and the slices of pie charts, through ECharts `itemStyle` per data point.
    A rule with a status is named in the tooltip and in the chart's screen reader
    description as text (for example "Critical"), so colour is not the only
    signal. Rules are stored in `block.format.conditional` (additive, no schema
    change; the validator is not specific to the block kind). They test the
    plotted value, which is the sum for a category or slice.
  - Number cells: number format with prefix and suffix, threshold rules (the
    status is shown as text as well as colour), alignment and bold.
- **Thousands separator.** `format.format.<column>.thousands` is an optional
  boolean (additive, no schema change; the validator accepts a boolean only).
  Absent keeps the default of the style (number, currency and percent group
  digits by the locale); `false` turns grouping off and `true` forces it. The
  shared formatter (`formatNumber` in `web/src/viz/format.ts`) passes it as
  `useGrouping`, so tables, cross tables, number cells and chart value formats
  follow it with the locale's separator. A valid custom pattern wins, as it does
  for decimals and style, and compact and duration styles do not group. The PDF
  export maps it to the print pattern (`#,##0` grouped, `0` ungrouped) so
  printed output matches the screen. The format panel shows a "Thousands
  separator" switch (44 px) for numeric formats other than compact and duration,
  with the live preview; with a custom pattern the switch is disabled and a
  hint says the pattern decides. Choosing a preset keeps the switch.
- **Not supported.** A header style of a table
  beyond the bold headers it has (the shared table style has none). Text style
  of cells (size and colour): the shared model has no such setting; number
  cells take alignment and bold only. Formats of merged dimensions of another
  query (the Format section lists the columns of the block's own query and
  its variables are not listed, so a calculated column keeps its default
  format). Colour scales, data bars and
  whole-row rules on charts (charts take threshold rules only), and rules on
  scatter, waterfall and other kinds not listed above. CSV export keeps the
  raw values and all columns (it is data, not presentation).
- **PDF.** Tables and number cells print the block's number format as an
  Excel-style pattern (decimals, percent, currency as a code suffix, prefix and
  suffix, a custom pattern), the alignment of a column and hidden columns.
  Compact and duration styles, date granularity, colours, conditional rules,
  striping, widths, totals and chart styling are not printed; charts print as
  before.
