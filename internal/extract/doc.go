// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Package extract manages extract definitions: which table or semantic model
// of a data source is copied into embedded DuckDB, how often, and how long
// the copy may be used (ADR-0010).
//
// Creating, changing, pausing and deleting an extract needs the
// extracts.manage permission and manage rights on the data source; reading
// needs extracts.read and view rights on the data source. Every change is
// versioned (extract_definition_versions) and audited. Generations (the
// copies themselves) are kept by internal/extract/store; the refresh pipeline
// that fills them is a later issue, so "refresh now" currently queues a
// request (status "queued") for it to pick up.
package extract
