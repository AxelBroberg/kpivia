// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package grid_test

import (
	"errors"
	"regexp"
	"strings"
	"testing"

	"github.com/AxelBroberg/kpivia/internal/grid"
	"github.com/AxelBroberg/kpivia/internal/semantic"
	"github.com/AxelBroberg/kpivia/internal/semantic/dialect"
)

func richQuery() *grid.Query {
	return steps(
		grid.Step{ID: "band", Op: grid.OpBucket, Bucket: &grid.BucketStep{Name: "Band", Column: "revenue", Method: grid.BucketEdges, Edges: &grid.EdgeBuckets{Edges: []float64{100, 500}}}},
		grid.Step{ID: "tier", Op: grid.OpBucket, Bucket: &grid.BucketStep{Name: "Tier", Method: grid.BucketConditions,
			Conditions: &grid.ConditionTiers{Tiers: []grid.Tier{{When: `region = "North" AND revenue > 5`, Label: "N"}}, Otherwise: "rest"}}},
		grid.Step{ID: "f", Op: grid.OpFormula, Formula: &grid.FormulaStep{Name: "Share", Expression: `IFERROR(revenue / SUM(revenue BY region), 0) & "x"`}},
		grid.Step{ID: "k", Op: grid.OpKeepGroups, KeepGroups: &grid.KeepGroupsStep{By: []string{"region"}, Condition: "SUM(revenue) > 5"}},
		grid.Step{ID: "t", Op: grid.OpTopN, TopN: &grid.TopNStep{N: 3, RankBy: "revenue", By: []string{"region"}}},
		group("g", []string{"region", "Band"}, agg("Total", "SUMIFS(revenue, qty > 1, product <> \"B\")"), agg("N", "COUNT()")),
	)
}

var placeholder = regexp.MustCompile(`\$\d+|@p\d+|\?`)

func TestCompilesForEveryDialect(t *testing.T) {
	for _, name := range []string{"postgres", "redshift", "duckdb", "mysql", "sqlite", "snowflake", "trino", "bigquery", "databricks", "clickhouse", "mssql"} {
		t.Run(name, func(t *testing.T) {
			d, ok := dialect.ByName(name)
			if !ok {
				t.Fatal("no dialect")
			}
			res, err := grid.Compile(baseQuery(), d, richQuery(), grid.Options{})
			if err != nil {
				if errors.Is(err, semantic.ErrUnsupported) {
					t.Skipf("documented fallback: %v", err)
				}
				t.Fatal(err)
			}
			if strings.Contains(res.SQL, "\x00") {
				t.Fatalf("unbound parameter marker in SQL:\n%s", res.SQL)
			}
			if strings.Contains(res.SQL, "North") || strings.Contains(res.SQL, "rest") {
				t.Fatalf("a value was written into the SQL text:\n%s", res.SQL)
			}
			if name != "mysql" && name != "sqlite" && name != "clickhouse" && name != "bigquery" && name != "databricks" && name != "snowflake" && name != "trino" && name != "duckdb" {
				// Numbered placeholders: every argument has its own marker.
				if got := len(placeholder.FindAllString(res.SQL, -1)); got != len(res.Args) {
					t.Fatalf("%d placeholders for %d args:\n%s", got, len(res.Args), res.SQL)
				}
			}
		})
	}
}

func TestDiagnostics(t *testing.T) {
	d, _ := dialect.ByName("postgres")
	tests := []struct {
		name string
		step grid.Step
		code string
		msg  string
	}{
		{"typo", grid.Step{ID: "s", Op: grid.OpFormula, Formula: &grid.FormulaStep{Name: "x", Expression: "SUM(revnue)"}}, "unknown_column", `Did you mean "revenue"`},
		{"function typo", grid.Step{ID: "s", Op: grid.OpFormula, Formula: &grid.FormulaStep{Name: "x", Expression: "SUMM(revenue)"}}, "unknown_function", "Did you mean SUM"},
		{"text plus number", grid.Step{ID: "s", Op: grid.OpFormula, Formula: &grid.FormulaStep{Name: "x", Expression: "region + 1"}}, "type_mismatch", "needs numbers"},
		{"wrong args", grid.Step{ID: "s", Op: grid.OpFormula, Formula: &grid.FormulaStep{Name: "x", Expression: "ROUND()"}}, "wrong_arg_count", "ROUND needs 1 to 2"},
		{"nested aggregate", grid.Step{ID: "s", Op: grid.OpFormula, Formula: &grid.FormulaStep{Name: "x", Expression: "SUM(SUM(revenue))"}}, "nested_aggregate", "inside another aggregate"},
		{"bare column in group", grid.Step{ID: "s", Op: grid.OpGroup, Group: &grid.GroupStep{By: []string{"region"}, Aggregates: []grid.Aggregate{agg("x", "revenue")}}}, "column_outside_aggregate", "neither a grouping column"},
		{"by in group", grid.Step{ID: "s", Op: grid.OpGroup, Group: &grid.GroupStep{By: []string{"region"}, Aggregates: []grid.Aggregate{agg("x", "SUM(revenue BY product)")}}}, "by_in_group", "already groups"},
		{"median beside rows", grid.Step{ID: "s", Op: grid.OpFormula, Formula: &grid.FormulaStep{Name: "x", Expression: "MEDIAN(revenue)"}}, "aggregate_needs_group", "group step"},
		{"not a condition", grid.Step{ID: "s", Op: grid.OpFilter, Filter: &grid.FilterStep{Expression: "revenue + 1"}}, "type_mismatch", "true/false"},
		{"syntax", grid.Step{ID: "s", Op: grid.OpFormula, Formula: &grid.FormulaStep{Name: "x", Expression: "revenue +"}}, "unexpected_end", "ends too early"},
		{"duplicate name", grid.Step{ID: "s", Op: grid.OpFormula, Formula: &grid.FormulaStep{Name: "revenue", Expression: "1"}}, "duplicate_column", "already a column"},
		{"bad date", grid.Step{ID: "s", Op: grid.OpFilter, Filter: &grid.FilterStep{Expression: `day > "yesterday"`}}, "bad_date", "YYYY-MM-DD"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := grid.Compile(baseQuery(), d, steps(tc.step), grid.Options{})
			var se *grid.StepError
			if !errors.As(err, &se) {
				t.Fatalf("got %v, want a step error", err)
			}
			if se.Diag.Code != tc.code || !strings.Contains(strings.ToLower(se.Diag.Message), strings.ToLower(tc.msg)) {
				t.Fatalf("got %s: %s\nwant %s containing %q", se.Diag.Code, se.Diag.Message, tc.code, tc.msg)
			}
		})
	}
}

