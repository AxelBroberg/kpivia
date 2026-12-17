// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package grid_test

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/AxelBroberg/kpivia/internal/grid"
	"github.com/AxelBroberg/kpivia/internal/semantic/dialect"
)

var update = flag.Bool("update", false, "rewrite the golden SQL files")

// goldenCases are the formulas whose SQL is pinned for every dialect. Each is a
// step of the kind named; the file holds the SQL and the bound arguments.

func goldenSteps() []struct {
	name string
	q    *grid.Query
} {
	f := func(expr string) grid.Step {
		return grid.Step{ID: "f", Op: grid.OpFormula, Formula: &grid.FormulaStep{Name: "X", Expression: expr}}
	}
	ord := "ORDER BY day"
	return []struct {
		name string
		q    *grid.Query
	}{
		{"arithmetic", steps(f(`revenue * 1.25 - qty / 3`))},
		{"safe divide", steps(f(`revenue / qty`))},
		{"text", steps(f(`UPPER(region) & "-" & LEFT(product, 2)`))},
		{"logic", steps(f(`IFS(revenue > 500, "high", revenue > 100, "mid", TRUE, "low")`))},
		{"switch", steps(f(`SWITCH(region, "North", 1, "South", 2, 0)`))},
		{"iferror", steps(f(`IFERROR(revenue / qty, 0)`))},
		{"dates", steps(f(`DATEADD(day, 7, "day")`))},
		{"date trunc", steps(f(`DATE_TRUNC(day, "month")`))},
		{"end of month", steps(f(`EOMONTH(day)`))},
		{"group by", steps(f(`revenue / SUM(revenue BY region)`))},
		{"sumifs", steps(group("g", []string{"region"}, agg("T", `SUMIFS(revenue, qty > 1, product <> "B")`)))},
		{"statistics", steps(group("g", []string{"region"}, agg("S", `STDEV(revenue)`), agg("C", `CORREL(revenue, qty)`)))},
		{"running sum", steps(f(`RUNNING_SUM(revenue ` + ord + ` BY region)`))},
		{"lag", steps(f(`LAG(revenue ` + ord + ` BY region)`))},
		{"moving average", steps(f(`MOVING_AVG(revenue, 3 ` + ord + `)`))},
		{"rank", steps(f(`RANK(revenue BY region)`))},
		{"percent of total", steps(f(`PERCENT_OF_TOTAL(revenue BY region)`))},
		{"ntile", steps(f(`NTILE(revenue, 4)`))},
		{"rich", richQuery()},
	}
}

// Formulas compile to parameterised SQL on every dialect and the SQL does not
// drift: run `go test ./internal/grid -run Golden -update` to accept a change.
func TestGoldenSQL(t *testing.T) {
	for _, name := range allDialects {
		d, _ := dialect.ByName(name)
		var b strings.Builder
		for _, c := range goldenSteps() {
			res, err := grid.Compile(baseQuery(), d, c.q, grid.Options{})
			fmt.Fprintf(&b, "-- %s\n", c.name)
			if err != nil {
				fmt.Fprintf(&b, "-- error: %v\n\n", err)
				continue
			}
			fmt.Fprintf(&b, "%s\n-- args: %v\n\n", res.SQL, res.Args)
			for _, a := range res.Args {
				if s, ok := a.(string); ok && s != "" && strings.Contains(res.SQL, "'"+s+"'") {
					t.Errorf("%s/%s: argument %q was written into the SQL", name, c.name, s)
				}
			}
		}
		path := filepath.Join("testdata", "golden", name+".sql")
		if *update {
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
				t.Fatal(err)
			}
			continue
		}
		want, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("%v (run with -update)", err)
		}
		if string(want) != b.String() {
			t.Errorf("%s: SQL changed; diff %s against the new output (run with -update to accept)\n%s", name, path, firstDiff(string(want), b.String()))
		}
	}
}

func firstDiff(a, b string) string {
	al, bl := strings.Split(a, "\n"), strings.Split(b, "\n")
	for i := 0; i < len(al) && i < len(bl); i++ {
		if al[i] != bl[i] {
			return fmt.Sprintf("line %d:\n  want %s\n  got  %s", i+1, al[i], bl[i])
		}
	}
	return "length differs"
}

// FuzzCompile feeds arbitrary formulas to the compiler on three dialects. It
// must never panic, and a successful compile must keep text values out of SQL.
func FuzzCompile(f *testing.F) {
	for _, s := range []string{`revenue + 1`, `IF(region = "x", 1, 2)`, `SUM(revenue BY region)`, `RANK(revenue ORDER BY day BY region)`,
		`"'; DROP TABLE sales; --"`, `[a b] & ""`, `MOVING_AVG(revenue, 99999 ORDER BY day)`, `DATEADD(day, -1, "month")`} {
		f.Add(s)
	}
	ds := []string{"postgres", "mysql", "mssql"}
	f.Fuzz(func(t *testing.T, expr string) {
		if !utf8.ValidString(expr) || len(expr) > 2000 {
			return
		}
		for _, name := range ds {
			d, _ := dialect.ByName(name)
			q := steps(grid.Step{ID: "f", Op: grid.OpFormula, Formula: &grid.FormulaStep{Name: "X", Expression: expr}})
			res, err := grid.Compile(baseQuery(), d, q, grid.Options{})
			if err != nil {
				continue
			}
			if strings.Contains(res.SQL, "\x00") {
				t.Fatalf("%s: unbound marker for %q", name, expr)
			}
			// A quoted literal in the formula must travel as an argument.
			if strings.Contains(expr, "DROP TABLE") && strings.Contains(res.SQL, "DROP TABLE") {
				t.Fatalf("%s: text reached the SQL: %s", name, res.SQL)
			}
		}
	})
}
