// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package grid_test

import (
	"database/sql"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	_ "modernc.org/sqlite" // database/sql driver "sqlite"

	"github.com/AxelBroberg/kpivia/internal/grid"
	"github.com/AxelBroberg/kpivia/internal/semantic"
	sqlitedialect "github.com/AxelBroberg/kpivia/internal/semantic/dialect/sqlite"
)

// The analysis SQL is run on a real engine: SQLite in process. The same
// statements are compiled for every dialect in compile_test.go.
func openSales(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	stmts := []string{
		`CREATE TABLE sales (region TEXT, product TEXT, revenue REAL, qty INTEGER, day TEXT)`,
		`INSERT INTO sales VALUES
		 ('North','A',50,1,'2024-01-15'),('North','B',150,2,'2024-02-10'),('North','A',600,3,'2024-03-05'),
		 ('South','A',90,1,'2024-01-20'),('South','B',400,4,'2024-02-25'),
		 ('East','C',1000,5,'2024-04-01'),('East','C',20,1,'2024-04-09'),('East','A',NULL,1,NULL),
		 ('West','B',10,1,'2024-05-01')`,
	}
	for _, s := range stmts {
		if _, err := db.Exec(s); err != nil {
			t.Fatal(err)
		}
	}
	return db
}

func baseQuery() *semantic.Compiled {
	return &semantic.Compiled{
		SQL: "SELECT region, product, revenue, qty, day FROM sales",
		Columns: []semantic.OutputColumn{
			{Name: "region", Kind: "dimension", Type: semantic.TypeString},
			{Name: "product", Kind: "dimension", Type: semantic.TypeString},
			{Name: "revenue", Kind: "measure", Type: semantic.TypeFloat},
			{Name: "qty", Kind: "measure", Type: semantic.TypeInteger},
			{Name: "day", Kind: "dimension", Type: semantic.TypeDate},
		},
	}
}

// run compiles and executes q, returning the visible rows as strings.
func run(t *testing.T, db *sql.DB, q *grid.Query) ([]string, [][]string) {
	t.Helper()
	res, err := grid.Compile(baseQuery(), sqlitedialect.New(), q, grid.Options{})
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
	var names []string
	for _, c := range res.Columns {
		names = append(names, c.Name)
	}
	var out [][]string
	for rows.Next() {
		vals := make([]any, n)
		ptrs := make([]any, n)
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			t.Fatal(err)
		}
		line := make([]string, n)
		for i, v := range vals {
			line[i] = cell(v)
		}
		out = append(out, line)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return names, out
}

func cell(v any) string {
	switch x := v.(type) {
	case nil:
		return "NULL"
	case []byte:
		return string(x)
	case float64:
		return fmt.Sprintf("%g", x)
	}
	return fmt.Sprint(v)
}

func steps(s ...grid.Step) *grid.Query { return &grid.Query{Steps: s} }

func group(id string, by []string, aggs ...grid.Aggregate) grid.Step {
	return grid.Step{ID: id, Op: grid.OpGroup, Group: &grid.GroupStep{By: by, Aggregates: aggs}}
}

func agg(name, expr string) grid.Aggregate { return grid.Aggregate{Name: name, Expression: expr} }

func expect(t *testing.T, got [][]string, want ...string) {
	t.Helper()
	lines := make([]string, len(got))
	for i, r := range got {
		lines[i] = strings.Join(r, "|")
	}
	if !reflect.DeepEqual(lines, want) {
		t.Fatalf("rows:\n got  %q\n want %q", lines, want)
	}
}

func TestSumByGroup(t *testing.T) {
	db := openSales(t)
	_, rows := run(t, db, steps(group("by_region", []string{"region"}, agg("Total", "SUM(revenue)"), agg("Orders", "COUNT()"))))
	expect(t, rows, "East|1020|3", "North|800|3", "South|490|2", "West|10|1")
}

