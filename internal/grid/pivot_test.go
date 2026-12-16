// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package grid_test

import (
	"database/sql"
	"errors"
	"testing"

	"github.com/AxelBroberg/kpivia/internal/grid"
	sqlitedialect "github.com/AxelBroberg/kpivia/internal/semantic/dialect/sqlite"
)

// runPivot does the two-phase compile: discover the column keys, then pivot.
func runPivot(t *testing.T, db *sql.DB, q *grid.Query) (*grid.Result, [][]string) {
	t.Helper()
	opts := grid.Options{PivotKeys: map[string]grid.PivotKeys{}}
	for i := 0; i < 4; i++ {
		res, err := grid.Compile(baseQuery(), sqlitedialect.New(), q, opts)
		var need *grid.NeedPivotKeys
		if errors.As(err, &need) {
			rows, qerr := db.Query(need.SQL, need.Args...)
			if qerr != nil {
				t.Fatalf("discover: %v\n%s", qerr, need.SQL)
			}
			var keys [][]any
			for rows.Next() {
				vals := make([]any, len(need.Dims))
				ptrs := make([]any, len(vals))
				for j := range vals {
					ptrs[j] = &vals[j]
				}
				if err := rows.Scan(ptrs...); err != nil {
					t.Fatal(err)
				}
				keys = append(keys, vals)
			}
			_ = rows.Close()
			opts.PivotKeys[need.StepID] = grid.PivotKeys{Keys: keys}
			continue
		}
		if err != nil {
			t.Fatalf("compile: %v", err)
		}
		rows, err := db.Query(res.SQL, res.Args...)
		if err != nil {
			t.Fatalf("run: %v\n%s", err, res.SQL)
		}
		defer rows.Close()
		n := len(res.Columns)
		if res.LevelIndex >= 0 {
			n++
		}
		var out [][]string
		for rows.Next() {
			vals := make([]any, n)
			ptrs := make([]any, n)
			for j := range vals {
				ptrs[j] = &vals[j]
			}
			if err := rows.Scan(ptrs...); err != nil {
				t.Fatal(err)
			}
			line := make([]string, n)
			for j, v := range vals {
				line[j] = cell(v)
			}
			out = append(out, line)
		}
		return res, out
	}
	t.Fatal("pivot keys never resolved")
	return nil, nil
}

func pivotStep(p grid.PivotStep) grid.Step {
	return grid.Step{ID: "p", Op: grid.OpPivot, Pivot: &p}
}

func TestPivotWithTotals(t *testing.T) {
	db := openSales(t)
	res, rows := runPivot(t, db, steps(pivotStep(grid.PivotStep{
		Rows: []string{"region"}, Columns: []string{"product"},
		Values: []grid.PivotValue{{Name: "Rev", Expression: "SUM(revenue)"}},
		Totals: grid.PivotTotals{Rows: true, Columns: true, Grand: true},
	})))
	if res.Pivot == nil || len(res.Pivot.Cells) == 0 {
		t.Fatalf("no pivot info: %+v", res.Pivot)
	}
	var totals int
	for _, c := range res.Pivot.Cells {
		if c.Total {
			totals++
		}
	}
	if totals == 0 {
		t.Fatal("expected a total column")
	}
	// East: A is NULL, C is 1020; row total 1020.
	got := map[string][]string{}
	for _, r := range rows {
		got[r[0]] = r
	}
	if r := got["North"]; r == nil || r[1] != "650" || r[2] != "150" {
		t.Fatalf("North row = %v (columns %v)", r, res.Columns)
	}
	last := rows[len(rows)-1]
	if last[len(last)-2] != "2320" {
		t.Fatalf("grand total row = %v", last)
	}
}

func TestPivotPercentOfTotalAndTruncation(t *testing.T) {
	db := openSales(t)
	res, rows := runPivot(t, db, steps(pivotStep(grid.PivotStep{
		Rows: []string{"region"}, Columns: []string{"product"}, MaxColumns: 2,
		Values: []grid.PivotValue{{Name: "Share", Expression: "SUM(revenue)", ShowAs: grid.ShowPercentOfTotal}},
	})))
	if len(res.Pivot.Cells) != 2 {
		t.Fatalf("cells = %+v", res.Pivot.Cells)
	}
	if res.Pivot.TruncatedColumns != 1 {
		t.Fatalf("truncated = %d", res.Pivot.TruncatedColumns)
	}
	if len(rows) == 0 {
		t.Fatal("no rows")
	}
}

func TestPivotShowAsVariants(t *testing.T) {
	db := openSales(t)
	for _, sa := range []grid.PivotShowAs{grid.ShowPercentOfRow, grid.ShowPercentOfColumn, grid.ShowDiffPrevious} {
		res, rows := runPivot(t, db, steps(pivotStep(grid.PivotStep{
			Rows: []string{"region"}, Columns: []string{"product"},
			Values: []grid.PivotValue{{Name: "V", Expression: "SUM(revenue)", ShowAs: sa}},
			Totals: grid.PivotTotals{Rows: true, Columns: true, Grand: true},
		})))
		if len(rows) == 0 || len(res.Columns) < 3 {
			t.Fatalf("%s: rows=%v cols=%v", sa, rows, res.Columns)
		}
		if sa == grid.ShowPercentOfRow {
			for _, r := range rows {
				if r[0] == "North" {
					t.Logf("North %%row: %v", r)
				}
			}
		}
	}
}
