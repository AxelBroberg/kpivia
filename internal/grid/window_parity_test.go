// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

//go:build cgo

package grid_test

import (
	"database/sql"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/duckdb/duckdb-go/v2"

	"github.com/AxelBroberg/kpivia/internal/grid"
	"github.com/AxelBroberg/kpivia/internal/semantic/dialect"
)

func openSalesDuck(t *testing.T) *sql.DB {
	t.Helper()
	c, err := duckdb.NewConnector("", nil)
	if err != nil {
		t.Fatal(err)
	}
	db := sql.OpenDB(c)
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	for _, s := range []string{
		`CREATE TABLE sales (region VARCHAR, product VARCHAR, revenue DOUBLE, qty INTEGER, day DATE)`,
		`INSERT INTO sales VALUES
		 ('North','A',50,1,'2024-01-15'),('North','B',150,2,'2024-02-10'),('North','A',600,3,'2024-03-05'),
		 ('South','A',90,1,'2024-01-20'),('South','B',400,4,'2024-02-25'),('South','B',400,2,'2024-02-25'),
		 ('East','C',1000,5,'2024-04-01'),('East','C',20,1,'2024-04-09'),('East','A',NULL,1,NULL),
		 ('West','B',10,1,'2024-05-01')`,
	} {
		if _, err := db.Exec(s); err != nil {
			t.Fatal(err)
		}
	}
	return db
}

// The same window formulas run on SQLite and DuckDB over the same rows,
// including empty values, ties and an empty date, and must agree cell by cell:
// NULL ordering, frames and ranking are spelled out in the SQL rather than left
// to each engine's defaults (#147).
func TestWindowSemanticsAgreeAcrossEngines(t *testing.T) {
	lite := openSales(t)
	if _, err := lite.Exec(`INSERT INTO sales VALUES ('South','B',400,2,'2024-02-25')`); err != nil {
		t.Fatal(err)
	}
	duck := openSalesDuck(t)

	cases := []string{
		`RUNNING_SUM(revenue ORDER BY day, qty BY region)`,
		`RUNNING_AVG(revenue ORDER BY day, qty BY region)`,
		`RUNNING_COUNT(ORDER BY day, qty BY region)`,
		`RUNNING_MAX(revenue ORDER BY day, qty)`,
		`RUNNING_MIN(revenue ORDER BY day, qty)`,
		`MOVING_AVG(revenue, 2 ORDER BY day, qty BY region)`,
		`MOVING_SUM(revenue, 3 ORDER BY day, qty)`,
		`LAG(revenue ORDER BY day, qty BY region)`,
		`LEAD(revenue ORDER BY day, qty BY region)`,
		`LAG(revenue, 2 ORDER BY day, qty)`,
		`CHANGE(revenue ORDER BY day, qty BY region)`,
		`PCT_CHANGE(revenue ORDER BY day, qty BY region)`,
		`RANK(revenue BY region)`,
		`DENSE_RANK(revenue BY region)`,
		`ROW_NUMBER(ORDER BY revenue DESC, qty, product BY region)`,
		`PERCENT_OF_TOTAL(revenue BY region)`,
		`PERCENT_OF_TOTAL(revenue)`,
		`NTILE(revenue, 3)`,
		`SUM(revenue BY region)`,
		`AVG(revenue BY region)`,
		`COUNT(revenue BY region)`,
	}
	for _, expr := range cases {
		t.Run(expr, func(t *testing.T) {
			q := steps(
				grid.Step{ID: "f", Op: grid.OpFormula, Formula: &grid.FormulaStep{Name: "X", Expression: expr}},
				grid.Step{ID: "s", Op: grid.OpSelect, Select: &grid.SelectStep{Columns: []grid.SelectColumn{{Name: "region"}, {Name: "product"}, {Name: "revenue"}, {Name: "qty"}, {Name: "X"}}}},
			)
			a := runOn(t, lite, "sqlite", q)
			b := runOn(t, duck, "duckdb", q)
			if !slices.Equal(a, b) {
				t.Fatalf("engines disagree\n sqlite: %q\n duckdb: %q", a, b)
			}
		})
	}
}

// runOn compiles q for the named dialect, runs it and returns normalised,
// sorted rows (numbers rounded so 50 and 50.0 compare equal).
func runOn(t *testing.T, db *sql.DB, name string, q *grid.Query) []string {
	t.Helper()
	d, _ := dialect.ByName(name)
	res, err := grid.Compile(baseQuery(), d, q, grid.Options{})
	if err != nil {
		t.Fatalf("%s compile: %v", name, err)
	}
	rows, err := db.Query(rebind(res.SQL), res.Args...)
	if err != nil {
		t.Fatalf("%s run: %v\n%s", name, err, res.SQL)
	}
	defer rows.Close()
	cols, _ := rows.Columns()
	var out []string
	for rows.Next() {
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			t.Fatal(err)
		}
		line := make([]string, len(cols))
		for i, v := range vals {
			line[i] = norm(v)
		}
		out = append(out, strings.Join(line, "|"))
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	slices.Sort(out)
	return out
}

// rebind leaves SQL alone: both engines take the dialect's own placeholders.
func rebind(s string) string { return s }

func norm(v any) string {
	if v == nil {
		return "NULL"
	}
	s := cell(v)
	if f, err := strconv.ParseFloat(s, 64); err == nil && !math.IsNaN(f) {
		return fmt.Sprintf("%.6g", f)
	}
	return s
}
