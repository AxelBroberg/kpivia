// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package grid_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/AxelBroberg/kpivia/internal/grid"
	gf "github.com/AxelBroberg/kpivia/internal/grid/formula"
	"github.com/AxelBroberg/kpivia/internal/semantic"
	"github.com/AxelBroberg/kpivia/internal/semantic/dialect"
)

// sampleCall builds a call of f over the columns of baseQuery from its
// documented arguments.
func sampleCall(f *grid.FuncDef) string {
	var args []string
	for _, a := range f.Args {
		if a.Optional && !a.Variadic {
			continue
		}
		switch a.Type {
		case "number":
			args = append(args, "revenue")
		case "text":
			args = append(args, "region")
		case "date":
			args = append(args, "day")
		case "bool", "condition":
			args = append(args, "revenue > 1")
		default:
			args = append(args, "revenue")
		}
		if a.Variadic {
			args = append(args, args[len(args)-1])
		}
	}
	call := f.Name + "(" + strings.Join(args, ", ")
	if f.Kind == "window" {
		call += " ORDER BY day"
	}
	return call + ")"
}

// Every function compiles on every dialect, or documents why not.
func TestEveryFunctionCompilesOnEveryDialect(t *testing.T) {
	if n := len(grid.Functions()); n < 150 {
		t.Fatalf("the library has %d functions, want at least 150", n)
	}
	for _, f := range grid.Functions() {
		if len(f.Examples) == 0 && f.Kind != "window" && f.Category != "period" {
			t.Errorf("%s has no example", f.Name)
		}
		expr := sampleCall(f)
		if override, ok := sampleOverrides[f.Name]; ok {
			expr = override
		}
		for _, name := range allDialects {
			d, _ := dialect.ByName(name)
			var s grid.Step
			if f.Kind == "aggregate" || f.Category == "statistics" {
				s = group("g", []string{"region"}, agg("X", expr))
			} else {
				s = grid.Step{ID: "f", Op: grid.OpFormula, Formula: &grid.FormulaStep{Name: "X", Expression: expr}}
			}
			res, err := grid.Compile(baseQuery(), d, steps(s), grid.Options{})
			if err != nil {
				var se *grid.StepError
				unsupported := errors.Is(err, semantic.ErrUnsupported) || (errors.As(err, &se) && se.Diag.Code == "unsupported")
				if unsupported && f.Fallback != "" {
					continue
				}
				t.Errorf("%s on %s: %s: %v", f.Name, name, expr, err)
				continue
			}
			if strings.Contains(res.SQL, "\x00") {
				t.Errorf("%s on %s: unbound marker", f.Name, name)
			}
		}
	}
}

// Functions whose arguments the generic builder cannot guess.
var sampleOverrides = map[string]string{
	"DATEADD":    `DATEADD(day, 7, "day")`,
	"DATEDIFF":   `DATEDIFF(day, day, "month")`,
	"DATE_TRUNC": `DATE_TRUNC(day, "month")`,
	"IFS":        `IFS(revenue > 1, 1, revenue > 0, 2)`,
	"CONTAINS":   `CONTAINS(region, "No")`,
	"STARTSWITH": `STARTSWITH(region, "No")`,
	"ENDSWITH":   `ENDSWITH(region, "th")`,
	"MOVING_SUM": `MOVING_SUM(revenue, 3 ORDER BY day)`,
	"MOVING_AVG": `MOVING_AVG(revenue, 3 ORDER BY day)`,
	"NTILE":      `NTILE(revenue, 4)`,
}

func TestExamplesParse(t *testing.T) {
	for _, f := range grid.Functions() {
		for _, e := range f.Examples {
			if _, err := gf.Parse(e.Formula); err != nil {
				t.Errorf("%s: example %q does not parse: %v", f.Name, e.Formula, err)
			}
		}
	}
}