func TestShareOfGroupKeepsRows(t *testing.T) {
	db := openSales(t)
	q := steps(
		grid.Step{ID: "share", Op: grid.OpFormula, Formula: &grid.FormulaStep{Name: "Share", Expression: "ROUND(revenue / SUM(revenue BY region), 2)"}},
		grid.Step{ID: "n", Op: grid.OpFilter, Filter: &grid.FilterStep{Expression: `region = "North"`}},
		grid.Step{ID: "sel", Op: grid.OpSelect, Select: &grid.SelectStep{Columns: []grid.SelectColumn{{Name: "product"}, {Name: "revenue"}, {Name: "Share"}}}},
	)
	_, rows := run(t, db, q)
	expect(t, rows, "A|50|0.06", "A|600|0.75", "B|150|0.19")
}

func TestFilterBelowGroupAverage(t *testing.T) {
	db := openSales(t)
	q := steps(
		grid.Step{ID: "below", Op: grid.OpFilter, Filter: &grid.FilterStep{Expression: "revenue < AVG(revenue BY region)"}},
		grid.Step{ID: "sel", Op: grid.OpSelect, Select: &grid.SelectStep{Columns: []grid.SelectColumn{{Name: "region"}, {Name: "revenue"}}}},
	)
	_, rows := run(t, db, q)
	expect(t, rows, "East|20", "North|50", "North|150", "South|90")
}

func TestKeepGroupsHaving(t *testing.T) {
	db := openSales(t)
	q := steps(
		grid.Step{ID: "big", Op: grid.OpKeepGroups, KeepGroups: &grid.KeepGroupsStep{By: []string{"region"}, Condition: "SUM(revenue) > 500 AND COUNT() >= 3"}},
		group("g", []string{"region"}, agg("Total", "SUM(revenue)")),
	)
	_, rows := run(t, db, q)
	expect(t, rows, "East|1020", "North|800")
}

func TestTopNPerGroup(t *testing.T) {
	db := openSales(t)
	q := steps(
		grid.Step{ID: "top", Op: grid.OpTopN, TopN: &grid.TopNStep{N: 1, RankBy: "revenue", By: []string{"region"}}},
		grid.Step{ID: "sel", Op: grid.OpSelect, Select: &grid.SelectStep{Columns: []grid.SelectColumn{{Name: "region"}, {Name: "revenue"}}}},
	)
	_, rows := run(t, db, q)
	expect(t, rows, "East|1000", "North|600", "South|400", "West|10")
}

func TestBucketEdgesThenAggregate(t *testing.T) {
	db := openSales(t)
	q := steps(
		grid.Step{ID: "band", Op: grid.OpBucket, Bucket: &grid.BucketStep{Name: "Band", Column: "revenue", Method: grid.BucketEdges, Edges: &grid.EdgeBuckets{Edges: []float64{100, 500}}}},
		group("by_band", []string{"Band"}, agg("Total", "SUM(revenue)"), agg("Rows", "COUNT()")),
	)
	_, rows := run(t, db, q)
	// Bands sort by band, not by label text; rows with no revenue form no band.
	expect(t, rows, "Under 100|170|4", "100 to 500|550|2", "500 and over|1600|2", "NULL|NULL|1")
}

func TestBucketWidthAndConditionsAndValues(t *testing.T) {
	db := openSales(t)
	w := steps(
		grid.Step{ID: "w", Op: grid.OpBucket, Bucket: &grid.BucketStep{Name: "W", Column: "revenue", Method: grid.BucketWidth, Width: &grid.WidthBuckets{Size: 100}}},
		group("g", []string{"W"}, agg("Rows", "COUNT()")),
	)
	_, rows := run(t, db, w)
	expect(t, rows, "0 to 100|4", "100 to 200|1", "400 to 500|1", "600 to 700|1", "1000 to 1100|1", "NULL|1")

	c := steps(
		grid.Step{ID: "c", Op: grid.OpBucket, Bucket: &grid.BucketStep{Name: "Tier", Method: grid.BucketConditions,
			Conditions: &grid.ConditionTiers{Tiers: []grid.Tier{{When: "revenue >= 500", Label: "Large"}, {When: "revenue >= 100", Label: "Medium"}}, Otherwise: "Small"}}},
		group("g", []string{"Tier"}, agg("Total", "SUM(revenue)")),
	)
	_, rows = run(t, db, c)
	expect(t, rows, "Large|1600", "Medium|550", "Small|170")

	v := steps(
		grid.Step{ID: "v", Op: grid.OpBucket, Bucket: &grid.BucketStep{Name: "Area", Column: "region", Method: grid.BucketValues,
			Values: &grid.ValueGroups{Groups: []grid.ValueGroup{{Label: "Cold", Values: []any{"North"}}, {Label: "Warm", Values: []any{"South", "East"}}}, Otherwise: "Other"}}},
		group("g", []string{"Area"}, agg("Total", "SUM(revenue)")),
	)
	_, rows = run(t, db, v)
	expect(t, rows, "Cold|800", "Warm|1510", "Other|10")
}

