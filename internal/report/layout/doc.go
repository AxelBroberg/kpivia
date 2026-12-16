// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Package layout turns a paginated report definition (ADR-0028) and the rows
// of its main dataset into pages of positioned primitives. It knows nothing
// about queries, permissions or output formats: callers fetch the rows as
// the viewing user and renderers (PDF, preview) draw the pages, so what the
// designer previews is what is printed. All sizes are millimetres.
package layout
