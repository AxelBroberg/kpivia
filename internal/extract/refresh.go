// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package extract

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"github.com/AxelBroberg/kpivia/internal/audit"
	"github.com/AxelBroberg/kpivia/internal/datasource"
	"github.com/AxelBroberg/kpivia/internal/extract/queries"
	"github.com/AxelBroberg/kpivia/internal/extract/store"
	"github.com/AxelBroberg/kpivia/internal/platform/logging"
	"github.com/AxelBroberg/kpivia/internal/schedule"
	"github.com/AxelBroberg/kpivia/internal/semantic"
	"github.com/AxelBroberg/kpivia/internal/semantic/dialect"
)

// Refresh failures with a message that is safe to show to anyone who can
// see the extract. Everything else is reported generically; the details go
// to the server log.
var (
	errCancelled = errors.New("refresh cancelled")
	errShrunk    = errors.New("the new copy has far fewer rows than the serving one")
	errTooBig    = errors.New("the extract is larger than its byte limit")
	errColumns   = errors.New("the source columns do not match the extract's column list")
	errWatermark = errors.New("the watermark column must be an integer, a date or a timestamp")
)

// SourceOpener opens a data source for reading (internal/datasource/sources).
type SourceOpener interface {
	Open(ctx context.Context, id uuid.UUID) (*datasource.Source, func(), error)
}

// ModelLoader returns a semantic model by id.
type ModelLoader func(ctx context.Context, id uuid.UUID) (*semantic.Model, error)

// Generations is the part of the store the pipeline uses.
type Generations interface {
	Begin(ctx context.Context, extractID uuid.UUID, estimateBytes int64) (*store.Staging, error)
	Sweep(ctx context.Context) (int, error)
	BeginFrom(ctx context.Context, extractID uuid.UUID, estimateBytes int64, prev uuid.UUID) (*store.Staging, error)
	Promoted(ctx context.Context, extractID uuid.UUID) (store.Generation, error)
	LastFullRefresh(ctx context.Context, extractID uuid.UUID) (time.Time, bool, error)
	Retire(ctx context.Context, extractID uuid.UUID) error
	DestroyRetired(ctx context.Context, extractID uuid.UUID) (int, error)
}

// RefreshConfig tunes the pipeline.
type RefreshConfig struct {
	// Timeout bounds one refresh.
	Timeout time.Duration
	// MaxConcurrentPerSource bounds simultaneous refreshes per data source.
	MaxConcurrentPerSource int
	// RowsPerSecond throttles reading; 0 is unlimited.
	RowsPerSecond int
	// MaxShrinkPercent fails a refresh that loses more than this share of
	// the serving generation's rows; 100 disables the check.
	MaxShrinkPercent int
	// MaxAge retires a generation that old even if it is still used, which
	// stops stale copies of personal data from serving forever when
	// refreshes keep failing; 0 disables the limit.
	MaxAge time.Duration
}

// RefresherDeps are the pipeline's collaborators.
type RefresherDeps struct {
	DB          *pgxpool.Pool
	Audit       audit.Recorder
	Sources     SourceOpener
	Models      ModelLoader
	Generations Generations
	Config      RefreshConfig
	// Protected returns the source columns that column policies deny to
	// everyone for what an extract reads; they are never extracted. Nil
	// means none.
	Protected func(ctx context.Context, src SourceRef) ([]string, error)
	Now       func() time.Time
	// ProgressEvery is how often a running refresh records its progress and
	// looks for a cancel request (default 2s).
	ProgressEvery time.Duration
}

// Refresher builds new generations of extracts: it streams the extract query
// from the source into a staging generation, validates it and promotes it
// atomically. A failed or cancelled refresh leaves the serving generation
// untouched.
type Refresher struct {
	deps RefresherDeps
	q    *queries.Queries
}

// NewRefresher returns a Refresher.
func NewRefresher(d RefresherDeps) *Refresher {
	if d.Now == nil {
		d.Now = time.Now
	}
	if d.ProgressEvery <= 0 {
		d.ProgressEvery = progressEvery
	}
	return &Refresher{deps: d, q: queries.New(d.DB)}
}

const (
	progressEvery    = 2 * time.Second
	stuckAfter       = 10 * time.Minute
	snoozeBusy       = 30 * time.Second
	maxBackoff       = 6 * time.Hour
	baseBackoff      = 5 * time.Minute
	maxJitter        = 2 * time.Minute
	defaultEstimate  = int64(16 << 20)
	maxStatusMessage = 200
)

