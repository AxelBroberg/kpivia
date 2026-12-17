// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Package query executes queries against data sources: it enforces
// per-caller concurrency (fair queuing on top of each source's own limits),
// tracks running executions so they can be cancelled, streams Arrow results
// and records every execution in the query history and the audit log.
//
// Callers use Run to start an execution, read its ResultStream, and Close
// it; Close records the outcome. Cancel stops a running execution at the
// source (connectors guarantee cancellation reaches the database).
//
// With a result cache (Options.Cache), complete results are kept per
// policy context and served again until they expire; see package cache.
package query

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/apache/arrow-go/v18/arrow"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/AxelBroberg/kpivia/internal/audit"
	"github.com/AxelBroberg/kpivia/internal/datasource"
	"github.com/AxelBroberg/kpivia/internal/query/cache"
	"github.com/AxelBroberg/kpivia/internal/query/queries"
)

// Errors returned by the engine.
var (
	// ErrBusy: the caller already runs the maximum number of queries and
	// none finished within the queue timeout.
	ErrBusy = errors.New("too many concurrent queries")
	// ErrNotFound: no running execution with this ID belongs to the caller.
	ErrNotFound = errors.New("query not found")
	// ErrDuplicateID: an execution with this ID is already running.
	ErrDuplicateID = errors.New("query id already in use")
	// ErrInvalid wraps request validation errors.
	ErrInvalid = errors.New("invalid query")
)

// Sources opens data sources; *sources.Service implements it.
type Sources interface {
	Open(ctx context.Context, id uuid.UUID) (*datasource.Source, func(), error)
}

// Principal is the caller of an execution.
type Principal struct {
	// Key identifies the caller for queuing, cancellation and history:
	// a user or service account ID, or "anonymous".
	Key   string
	Actor audit.Actor
}

// Options configure an Engine.
type Options struct {
	// MaxPerPrincipal bounds the executions one caller runs at once.
	MaxPerPrincipal int
	// QueueTimeout bounds how long an execution waits for a caller slot.
	QueueTimeout time.Duration
	// MaxSQLBytes bounds the statement size.
	MaxSQLBytes int
	// Cache keeps results; nil disables caching.
	Cache *cache.Cache
}

// DefaultOptions are used for zero fields.
var DefaultOptions = Options{MaxPerPrincipal: 4, QueueTimeout: 30 * time.Second, MaxSQLBytes: 1 << 20}

// Engine runs queries. It is safe for concurrent use.
type Engine struct {
	sources Sources
	db      *pgxpool.Pool // nil: no history
	audit   audit.Recorder
	opts    Options
	logger  *slog.Logger

	mu      sync.Mutex
	slots   map[string]chan struct{}
	running map[uuid.UUID]*Execution
	// flights are the cacheable statements running now, so an identical
	// request (twelve tiles asking the same thing) waits for the first
	// one's cached result instead of querying the source again.
	flights map[cache.Key]chan struct{}
}

