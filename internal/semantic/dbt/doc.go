// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Package dbt converts dbt semantic models and metrics (MetricFlow) into
// Kpivia models. It reads a dbt project's YAML, in the current spec
// (semantic_model on models) or the legacy semantic_models spec, or a
// manifest.json, and never runs dbt or Jinja.
//
// The conversion is exact or it is skipped: constructs Kpivia cannot express
// with the same meaning (semi-additive measures, windowed running totals,
// conversion metrics, filters beyond simple comparisons) are reported as
// notes and left out. See docs/semantic/dbt.md.
package dbt