// Run refreshes one extract. It returns nil when there is nothing to do or
// the refresh failed (the failure is recorded on the extract and retried on a
// backoff schedule), and a River snooze when the data source is busy.
func (r *Refresher) Run(ctx context.Context, id uuid.UUID) error {
	log := logging.FromContext(ctx)
	now := r.deps.Now()
	def, err := r.q.StartRefresh(ctx, queries.StartRefreshParams{ID: id, Now: now})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil // deleted, or already running
	}
	if err != nil {
		return err
	}
	release, ok, err := r.acquireSourceSlot(ctx, def.DataSourceID)
	if err != nil {
		_ = r.requeue(ctx, id)
		return err
	}
	if !ok {
		if err := r.requeue(ctx, id); err != nil {
			return err
		}
		return river.JobSnooze(snoozeBusy)
	}
	defer release()

	rctx, cancel := context.WithTimeout(ctx, r.deps.Config.Timeout)
	defer cancel()
	began := r.deps.Now()
	gen, rows, err := r.execute(rctx, def)
	// Record the outcome even when the job context ended.
	fctx := context.WithoutCancel(ctx)
	switch {
	case err == nil:
		recordRefresh(fctx, "success", began, r.deps.Now(), rows, gen.SizeBytes)
		return r.finishOK(fctx, def, gen, rows, began)
	case errors.Is(err, errCancelled):
		recordRefresh(fctx, "cancelled", began, r.deps.Now(), 0, 0)
		if err := r.q.FinishRefreshCancelled(fctx, id); err != nil {
			return err
		}
		return r.recordSystem(fctx, "extract.refresh.cancel", id, nil)
	case ctx.Err() != nil:
		// The process is shutting down: put the refresh back in the queue.
		_ = r.requeue(fctx, id)
		return ctx.Err()
	default:
		log.WarnContext(ctx, "extract refresh failed", "extract", id.String(), "error", logging.ErrorText(err))
		recordRefresh(fctx, "failed", began, r.deps.Now(), 0, 0)
		return r.finishFailed(fctx, def, err)
	}
}

func (r *Refresher) requeue(ctx context.Context, id uuid.UUID) error {
	return r.q.RequeueRefresh(context.WithoutCancel(ctx), id)
}

func (r *Refresher) recordSystem(ctx context.Context, action string, id uuid.UUID, details map[string]any) error {
	return r.deps.Audit.Record(ctx, audit.Event{
		Actor: audit.Actor{Type: audit.ActorSystem}, Action: action,
		Target: audit.Target{Type: "extract", ID: id.String()}, Outcome: audit.Success, Details: details,
	})
}

// acquireSourceSlot takes one of MaxConcurrentPerSource session-level
// advisory locks for the data source, shared by every process. The lock is
// released with the returned function, or when the connection ends.
func (r *Refresher) acquireSourceSlot(ctx context.Context, source uuid.UUID) (func(), bool, error) {
	conn, err := r.deps.DB.Acquire(ctx)
	if err != nil {
		return nil, false, err
	}
	n := max(r.deps.Config.MaxConcurrentPerSource, 1)
	for slot := range n {
		var got bool
		if err := conn.QueryRow(ctx, "SELECT pg_try_advisory_lock(hashtext($1), $2)", "kpivia.extract.source."+source.String(), slot).Scan(&got); err != nil {
			conn.Release()
			return nil, false, err
		}
		if got {
			return func() {
				_, _ = conn.Exec(context.WithoutCancel(ctx), "SELECT pg_advisory_unlock(hashtext($1), $2)", "kpivia.extract.source."+source.String(), slot)
				conn.Release()
			}, true, nil
		}
	}
	conn.Release()
	return nil, false, nil
}

// errNeedFull aborts an incremental build that cannot continue; the refresh
// is redone as a full load.
var errNeedFull = errors.New("an incremental refresh is not possible")

func (r *Refresher) execute(ctx context.Context, def queries.ExtractDefinition) (store.Generation, int64, error) {
	prev, err := r.serving(ctx, def.ID)
	if err != nil {
		return store.Generation{}, 0, err
	}
	src, closeSrc, err := r.deps.Sources.Open(ctx, def.DataSourceID)
	if err != nil {
		return store.Generation{}, 0, fmt.Errorf("open data source: %w", err)
	}
	defer closeSrc()
	cols, left, err := r.columns(ctx, def, src)
	if err != nil {
		return store.Generation{}, 0, err
	}
	sql, err := r.extractQuery(ctx, def, src.Info(), cols, nil)
	if err != nil {
		return store.Generation{}, 0, err
	}
	b := &build{def: def, src: src, sql: sql, cols: cols, prev: prev, hash: definitionHash(def, sql)}
	b.want = def.Columns
	if len(cols) > 0 {
		b.want = cols
	}
	b.inc, b.reason = r.incrementalBase(ctx, def, prev, b.hash)
	var gen store.Generation
	var rows int64
	if b.inc != nil {
		gen, rows, err = r.build(ctx, b)
		if errors.Is(err, errNeedFull) {
			b.inc, b.reason = nil, err.Error()
			gen, rows, err = r.build(ctx, b)
		}
	} else {
		gen, rows, err = r.build(ctx, b)
	}
	if err != nil {
		return store.Generation{}, 0, err
	}
	if len(left) > 0 {
		// Which policy-denied columns were left out is part of the audit trail.
		_ = r.recordSystem(context.WithoutCancel(ctx), "extract.refresh.columns_excluded", def.ID, map[string]any{"columns": left, "generation_id": gen.ID.String()})
	}
	if def.Strategy != StrategyFull && b.inc == nil && b.reason != "" {
		_ = r.recordSystem(context.WithoutCancel(ctx), "extract.refresh.full_forced", def.ID, map[string]any{"reason": b.reason, "generation_id": gen.ID.String()})
	}
	return gen, rows, nil
}

