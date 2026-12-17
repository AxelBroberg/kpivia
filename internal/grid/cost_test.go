// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package grid_test

import (
	"strings"
	"testing"

	"github.com/AxelBroberg/kpivia/internal/grid"
	"github.com/AxelBroberg/kpivia/internal/semantic/dialect"
)

func TestCostWarnings(t *testing.T) {
	q := steps(
		formula("a", "Run", "RUNNING_SUM(revenue ORDER BY day)"),
		formula("b", "RunBy", "RUNNING_SUM(revenue ORDER BY day BY region)"),
		formula("c", "Look", "XLOOKUP(region, region, revenue, 0)"),
		grid.Step{ID: "d", Op: grid.OpTopN, TopN: &grid.TopNStep{N: 3, RankBy: "revenue"}},
		grid.Step{ID: "e", Op: grid.OpFormula, Disabled: true, Formula: &grid.FormulaStep{Name: "Skipped", Expression: "NTILE(revenue, 4)"}},
	)
	got := map[string]string{}
	for _, w := range grid.CostWarnings(q) {
		got[w.StepID] = w.Code
	}
	want := map[string]string{"a": "single_partition", "c": "expensive_function", "d": "sorts_everything"}
	if len(got) != len(want) {
		t.Fatalf("warnings = %v, want %v", got, want)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("step %s: %q, want %q", k, got[k], v)
		}
	}
}

func TestSampledPreview(t *testing.T) {
	db := openSales(t)
	q := steps(formula("f", "Double", "revenue * 2"))
	for _, name := range []string{"sqlite", "postgres", "duckdb"} {
		d, _ := dialect.ByName(name)
		res, err := grid.Compile(baseQuery(), d, q, grid.Options{SampleRows: 4})
		if err != nil {
			t.Fatal(err)
		}
		if !res.Sampled || !strings.Contains(res.SQL, "kpv_sample") {
			t.Errorf("%s: not sampled:\n%s", name, res.SQL)
		}
	}
	d, _ := dialect.ByName("sqlite")
	res, err := grid.Compile(baseQuery(), d, q, grid.Options{SampleRows: 4})
	if err != nil {
		t.Fatal(err)
	}
	rows, err := db.Query(res.SQL, res.Args...)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for rows.Next() {
		n++
	}
	_ = rows.Close()
	if n != 4 {
		t.Fatalf("the preview returned %d rows, want 4", n)
	}
	// The exact query is unchanged.
	if res, err = grid.Compile(baseQuery(), d, q, grid.Options{}); err != nil || res.Sampled || strings.Contains(res.SQL, "kpv_sample") {
		t.Fatalf("exact query sampled: %v %v", res.Sampled, err)
	}
	// SQL Server cannot limit a subquery without ORDER BY: the exact query runs.
	ms, _ := dialect.ByName("mssql")
	res, err = grid.Compile(baseQuery(), ms, q, grid.Options{SampleRows: 4})
	if err != nil || res.Sampled {
		t.Fatalf("mssql sampled=%v err=%v", res.Sampled, err)
	}
}