// New returns an engine. db may be nil to disable the history.
func New(src Sources, db *pgxpool.Pool, rec audit.Recorder, logger *slog.Logger, opts Options) *Engine {
	if opts.MaxPerPrincipal <= 0 {
		opts.MaxPerPrincipal = DefaultOptions.MaxPerPrincipal
	}
	if opts.QueueTimeout <= 0 {
		opts.QueueTimeout = DefaultOptions.QueueTimeout
	}
	if opts.MaxSQLBytes <= 0 {
		opts.MaxSQLBytes = DefaultOptions.MaxSQLBytes
	}
	if rec == nil {
		rec = audit.Nop{}
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &Engine{
		sources: src, db: db, audit: rec, opts: opts, logger: logger,
		slots: map[string]chan struct{}{}, running: map[uuid.UUID]*Execution{},
		flights: map[cache.Key]chan struct{}{},
	}
}

// Request describes an execution.
type Request struct {
	DataSourceID uuid.UUID
	SQL          string
	Args         []any
	// MaxRows caps the result below the source's own limit; 0 means the
	// source's limit.
	MaxRows int64
	// ID, if set, names the execution so the client can cancel it before
	// the first result arrives. It must be unique among running queries.
	ID uuid.UUID
	// PolicyContext identifies the row and column policies that shaped
	// the statement. Results are shared only between equal contexts. Empty
	// means the result is private to the principal.
	PolicyContext string
	// Cache selects how the result cache is used.
	Cache CacheMode
	// CacheTTL overrides the cache's default time to live when positive.
	CacheTTL time.Duration
	// Route, if set, answers the statement from an extract generation
	// instead of the data source. The statement must already be compiled
	// for the extract (see package internal/extract/route).
	Route *Route
}

// Route is an extract generation that serves a query (ADR-0010).
type Route struct {
	ExtractID    uuid.UUID
	GenerationID uuid.UUID
	// Generation numbers the extract's generations from 1.
	Generation int64
	// RefreshedAt is when the generation was read from the source.
	RefreshedAt time.Time
	// MaxStaleness is the staleness the extract accepts; 0 means no limit.
	MaxStaleness time.Duration
	// Open runs q on the generation, read-only. Closing the stream
	// releases the generation.
	Open func(ctx context.Context, q datasource.Query) (datasource.ResultStream, error)
	// Used, if set, is called once when the route serves a query.
	Used func(ctx context.Context)
}

// CacheMode selects how an execution uses the result cache.
type CacheMode int

// Cache modes.
const (
	// CacheUse serves a cached result if there is one and stores a fresh one.
	CacheUse CacheMode = iota
	// CacheRefresh runs the query at the source and stores the result.
	CacheRefresh
	// CacheBypass neither reads nor stores.
	CacheBypass
)

// Status is the outcome of an execution.
type Status string

// Outcomes.
const (
	StatusSuccess   Status = "success"
	StatusFailure   Status = "failure"
	StatusCancelled Status = "cancelled"
	StatusTimeout   Status = "timeout"
)

// Execution is a running query. Read Stream, then Close.
type Execution struct {
	ID        uuid.UUID
	Stream    datasource.ResultStream
	StartedAt time.Time

	engine    *Engine
	principal Principal
	req       Request
	cancel    context.CancelCauseFunc
	release   func()
	rows      int64
	// Cached is set when the result came from the cache; CachedAt is when
	// it was produced at the source.
	Cached   bool
	CachedAt time.Time
	// Route is set when an extract answered the query.
	Route *Route
	tee   *teeStream // nil: the result is not stored
	// flight is the key this execution answers for waiting identical
	// requests until it ends; the zero value when there is none.
	flight    cache.Key
	hasFlight bool

	closeOnce sync.Once
	closeErr  error
	cancelled bool
}

var errCancelledByUser = errors.New("query cancelled")

// Run starts an execution. On success the caller must Close it.
func (e *Engine) Run(ctx context.Context, p Principal, req Request) (*Execution, error) {
	if err := e.validate(req); err != nil {
		return nil, err
	}
	if req.ID == uuid.Nil {
		id, err := uuid.NewV7()
		if err != nil {
			return nil, err
		}
		req.ID = id
	}
	started := time.Now()
	key, cacheable := e.cacheKey(p, req)
	leader := false
	if cacheable && req.Cache == CacheUse {
		if ent, ok := e.opts.Cache.Get(ctx, key); ok {
			return e.serveCached(p, req, started, ent)
		}
		var ent *cache.Entry
		leader, ent = e.joinFlight(ctx, key)
		if ent != nil {
			return e.serveCached(p, req, started, ent)
		}
	}
	// The flight ends with the execution; until it is handed over, any
	// early return ends it here.
	handedOver := false
	defer func() {
		if leader && !handedOver {
			e.endFlight(key)
		}
	}()
	releaseSlot, err := e.acquire(ctx, p.Key)
	if err != nil {
		e.finish(context.WithoutCancel(ctx), p, req, started, statusOf(err), 0, false, false, err)
		return nil, err
	}
	qctx, cancel := context.WithCancelCause(ctx)
	x := &Execution{ID: req.ID, StartedAt: started, engine: e, principal: p, req: req, cancel: cancel}
	if leader {
		x.flight, x.hasFlight = key, true
	}
	if err := e.register(x); err != nil {
		cancel(nil)
		releaseSlot()
		return nil, err
	}
	fail := func(err error) (*Execution, error) {
		e.unregister(x.ID)
		cancel(nil)
		releaseSlot()
		e.finish(context.WithoutCancel(ctx), p, req, started, x.status(err), 0, false, false, err)
		return nil, err
	}
	var (
		rs         datasource.ResultStream
		releaseSrc = func() {}
	)
	if req.Route != nil {
		x.Route = req.Route
		rs, err = req.Route.Open(qctx, datasource.Query{SQL: req.SQL, Args: req.Args, MaxRows: req.MaxRows})
		if err != nil {
			return fail(err)
		}
		if req.Route.Used != nil {
			req.Route.Used(context.WithoutCancel(ctx))
		}
	} else {
		var src *datasource.Source
		src, releaseSrc, err = e.sources.Open(qctx, req.DataSourceID)
		if err != nil {
			return fail(err)
		}
		rs, err = src.Query(qctx, datasource.Query{SQL: req.SQL, Args: req.Args, MaxRows: req.MaxRows})
		if err != nil {
			releaseSrc()
			return fail(err)
		}
	}
	if cacheable {
		x.tee = newTee(rs, e.opts.Cache.MaxEntryBytes(), key)
		rs = x.tee
	}
	x.Stream = &countingStream{ResultStream: rs, rows: &x.rows}
	x.release = func() {
		releaseSrc()
		releaseSlot()
	}
	handedOver = true
	return x, nil
}

// joinFlight is called after a cache miss. It returns leader when nobody
// else runs the statement (the caller now does, and must end the flight).
// Otherwise it waits for the running one, up to the queue timeout, and
// returns the cached result it produced if there is one; if not, the
// caller runs the statement itself, without leading.
func (e *Engine) joinFlight(ctx context.Context, key cache.Key) (leader bool, ent *cache.Entry) {
	e.mu.Lock()
	ch, running := e.flights[key]
	if !running {
		e.flights[key] = make(chan struct{})
	}
	e.mu.Unlock()
	if !running {
		return true, nil
	}
	t := time.NewTimer(e.opts.QueueTimeout)
	defer t.Stop()
	select {
	case <-ch:
	case <-t.C:
		return false, nil
	case <-ctx.Done():
		return false, nil
	}
	ent, _ = e.opts.Cache.Get(ctx, key)
	return false, ent
}

// endFlight wakes the requests waiting for the statement.
func (e *Engine) endFlight(key cache.Key) {
	e.mu.Lock()
	ch := e.flights[key]
	delete(e.flights, key)
	e.mu.Unlock()
	if ch != nil {
		close(ch)
	}
}

func (e *Engine) validate(req Request) error {
	switch {
	case req.DataSourceID == uuid.Nil:
		return fmt.Errorf("%w: data source is required", ErrInvalid)
	case strings.TrimSpace(req.SQL) == "":
		return fmt.Errorf("%w: SQL is required", ErrInvalid)
	case len(req.SQL) > e.opts.MaxSQLBytes:
		return fmt.Errorf("%w: SQL is longer than %d bytes", ErrInvalid, e.opts.MaxSQLBytes)
	case !utf8.ValidString(req.SQL) || strings.ContainsRune(req.SQL, 0):
		return fmt.Errorf("%w: SQL is not valid text", ErrInvalid)
	case req.MaxRows < 0:
		return fmt.Errorf("%w: maxRows must not be negative", ErrInvalid)
	}
	return nil
}

// Cancel stops a running execution of the principal.
func (e *Engine) Cancel(p Principal, id uuid.UUID) error {
	e.mu.Lock()
	x, ok := e.running[id]
	e.mu.Unlock()
	if !ok || x.principal.Key != p.Key {
		return ErrNotFound
	}
	e.mu.Lock()
	x.cancelled = true
	e.mu.Unlock()
	x.cancel(errCancelledByUser)
	return nil
}

// Running returns the IDs of the principal's running executions.
func (e *Engine) Running(p Principal) []uuid.UUID {
	e.mu.Lock()
	defer e.mu.Unlock()
	var ids []uuid.UUID
	for id, x := range e.running {
		if x.principal.Key == p.Key {
			ids = append(ids, id)
		}
	}
	return ids
}

func (e *Engine) register(x *Execution) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if _, dup := e.running[x.ID]; dup {
		return ErrDuplicateID
	}
	e.running[x.ID] = x
	return nil
}