// build is one attempt to make a generation: a delta on the serving one when
// b.inc is set, otherwise a full load.
type build struct {
	def    queries.ExtractDefinition
	src    *datasource.Source
	sql    string
	cols   []string
	want   []string
	prev   *Serving
	hash   string
	inc    *store.Generation // the serving generation to extend, or nil
	reason string            // why an incremental strategy ran a full load
}

// definitionHash fingerprints what a generation holds: the extraction query
// and the columns the strategy depends on. Settings that only change timing
// (lookback, periodic full refresh) are left out.
func definitionHash(def queries.ExtractDefinition, sql string) string {
	var cfg StrategyConfig
	_ = json.Unmarshal(def.StrategyConfig, &cfg)
	keys := make([]string, len(cfg.KeyColumns))
	for i, k := range cfg.KeyColumns {
		keys[i] = strings.ToLower(k)
	}
	sum := sha256.Sum256([]byte(strings.Join([]string{sql, def.Strategy, strings.ToLower(cfg.WatermarkColumn), strings.Join(keys, ",")}, "\x00")))
	return hex.EncodeToString(sum[:])
}

// incrementalBase decides whether the refresh can extend the serving
// generation. When it cannot it says why (empty for a full strategy).
func (r *Refresher) incrementalBase(ctx context.Context, def queries.ExtractDefinition, prev *Serving, hash string) (*store.Generation, string) {
	if def.Strategy == StrategyFull {
		return nil, ""
	}
	switch {
	case prev == nil:
		return nil, "there is no serving generation yet"
	case def.EraseRequestedAt.Valid:
		return nil, "data was erased at the source"
	case def.ConsecutiveFailures >= 2:
		return nil, "incremental refreshes failed repeatedly"
	}
	gen, err := r.deps.Generations.Promoted(ctx, def.ID)
	if err != nil {
		return nil, "the serving generation could not be read"
	}
	if gen.DefinitionHash != hash || len(gen.Columns) == 0 {
		return nil, "the definition changed since the serving generation was built"
	}
	var cfg StrategyConfig
	_ = json.Unmarshal(def.StrategyConfig, &cfg)
	if every := time.Duration(cfg.FullRefreshEverySeconds) * time.Second; every > 0 {
		at, ok, err := r.deps.Generations.LastFullRefresh(ctx, def.ID)
		if err != nil || !ok || r.deps.Now().Sub(at) >= every {
			return nil, "the periodic full refresh is due"
		}
	}
	return &gen, ""
}

func (r *Refresher) build(ctx context.Context, b *build) (store.Generation, int64, error) {
	def := b.def
	estimate := defaultEstimate
	if b.prev != nil {
		estimate = b.prev.SizeBytes + b.prev.SizeBytes/5
	}
	if def.MaxBytes > 0 && estimate > def.MaxBytes {
		estimate = def.MaxBytes
	}
	var st *store.Staging
	var err error
	if b.inc != nil {
		st, err = r.deps.Generations.BeginFrom(ctx, def.ID, estimate, b.inc.ID)
	} else {
		st, err = r.deps.Generations.Begin(ctx, def.ID, estimate)
	}
	if err != nil {
		return store.Generation{}, 0, err
	}
	promoted := false
	defer func() {
		if !promoted {
			_ = st.Abort(context.WithoutCancel(ctx))
		}
	}()

	var rows int64
	var loaded []string
	if b.inc != nil {
		rows, loaded, err = r.loadDelta(ctx, b, st)
	} else {
		rows, loaded, err = r.loadFull(ctx, b, st)
	}
	if err != nil {
		return store.Generation{}, 0, err
	}
	if _, err := st.DB.ExecContext(ctx, "CHECKPOINT "+store.Alias); err != nil {
		return store.Generation{}, 0, fmt.Errorf("checkpoint: %w", err)
	}
	if def.MaxBytes > 0 {
		if size, err := st.Size(); err != nil || size > def.MaxBytes {
			if err == nil {
				err = errTooBig
			}
			return store.Generation{}, 0, err
		}
	}
	st.SetColumns(loaded)
	st.SetMeta(b.hash, b.inc == nil)
	gen, err := st.Promote(ctx, rows)
	if err != nil {
		promoted = true // Promote abandons the staging generation itself
		return store.Generation{}, 0, err
	}
	promoted = true
	return gen, rows, nil
}