func TestBucketQuantileDatePartAndTopN(t *testing.T) {
	db := openSales(t)
	qn := steps(
		grid.Step{ID: "q", Op: grid.OpBucket, Bucket: &grid.BucketStep{Name: "Half", Column: "qty", Method: grid.BucketQuantile, Quantile: &grid.QuantileBuckets{Count: 2, Labels: []string{"low", "high"}}}},
		group("g", []string{"Half"}, agg("Rows", "COUNT()")),
	)
	_, rows := run(t, db, qn)
	expect(t, rows, "low|5", "high|4")

	dp := steps(
		grid.Step{ID: "m", Op: grid.OpBucket, Bucket: &grid.BucketStep{Name: "Month", Column: "day", Method: grid.BucketDateParts, DateParts: &grid.DatePartBuckets{Part: grid.PartMonth}}},
		group("g", []string{"Month"}, agg("Total", "SUM(revenue)")),
	)
	_, rows = run(t, db, dp)
	expect(t, rows, "1|140", "2|550", "3|600", "4|1020", "5|10", "NULL|NULL")

	top := steps(
		grid.Step{ID: "t", Op: grid.OpBucket, Bucket: &grid.BucketStep{Name: "Top region", Column: "region", Method: grid.BucketTopN, TopN: &grid.TopNBuckets{N: 2, By: "SUM(revenue)"}}},
		group("g", []string{"Top region"}, agg("Total", "SUM(revenue)")),
	)
	_, rows = run(t, db, top)
	expect(t, rows, "East|1020", "North|800", "Other|500")
}

func TestSubtotalsAndTotals(t *testing.T) {
	db := openSales(t)
	g := grid.Step{ID: "g", Op: grid.OpGroup, Group: &grid.GroupStep{By: []string{"region", "product"}, Aggregates: []grid.Aggregate{agg("Total", "SUM(revenue)")}, Subtotals: true}}
	_, rows := run(t, db, steps(g, grid.Step{ID: "f", Op: grid.OpFilter, Filter: &grid.FilterStep{Expression: `region = "North" OR ISBLANK(region)`}}))
	expect(t, rows,
		"North|A|650|2", "North|B|150|2", "North|NULL|800|1", "NULL|NULL|2320|0")

	q := steps(group("g", []string{"region"}, agg("Total", "SUM(revenue)")))
	q.Totals = true
	_, rows = run(t, db, q)
	expect(t, rows, "East|1020|1", "North|800|1", "South|490|1", "West|10|1", "NULL|2320|0")
}

func TestPagingAndTotalCount(t *testing.T) {
	db := openSales(t)
	q := steps(group("g", []string{"region"}, agg("Total", "SUM(revenue)")))
	q.Limit, q.Offset = 2, 1
	_, rows := run(t, db, q)
	expect(t, rows, "North|800", "South|490")
	res, err := grid.Compile(baseQuery(), sqlitedialect.New(), q, grid.Options{})
	if err != nil {
		t.Fatal(err)
	}
	var n int
	if err := db.QueryRow(res.CountSQL, res.Args...).Scan(&n); err != nil || n != 4 {
		t.Fatalf("count = %d, %v", n, err)
	}
}

