package extract

import "strings"

// quoteDuck quotes an identifier for DuckDB.
func quoteDuck(s string) string { return `"` + strings.ReplaceAll(s, `"`, `""`) + `"` }