func (r *Refresher) progress(ctx context.Context, def queries.ExtractDefinition, st *store.Staging) func(int64) error {
	last := time.Now()
	return func(n int64) error {
		if time.Since(last) < r.deps.ProgressEvery {
			return nil
		}
		last = time.Now()
		cancelled, err := r.q.UpdateProgress(ctx, queries.UpdateProgressParams{ID: def.ID, ProgressRows: n})
		if err != nil {
			return err
		}
		if cancelled {
			return errCancelled
		}
		if def.MaxBytes > 0 {
			if size, err := st.Size(); err == nil && size > def.MaxBytes*2 {
				return errTooBig // early exit; the exact check follows the checkpoint
			}
		}
		return nil
	}
}

func (r *Refresher) loadFull(ctx context.Context, b *build, st *store.Staging) (int64, []string, error) {
	def := b.def
	q := datasource.Query{SQL: b.sql, Bulk: true, Timeout: r.deps.Config.Timeout, BatchSize: 8192}
	if def.MaxRows > 0 {
		q.MaxRows = def.MaxRows + 1 // one more than allowed proves the limit was exceeded
	}
	rs, err := b.src.Query(ctx, q)
	if err != nil {
		return 0, nil, fmt.Errorf("query data source: %w", err)
	}
	defer rs.Close()
	rows, loaded, err := loadStream(ctx, st.DB, rs, loadOptions{
		MaxRows: def.MaxRows, RowsPerSecond: r.deps.Config.RowsPerSecond, OnBatch: r.progress(ctx, def, st),
	})
	if err != nil {
		return 0, nil, err
	}
	maxShrink := r.deps.Config.MaxShrinkPercent
	if def.EraseRequestedAt.Valid {
		maxShrink = 100 // erased rows are expected to be missing
	}
	if err := validate(b.want, loaded, rows, b.prev, maxShrink); err != nil {
		return 0, nil, err
	}
	return rows, loaded, nil
}

// loadDelta builds the generation from the serving one plus the rows past
// its watermark: appended for the append strategy, merged by key (with a
// lookback window) for upsert.
func (r *Refresher) loadDelta(ctx context.Context, b *build, st *store.Staging) (int64, []string, error) {
	def, prev := b.def, b.inc
	var cfg StrategyConfig
	_ = json.Unmarshal(def.StrategyConfig, &cfg)
	if !hasColumn(prev.Columns, cfg.WatermarkColumn) {
		return 0, nil, fmt.Errorf("%w: the watermark column %q is not extracted", errNeedFull, cfg.WatermarkColumn)
	}
	wm, err := watermark(ctx, st.DB, cfg.WatermarkColumn)
	if err != nil {
		return 0, nil, err
	}
	if wm == nil {
		return 0, nil, fmt.Errorf("%w: the serving generation has no watermark", errNeedFull)
	}
	df := &deltaFilter{Column: cfg.WatermarkColumn, Inclusive: def.Strategy == StrategyUpsert, Arg: wm}
	if def.Strategy == StrategyUpsert && cfg.LookbackSeconds > 0 {
		df.Arg = lookback(wm, time.Duration(cfg.LookbackSeconds)*time.Second)
	}
	sql, err := r.extractQuery(ctx, def, b.src.Info(), b.cols, df)
	if err != nil {
		return 0, nil, err
	}
	q := datasource.Query{SQL: sql, Args: []any{df.Arg}, Bulk: true, Timeout: r.deps.Config.Timeout, BatchSize: 8192}
	if def.MaxRows > 0 {
		q.MaxRows = def.MaxRows + 1
	}
	rs, err := b.src.Query(ctx, q)
	if err != nil {
		return 0, nil, fmt.Errorf("query data source: %w", err)
	}
	defer rs.Close()
	// A source whose columns changed gets a full load, never a delta.
	names := rs.Schema().Fields()
	if len(names) != len(prev.Columns) {
		return 0, nil, fmt.Errorf("%w: the source columns changed", errNeedFull)
	}
	for i, f := range names {
		if !strings.EqualFold(f.Name, prev.Columns[i]) {
			return 0, nil, fmt.Errorf("%w: the source columns changed", errNeedFull)
		}
	}
	data := store.Alias + ".main." + quoteDuck(TableName)
	old := store.PrevAlias + ".main." + quoteDuck(TableName)
	opts := loadOptions{MaxRows: def.MaxRows, RowsPerSecond: r.deps.Config.RowsPerSecond, OnBatch: r.progress(ctx, def, st)}
	if def.Strategy == StrategyAppend {
		if _, err := st.DB.ExecContext(ctx, "CREATE TABLE "+data+" AS SELECT * FROM "+old); err != nil {
			return 0, nil, fmt.Errorf("copy serving generation: %w", err)
		}
		opts.Existing = true
		if _, _, err := loadStream(ctx, st.DB, rs, opts); err != nil {
			return 0, nil, err
		}
	} else {
		for _, k := range cfg.KeyColumns {
			if !hasColumn(prev.Columns, k) {
				return 0, nil, fmt.Errorf("%w: the key column %q is not extracted", errNeedFull, k)
			}
		}
		delta := store.Alias + ".main.delta"
		opts.Table = "delta"
		if _, _, err := loadStream(ctx, st.DB, rs, opts); err != nil {
			return 0, nil, err
		}
		same := make([]string, len(cfg.KeyColumns))
		for i, k := range cfg.KeyColumns {
			same[i] = "d." + quoteDuck(k) + " IS NOT DISTINCT FROM p." + quoteDuck(k)
		}
		for _, stmt := range []string{
			"CREATE TABLE " + data + " AS SELECT p.* FROM " + old + " p WHERE NOT EXISTS (SELECT 1 FROM " + delta + " d WHERE " + strings.Join(same, " AND ") + ")",
			"INSERT INTO " + data + " SELECT * FROM " + delta,
			"DROP TABLE " + delta,
		} {
			if _, err := st.DB.ExecContext(ctx, stmt); err != nil {
				return 0, nil, fmt.Errorf("merge delta: %w", err)
			}
		}
	}
	var total int64
	if err := st.DB.QueryRowContext(ctx, "SELECT count(*) FROM "+data).Scan(&total); err != nil {
		return 0, nil, fmt.Errorf("count extract rows: %w", err)
	}
	if def.MaxRows > 0 && total > def.MaxRows {
		return 0, nil, ErrTooManyRows
	}
	return total, prev.Columns, nil
}

