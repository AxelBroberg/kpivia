# ADR-0023: Dashboard input widgets and what-if parameters

- Status: Accepted
- Date: 2026-12-16

## Context

Issue #158 puts the governed input tables of ADR-0021 on dashboards and adds
what-if analysis: a viewer should be able to enter a row, edit a table in
place and drag a slider such as "price increase" to see metrics react,
without leaving the dashboard and without a second authorisation path.

## Decision

- **Input cards call the existing input-table API.** Dashboard cards of type
  `input_form` and `input_table` reference an input table by id. They hold no
  data and grant nothing: what a viewer sees and can change is decided by the
  input-table permissions and grants of ADR-0021 on every request. A viewer
  with only `view` access gets a read-only card. Restricted columns are
  hidden from non-managers, and edits send the row version so a stale edit
  fails with 409 and offers a reload.
- **What-if parameters are declared by the semantic model.** A model lists
  typed `parameters` (number or integer, default, optional min and max).
  Derived metrics refer to them as `${param:name}`. A query carries
  `parameters` keyed `model.name`. The compiler validates type and range and
  binds the value as a SQL parameter, never as text, so a parameter cannot
  inject SQL and the SQL text, and therefore the cache key, only changes
  through its arguments.
- **A dashboard binds parameters to controls.** `DashboardDefinition.parameters`
  (at most 20) describes each control: id, label, `model.name` key, default,
  min, max and step. Only values that differ from the default are sent, and
  only to questions whose model reads the parameter. Values are per viewer
  and session; nothing is persisted.
- **Writes keep the audit trail.** Row changes from a dashboard are the same
  audited input-row writes as before; moving a slider is a read and is not
  audited.

## Consequences

- Input tables are still not queryable through the semantic layer, so
  dashboards cannot yet chart entered data. That needs ADR-0007 row and column
  policies to apply to input rows and is a follow-up.
- Parameters influence only metrics that opt in with `${param:...}`; existing
  models are unchanged.
- Question cache entries multiply by distinct parameter values; clamping to
  min and max and the step bound the cardinality.

## Running dashboard cards as the viewer (issue #368)

Viewers hold neither `query.builder` nor `query.sql`, so a dashboard cannot run
its questions through `POST /api/v1/semantic/query` or `/api/v1/queries`.
`POST /api/v1/dashboards/{dashboardId}/cards/{cardId}/run` (permission
`content.read`) runs a question card on the server instead:

- The card, its question, the dashboard's `filters` and `parameters` always come
  from storage. The request carries only `filters` (`{id, values}`) and
  `parameters` (`{id, value}`) and how to cache; it can never carry a query.
- A filter ID must exist in the dashboard, its values must match the declared
  type and operator (one value, two for `between`, a list for `in`/`not_in`;
  numbers, booleans, dates as `YYYY-MM-DD` or RFC 3339, text up to 1000
  characters) and are added to the stored query on the field the filter maps for
  the question's model. Filters that map no field of the model are ignored,
  as in the UI. A parameter ID must exist and its value must lie within the
  declared min and max; it is set on the query when the query reads that
  model and the value differs from the default.
- The caller needs read access to the dashboard, to the question (a dashboard
  grant never opens its questions, ADR-0009, same as `GET /api/v1/questions/{id}`
  that the page already used) and a view grant on the data source. Semantic
  queries compile with the caller's row and column policies (ADR-0007) and use
  the result cache and extract routing; every execution is audited.
- Raw SQL questions run as written, without semantic policies. Because a viewer
  can now run them, saving a SQL question (create, change, or restoring a
  version with other SQL) needs `query.sql`, as for documents (ADR-0029).
  SQL questions saved before this change are not re-checked.
- Labels and number formats of semantic fields are added to the result columns by
  the server, because viewers cannot list semantic models.
- The dashboard editor previews unsaved changes through the ad hoc endpoints
  (it needs `query.builder`); saved dashboards, in the app and embedded, use
  the run endpoint.
