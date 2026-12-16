// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package query_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/AxelBroberg/kpivia/internal/datasource"
	"github.com/AxelBroberg/kpivia/internal/query"
)

func TestRoutedQueryBypassesTheSourceAndIsAudited(t *testing.T) {
	e, srcs, rec := newCachedEngine(t)
	var opens int
	req := query.Request{
		DataSourceID: dsID, SQL: "SELECT x FROM t ORDER BY x",
		Route: &query.Route{
			ExtractID: uuid.MustParse("01940000-0000-7000-8000-0000000000e1"), GenerationID: uuid.New(), Generation: 3,
			RefreshedAt: time.Date(2026, 12, 16, 1, 0, 0, 0, time.UTC), MaxStaleness: time.Hour,
			Open: func(ctx context.Context, q datasource.Query) (datasource.ResultStream, error) {
				opens++
				return srcs.Sources.(fakeSources).src.Query(ctx, q)
			},
		},
	}
	got, x := read(t, e, ada, req)
	if len(got) != 3 || x.Route == nil || x.Route.Generation != 3 || opens != 1 || srcs.opens.Load() != 0 {
		t.Fatalf("rows=%v route=%v routeOpens=%d sourceOpens=%d", got, x.Route, opens, srcs.opens.Load())
	}
	ev := rec.last(t)
	if ev.Details["servedFrom"] != "extract" || ev.Details["extractId"] != req.Route.ExtractID.String() ||
		ev.Details["generationId"] != req.Route.GenerationID.String() {
		t.Fatalf("audit: %+v", ev.Details)
	}
}

func TestCacheNeverCrossesGenerations(t *testing.T) {
	e, srcs, _ := newCachedEngine(t)
	var opens int
	open := func(ctx context.Context, q datasource.Query) (datasource.ResultStream, error) {
		opens++
		return srcs.Sources.(fakeSources).src.Query(ctx, q)
	}
	run := func(gen uuid.UUID) *query.Execution {
		_, x := read(t, e, ada, query.Request{
			DataSourceID: dsID, SQL: "SELECT x FROM t ORDER BY x",
			Route: &query.Route{GenerationID: gen, Generation: 1, Open: open},
		})
		return x
	}
	g1, g2 := uuid.New(), uuid.New()
	if x := run(g1); x.Cached {
		t.Fatal("first run cached")
	}
	if x := run(g1); !x.Cached || x.Route == nil {
		t.Fatal("same generation must hit the cache and keep its freshness")
	}
	if x := run(g2); x.Cached {
		t.Fatal("a new generation must not be served from the old generation's cache")
	}
	// The same statement against the live source is not the extract's entry either.
	if _, x := read(t, e, ada, query.Request{DataSourceID: dsID, SQL: "SELECT x FROM t ORDER BY x"}); x.Cached || x.Route != nil {
		t.Fatalf("live query served from an extract entry: cached=%v", x.Cached)
	}
	if opens != 2 {
		t.Fatalf("extract opens = %d, want 2", opens)
	}
}