func hasColumn(cols []string, c string) bool {
	return slices.ContainsFunc(cols, func(x string) bool { return strings.EqualFold(x, c) })
}

// watermark returns the largest value of col in the serving generation and
// its DuckDB type. Only integers, dates and timestamps are monotonic enough.
func watermark(ctx context.Context, db *sql.DB, col string) (any, error) {
	var v any
	var typ string
	q := "SELECT max(" + quoteDuck(col) + "), typeof(max(" + quoteDuck(col) + ")) FROM " + store.PrevAlias + ".main." + quoteDuck(TableName)
	if err := db.QueryRowContext(ctx, q).Scan(&v, &typ); err != nil {
		return nil, fmt.Errorf("read watermark: %w", err)
	}
	switch typ {
	case "BIGINT", "DATE", "TIMESTAMP":
		return v, nil
	}
	return nil, fmt.Errorf("%w (it is %s)", errWatermark, typ)
}

// lookback moves a watermark back by d (by d seconds for integers).
func lookback(v any, d time.Duration) any {
	switch x := v.(type) {
	case time.Time:
		return x.Add(-d)
	case int64:
		return x - int64(d/time.Second)
	}
	return v
}

// validate checks the loaded copy before it replaces the serving one.
func validate(want, cols []string, rows int64, prev *Serving, maxShrinkPercent int) error {
	if len(want) > 0 {
		if len(cols) != len(want) {
			return errColumns
		}
		for i, c := range want {
			if !strings.EqualFold(c, cols[i]) {
				return errColumns
			}
		}
	}
	if prev != nil && prev.RowCount > 0 && maxShrinkPercent < 100 {
		if rows*100 < prev.RowCount*int64(100-maxShrinkPercent) {
			return errShrunk
		}
	}
	return nil
}

func (r *Refresher) serving(ctx context.Context, id uuid.UUID) (*Serving, error) {
	sv, err := r.q.ServingSummaries(ctx)
	if err != nil {
		return nil, err
	}
	for _, s := range sv {
		if s.ExtractID == id {
			return &Serving{GenerationID: s.GenerationID, SizeBytes: s.SizeBytes, RowCount: s.RowCount, RefreshedAt: s.PromotedAt.Time}, nil
		}
	}
	return nil, nil
}

