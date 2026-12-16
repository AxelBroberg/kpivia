// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Package semantic is Kpivia's semantic layer: model definitions, validation,
// the metric graph and the compiler that turns a semantic query (metrics ×
// dimensions × filters × time grain) into dialect SQL. See ADR-0003.
//
// The compiler is security-critical. It never interpolates values into SQL:
// every value becomes a bound parameter, every identifier is quoted by the
// target [Dialect], and every SQL keyword it emits comes from a closed set of
// constants. Dialects follow the same rule, so that the only text that reaches
// a database is either a constant, a quoted identifier, a placeholder or a
// number formatted by strconv.
package semantic
