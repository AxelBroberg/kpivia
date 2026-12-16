// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Package input implements governed input tables, the write-back foundation
// (issue #157, docs/adr/0021-input-tables.md): Kpivia-managed tables with
// typed, validated columns that people fill in from dashboards and apps.
//
// Rows live in Kpivia's own metadata database, never in a customer's data
// source: nothing in this package imports the data source connectors, and
// depguard keeps it that way. Every change is validated, authorised per
// table, column and row, committed with an immutable history entry (actor,
// before and after) and an audit event in one transaction. Personal columns
// can be erased by pseudonymisation and history is retained for a
// configurable time.
package input
