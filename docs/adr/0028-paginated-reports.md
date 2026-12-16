# ADR-0028: Paginated reports

- Status: Accepted
- Date: 2026-12-16

## Context

Dashboards and spreadsheets answer questions on screen. Organisations also
need print-ready documents with fixed page layout: invoices, statements,
delivery notes, labels and regulatory listings. These need page headers and
footers, grouping with subtotals, page breaks, subreports and exact PDFs.
The goal is that Kpivia can replace a banded report writer such as Crystal
Reports. Kpivia's design is its own; it does not copy another product's UI,
file format or branding.

## Decision

- **Content kind `report`** (ADR-0009): a JSON definition validated on save,
  with versions, collections and grants like other kinds. It stores the
  design, never data. Running it uses the viewer's own data permissions and
  policies (ADR-0007), so a report never shares data on its own.
- **Definition (schemaVersion 1):** page setup (size, orientation, margins),
  parameters, one or more datasets (each a semantic query, so the semantic
  layer, connectors, cache and policies are reused), and an ordered band
  tree: report header and footer, page header and footer, group header and
  footer per grouping, and detail. Bands hold absolutely positioned elements
  (text, field, expression, line, box, image, chart later, subreport).
- **Formulas and running totals** use a small row-level expression language
  (`internal/report/expr`), not the spreadsheet engine of ADR-0013: that one
  compiles formulas to SQL over whole result sets, while a report needs
  per-row and per-group evaluation with page and running state. Expressions
  read `[field]`, `@parameter`, group or report aggregates and running sums;
  they are side-effect free, size- and depth-limited, and cannot reach files,
  the network or the database. A broken expression prints `#ERROR` rather than
  failing the report; syntax is checked when the report is saved.
- **Parameters** are declared in the definition (typed, with defaults) and
  supplied at run time. In a dataset query the string `"@name"` is replaced by
  the typed value before the semantic layer parses it, so values are bound by
  the semantic layer and never interpolated into SQL.
- **Layout engine** is pure Go and independent of the output format. It
  takes the definition and result rows and produces a list of pages with
  positioned primitives. Pagination rules: keep-together, page break before
  or after a group, repeat group header on a new page, and widow handling.
- **PDF output** is produced natively in Go from those primitives with an
  embedded-font PDF library. A browser is not needed, output is
  deterministic, and it works in the main image. Fonts are bundled
  (open licences) so pages look the same everywhere. The headless renderer
  of ADR-0014 stays for dashboards.
- **Subreports** run as a separate dataset with parameters linked from the
  parent row. They run as the same viewer, with a depth limit (3) and a total
  row and time budget to bound cost.
- **Exports:** PDF first; XLSX and CSV of the report data (grouped, with
  subtotals) later. Existing export controls apply (`export.download`,
  row caps, CSV and XLSX formula neutralisation).
- **Scheduling:** subscriptions (internal/schedule) get a report target and
  a PDF/XLSX/CSV format. Recipients are evaluated as today, including the
  external-address rules of send-as-owner and the domain allow-list.
- **Subreports:** a `subreport` element embeds another report below its
  row. The embedded report runs as the viewer (view access on it and the
  viewer's data policies apply), receives one parameter from a field of the
  parent row, and is laid out as bands that flow across pages. They do not
  nest; at most 1,000 subreport runs per report, 10,000 rows each, and runs
  with the same link value are shared.
- **Limits:** maximum definition size, element count, pages and rows per run,
  and a render timeout, all configurable with secure defaults. Images are
  embedded from uploads only; no remote URLs, so a report cannot make the
  server fetch addresses.
- **Audit:** create, update and delete as for content; every run and export
  emits an event with the report id and format, never data.

## Consequences

- One layout engine serves preview, PDF and later formats, so what the
  designer shows is what is printed.
- Absolute positioning gives Crystal-style precision but needs a good
  designer (snap, guides, can-grow text) in the UI.
- Bundling fonts increases the image slightly.
- Complex typography (right-to-left, ligatures) is out of scope for the
  first version.