// extractQuery builds the SELECT that reads the extract's source in the
// source's dialect, quoting every identifier through the dialect.
func (r *Refresher) extractQuery(ctx context.Context, def queries.ExtractDefinition, info datasource.Info, cols []string, df *deltaFilter) (string, error) {
	d, ok := dialect.ByName(info.Dialect)
	if !ok {
		return "", fmt.Errorf("no SQL dialect %q", info.Dialect)
	}
	quoteAll := func(parts ...string) (string, error) {
		var out []string
		for _, p := range parts {
			if p == "" {
				continue
			}
			q, err := d.QuoteIdent(p)
			if err != nil {
				return "", err
			}
			out = append(out, q)
		}
		return strings.Join(out, "."), nil
	}
	switch def.SourceKind {
	case SourceTable:
		from, err := quoteAll(def.SourceSchema, def.SourceTable)
		if err != nil {
			return "", err
		}
		list, err := columnList(quoteAll, cols)
		if err != nil {
			return "", err
		}
		sql := "SELECT " + list + " FROM " + from
		var conds []string
		if def.Filter != "" {
			conds = append(conds, "("+def.Filter+")")
		}
		if df != nil {
			c, err := df.cond(d, quoteAll)
			if err != nil {
				return "", err
			}
			conds = append(conds, c)
		}
		if len(conds) > 0 {
			sql += " WHERE " + strings.Join(conds, " AND ")
		}
		return sql, nil
	case SourceModel:
		if def.ModelID == nil || r.deps.Models == nil {
			return "", errors.New("model extracts need the semantic layer")
		}
		m, err := r.deps.Models(ctx, *def.ModelID)
		if err != nil {
			return "", fmt.Errorf("load model: %w", err)
		}
		list, err := columnList(quoteAll, cols)
		if err != nil {
			return "", err
		}
		if m.Table != nil {
			from, err := quoteAll(m.Table.Parts()...)
			if err != nil {
				return "", err
			}
			return withDelta(d, quoteAll, "SELECT "+list+" FROM "+from, df)
		}
		raw := strings.TrimRight(strings.TrimSpace(m.SQL), "; \n\t")
		alias, err := quoteAll("kpivia_model")
		if err != nil {
			return "", err
		}
		return withDelta(d, quoteAll, "SELECT "+list+" FROM ("+raw+") AS "+alias, df)
	}
	return "", errors.New("unknown extract source kind")
}

// deltaFilter restricts an extraction query to rows past a watermark.
type deltaFilter struct {
	Column string
	// Inclusive reads rows equal to the watermark too (upserts re-read a
	// lookback window; appends only read newer rows).
	Inclusive bool
	// Arg is the bound watermark value.
	Arg any
}

func (f *deltaFilter) cond(d semantic.Dialect, quote func(...string) (string, error)) (string, error) {
	col, err := quote(f.Column)
	if err != nil {
		return "", err
	}
	op := " > "
	if f.Inclusive {
		op = " >= "
	}
	return col + op + d.Placeholder(1), nil
}

// withDelta appends the delta condition to a statement without a WHERE.
func withDelta(d semantic.Dialect, quote func(...string) (string, error), sql string, f *deltaFilter) (string, error) {
	if f == nil {
		return sql, nil
	}
	c, err := f.cond(d, quote)
	if err != nil {
		return "", err
	}
	return sql + " WHERE " + c, nil
}

// columnList quotes an explicit column list, or returns * for none.
func columnList(quote func(...string) (string, error), cols []string) (string, error) {
	if len(cols) == 0 {
		return "*", nil
	}
	qs := make([]string, len(cols))
	for i, c := range cols {
		q, err := quote(c)
		if err != nil {
			return "", err
		}
		qs[i] = q
	}
	return strings.Join(qs, ", "), nil
}

// SourceRef identifies what an extract reads.
type SourceRef struct {
	Kind    string
	Schema  string
	Table   string
	ModelID *uuid.UUID
}

// columns returns the columns to extract, or nil for all of them, leaving out
// the columns policies deny to everyone. It reports the columns it left out.
func (r *Refresher) columns(ctx context.Context, def queries.ExtractDefinition, src *datasource.Source) (cols, left []string, err error) {
	var denied []string
	if r.deps.Protected != nil {
		denied, err = r.deps.Protected(ctx, SourceRef{Kind: def.SourceKind, Schema: def.SourceSchema, Table: def.SourceTable, ModelID: def.ModelID})
		if err != nil {
			return nil, nil, fmt.Errorf("load column policies: %w", err)
		}
	}
	isDenied := func(c string) bool {
		return slices.ContainsFunc(denied, func(d string) bool { return strings.EqualFold(d, c) })
	}
	if len(def.Columns) > 0 {
		for _, c := range def.Columns {
			if isDenied(c) {
				left = append(left, c)
			} else {
				cols = append(cols, c)
			}
		}
		if len(cols) == 0 {
			return nil, nil, errors.New("every selected column is denied to everyone by a column policy")
		}
		return cols, left, nil
	}
	if len(denied) == 0 {
		return nil, nil, nil
	}
	// Ask the source for the column names: a one-row probe, nothing is kept.
	info := src.Info()
	probe, err := r.extractQuery(ctx, def, info, nil, nil)
	if err != nil {
		return nil, nil, err
	}
	rs, err := src.Query(ctx, datasource.Query{SQL: probe, MaxRows: 1, Bulk: true, Timeout: r.deps.Config.Timeout})
	if err != nil {
		return nil, nil, fmt.Errorf("read column names: %w", err)
	}
	defer rs.Close()
	for _, f := range rs.Schema().Fields() {
		if isDenied(f.Name) {
			left = append(left, f.Name)
		} else {
			cols = append(cols, f.Name)
		}
	}
	if len(cols) == 0 {
		return nil, nil, errors.New("every column is denied to everyone by a column policy")
	}
	if len(left) == 0 {
		return nil, nil, nil
	}
	return cols, left, nil
}

