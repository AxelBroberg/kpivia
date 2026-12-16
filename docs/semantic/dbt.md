# Importing dbt semantic models

Teams that already describe their metrics in dbt's semantic layer (MetricFlow) can convert them into Kpivia models instead of writing them again. The importer reads the dbt project's YAML or a `manifest.json`; it never runs dbt, Jinja or SQL.

```console
$ kpivia import-dbt -data-source warehouse -out models/ ~/src/jaffle-shop
imported 6 models; 0 items skipped; 0 validation issues
$ kpivia validate models/
ok: 6 models valid (0 warnings)
```

| Flag                | Meaning                                                                                                     |
| ------------------- | ----------------------------------------------------------------------------------------------------------- |
| `-data-source NAME` | The Kpivia data source the models read from (required).                                                     |
| `-schema NAME`      | Schema of every table. Defaults to the manifest's schema; YAML has none, so tables stay unqualified.        |
| `-catalog NAME`     | Catalog (database) of every table. The manifest's database is not used, because it names dbt's connection.  |
| `-out DIR`          | Write one `<model>.yaml` per model (replacing existing files). Without it the project is printed to stdout. |
| `-strict`           | Exit 1 if anything was skipped or the result has validation warnings.                                       |

The argument is a dbt project directory (with `dbt_project.yml`; every `*.yml` under its `model-paths` is read) or a `manifest.json` / `semantic_manifest.json` from `dbt parse`. Both the current spec (`semantic_model:` on a model, `entity:` and `dimension:` on columns, metrics on the model) and the legacy `semantic_models:` spec are understood.

Run it again after changing the dbt project and review the diff of the generated files: the result is meant to be committed (content as code).

## What is converted

| dbt                              | Kpivia                                                                                                                                                                               |
| -------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| Semantic model                   | Model reading the dbt model's table (its `alias`, or the name in `ref()`), tagged `dbt`                                                                                              |
| Primary entity                   | `primary_key`                                                                                                                                                                        |
| Foreign entity                   | `many_to_one` join to the model whose primary entity has the same name; a `unique` or `natural` entity gives a `one_to_one` join                                                     |
| Categorical dimension            | Dimension; the type comes from the column's `data_type`, else from the literals filters compare it with, else `string`                                                               |
| Time dimension                   | Dimension of type `timestamp` (or the column's `data_type`), offering grains from its granularity up                                                                                 |
| Measure / simple metric          | Measure. `sum` of `1` becomes `count`; `average` becomes `avg`; `sum_boolean` sums a `CASE`; a continuous 50th `percentile` is `median`. Measures that no metric exposes are hidden. |
| Metric `filter`                  | Measure `filters` (a simple metric with a filter becomes its own measure)                                                                                                            |
| Ratio metric                     | `ratio` metric                                                                                                                                                                       |
| Derived metric                   | `derived` metric; input names and aliases become `${references}`                                                                                                                     |
| Input with `offset_window`       | A hidden `period_over_period` metric (`comparison: previous`) used by the derived metric                                                                                             |
| Cumulative metric without window | `cumulative` metric along the model's `agg_time_dimension`                                                                                                                           |

Expressions keep their SQL; bare column names become `${column}` so the compiler can qualify them, and since they are raw SQL, saving such a model needs the `query.sql` permission. Calculated metrics live on the model of their first input from which every other input is reachable through joins, and refer to the others as `model.name`.

## What is skipped

Anything Kpivia cannot express with the same meaning is left out and reported (`skipped: <file>: <entry>: ...` on stderr), rather than imported with a different meaning:

- semi-additive measures (`non_additive_dimension`) and percentiles other than the continuous median;
- cumulative metrics with a `window` or `grain_to_date`, inputs with `offset_to_grain`, and conversion metrics;
- filters other than ANDed comparisons of `{{ Dimension('entity__dimension') }}` (or `{{ TimeDimension('metric_time') }}`) with literals (`=`, `!=`, `<`, `<=`, `>`, `>=`, `IN`, `NOT IN`, `IS [NOT] NULL`, `BETWEEN`, simple `LIKE`); multi-hop entity paths and grains in filters;
- expressions with Jinja, comments or table-qualified columns;
- metrics that depend on anything skipped.

Saved queries, exports, time spines and dbt tests are not imported.

## Checking the import against jaffle-shop

dbt Labs' [jaffle-shop](https://github.com/dbt-labs/jaffle-shop) imports with nothing skipped. CI clones a pinned commit and runs `TestJaffleShop`, which also compiles every measure and metric; locally:

```console
$ git clone https://github.com/dbt-labs/jaffle-shop /tmp/jaffle-shop
$ KPIVIA_DBT_JAFFLE_SHOP=/tmp/jaffle-shop go test ./internal/semantic/dbt -run JaffleShop
```
