// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Package lineage builds a dependency graph of what feeds what in Kpivia:
// data sources, tables and columns, semantic models and their dimensions,
// measures and metrics, saved questions, dashboards, extracts, alerts and
// report subscriptions. See ADR-0018.
//
// The package is pure: Build takes the objects the viewer is allowed to see
// (the caller loads and permission-filters them) and returns a Graph. An
// object that is not in the input cannot appear in the graph, and neither can
// an edge to it, so lineage never reveals what the viewer cannot open.
//
// Edges are exact when they come from structured definitions (semantic
// models, semantic queries, dashboards, extracts) and best effort when they
// come from parsing saved SQL; those carry a confidence between 0 and 1.
package lineage
