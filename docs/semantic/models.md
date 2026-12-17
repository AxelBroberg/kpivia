# Semantic models

Semantic models define business logic once (what "revenue" or "active customer" means) so that the query builder, dashboards, API and alerts all agree. See [ADR-0003](../adr/0003-semantic-layer-first.md).

Models are stored in the metadata database and can also live as YAML files in git (content as code). `kpivia validate` checks files offline, which makes it a good CI step:

```console
$ kpivia validate models/
models/orders.yaml:14: error: models[0].dimensions[1].type: unknown type "strng" (did you mean "string"?); use one of string, integer, ...
kpivia: models are invalid: 1 errors, 0 warnings
```

Models can also be generated from a dbt project's semantic layer with `kpivia import-dbt`; see [dbt.md](dbt.md). To deploy files from git to the database, and to write editor changes back to files, use `kpivia models push` and `pull`; see [git-sync.md](git-sync.md).

Flags: `-json` prints a machine-readable report; `-strict` also fails on warnings. Files are `*.yaml` or `*.yml`; directories are walked (hidden ones skipped). Models from all files form one project, so joins can cross files.

## Format

```yaml
version: 1
models:
  - name: orders                 # lower_snake_case, unique
    label: Orders
    description: One row per order.
    data_source: warehouse       # name of the data source
    table: { schema: shop, name: orders }   # or: sql: SELECT ... (raw SQL permission needed)
    primary_key: [id]            # enables fan-out protection
    owner: data-team
    certified: true
    deprecated: false            # true flags the model and everything built on it in lineage and search

    dimensions:
      - name: status
        type: string             # string, integer, decimal, float, boolean, date, timestamp, timestamptz, json
      - name: ordered_at
        type: timestamptz
        time_grains: [day, week, month, quarter, year]   # default: all grains the type supports
      - name: email
        type: string
        pii: email               # name, email, phone, address, national_id, ip_address, other
      - name: amount_eur
        type: decimal
        expr: ${amount} / 100    # raw SQL over columns (${column}); raw SQL permission needed
      - name: customer_id
        type: integer
        column: cust_id          # defaults to the dimension name
        hidden: true

    measures:
      - name: order_count
        agg: count               # count, count_distinct, sum, avg, min, max, median
      - name: revenue
        agg: sum
        column: amount
        format: currency
      - name: completed_revenue
        agg: sum
        column: amount
        filters:
          - { dimension: status, op: eq, values: [completed] }

    metrics:                     # calculations over measures; never raw SQL
      - name: aov
        type: ratio              # NULL when the denominator is 0
        numerator: revenue
        denominator: order_count
      - name: revenue_per_customer
        type: ratio
        numerator: revenue
        denominator: customers.customer_count   # measures of joined models too
      - name: net_revenue
        type: derived            # ${refs}, numbers, + - * / and parentheses
        expr: "${revenue} * 0.8 - ${refunds}"
      - name: revenue_running
        type: cumulative         # running total along a time dimension
        measure: revenue         # sum, count, min or max measure
        time_dimension: ordered_at
      - name: revenue_yoy
        type: period_over_period
        measure: revenue
        time_dimension: ordered_at
        grain: year              # compare with the same period one year earlier
        offset: 1                # default 1
        comparison: ratio        # previous, difference or ratio (relative change; default)

    joins:                       # declared on the side holding the foreign key
      - model: customers
        relationship: many_to_one   # many_to_one, one_to_one, one_to_many, many_to_many
        type: left                  # left (default) or inner
        on: [{ from: customer_id, to: id }]

    segments:                    # reusable named filters
      - name: swedish_customers
        filters:
          - { dimension: customers.country, op: eq, values: [SE] }
```

Cumulative and period-over-period metrics need their time dimension in the query, with a grain (for period-over-period, the same as or finer than the metric's grain). Running totals restart for each combination of the other dimensions and include only rows that pass the query's filters. Period-over-period values are computed from the earlier period's own rows, so a query filtered to 2025 still compares with 2024; periods without data compare as NULL.

Filter operators: `eq`, `neq`, `in`, `not_in`, `gt`, `gte`, `lt`, `lte`, `between` and `not_between` (two values), `contains`, `not_contains`, `starts_with`, `ends_with` (strings only), `is_null`, `not_null` (no values). Values are plain strings, numbers or booleans; they are always sent to the database as bound parameters.

A filter can name a dimension of a joined model as `model.dimension`.

## What-if parameters

A model can declare typed inputs for scenarios such as a growth rate or a price change. Derived metrics use them as `${param:name}`:

```yaml
parameters:
  - {name: growth, type: number, default: 0.05, min: -1, max: 1}
metrics:
  - {name: forecast, type: derived, expr: "${revenue} * (1 + ${param:growth})"}
```

`type` is `number` or `integer`; `default` applies when a query sets nothing; `min` and `max` are optional bounds. A query sets values with `parameters: {"sales.growth": 0.2}` (keys are `model.name`). Values are checked against the declared type and range, rejected when no model declares them, and passed to the database as bound parameters, never as SQL text, so the SQL of a query does not depend on them. Cached results are keyed by the values, so scenarios never share an entry. Parameters work in derived metrics only; they cannot appear in raw SQL expressions.

## Validation

Errors make a model invalid and are rejected on save. They include unknown types, aggregations or operators (with "did you mean" hints), duplicate names, missing sources, joins to unknown models or across data sources, filters on dimensions that are not reachable, wrong value counts, and string operators on non-string dimensions. When the data source catalogue is available, tables and columns are checked too.

Warnings point at likely mistakes: joins where measures could be double counted because a model lacks `primary_key`, and models reachable along more than one equally short join path (queries that need such a path are rejected as ambiguous).

## Raw SQL

`sql` sources and `expr` fields are raw SQL. They are syntactically limited (a single `SELECT`/`WITH` statement, no semicolons, no comments, balanced parentheses), but that is not a security boundary: saving them requires the raw SQL permission on the data source, the same permission as the SQL editor.

## Storage

Each model is one row in `semantic_models` (definition as JSON); every saved version is kept in `semantic_model_versions`. Writes validate the whole project in a transaction under an advisory lock and use optimistic concurrency (the caller passes the version it edited).

## HTTP API

`/api/v1/semantic/models` lists (`query.builder`) and creates (`models.manage`) models; `/api/v1/semantic/models/{id}` reads, replaces (with the `version` last read) and deletes them; `/versions` lists the history. Saving a model with raw SQL (a `sql` source or any `expr`) also needs `query.sql`. Validation errors are a 422 problem with code `invalid_model` and an `issues` array whose paths are relative to the model (`dimensions[1].type`); issues in other models are prefixed with their name. `POST /api/v1/semantic/validate` checks a draft without saving it, and `POST /api/v1/semantic/compile` returns the SQL and parameters a query compiles to, optionally against an unsaved draft (the editor's live preview; it runs nothing and applies no data policies). Every change is recorded in the audit log (`semantic.model.create`, `.update`, `.delete`).
