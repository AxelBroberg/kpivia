# Semantic models

Semantic models define business logic once (what "revenue" or "active customer" means) so that the query builder, dashboards, API and alerts all agree. See [ADR-0003](../adr/0003-semantic-layer-first.md).

Models are stored in the metadata database and can also live as YAML files in git (content as code). `kpivia validate` checks files offline, which makes it a good CI step:

```console
$ kpivia validate models/
models/orders.yaml:14: error: models[0].dimensions[1].type: unknown type "strng" (did you mean "string"?); use one of string, integer, ...
kpivia: models are invalid: 1 errors, 0 warnings
```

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

Filter operators: `eq`, `neq`, `in`, `not_in`, `gt`, `gte`, `lt`, `lte`, `between` (two values), `contains`, `not_contains`, `starts_with` (strings only), `is_null`, `not_null` (no values). Values are plain strings, numbers or booleans; they are always sent to the database as bound parameters.

A filter can name a dimension of a joined model as `model.dimension`.

## Validation

Errors make a model invalid and are rejected on save. They include unknown types, aggregations or operators (with "did you mean" hints), duplicate names, missing sources, joins to unknown models or across data sources, filters on dimensions that are not reachable, wrong value counts, and string operators on non-string dimensions. When the data source catalogue is available, tables and columns are checked too.

Warnings point at likely mistakes: joins where measures could be double counted because a model lacks `primary_key`, and models reachable along more than one equally short join path (queries that need such a path are rejected as ambiguous).

## Raw SQL

`sql` sources and `expr` fields are raw SQL. They are syntactically limited (a single `SELECT`/`WITH` statement, no semicolons, no comments, balanced parentheses), but that is not a security boundary: saving them requires the raw SQL permission on the data source, the same permission as the SQL editor.

## Storage

Each model is one row in `semantic_models` (definition as JSON); every saved version is kept in `semantic_model_versions`. Writes validate the whole project in a transaction under an advisory lock and use optimistic concurrency (the caller passes the version it edited).
