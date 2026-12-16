// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Package migrations embeds Kpivia's goose SQL migrations into the binary.
//
// Files are named NNNNN_description.sql (sequential versions, applied in
// order) and use goose annotations (-- +goose Up / -- +goose Down). sqlc
// reads the same files as its schema, so a migration change is followed by
// `make generate`. Migrations that have shipped in a release are immutable:
// fix mistakes with a new migration.
//
// Run them with `kpivia migrate up|down|status`, or automatically on start-up
// with KPIVIA_DATABASE_AUTO_MIGRATE=true (see internal/platform/database).
package migrations

import "embed"

// FS holds the SQL migration files.
//
//go:embed *.sql
var FS embed.FS
