// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

//go:build cgo

package grid_test

import (
	"database/sql"
	"fmt"
	"os"
	"strconv"
	"testing"

	"github.com/duckdb/duckdb-go/v2"

	"github.com/AxelBroberg/kpivia/internal/grid"
	"github.com/AxelBroberg/kpivia/internal/semantic/dialect"
)

func openBig(tb testing.TB, rows int) *sql.DB {
	tb.Helper()
	c, err := duckdb.NewConnector("", nil)
	if err != nil {
		tb.Fatal(err)
	}
	db := sql.OpenDB(c)
	db.SetMaxOpenConns(1)
	tb.Cleanup(func() { _ = db.Close() })
	_, err = db.Exec(fmt.Sprintf(`CREATE TABLE sales AS SELECT
		(ARRAY['North','South','East','West'])[1 + (i %% 4)] AS region,
		(ARRAY['A','B','C'])[1 + (i %% 3)] AS product,
		CAST((i * 37) %% 1000 AS DOUBLE) AS revenue,
		CAST(1 + (i %% 5) AS INTEGER) AS qty,
		DATE '2020-01-01' + CAST(i %% 1500 AS INTEGER) AS day
		FROM range(%d) t(i)`, rows))
	if err != nil {
		tb.Fatal(err)
	}
	return db
}

func TestSampledPreviewOnDuckDB(t *testing.T) {
	db := openBig(t, 20_000)
	q := steps(group("g", []string{"region"}, agg("N", "COUNT()")))
	d, _ := dialect.ByName("duckdb")
	exact, err := grid.Compile(baseQuery(), d, q, grid.Options{})
	if err != nil {
		t.Fatal(err)
	}
	prev, err := grid.Compile(baseQuery(), d, q, grid.Options{SampleRows: 1000})
	if err != nil {
		t.Fatal(err)
	}
	sum := func(r *grid.Result) int {
		rows, err := db.Query(r.SQL, r.Args...)
		if err != nil {
			t.Fatalf("%v\n%s", err, r.SQL)
		}
		defer rows.Close()
		total := 0
		for rows.Next() {
			var region string
			var n int
			if err := rows.Scan(&region, &n); err != nil {
				t.Fatal(err)
			}
			total += n
		}
		return total
	}
	if got := sum(exact); got != 20_000 {
		t.Fatalf("exact counted %d", got)
	}
	if got := sum(prev); got != 1000 {
		t.Fatalf("preview counted %d, want a 1000 row sample", got)
	}
}

// BenchmarkPreviewVersusExact compares the sampled preview with the exact
// result of the same analysis on DuckDB (the engine an extract runs on), the
// numbers behind "edits feel instant on 10M-row extracts" (#151):
//
//	KPIVIA_BENCH_ROWS=10000000 go test ./internal/grid -run '^$' -bench Preview -benchtime 5x
func BenchmarkPreviewVersusExact(b *testing.B) {
	rows := 100_000
	if v, err := strconv.Atoi(os.Getenv("KPIVIA_BENCH_ROWS")); err == nil && v > 0 {
		rows = v
	}
	db := openBig(b, rows)
	q := steps(
		formula("f", "Share", "revenue / SUM(revenue BY region)"),
		formula("r", "Run", "RUNNING_SUM(revenue ORDER BY day BY region)"),
		group("g", []string{"region", "product"}, agg("Total", "SUM(revenue)"), agg("Avg", "AVG(Share)"), agg("Last", "MAX(Run)")),
	)
	d, _ := dialect.ByName("duckdb")
	for _, c := range []struct {
		name   string
		sample int64
	}{{"exact", 0}, {"preview", 100_000}} {
		res, err := grid.Compile(baseQuery(), d, q, grid.Options{SampleRows: c.sample})
		if err != nil {
			b.Fatal(err)
		}
		b.Run(c.name, func(b *testing.B) {
			for b.Loop() {
				r, err := db.Query(res.SQL, res.Args...)
				if err != nil {
					b.Fatal(err)
				}
				for r.Next() {
				}
				_ = r.Close()
			}
		})
	}
}
