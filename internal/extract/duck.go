// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package extract

import "strings"

// quoteDuck quotes an identifier for DuckDB.
func quoteDuck(s string) string { return `"` + strings.ReplaceAll(s, `"`, `""`) + `"` }