// NextRun returns the next scheduled refresh after t, spread by a small
// per-extract jitter so extracts on one schedule do not start together.
func NextRun(id uuid.UUID, cron, tz string, t time.Time) (time.Time, error) {
	next, err := schedule.Next(cron, tz, t)
	if err != nil {
		return time.Time{}, err
	}
	frac := float64(uint16(id[14])<<8|uint16(id[15])) / 65535
	return next.Add(time.Duration(frac * float64(maxJitter))), nil
}

func backoff(failures int) time.Duration {
	d := baseBackoff
	for i := 1; i < failures && d < maxBackoff; i++ {
		d *= 2
	}
	return min(d, maxBackoff)
}

func (r *Refresher) finishOK(ctx context.Context, def queries.ExtractDefinition, gen store.Generation, rows int64, began time.Time) error {
	now := r.deps.Now()
	var next *time.Time
	if def.Enabled {
		n, err := NextRun(def.ID, def.Cron, def.Timezone, now)
		if err == nil {
			next = &n
		}
	}
	if _, err := r.q.FinishRefreshOK(ctx, queries.FinishRefreshOKParams{ID: def.ID, Now: now, NextRefreshAt: ts(next)}); err != nil {
		return err
	}
	if err := r.recordSystem(ctx, "extract.refresh.success", def.ID, map[string]any{"generation_id": gen.ID.String(), "rows": rows, "bytes": gen.SizeBytes}); err != nil {
		return err
	}
	return r.completeErasure(ctx, def.ID, began)
}

// completeErasure finishes an erasure request: when the refresh that just
// promoted began after the request, the previous generations (which still
// hold the erased data) are destroyed now, without the grace period. A
// request that arrived during the refresh stays pending and queues another.
func (r *Refresher) completeErasure(ctx context.Context, id uuid.UUID, began time.Time) error {
	_, err := r.q.ClearEraseIfFresh(ctx, queries.ClearEraseIfFreshParams{ID: id, Began: began})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		pending, err := r.q.ErasePending(ctx, id)
		if err != nil || !pending {
			return err
		}
		_, err = r.q.RequestRefresh(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		return err
	case err != nil:
		return err
	}
	n, err := r.deps.Generations.DestroyRetired(ctx, id)
	if err != nil {
		return err
	}
	return r.recordSystem(ctx, "extract.erase.complete", id, map[string]any{"destroyed_generations": n})
}

func (r *Refresher) finishFailed(ctx context.Context, def queries.ExtractDefinition, cause error) error {
	next := r.deps.Now().Add(backoff(int(def.ConsecutiveFailures) + 1))
	msg := safeMessage(cause)
	if _, err := r.q.FinishRefreshFailed(ctx, queries.FinishRefreshFailedParams{ID: def.ID, LastError: msg, NextRefreshAt: ts(&next)}); err != nil {
		return err
	}
	e := audit.Event{
		Actor: audit.Actor{Type: audit.ActorSystem}, Action: "extract.refresh.fail",
		Target: audit.Target{Type: "extract", ID: def.ID.String()}, Outcome: audit.Failure,
		Details: map[string]any{"reason": msg, "consecutive_failures": def.ConsecutiveFailures + 1},
	}
	return r.deps.Audit.Record(ctx, e)
}

// safeMessage maps a failure to a short message that reveals nothing about
// the source's data or credentials.
func safeMessage(err error) string {
	switch {
	case errors.Is(err, store.ErrQuota):
		return "The extract does not fit the storage quota."
	case errors.Is(err, store.ErrDiskFull):
		return "There is not enough free disk space for the extract."
	case errors.Is(err, store.ErrUnavailable):
		return "Extracts are not available in this build."
	case errors.Is(err, ErrTooManyRows):
		return "The source has more rows than the extract's row limit."
	case errors.Is(err, errTooBig):
		return "The extract is larger than its byte limit."
	case errors.Is(err, errShrunk):
		return "The new copy has far fewer rows than the serving one, so it was not used. Check the source and the extract's filter, then refresh again."
	case errors.Is(err, errColumns):
		return "The source columns no longer match the extract's column list."
	case errors.Is(err, errWatermark):
		return "The watermark column must be an integer, a date or a timestamp."
	case errors.Is(err, datasource.ErrTimeout), errors.Is(err, context.DeadlineExceeded):
		return "The refresh took longer than the allowed time."
	case errors.Is(err, datasource.ErrBusy):
		return "The data source was busy."
	}
	return "The refresh failed; ask an administrator to check the server log."
}