func (e *Engine) unregister(id uuid.UUID) {
	e.mu.Lock()
	delete(e.running, id)
	e.mu.Unlock()
}

func (e *Engine) acquire(ctx context.Context, key string) (func(), error) {
	e.mu.Lock()
	ch, ok := e.slots[key]
	if !ok {
		ch = make(chan struct{}, e.opts.MaxPerPrincipal)
		e.slots[key] = ch
	}
	e.mu.Unlock()
	release := func() { <-ch }
	select {
	case ch <- struct{}{}:
		return release, nil
	default:
	}
	t := time.NewTimer(e.opts.QueueTimeout)
	defer t.Stop()
	select {
	case ch <- struct{}{}:
		return release, nil
	case <-t.C:
		return nil, ErrBusy
	case <-ctx.Done():
		return nil, context.Cause(ctx)
	}
}

// Schema returns the result schema.
func (x *Execution) Schema() *arrow.Schema { return x.Stream.Schema() }

// Rows returns the number of rows read so far.
func (x *Execution) Rows() int64 { return x.rows }

// Duration is the time since the execution started.
func (x *Execution) Duration() time.Duration { return time.Since(x.StartedAt) }

// Close ends the execution, stopping the query if it still runs, and
// records it in the history and audit log. err is the error that ended
// reading (Stream.Err or a write error), if any.
func (x *Execution) Close(ctx context.Context) error {
	x.closeOnce.Do(func() {
		readErr := x.Stream.Err()
		x.cancel(nil)
		closeErr := x.Stream.Close()
		x.release()
		x.engine.unregister(x.ID)
		err := readErr
		if err == nil && x.wasCancelled() {
			err = errCancelledByUser
		}
		if x.tee != nil {
			x.engine.store(context.WithoutCancel(ctx), x, err == nil && closeErr == nil)
		}
		if x.hasFlight {
			x.engine.endFlight(x.flight)
		}
		x.engine.finish(context.WithoutCancel(ctx), x.principal, x.req, x.StartedAt,
			x.status(err), x.rows, x.Stream.Truncated(), x.Cached, err)
		x.closeErr = closeErr
	})
	return x.closeErr
}

