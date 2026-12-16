# Semantic queries and the SQL compiler

The query builder, dashboards, API and alerts ask for data as a **semantic query**; the compiler (`semantic.Compile`) turns it into SQL for the data source's dialect. See [models.md](models.md) for how models are defined and [ADR-0003](../adr/0003-semantic-layer-first.md) for why.

## Query shape

```json
{
  "measures": ["orders.revenue", "customers.customer_count"],
  "dimensions": [
    { "field": "customers.country" },
    { "field": "orders.ordered_at", "grain": "month" }
  ],
  "filters": [
    {
      "field": "orders.status",
      "op": "in",
      "values": ["completed", "shipped"]
    },
    { "field": "orders.revenue", "op": "gt", "values": [1000] }
  ],
  "segments": ["customers.nordic"],
  "sort": [{ "field": "orders.revenue", "desc": true }],
  "limit": 100,
  "offset": 0,
  "time_zone": "Europe/Stockholm"
}
```

- Fields are `model.field`. Filters on dimensions apply to rows; filters on (selected) measures apply to the aggregated result.
- `time_zone` (IANA, default UTC) decides how `timestamptz` dimensions are bucketed into grains. Date and timestamp filter values are `YYYY-MM-DD` or RFC 3339; without an offset they are UTC.
- `neq`, `not_in` and `not_contains` keep rows where the dimension is NULL. `contains` and `starts_with` are case-insensitive.
- Without `sort`, results are ordered by time dimensions, else by the first measure descending; every dimension is added as a tie-breaker so paging is stable. Without `limit` (or above it) the row cap applies (`CompileOptions.MaxRows`, default 10,000).

## Guarantees

- **No interpolated values.** Every value becomes a bound parameter; identifiers are quoted by the dialect. The SQL text depends only on the models, the dialect and the query's shape, never on its values. `FuzzCompileValues` checks exactly this for every dialect.
- **Fan-out protection.** Measures are aggregated per model in their own subquery, rooted at that model. When a join can multiply a model's rows (one-to-many from its side, for example customer counts grouped by order status), its rows are first made distinct on the model's `primary_key`, so sums, counts and averages are not inflated. Models without a primary key cannot be aggregated across such joins.
- **Unambiguous joins.** The compiler joins along the unique shortest path between models and rejects queries where two equally short paths exist.
- **Consistent semantics across engines.** ISO weeks (Monday), month-end clamping, NULL ordering, NULL-safe matching of dimension values across subqueries, and literal `%`/`_` in text filters behave the same everywhere; `dialecttest.Live` and the golden tests in `internal/semantic/testdata/golden/<dialect>/` pin this down.

## Dialects

| Dialect                                    | Name         | Notes                                                                                                                                                                                           |
| ------------------------------------------ | ------------ | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| PostgreSQL (and Neon, Supabase, Timescale) | `postgres`   |                                                                                                                                                                                                 |
| Amazon Redshift                            | `redshift`   | Intervals use `DATEADD`; no aggregate `FILTER`; strings cast to `varchar(max)`.                                                                                                                 |
| Snowflake                                  | `snowflake`  | Bind parameters are `?`. Needs `TIMEZONE=UTC` and `WEEK_START=1` (the connector sets both). Intervals use `DATEADD`; no aggregate `FILTER`.                                                     |
| Amazon Athena (engine v3)                  | `trino`      | Athena uses the Trino dialect; see Trino.                                                                                                                                                       |
| Google BigQuery                            | `bigquery`   | Bind parameters are positional `?`. Timestamps without a zone are `DATETIME`, with a zone `TIMESTAMP`. No `median`; no aggregate `FILTER`.                                                      |
| Databricks SQL                             | `databricks` | Bind parameters are named (`:p1`, `:p2`). Warehouse session time zone must be UTC. Exact `median`.                                                                                              |
| Trino, Starburst                           | `trino`      | Bind parameters are `?` (sent as a prepared statement). `OFFSET` precedes `LIMIT`. No `median`.                                                                                                 |
| Oracle Database 19c+                       | `oracle`     | Bind parameters are `:1`, `:2`. Unquoted names are upper case; empty string is NULL. `FETCH NEXT`/`OFFSET ... ROWS` paging; no aggregate `FILTER`. Casts to `BOOLEAN` need 23ai, to `JSON` 21c. |
| MySQL 8.0+, MariaDB 10.6+                  | `mysql`      | Time zones need the server's tz tables (`mysql_tzinfo_to_sql`); connections should use `time_zone='+00:00'`. No `median`.                                                                       |
| SQL Server 2022+, Azure SQL                | `mssql`      | `DATETRUNC` needs 2022 (compatibility level 160). IANA zones are mapped to Windows zones (CLDR). No `median`.                                                                                   |
| SQLite 3.46+                               | `sqlite`     | Dates are ISO text. Time grains only in UTC. No `median`.                                                                                                                                       |
| ClickHouse 24.3+                           | `clickhouse` | Connections need `join_use_nulls=1` and `cast_string_to_date_time_mode=best_effort`.                                                                                                            |
| DuckDB 1.1+                                | `duckdb`     | Time zones use the bundled ICU extension.                                                                                                                                                       |

`dialect.ByName` resolves a connector's dialect name. A new dialect implements `semantic.Dialect` (and optionally `TimeZoneNamer`, `LikeEscaper`, `NullSafeEqualer`), passes `dialecttest.Static` and `dialecttest.Live`, and gets golden files with `go test ./internal/semantic -run Golden -update`.