// Tick enqueues refreshes of extracts that are due, moves due extracts that
// are outside their maintenance window to its next start, re-enqueues
// refreshes whose job went missing, and fails refreshes whose worker died.
func (r *Refresher) Tick(ctx context.Context, enq Enqueuer) (int, error) {
	n := 0
	now := r.deps.Now()
	if _, err := r.q.RecoverStuckRefreshes(ctx, queries.RecoverStuckRefreshesParams{RetryAt: now.Add(baseBackoff), StaleBefore: now.Add(-stuckAfter)}); err != nil {
		return 0, err
	}
	err := pgx.BeginFunc(ctx, r.deps.DB, func(tx pgx.Tx) error {
		q := r.q.WithTx(tx)
		due, err := q.ClaimDueExtracts(ctx, queries.ClaimDueExtractsParams{Now: now, MaxRows: 100})
		if err != nil {
			return err
		}
		for _, d := range due {
			if d.WindowStart != "" {
				if ok, start := inWindow(now, d.Timezone, d.WindowStart, d.WindowEnd); !ok {
					if err := q.RescheduleExtract(ctx, queries.RescheduleExtractParams{ID: d.ID, NextRefreshAt: ts(&start)}); err != nil {
						return err
					}
					continue
				}
			}
			if err := q.QueueExtract(ctx, queries.QueueExtractParams{ID: d.ID, Now: now}); err != nil {
				return err
			}
			if _, err := enq.InsertTx(ctx, tx, RefreshArgs{ExtractID: d.ID}, nil); err != nil {
				return err
			}
			n++
		}
		staleBefore := now.Add(-stuckAfter)
		stale, err := q.ListStaleQueued(ctx, ts(&staleBefore))
		if err != nil {
			return err
		}
		for _, d := range stale {
			if _, err := enq.InsertTx(ctx, tx, RefreshArgs{ExtractID: d.ID}, nil); err != nil {
				return err
			}
		}
		return nil
	})
	return n, err
}

// inWindow reports whether t is inside the daily window [start, end) of
// local times in tz (the window may wrap midnight) and, when it is not, when
// the window next opens.
func inWindow(t time.Time, tz, start, end string) (bool, time.Time) {
	loc, err := time.LoadLocation(tz)
	if err != nil {
		return true, time.Time{}
	}
	lt := t.In(loc)
	parse := func(hhmm string) int {
		var h, m int
		_, _ = fmt.Sscanf(hhmm, "%d:%d", &h, &m)
		return h*60 + m
	}
	s, e, cur := parse(start), parse(end), lt.Hour()*60+lt.Minute()
	in := cur >= s && cur < e
	if s > e { // wraps midnight
		in = cur >= s || cur < e
	}
	if in || s == e {
		return true, time.Time{}
	}
	open := time.Date(lt.Year(), lt.Month(), lt.Day(), s/60, s%60, 0, 0, loc)
	if !open.After(lt) {
		open = open.AddDate(0, 0, 1)
	}
	return false, open.UTC()
}

// EnforceRetention applies the retention limits: an extract nobody used for
// its idle retention is emptied and paused, and a generation older than the
// absolute limit is retired (a refresh then makes a new one). Retired
// generations are destroyed by Sweep after the grace period.
func (r *Refresher) EnforceRetention(ctx context.Context) error {
	now := r.deps.Now()
	var errs []error
	idle, err := r.q.ListIdleServing(ctx, now)
	if err != nil {
		return err
	}
	for _, d := range idle {
		if err := r.deps.Generations.Retire(ctx, d.ID); err != nil {
			errs = append(errs, err)
			continue
		}
		msg := fmt.Sprintf("paused after %d days without use", d.IdleRetentionDays)
		if err := r.q.DisableDefinition(ctx, queries.DisableDefinitionParams{ID: d.ID, LastError: msg}); err != nil {
			errs = append(errs, err)
			continue
		}
		errs = append(errs, r.recordSystem(ctx, "extract.retention.idle", d.ID, map[string]any{"idle_days": d.IdleRetentionDays}))
	}
	if r.deps.Config.MaxAge > 0 {
		old, err := r.q.ListExpiredServing(ctx, now.Add(-r.deps.Config.MaxAge))
		if err != nil {
			return errors.Join(append(errs, err)...)
		}
		for _, id := range old {
			if err := r.deps.Generations.Retire(ctx, id); err != nil {
				errs = append(errs, err)
				continue
			}
			errs = append(errs, r.recordSystem(ctx, "extract.retention.expired", id, map[string]any{"max_age": r.deps.Config.MaxAge.String()}))
		}
	}
	return errors.Join(errs...)
}