func (x *Execution) wasCancelled() bool {
	x.engine.mu.Lock()
	defer x.engine.mu.Unlock()
	return x.cancelled
}

func (x *Execution) status(err error) Status {
	if err != nil && x.wasCancelled() {
		return StatusCancelled
	}
	return statusOf(err)
}

func statusOf(err error) Status {
	switch {
	case err == nil:
		return StatusSuccess
	case errors.Is(err, errCancelledByUser), errors.Is(err, context.Canceled):
		return StatusCancelled
	case errors.Is(err, datasource.ErrTimeout), errors.Is(err, context.DeadlineExceeded):
		return StatusTimeout
	}
	return StatusFailure
}

// Hash returns the hex SHA-256 of a statement, the fingerprint used in the
// audit log and history.
func Hash(sql string) string {
	sum := sha256.Sum256([]byte(sql))
	return hex.EncodeToString(sum[:])
}

func (e *Engine) finish(ctx context.Context, p Principal, req Request, started time.Time, st Status, rows int64, truncated, cached bool, runErr error) {
	dur := time.Since(started)
	hash := Hash(req.SQL)
	outcome := audit.Success
	if st != StatusSuccess {
		outcome = audit.Failure
	}
	details := map[string]any{
		"queryId": req.ID.String(), "queryHash": hash, "status": string(st),
		"rows": rows, "truncated": truncated, "durationMs": dur.Milliseconds(), "cached": cached,
		"servedFrom": "source",
	}
	if req.Route != nil {
		details["servedFrom"] = "extract"
		details["extractId"] = req.Route.ExtractID.String()
		details["generationId"] = req.Route.GenerationID.String()
	}
	if err := e.audit.Record(ctx, audit.Event{
		Actor: p.Actor, Action: "query.execute",
		Target:  audit.Target{Type: "datasource", ID: req.DataSourceID.String()},
		Outcome: outcome, Details: details,
	}); err != nil {
		e.logger.ErrorContext(ctx, "audit query execution", slog.Any("error", err))
	}
	if e.db == nil {
		return
	}
	msg := ""
	if runErr != nil {
		msg = runErr.Error()
		if len(msg) > 2000 {
			msg = msg[:2000]
		}
		msg = strings.ToValidUTF8(msg, "")
	}
	err := queries.New(e.db).InsertHistory(ctx, queries.InsertHistoryParams{
		ID: req.ID, Principal: p.Key, DataSourceID: pgtype.UUID{Bytes: req.DataSourceID, Valid: true},
		SqlText: req.SQL, SqlHash: hash, Status: string(st), RowCount: rows, Truncated: truncated,
		DurationMs: dur.Milliseconds(), Error: msg, StartedAt: started, Cached: cached,
	})
	if err != nil {
		e.logger.ErrorContext(ctx, "record query history", slog.Any("error", err))
	}
}

