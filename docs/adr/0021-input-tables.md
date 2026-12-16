# ADR-0021: Governed input tables (write-back foundation)

- Status: Accepted
- Date: 2026-12-16

## Context

Issue #157 starts the write-back epic (#160): people should enter and change
data from dashboards, such as a sales forecast, a budget assumption or an
approval flag, without a spreadsheet on the side. Writing is where the
platform's guarantees are easiest to lose. A write path that skips the
authorisation model, leaves no trace of who changed what, or cannot forget a
person, would undo ADR-0007's work on reading. Writing into a customer's own
database is a bigger step than any of the read-only connectors: it needs
credentials with write privileges that Kpivia deliberately never asks for.

## Decision

- **Rows live in Kpivia's own database, never in a data source.**
  `input_tables` holds the definition, `input_rows` the current rows and
  `input_row_history` every change. Nothing in `internal/input` may import the
  data source packages (a `depguard` rule enforces it), so no code path writes
  to a customer's source. Writing back to a source is a later, separate
  feature: it needs an administrator-created connection with write privileges
  and a mapping, and is off unless configured. Until then the acceptance
  criterion "source write-back is disabled unless explicitly configured" holds
  because the capability does not exist.
- **Typed columns validated on the server, rows stored as JSONB.** A table
  has up to 100 columns of type `text`, `integer`, `number`, `boolean`,
  `date`, `timestamp` or `enum`, with required, unique, range, length,
  pattern (RE2, anchored) and option rules. `Normalise` is the only way a
  value enters a row and returns it in canonical form. We chose JSONB over a
  dynamically created PostgreSQL table per input table: it avoids DDL driven
  by user input and migrations for user schemas, and keeps every table in one
  set of statically checked queries. The cost is that reading the rows through
  the semantic layer needs a typed projection (see Consequences). Integers
  are limited to 2^53 so the JSON round trip is exact.
- **Authorisation: a permission and a grant, both required.** Permissions
  `input.read` (viewer and up), `input.write` (analyst and up) and
  `input.manage` (editor and up) say what a role may do at all. The grants of
  ADR-0009 on resource type `input_table` (`view`, `edit`, `manage`) say on
  which tables. Tables a caller cannot see are 404; refusing something they
  can see is 403 and is audited. On top of that:
  - **Row ownership.** The creator owns a row. `readScope` (`all` or `own`) and
    `writeScope` (`all` or `own`) decide whether people with `view`/`edit` see
    and change every row or only their own. The default is read all, write own.
    Managers always see and change every row. A row someone may not read does
    not exist for them (404), also for updates.
  - **Restricted columns.** A column marked `restricted` is hidden from and
    cannot be written by anyone who does not manage the table (an approval
    flag, a reviewer's comment). An editor's update keeps its stored value.
  - **Table definition changes** need `manage`. While rows exist, columns can
    not be removed or retyped and no required column can be added.
- **Optimistic concurrency.** Rows and tables carry a version. Updates and
  deletes say which version they are based on; a stale one is 409 and the
  client reloads. Concurrent writers are serialised on the row (`FOR UPDATE`),
  uniqueness checks on the table (advisory lock).
- **History is part of the write.** Insert, update and delete write an
  `input_row_history` entry (actor, version, changed columns, before and
  after) and an audit event in the same transaction as the change. A trigger
  makes the history append-only: updates are allowed only for pseudonymisation
  and only inside an erasure, deletes only inside an explicit purge (table
  deletion or retention). Audit events carry identifiers, version and column
  names only, never values, so the audit log, which is retained and exported
  to SIEMs, does not become a second copy of personal data. The history entry
  holds the values and can be pseudonymised.
- **Personal data (GDPR).** Columns can be marked `personal`.
  `POST /input-tables/{id}/erasure` (manage) removes the values of personal
  columns from the rows a person owns or that are listed, and from the history
  entries about those rows or made by that person; entries stay, marked
  `erasedAt`, with the actor detached, so the record that something changed
  survives while the personal content does not (as for audit events, Art. 17
  vs. integrity). The person is detached from the rows they own. Retention is
  per table (`retentionDays`): a worker purges older history hourly and audits
  it. Export of what a table holds about a person is the history and row
  listing filtered by the caller.
- **Read paths.** The row API applies the table's grants, scopes and
  restricted columns. This is the "policy" of an input table. The row and
  column policies of ADR-0007 are enforced by the semantic compiler, so they
  apply once input tables are queryable through the semantic layer; that
  exposure is deliberately not part of this change (see below), so for now no
  input row reaches a query, a cache, an extract or an export without passing
  through this package's checks.

## Consequences

- Dashboards cannot yet chart input data. The follow-up (tracked on #158)
  exposes an input table as a built-in data source whose columns come from the
  definition, so the compiler's row and column policies, the result cache and
  extracts treat it like any source. Until it lands, input tables are a store
  with an API.
- JSONB means no database-level type or uniqueness constraints on user
  columns; the service enforces them, serialised per table when a unique
  column exists, which limits write throughput on such tables.
- Erasing a required personal column leaves the row without a value for it;
  the next update must supply one.
- A per-table row cap and bulk import are not part of this change.
- Writing to a customer's source, scheduled export of input tables and
  workflow states on rows belong to #158 and #159 and later issues.
