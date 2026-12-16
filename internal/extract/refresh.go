package extract

import (
	"context"
	"errors"
	"fmt"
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
}

// RefresherDeps are the pipeline's collaborators.
type RefresherDeps struct {
	DB          *pgxpool.Pool
	Audit       audit.Recorder
	Sources     SourceOpener
	Models      ModelLoader
	Generations Generations
	Config      RefreshConfig
	Now         func() time.Time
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
	gen, rows, err := r.execute(rctx, def)
	// Record the outcome even when the job context ended.
	fctx := context.WithoutCancel(ctx)
	switch {
	case err == nil:
		return r.finishOK(fctx, def, gen, rows)
	case errors.Is(err, errCancelled):
		if err := r.q.FinishRefreshCancelled(fctx, id); err != nil {
			return err
		}
		return r.recordSystem(fctx, "extract.refresh.cancel", id, nil)
	case ctx.Err() != nil:
		// The process is shutting down: put the refresh back in the queue.
		_ = r.requeue(fctx, id)
		return ctx.Err()
	default:
		log.WarnContext(ctx, "extract refresh failed", "extract", id.String(), "error", err)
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
	sql, err := r.extractQuery(ctx, def, src.Info())
	if err != nil {
		return store.Generation{}, 0, err
	}

	estimate := defaultEstimate
	if prev != nil {
		estimate = prev.SizeBytes + prev.SizeBytes/5
	}
	if def.MaxBytes > 0 && estimate > def.MaxBytes {
		estimate = def.MaxBytes
	}
	st, err := r.deps.Generations.Begin(ctx, def.ID, estimate)
	if err != nil {
		return store.Generation{}, 0, err
	}
	promoted := false
	defer func() {
		if !promoted {
			_ = st.Abort(context.WithoutCancel(ctx))
		}
	}()

	q := datasource.Query{SQL: sql, Bulk: true, Timeout: r.deps.Config.Timeout, BatchSize: 8192}
	if def.MaxRows > 0 {
		q.MaxRows = def.MaxRows + 1 // one more than allowed proves the limit was exceeded
	}
	rs, err := src.Query(ctx, q)
	if err != nil {
		return store.Generation{}, 0, fmt.Errorf("query data source: %w", err)
	}
	defer rs.Close()

	last := time.Now()
	rows, cols, err := loadStream(ctx, st.DB, rs, loadOptions{
		MaxRows: def.MaxRows, RowsPerSecond: r.deps.Config.RowsPerSecond,
		OnBatch: func(n int64) error {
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
		},
	})
	if err != nil {
		return store.Generation{}, 0, err
	}
	if err := validate(def, cols, rows, prev, r.deps.Config.MaxShrinkPercent); err != nil {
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
	gen, err := st.Promote(ctx, rows)
	if err != nil {
		promoted = true // Promote abandons the staging generation itself
		return store.Generation{}, 0, err
	}
	promoted = true
	return gen, rows, nil
}

// validate checks the loaded copy before it replaces the serving one.
func validate(def queries.ExtractDefinition, cols []string, rows int64, prev *Serving, maxShrinkPercent int) error {
	if len(def.Columns) > 0 {
		if len(cols) != len(def.Columns) {
			return errColumns
		}
		for i, c := range def.Columns {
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
func (r *Refresher) extractQuery(ctx context.Context, def queries.ExtractDefinition, info datasource.Info) (string, error) {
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
		list := "*"
		if len(def.Columns) > 0 {
			qs := make([]string, len(def.Columns))
			for i, c := range def.Columns {
				if qs[i], err = quoteAll(c); err != nil {
					return "", err
				}
			}
			list = strings.Join(qs, ", ")
		}
		sql := "SELECT " + list + " FROM " + from
		if def.Filter != "" {
			sql += " WHERE (" + def.Filter + ")"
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
		if m.Table != nil {
			from, err := quoteAll(m.Table.Parts()...)
			if err != nil {
				return "", err
			}
			return "SELECT * FROM " + from, nil
		}
		raw := strings.TrimRight(strings.TrimSpace(m.SQL), "; \n\t")
		alias, err := quoteAll("kpivia_model")
		if err != nil {
			return "", err
		}
		return "SELECT * FROM (" + raw + ") AS " + alias, nil
	}
	return "", errors.New("unknown extract source kind")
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

func (r *Refresher) finishOK(ctx context.Context, def queries.ExtractDefinition, gen store.Generation, rows int64) error {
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
	return r.recordSystem(ctx, "extract.refresh.success", def.ID, map[string]any{"generation_id": gen.ID.String(), "rows": rows, "bytes": gen.SizeBytes})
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
