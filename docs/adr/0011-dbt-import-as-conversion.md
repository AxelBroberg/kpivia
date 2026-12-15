# ADR-0011: dbt semantic models are imported by conversion, exactly or not at all

- Status: Accepted
- Date: 2026-12-15

## Context

Teams with an existing dbt semantic layer (MetricFlow) should not have to describe their metrics twice (#34). MetricFlow and Kpivia models overlap but are not the same language: MetricFlow has semi-additive measures, windowed cumulative metrics, conversion metrics and Jinja filters; Kpivia has policies, PII tags and a closed metric expression language. dbt's specification also exists in two YAML forms (the legacy `semantic_models` and the current spec on models) plus the compiled `manifest.json`.

## Decision

- **Convert, do not federate.** `kpivia import-dbt` turns dbt definitions into ordinary Kpivia model YAML, which is then reviewed, committed and validated like any hand-written model. Kpivia does not call MetricFlow at query time, so the compiler, data policies and the result cache apply unchanged.
- **Read, never execute.** The importer parses YAML and JSON only. It does not run dbt, render Jinja or connect to the warehouse, so importing an untrusted project cannot run code. Filters are parsed by a small grammar; expressions keep their SQL as Kpivia raw expressions (which need `query.sql` to save).
- **Exact or skipped.** Each construct either maps to a Kpivia construct with the same meaning or is skipped with a note naming the file and entry. Approximations (for example a 7-day window treated as all-time) would give plausible but wrong numbers. `-strict` turns skips into a failure for CI.
- **One intermediate form.** The three inputs are read into one internal representation, so the conversion rules are written once.

## Consequences

- Some dbt metrics need hand-written Kpivia equivalents (or a Kpivia feature) before they are available; the report lists them.
- The importer is a one-way, repeatable step: dbt stays the source of truth for imported models, and re-running it overwrites the generated files. Edits belong in dbt or in separate Kpivia models.
- Column types are not known without the warehouse; they come from dbt's `data_type`, filter literals, or default to `string`, and `kpivia validate` against a connected data source catches mismatches.
