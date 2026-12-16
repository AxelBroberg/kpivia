// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

//go:build cgo

package route_test

import (
	"os"
	"strconv"
	"testing"

	"github.com/AxelBroberg/kpivia/internal/semantic"
)

// Live versus extract latency for the same semantic queries on the same data
// (ADR-0010, #141). The nightly workflow runs it with a large table:
//
//	KPIVIA_BENCH_ROWS=10000000 KPIVIA_INTEGRATION=1 go test ./internal/extract/route \
//	  -run '^$' -bench Extract -benchtime 20x -timeout 2h
//
// The default is small so the benchmark also runs, quickly, on a laptop.
func benchRows() int {
	if v, err := strconv.Atoi(os.Getenv("KPIVIA_BENCH_ROWS")); err == nil && v > 0 {
		return v
	}
	return 100_000
}

func BenchmarkExtractVsLive(b *testing.B) {
	h := newHarness(b, func(h *harness) { h.rows = benchRows() })
	ctx := b.Context()
	principal := principals["admin"]
	queries := []struct {
		name string
		q    semantic.Query
	}{
		{"aggregate", semantic.Query{Measures: []string{"sales.revenue", "sales.orders"}}},
		{"group by region and status", semantic.Query{Measures: []string{"sales.revenue", "sales.avg_amount"}, Dimensions: dims("sales.region", "sales.status")}},
		{"group by day", semantic.Query{Measures: []string{"sales.orders"}, Dimensions: []semantic.QueryDim{grain("sales.ship_date", semantic.GrainDay)}}},
		{"top customers", semantic.Query{Measures: []string{"sales.revenue"}, Dimensions: dims("sales.customer"), Sort: []semantic.QuerySort{{Field: "sales.revenue", Desc: true}}, Limit: 10}},
	}
	for _, c := range queries {
		b.Run(c.name+"/live", func(b *testing.B) {
			for b.Loop() {
				if r := h.runLive(ctx, &c.q, principal); r.err != "" {
					b.Fatal(r.err)
				}
			}
		})
		b.Run(c.name+"/extract", func(b *testing.B) {
			for b.Loop() {
				r, ok := h.runExtract(ctx, &c.q, principal)
				if !ok || r.err != "" {
					b.Fatalf("not served from the extract: %v %s", ok, r.err)
				}
			}
		})
	}
}
