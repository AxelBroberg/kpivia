// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

//go:build !embedui

// Package web exposes the built single-page application (web/dist) to the Go
// server. Build with `-tags embedui` after `pnpm build` (make build does
// both); without the tag the server serves a placeholder page instead.
package web

import "io/fs"

// Dist returns nil: this binary was built without the embedui tag.
func Dist() fs.FS { return nil }
