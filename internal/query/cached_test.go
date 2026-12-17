// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package query_test

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/apache/arrow-go/v18/arrow/array"
	"github.com/google/uuid"

	"github.com/AxelBroberg/kpivia/internal/datasource"
	"github.com/AxelBroberg/kpivia/internal/query"
	"github.com/AxelBroberg/kpivia/internal/query/cache"
)

type countingSources struct {
	query.Sources
	opens atomic.Int64
}

func (c *countingSources) Open(ctx context.Context, id uuid.UUID) (*datasource.Source, func(), error) {
	c.opens.Add(1)
	return c.Sources.Open(ctx, id)
}

func newCachedEngine(t *testing.T) (*query.Engine, *countingSources, *recorder) {
	t.Helper()
	c, err := cache.New(cache.Options{MemoryBytes: 1 << 20, Dir: t.TempDir(), DiskBytes: 1 << 20, TTL: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	src := &countingSources{Sources: sqliteSources(t)}
	rec := &recorder{}
	return query.New(src, nil, rec, nil, query.Options{Cache: c}), src, rec
}

// read runs a request to completion and returns the values of column x.
func read(t *testing.T, e *query.Engine, p query.Principal, req query.Request) ([]int64, *query.Execution) {
	t.Helper()
	x, err := e.Run(t.Context(), p, req)
	if err != nil {
		t.Fatal(err)
	}
	var out []int64
	for x.Stream.Next() {
		out = append(out, x.Stream.RecordBatch().Column(0).(*array.Int64).Int64Values()...)
	}
	if err := x.Close(t.Context()); err != nil {
		t.Fatal(err)
	}
	return out, x
}

func TestCacheServesRepeatsWithinPolicyContext(t *testing.T) {
	e, src, rec := newCachedEngine(t)
	req := query.Request{DataSourceID: dsID, SQL: "SELECT x FROM t ORDER BY x"}

	first, x := read(t, e, ada, req)
	if x.Cached || src.opens.Load() != 1 {
		t.Fatalf("first run cached=%v opens=%d", x.Cached, src.opens.Load())
	}
	again, x := read(t, e, ada, query.Request{DataSourceID: dsID, SQL: "SELECT x FROM t ORDER BY x;\n"})
	if !x.Cached || src.opens.Load() != 1 || len(again) != len(first) || again[2] != 3 || x.Rows() != 3 {
		t.Fatalf("repeat: cached=%v opens=%d rows=%v", x.Cached, src.opens.Load(), again)
	}
	if ev := rec.last(t); ev.Details["cached"] != true || ev.Details["rows"] != int64(3) {
		t.Fatalf("audit of a cache hit: %+v", ev.Details)
	}

	// Another principal has its own policy context.
	if _, x := read(t, e, bob, req); x.Cached || src.opens.Load() != 2 {
		t.Fatalf("bob got ada's result: cached=%v", x.Cached)
	}
	// An explicit, equal policy context is shared; a different one is not.
	shared := req
	shared.PolicyContext = "region=EU"
	read(t, e, ada, shared)
	if _, x := read(t, e, bob, shared); !x.Cached {
		t.Fatal("equal policy contexts did not share")
	}
	other := shared
	other.PolicyContext = "region=US"
	if _, x := read(t, e, bob, other); x.Cached {
		t.Fatal("different policy context was served a cached result")
	}

	// Refresh goes to the source and stores; bypass neither reads nor stores.
	opens := src.opens.Load()
	refresh := req
	refresh.Cache = query.CacheRefresh
	if _, x := read(t, e, ada, refresh); x.Cached || src.opens.Load() != opens+1 {
		t.Fatal("refresh served from cache")
	}
	bypass := req
	bypass.SQL = "SELECT x FROM t WHERE x > 1"
	bypass.Cache = query.CacheBypass
	read(t, e, ada, bypass)
	bypass.Cache = query.CacheUse
	if _, x := read(t, e, ada, bypass); x.Cached {
		t.Fatal("bypass stored its result")
	}

	// Invalidation drops the source's results.
	e.InvalidateCache(t.Context(), dsID)
	if _, x := read(t, e, ada, req); x.Cached {
		t.Fatal("served after invalidation")
	}
	if s := e.CacheStats(); s.Hits < 2 || s.MemoryEntries == 0 || s.DiskEntries == 0 {
		t.Fatalf("stats: %+v", s)
	}
	if err := e.PurgeCache(t.Context(), ada, nil); err != nil {
		t.Fatal(err)
	}
	if ev := rec.last(t); ev.Action != "query.cache.purge" || ev.Actor.ID != "ada" {
		t.Fatalf("purge audit: %+v", ev)
	}
	if s := e.CacheStats(); s.MemoryEntries != 0 || s.DiskEntries != 0 {
		t.Fatalf("after purge: %+v", s)
	}
}

func TestCacheKeepsOnlyCompleteResults(t *testing.T) {
	e, _, _ := newCachedEngine(t)
	req := query.Request{DataSourceID: dsID, SQL: "SELECT x FROM t"}

	// Closed before the end: nothing is stored.
	x, err := e.Run(t.Context(), ada, req)
	if err != nil {
		t.Fatal(err)
	}
	if err := x.Close(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, x := read(t, e, ada, req); x.Cached {
		t.Fatal("a partially read result was cached")
	}

	// A truncated result is stored with its flag, under its row limit.
	lim := req
	lim.MaxRows = 2
	read(t, e, ada, lim)
	got, x := read(t, e, ada, lim)
	if !x.Cached || !x.Stream.Truncated() || len(got) != 2 {
		t.Fatalf("truncated: cached=%v truncated=%v rows=%v", x.Cached, x.Stream.Truncated(), got)
	}

	// A failed statement is not stored.
	bad := query.Request{DataSourceID: dsID, SQL: "SELECT nope FROM t"}
	for range 2 {
		x, err := e.Run(t.Context(), ada, bad)
		if err == nil {
			for x.Stream.Next() {
			}
			_ = x.Close(t.Context())
			if x.Cached {
				t.Fatal("failure served from cache")
			}
		}
	}
}

func TestIdenticalRequestsShareTheRunningQuery(t *testing.T) {
	e, src, _ := newCachedEngine(t)
	req := query.Request{DataSourceID: dsID, SQL: "SELECT x FROM t ORDER BY x"}

	// The first request is running (not yet read to the end) ...
	leader, err := e.Run(t.Context(), ada, req)
	if err != nil {
		t.Fatal(err)
	}
	type outcome struct {
		rows   []int64
		cached bool
	}
	done := make(chan outcome, 1)
	go func() {
		rows, x := read(t, e, ada, req)
		done <- outcome{rows, x.Cached}
	}()
	select {
	case <-done:
		t.Fatal("the identical request did not wait for the running one")
	case <-time.After(100 * time.Millisecond):
	}
	for leader.Stream.Next() {
	}
	if err := leader.Close(t.Context()); err != nil {
		t.Fatal(err)
	}
	// ... and the second one is answered from its result.
	select {
	case o := <-done:
		if !o.cached || len(o.rows) != 3 || src.opens.Load() != 1 {
			t.Fatalf("waiter: cached=%v rows=%v opens=%d", o.cached, o.rows, src.opens.Load())
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the waiting request was never released")
	}
}
