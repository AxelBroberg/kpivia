# ADR-0022: Dashboard input widgets and what-if parameters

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
