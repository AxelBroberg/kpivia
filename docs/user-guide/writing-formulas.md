# Writing formulas

Formulas in the analysis grid look like the ones in a spreadsheet. This page covers the basics; the [function reference](function-reference.md) lists every function with an example.

## The basics

| You want           | Write                                                                   |
| ------------------ | ----------------------------------------------------------------------- |
| A column           | `revenue`, or `[Net revenue]` when the name has spaces, dots or symbols |
| Numbers and text   | `12`, `0.5`, `"won"` (double a quote to include one)                    |
| True, false, empty | `TRUE`, `FALSE`, `NULL`                                                 |
| Arithmetic         | `+ - * / ^`, and `5%` for 0.05                                          |
| Join text          | `[First] & " " & [Last]`                                                |
| Compare            | `= <> < <= > >=`                                                        |
| Combine tests      | `AND`, `OR`, `NOT`                                                      |

Function names are not case-sensitive. Dividing by zero gives an empty cell, not an error, and comparing with an empty value gives empty (treated as false by filters); test for empty with `ISBLANK(x)`.

## Totals

- `SUM(revenue)` adds up the whole column. `COUNT()` counts rows.
- Add **BY** to get a total per group while keeping every row: `SUM(revenue BY country)`. This makes shares easy: `revenue / SUM(revenue BY country)` is each row's share of its country.
- `SUMIFS(revenue, status = "completed", country = "Sweden")` adds only the rows that meet every condition. `COUNTIFS`, `AVERAGEIFS`, `MAXIFS` and `MINIFS` work the same way.

## Running totals, ranks and previous rows

Functions that depend on order take **ORDER BY**, and can restart per group with **BY**:

```
RUNNING_SUM(revenue ORDER BY month BY country)
RANK(revenue BY country)
LAG(revenue, 1 ORDER BY month)
```

`RANK(...) <= 3` keeps the top three per group when used in a filter.

## Making groups

```
IFS(revenue < 100, "Small", revenue < 500, "Medium", TRUE, "Large")
BUCKET(revenue, 0, 100, 500)
QUANTILE_BUCKET(revenue, 4)
TOP_N_OTHER(customer, 10, SUM(revenue))
```

`IFS` takes the first test that is true; end with `TRUE` for "everything else". `BUCKET` makes bands from edges and `QUANTILE_BUCKET` splits into equal-sized groups. The **Into groups** dialog does the same without a formula.

## Dates and periods

`DATE_TRUNC`, `DATEADD`, `DATEDIFF`, `TODAY` and the `START_OF_*` and `END_OF_*` functions handle dates. For period comparisons there are `YTD`, `QTD` and `MTD` (total since the start of the year, quarter or month), `YOY`, `QOQ`, `MOM` and `WOW` (the same period a year, quarter, month or week earlier) and their `*_PCT` versions that give the change as a fraction. On large tables, group by the period first so these stay fast. Not every database supports every date part; if a function is unavailable on your data source, Kpivia says so.

## Good habits

- Name new columns clearly ("Share of country revenue") so the steps list reads like a story.
- Build in small steps: add one column, check it, then the next.
- If a formula is slow on a large table, group first and calculate on the grouped result.