func TestPositionsPointAtTheProblem(t *testing.T) {
	d, _ := dialect.ByName("postgres")
	_, err := grid.Compile(baseQuery(), d, steps(grid.Step{ID: "s", Op: grid.OpFormula, Formula: &grid.FormulaStep{Name: "x", Expression: "1 + SUM(revnue)"}}), grid.Options{})
	var se *grid.StepError
	if !errors.As(err, &se) || se.Diag.Start != 8 || se.Diag.End != 14 {
		t.Fatalf("got %+v", se)
	}
}

func TestFunctionLibraryIsDocumented(t *testing.T) {
	seen := map[string]bool{}
	for _, f := range grid.Functions() {
		if f.Name == "" || f.Summary == "" || f.Signature == "" || f.Category == "" || (f.Kind != "row" && f.Kind != "aggregate" && f.Kind != "window") {
			t.Errorf("incomplete metadata: %+v", f)
		}
		if seen[f.Name] {
			t.Errorf("duplicate %s", f.Name)
		}
		seen[f.Name] = true
	}
	if len(seen) < 40 {
		t.Fatalf("only %d functions", len(seen))
	}
}

func TestCheck(t *testing.T) {
	d, _ := dialect.ByName("postgres")
	cols := []grid.Column{{Name: "revenue", Type: semantic.TypeFloat}, {Name: "region", Type: semantic.TypeString}}

	r := grid.Check(d, grid.CheckInput{Expression: "revenue / SUM(revenue BY region)", Columns: cols, Cursor: -1})
	if !r.Valid || r.Type != semantic.TypeFloat || r.Kind != "window" || len(r.References) != 2 {
		t.Fatalf("%+v", r)
	}
	r = grid.Check(d, grid.CheckInput{Expression: "SUM(revenue BY region)", Columns: cols, Cursor: -1})
	if r.Explanation != "Total of the values, computed per region." {
		t.Fatalf("explanation = %q", r.Explanation)
	}
	r = grid.Check(d, grid.CheckInput{Expression: "revnue * 2", Columns: cols, Cursor: -1})
	if r.Valid || len(r.Diagnostics) != 1 || r.Diagnostics[0].Code != "unknown_column" || r.Diagnostics[0].Start != 0 {
		t.Fatalf("%+v", r)
	}
	r = grid.Check(d, grid.CheckInput{Expression: "revenue", Columns: cols, Context: "condition", Cursor: -1})
	if r.Valid {
		t.Fatalf("a number is not a condition: %+v", r)
	}
	r = grid.Check(d, grid.CheckInput{Expression: "revenue", Columns: cols, Context: "aggregate", Cursor: -1})
	if r.Valid || r.Diagnostics[0].Code != "column_outside_aggregate" {
		t.Fatalf("%+v", r)
	}
	r = grid.Check(d, grid.CheckInput{Expression: "1 + SU", Columns: cols, Cursor: 6})
	if len(r.Completions) == 0 || r.Completions[0].Label != "SUBSTITUTE" && r.Completions[0].Label != "SUM" && r.Completions[0].Label != "SUMIFS" {
		t.Fatalf("completions: %+v", r.Completions)
	}
	r = grid.Check(d, grid.CheckInput{Expression: "re", Columns: cols, Cursor: 2})
	if len(r.Completions) < 2 || r.Completions[0].Label != "revenue" || r.Completions[1].Label != "region" {
		t.Fatalf("columns come first: %+v", r.Completions)
	}
}