// HistoryEntry is one past execution.
type HistoryEntry struct {
	ID           uuid.UUID
	DataSourceID *uuid.UUID
	SQL          string
	Status       Status
	Rows         int64
	Truncated    bool
	Duration     time.Duration
	Error        string
	StartedAt    time.Time
	Cached       bool
}

// History lists the principal's most recent executions, newest first.
func (e *Engine) History(ctx context.Context, p Principal, dataSource *uuid.UUID, limit int) ([]HistoryEntry, error) {
	if e.db == nil {
		return nil, nil
	}
	if limit <= 0 || limit > 500 {
		limit = 50
	}
	arg := queries.ListHistoryParams{Principal: p.Key, MaxRows: int32(limit)} // #nosec G115 -- bounded above
	if dataSource != nil {
		arg.DataSourceID = pgtype.UUID{Bytes: *dataSource, Valid: true}
	}
	rows, err := queries.New(e.db).ListHistory(ctx, arg)
	if err != nil {
		return nil, err
	}
	out := make([]HistoryEntry, 0, len(rows))
	for _, r := range rows {
		h := HistoryEntry{
			ID: r.ID, SQL: r.SqlText, Status: Status(r.Status), Rows: r.RowCount, Truncated: r.Truncated,
			Duration: time.Duration(r.DurationMs) * time.Millisecond, Error: r.Error, StartedAt: r.StartedAt,
			Cached: r.Cached,
		}
		if r.DataSourceID.Valid {
			id := uuid.UUID(r.DataSourceID.Bytes)
			h.DataSourceID = &id
		}
		out = append(out, h)
	}
	return out, nil
}

// countingStream counts rows as batches are read.
type countingStream struct {
	datasource.ResultStream
	rows *int64
}

func (c *countingStream) Next() bool {
	if !c.ResultStream.Next() {
		return false
	}
	*c.rows += c.RecordBatch().NumRows()
	return true
}
