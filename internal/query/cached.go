// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package query

import (
	"context"
	"time"

	"github.com/apache/arrow-go/v18/arrow"
	"github.com/apache/arrow-go/v18/arrow/util"
	"github.com/google/uuid"

	"github.com/AxelBroberg/kpivia/internal/audit"
	"github.com/AxelBroberg/kpivia/internal/datasource"
	"github.com/AxelBroberg/kpivia/internal/query/cache"
)

// policyContext is the cache partition of a request: the caller's own
// unless the request names the policies that shaped it.
func policyContext(p Principal, req Request) string {
	pc := "principal:" + p.Key
	if req.PolicyContext != "" {
		pc = "policy:" + req.PolicyContext
	}
	if req.Route != nil {
		// Entries never cross generations (ADR-0010).
		pc += "|generation:" + req.Route.GenerationID.String()
	}
	return pc
}

func (e *Engine) cacheKey(p Principal, req Request) (cache.Key, bool) {
	if e.opts.Cache == nil || req.Cache == CacheBypass {
		return cache.Key{}, false
	}
	k, err := cache.NewKey(cache.KeyInput{
		Source: req.DataSourceID, SQL: req.SQL, Args: req.Args, MaxRows: req.MaxRows,
		Policy: policyContext(p, req),
	})
	return k, err == nil
}

// serveCached returns an execution that replays a cached result.
func (e *Engine) serveCached(p Principal, req Request, started time.Time, ent *cache.Entry) (*Execution, error) {
	x := &Execution{
		ID: req.ID, StartedAt: started, engine: e, principal: p, req: req, cancel: func(error) {},
		release: func() {}, Cached: true, CachedAt: ent.CreatedAt, Route: req.Route,
	}
	if err := e.register(x); err != nil {
		ent.Release()
		return nil, err
	}
	x.Stream = &countingStream{ResultStream: &replayStream{entry: ent, pos: -1}, rows: &x.rows}
	return x, nil
}

// store keeps the result of a finished execution if it was read in full.
func (e *Engine) store(ctx context.Context, x *Execution, ok bool) {
	t := x.tee
	ent := t.take(ok && !x.wasCancelled())
	if ent == nil {
		return
	}
	ttl := x.req.CacheTTL
	if ttl <= 0 {
		ttl = e.opts.Cache.TTL()
	}
	ent.CreatedAt = x.StartedAt
	ent.ExpiresAt = x.StartedAt.Add(ttl)
	e.opts.Cache.Put(ctx, t.key, ent)
}

// InvalidateCache drops the cached results of a data source, for example
// after its settings changed.
func (e *Engine) InvalidateCache(ctx context.Context, dataSource uuid.UUID) {
	e.opts.Cache.InvalidateSource(ctx, dataSource)
}

// PurgeCache drops the cached results of one data source, or of all when
// dataSource is nil, on behalf of an administrator, and audits it.
func (e *Engine) PurgeCache(ctx context.Context, p Principal, dataSource *uuid.UUID) error {
	target := audit.Target{Type: "query_cache"}
	if dataSource != nil {
		e.opts.Cache.InvalidateSource(ctx, *dataSource)
		target = audit.Target{Type: "datasource", ID: dataSource.String()}
	} else {
		e.opts.Cache.Purge(ctx)
	}
	return e.audit.Record(ctx, audit.Event{
		Actor: p.Actor, Action: "query.cache.purge", Target: target, Outcome: audit.Success,
	})
}

// CacheStats describes the result cache; the zero value when disabled.
func (e *Engine) CacheStats() cache.Stats { return e.opts.Cache.Stats() }

// CacheEnabled reports whether results are cached.
func (e *Engine) CacheEnabled() bool { return e.opts.Cache != nil }

// teeStream keeps references to the batches it passes on, up to a size
// limit, so a complete result can be cached when the reader is done.
type teeStream struct {
	datasource.ResultStream
	key     cache.Key
	limit   int64
	size    int64
	batches []arrow.RecordBatch
	over    bool // exceeded the limit: nothing is kept
	done    bool // Next returned false
}

func newTee(rs datasource.ResultStream, limit int64, key cache.Key) *teeStream {
	return &teeStream{ResultStream: rs, key: key, limit: limit}
}

func (t *teeStream) Next() bool {
	if !t.ResultStream.Next() {
		t.done = true
		return false
	}
	if t.over {
		return true
	}
	b := t.RecordBatch()
	t.size += util.TotalRecordSize(b)
	if t.size > t.limit {
		t.drop()
		t.over = true
		return true
	}
	b.Retain()
	t.batches = append(t.batches, b)
	return true
}

func (t *teeStream) drop() {
	for _, b := range t.batches {
		b.Release()
	}
	t.batches = nil
}

// take returns the kept result if keep and the stream was read to its end
// without error; otherwise it releases what it kept.
func (t *teeStream) take(keep bool) *cache.Entry {
	if !keep || t.over || !t.done || t.Err() != nil {
		t.drop()
		return nil
	}
	var rows int64
	for _, b := range t.batches {
		rows += b.NumRows()
	}
	ent := &cache.Entry{
		Schema: t.Schema(), Batches: t.batches, Rows: rows,
		Truncated: t.Truncated(), Bytes: t.size,
	}
	t.batches = nil
	return ent
}

// replayStream reads a cached result.
type replayStream struct {
	entry  *cache.Entry
	pos    int
	closed bool
}

func (r *replayStream) Schema() *arrow.Schema { return r.entry.Schema }

func (r *replayStream) Next() bool {
	if r.closed || r.pos+1 >= len(r.entry.Batches) {
		r.pos = len(r.entry.Batches)
		return false
	}
	r.pos++
	return true
}

func (r *replayStream) RecordBatch() arrow.RecordBatch {
	if r.pos < 0 || r.pos >= len(r.entry.Batches) {
		return nil
	}
	return r.entry.Batches[r.pos]
}

func (r *replayStream) Err() error { return nil }

func (r *replayStream) Truncated() bool { return r.entry.Truncated }

func (r *replayStream) Close() error {
	if !r.closed {
		r.closed = true
		r.entry.Release()
	}
	return nil
}
