# Formulas (spreadsheet engine)

Formulas look like Excel's. The function list, with signatures and examples,
is served at `GET /api/v1/grid/functions`. This page fixes the syntax; see
ADR-0013 for how formulas run.

## Syntax

|                         |                                                                                                      |
| ----------------------- | ---------------------------------------------------------------------------------------------------- |
| Columns                 | `revenue`, or `[Net revenue]` when the name has spaces or symbols                                    |
| Numbers, text, booleans | `12`, `0.5`, `1e3`, `"won"` (double a quote to include one: `"say ""hi"""`), `TRUE`, `FALSE`, `NULL` |
| Operators               | `+ - * / ^`, `&` (join text), `= <> < <= > >=`, `AND OR NOT`, `%` suffix (`5%` is `0.05`)            |
| Functions               | `NAME(arg, arg, ...)`, case-insensitive                                                              |
| Comments                | none; use the step label                                                                             |

Division by zero gives NULL, not an error. Comparing with NULL is NULL
(treated as false by filters); use `ISBLANK(x)`.

## Aggregates and groups

- `SUM(revenue)` over all rows of the step. `COUNT()` counts rows.
- `SUM(revenue BY region, year)` computes the sum per group and keeps every
  row, so `revenue / SUM(revenue BY region)` is the share of its region.
- `SUMIFS(revenue, status = "won", region = "EU")` sums rows meeting every
  condition; `COUNTIFS`, `AVERAGEIFS`, `MAXIFS`, `MINIFS` work the same.
- Window functions take `ORDER BY` and `BY`:
  `RUNNING_SUM(revenue ORDER BY month BY region)`,
  `RANK(revenue BY region)`, `LAG(revenue, 1 ORDER BY month)`.

## Making groups

```
IFS(revenue < 100, "Small", revenue < 500, "Medium", TRUE, "Large")
BUCKET(revenue, 0, 100, 500)        -- 0 to 100, 100 to 500, 500 and over
QUANTILE_BUCKET(revenue, 4)         -- quartiles
TOP_N_OTHER(customer, 10, SUM(revenue))
```

The same results are available as structured `bucket` steps (width, edges,
quantiles, conditions, values, date parts, top-N) without writing a formula.

## Function library (v2)

About 125 functions in 146 names, served with examples by `GET /api/v1/grid/functions`. Categories: logical (IF, IFS, SWITCH, IN, BETWEEN, XOR, NULLIF), math (ROUND, MOD, TRUNC, LOG, LEAST, GREATEST, CLAMP, trigonometry), text (LEFT, RIGHT, MID, FIND, STARTSWITH, TEXT, VALUE), date (DATE_TRUNC, DATEADD, DATEDIFF, TODAY, START_OF_* and END_OF_*), aggregate (SUM, AVG, COUNTD, SUMIFS, SUMPRODUCT, WEIGHTED_AVG), statistics (STDEV, VAR, CORREL, SLOPE, INTERCEPT, RSQ, COVAR, CV), window (running, moving, LAG/LEAD, RANK, PERCENT_OF_TOTAL) and lookup (`XLOOKUP`).

`XLOOKUP(value, keys, results, [if_missing])` looks up within the same data as a correlated subquery; it is O(n²) without an index on large inputs, so prefer a group step plus a join in the model for big tables. It is not available on ClickHouse. Statistics are written with sums and counts so they run on every dialect. Date parts (and so DATEDIFF in months or years) are not available on Oracle.

## Period calculations

`YTD`, `QTD` and `MTD` give the total since the start of the year, quarter or month, per row, in date order (`YTD(revenue, order_date BY region)`). `YOY`, `QOQ`, `MOM` and `WOW` return the total of the period one year, quarter, month or week earlier, and `*_PCT` the change against it as a fraction. Periods are compared at a grain (default: month for YOY and MOM, quarter for QOQ, week for WOW) given as a third argument. They use a correlated subquery over the same data, so group by the period first on large tables. `COHORT_INDEX(MIN(order_date BY customer), order_date)` gives the months since a customer's first order.
