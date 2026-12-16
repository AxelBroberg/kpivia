// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Package grid is the spreadsheet engine: Excel-style formulas, named steps
// and group operations, compiled to SQL through the semantic compiler so that
// row and column policies apply before any step sees a row (ADR-0007,
// ADR-0013). Query is the in-memory form of the API's GridQuery.
package grid