func TestStringsAreBoundNotInterpolated(t *testing.T) {
	db := openSales(t)
	evil := `x'; DROP TABLE sales; --`
	q := steps(grid.Step{ID: "f", Op: grid.OpFormula, Formula: &grid.FormulaStep{Name: "Label", Expression: `IF(region = "North", "` + strings.ReplaceAll(evil, `"`, `""`) + `", "other")`}})
	res, err := grid.Compile(baseQuery(), sqlitedialect.New(), q, grid.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(res.SQL, "DROP TABLE") {
		t.Fatalf("a value reached the SQL text:\n%s", res.SQL)
	}
	if _, err := db.Query(res.SQL, res.Args...); err != nil {
		t.Fatal(err)
	}
}

func formula(id, name, expr string) grid.Step {
	return grid.Step{ID: id, Op: grid.OpFormula, Formula: &grid.FormulaStep{Name: name, Expression: expr}}
}

func sel(id string, cols ...string) grid.Step {
	var cs []grid.SelectColumn
	for _, c := range cols {
		cs = append(cs, grid.SelectColumn{Name: c})
	}
	return grid.Step{ID: id, Op: grid.OpSelect, Select: &grid.SelectStep{Columns: cs}}
}

func TestWindowFunctions(t *testing.T) {
	db := openSales(t)
	nonNull := grid.Step{ID: "nn", Op: grid.OpFilter, Filter: &grid.FilterStep{Expression: "NOT ISBLANK(revenue)"}}

	_, rows := run(t, db, steps(nonNull,
		formula("run", "Running", "RUNNING_SUM(revenue ORDER BY day BY region)"),
		formula("prev", "Prev", "LAG(revenue ORDER BY day BY region)"),
		formula("chg", "Change", "CHANGE(revenue ORDER BY day BY region)"),
		sel("s", "region", "revenue", "Running", "Prev", "Change"),
		grid.Step{ID: "f", Op: grid.OpFilter, Filter: &grid.FilterStep{Expression: `region = "North"`}},
	))
	// Default order is by every column, so compare as a set.
	expect(t, rows, "North|50|50|NULL|NULL", "North|150|200|50|100", "North|600|800|150|450")

	_, rows = run(t, db, steps(nonNull,
		formula("rk", "Rank", "RANK(revenue BY region)"),
		formula("sh", "Share", "ROUND(PERCENT_OF_TOTAL(revenue BY region), 2)"),
		grid.Step{ID: "f", Op: grid.OpFilter, Filter: &grid.FilterStep{Expression: "Rank <= 1"}},
		sel("s", "region", "revenue", "Rank", "Share"),
	))
	expect(t, rows, "East|1000|1|0.98", "North|600|1|0.75", "South|400|1|0.82", "West|10|1|1")

	// A window function straight in a filter is computed first, then filtered.
	_, rows = run(t, db, steps(nonNull,
		grid.Step{ID: "f", Op: grid.OpFilter, Filter: &grid.FilterStep{Expression: "RANK(revenue BY region) = 2"}},
		sel("s", "region", "revenue"),
	))
	expect(t, rows, "East|20", "North|150", "South|90")

	_, rows = run(t, db, steps(nonNull,
		formula("ma", "MA", "MOVING_AVG(revenue, 2 ORDER BY day)"),
		formula("q", "Quartile", "NTILE(revenue, 4)"),
		sel("s", "revenue", "MA", "Quartile"),
	))
	expect(t, rows, "10|15|1", "20|510|1", "50|50|2", "90|70|2", "150|120|3", "400|275|3", "600|500|4", "1000|800|4")
}

func TestWindowRules(t *testing.T) {
	db := openSales(t)
	_ = db
	for expr, code := range map[string]string{
		"RUNNING_SUM(revenue)":                   "order_needed",
		"LAG(revenue, 0 ORDER BY day)":           "unsupported",
		"MOVING_AVG(revenue, qty ORDER BY day)":  "unsupported",
		"SUM(RUNNING_SUM(revenue ORDER BY day))": "nested_aggregate",
	} {
		_, err := grid.Compile(baseQuery(), sqlitedialect.New(), steps(formula("f", "x", expr)), grid.Options{})
		var se *grid.StepError
		if !errors.As(err, &se) || se.Diag.Code != code {
			t.Errorf("%s: got %v, want %s", expr, err, code)
		}
	}
	g := group("g", []string{"region"}, agg("x", "RANK(revenue)"))
	_, err := grid.Compile(baseQuery(), sqlitedialect.New(), steps(g), grid.Options{})
	var se *grid.StepError
	if !errors.As(err, &se) || se.Diag.Code != "window_in_group" {
		t.Errorf("window in group: %v", err)
	}
}
