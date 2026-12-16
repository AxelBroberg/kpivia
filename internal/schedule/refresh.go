// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package schedule

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/riverqueue/river"

	"github.com/AxelBroberg/kpivia/internal/audit"
	"github.com/AxelBroberg/kpivia/internal/authz"
	"github.com/AxelBroberg/kpivia/internal/content"
	"github.com/AxelBroberg/kpivia/internal/platform/jobs"
	"github.com/AxelBroberg/kpivia/internal/platform/logging"
	"github.com/AxelBroberg/kpivia/internal/schedule/queries"
)

// Refresh job kinds.
const (
	RefreshCacheWarm   = "cache_warm"
	RefreshMaterialise = "materialise"
)

// MaterialiseMaxRows bounds a materialised result; larger ones fail rather
// than load a partial table.
const MaterialiseMaxRows = 1_000_000

// Materialiser loads a CSV into a table of an uploads data source, replacing
// its contents. The subject in ctx is the job owner.
type Materialiser interface {
	Materialise(ctx context.Context, source uuid.UUID, table string, retentionDays int, csv []byte) error
}

var tableRE = regexp.MustCompile(`^[a-z_][a-z0-9_]{0,62}$`)

// RefreshInput creates or replaces a refresh job.
type RefreshInput struct {
	Name     string
	Kind     string
	TargetID uuid.UUID
	Cron     string
	Timezone string
	Enabled  bool
	// cache_warm
	WarmUserIDs     []uuid.UUID
	CacheTTLMinutes int
	// materialise
	DestSourceID  *uuid.UUID
	DestTable     string
	RetentionDays int
}

// RefreshJob is a stored refresh job.
type RefreshJob struct {
	ID              uuid.UUID
	OwnerID         uuid.UUID
	Name            string
	Kind            string
	TargetID        uuid.UUID
	Cron            string
	Timezone        string
	Enabled         bool
	WarmUserIDs     []uuid.UUID
	CacheTTLMinutes int
	DestSourceID    *uuid.UUID
	DestTable       string
	RetentionDays   int
	NextRunAt       *time.Time
	LastRunAt       *time.Time
	LastStatus      string
	LastDetail      string
	LastRows        *int64
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

func toRefresh(r queries.RefreshJob) RefreshJob {
	return RefreshJob{
		ID: r.ID, OwnerID: r.OwnerID, Name: r.Name, Kind: r.Kind, TargetID: r.TargetID, Cron: r.Cron, Timezone: r.Timezone,
		Enabled: r.Enabled, WarmUserIDs: r.WarmUserIds, CacheTTLMinutes: int(r.CacheTtlMinutes), DestSourceID: r.DestSourceID,
		DestTable: r.DestTable, RetentionDays: int(r.RetentionDays), NextRunAt: ptrTime(r.NextRunAt), LastRunAt: ptrTime(r.LastRunAt),
		LastStatus: r.LastStatus, LastDetail: r.LastDetail, LastRows: r.LastRows, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
	}
}

func (s *Service) validateRefresh(ctx context.Context, in *RefreshInput, kind string) (*time.Time, error) {
	in.Name = strings.TrimSpace(in.Name)
	if n := len([]rune(in.Name)); n < 1 || n > MaxNameLen {
		return nil, fmt.Errorf("%w: name must have 1 to %d characters", ErrInvalid, MaxNameLen)
	}
	switch kind {
	case RefreshCacheWarm:
		if n := len(in.WarmUserIDs); n < 1 || n > 50 {
			return nil, fmt.Errorf("%w: between 1 and 50 users to warm the cache for are required", ErrInvalid)
		}
		if in.CacheTTLMinutes < 0 || in.CacheTTLMinutes > 1440 {
			return nil, fmt.Errorf("%w: cache lifetime must be between 0 and 1440 minutes", ErrInvalid)
		}
		for _, u := range in.WarmUserIDs {
			if ref, err := s.deps.Directory.User(ctx, u); err != nil || !ref.Active {
				return nil, fmt.Errorf("%w: user not found", ErrInvalid)
			}
		}
	case RefreshMaterialise:
		if in.DestSourceID == nil || !tableRE.MatchString(in.DestTable) {
			return nil, fmt.Errorf("%w: materialising needs an uploads data source and a table name (lowercase letters, digits, underscores)", ErrInvalid)
		}
		if in.RetentionDays < 0 || in.RetentionDays > 3650 {
			return nil, fmt.Errorf("%w: retention must be between 0 and 3650 days", ErrInvalid)
		}
		if err := s.deps.Checker.Require(ctx, authz.DataSourcesManage); err != nil {
			return nil, err
		}
	default:
		return nil, fmt.Errorf("%w: kind must be cache_warm or materialise", ErrInvalid)
	}
	if _, err := s.deps.Content.GetItem(ctx, content.KindQuestion, in.TargetID); err != nil {
		if errors.Is(err, content.ErrNotFound) {
			return nil, fmt.Errorf("%w: question not found", ErrInvalid)
		}
		return nil, err
	}
	next, err := Next(in.Cron, in.Timezone, s.deps.Now())
	if err != nil || !in.Enabled {
		return nil, err
	}
	return &next, nil
}

func refreshParams(in RefreshInput) (warm []uuid.UUID, ttl, ret int32) {
	warm = in.WarmUserIDs
	if warm == nil {
		warm = []uuid.UUID{}
	}
	return warm, int32(in.CacheTTLMinutes), int32(in.RetentionDays) //nolint:gosec // validated ranges
}

// CreateRefresh adds a refresh job. Needs schedules.admin.
func (s *Service) CreateRefresh(ctx context.Context, in RefreshInput) (RefreshJob, error) {
	if err := s.requireAdmin(ctx); err != nil {
		return RefreshJob{}, err
	}
	me, _ := s.deps.Subject(ctx)
	next, err := s.validateRefresh(ctx, &in, in.Kind)
	if err != nil {
		return RefreshJob{}, err
	}
	id := uuid.Must(uuid.NewV7())
	warm, ttl, ret := refreshParams(in)
	var out RefreshJob
	err = pgx.BeginFunc(ctx, s.deps.DB, func(tx pgx.Tx) error {
		row, err := s.q.WithTx(tx).InsertRefreshJob(ctx, queries.InsertRefreshJobParams{
			ID: id, OwnerID: me.UserID, Name: in.Name, Kind: in.Kind, TargetKind: TargetQuestion, TargetID: in.TargetID,
			Cron: in.Cron, Timezone: in.Timezone, Enabled: in.Enabled, WarmUserIds: warm, CacheTtlMinutes: ttl,
			DestSourceID: in.DestSourceID, DestTable: in.DestTable, RetentionDays: ret, NextRunAt: tsOf(next),
		})
		if err != nil {
			return err
		}
		out = toRefresh(row)
		return s.record(ctx, tx, s.actor(ctx), "refresh.create", "refresh_job", id, map[string]any{"kind": in.Kind, "target": in.TargetID.String()})
	})
	return out, err
}

func (s *Service) loadRefresh(ctx context.Context, id uuid.UUID) (queries.RefreshJob, error) {
	if err := s.requireAdmin(ctx); err != nil {
		return queries.RefreshJob{}, err
	}
	row, err := s.q.GetRefreshJob(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return row, ErrNotFound
	}
	return row, err
}

// GetRefresh returns one job.
func (s *Service) GetRefresh(ctx context.Context, id uuid.UUID) (RefreshJob, error) {
	row, err := s.loadRefresh(ctx, id)
	return toRefresh(row), err
}

// ListRefresh returns all jobs.
func (s *Service) ListRefresh(ctx context.Context) ([]RefreshJob, error) {
	if err := s.requireAdmin(ctx); err != nil {
		return nil, err
	}
	rows, err := s.q.ListRefreshJobs(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]RefreshJob, len(rows))
	for i, r := range rows {
		out[i] = toRefresh(r)
	}
	return out, nil
}

// UpdateRefresh replaces a job's settings; its kind and target stay.
func (s *Service) UpdateRefresh(ctx context.Context, id uuid.UUID, in RefreshInput) (RefreshJob, error) {
	cur, err := s.loadRefresh(ctx, id)
	if err != nil {
		return RefreshJob{}, err
	}
	in.Kind, in.TargetID = cur.Kind, cur.TargetID
	next, err := s.validateRefresh(ctx, &in, cur.Kind)
	if err != nil {
		return RefreshJob{}, err
	}
	warm, ttl, ret := refreshParams(in)
	var out RefreshJob
	err = pgx.BeginFunc(ctx, s.deps.DB, func(tx pgx.Tx) error {
		row, err := s.q.WithTx(tx).UpdateRefreshJob(ctx, queries.UpdateRefreshJobParams{
			ID: id, Name: in.Name, Cron: in.Cron, Timezone: in.Timezone, Enabled: in.Enabled, WarmUserIds: warm,
			CacheTtlMinutes: ttl, DestSourceID: in.DestSourceID, DestTable: in.DestTable, RetentionDays: ret, NextRunAt: tsOf(next),
		})
		if err != nil {
			return err
		}
		out = toRefresh(row)
		return s.record(ctx, tx, s.actor(ctx), "refresh.update", "refresh_job", id, map[string]any{"enabled": in.Enabled})
	})
	return out, err
}

// DeleteRefresh removes a job. A materialised table stays until its retention
// ends or an administrator drops it.
func (s *Service) DeleteRefresh(ctx context.Context, id uuid.UUID) error {
	if _, err := s.loadRefresh(ctx, id); err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, s.deps.DB, func(tx pgx.Tx) error {
		if _, err := s.q.WithTx(tx).DeleteRefreshJob(ctx, id); err != nil {
			return err
		}
		return s.record(ctx, tx, s.actor(ctx), "refresh.delete", "refresh_job", id, nil)
	})
}

// RefreshArgs runs one refresh job. It carries an ID only.
type RefreshArgs struct {
	JobID uuid.UUID `json:"job_id"`
}

// Kind implements river.JobArgs.
func (RefreshArgs) Kind() string { return "refresh.run" }

// InsertOpts collapses duplicate pending runs of a job.
func (RefreshArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{MaxAttempts: 2, UniqueOpts: river.UniqueOpts{ByArgs: true}}
}

// RefreshTickArgs is the periodic job that enqueues due refresh jobs.
type RefreshTickArgs struct{}

// Kind implements river.JobArgs.
func (RefreshTickArgs) Kind() string { return "refresh.tick" }

// RegisterRefresh adds the refresh workers and periodic tick to reg.
func RegisterRefresh(reg *jobs.Registry, s *Service) {
	jobs.Register(reg, &refreshTickWorker{svc: s})
	jobs.Register(reg, &refreshWorker{svc: s})
	reg.Periodic(TickInterval, func() river.JobArgs { return RefreshTickArgs{} }, true)
}

type refreshTickWorker struct {
	river.WorkerDefaults[RefreshTickArgs]
	svc *Service
}

func (w *refreshTickWorker) Work(ctx context.Context, _ *river.Job[RefreshTickArgs]) error {
	_, err := w.svc.TickRefresh(ctx)
	return err
}

type refreshWorker struct {
	river.WorkerDefaults[RefreshArgs]
	svc *Service
}

func (w *refreshWorker) Timeout(*river.Job[RefreshArgs]) time.Duration { return 30 * time.Minute }

func (w *refreshWorker) Work(ctx context.Context, j *river.Job[RefreshArgs]) error {
	return w.svc.ExecuteRefresh(ctx, j.Args.JobID)
}

// TickRefresh enqueues due refresh jobs and advances their schedules.
func (s *Service) TickRefresh(ctx context.Context) (int, error) {
	n := 0
	err := pgx.BeginFunc(ctx, s.deps.DB, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		now := s.deps.Now()
		due, err := q.ClaimDueRefreshJobs(ctx, queries.ClaimDueRefreshJobsParams{Now: now, MaxRows: tickBatch})
		if err != nil || len(due) == 0 {
			return err
		}
		enq := s.jobs
		if enq == nil {
			rc, err := river.ClientFromContextSafely[pgx.Tx](ctx)
			if err != nil {
				return err
			}
			enq = riverEnqueuer{rc}
		}
		for _, d := range due {
			next, nerr := Next(d.Cron, d.Timezone, now)
			var np *time.Time
			if nerr == nil {
				np = &next
			} else {
				logging.FromContext(ctx).WarnContext(ctx, "refresh schedule is invalid; it will not run again", "job", d.ID.String())
			}
			if err := q.AdvanceRefreshJob(ctx, queries.AdvanceRefreshJobParams{ID: d.ID, NextRunAt: tsOf(np), LastRunAt: now}); err != nil {
				return err
			}
			if nerr != nil {
				continue
			}
			if _, err := enq.InsertTx(ctx, tx, RefreshArgs{JobID: d.ID}, nil); err != nil {
				return err
			}
			n++
		}
		return nil
	})
	return n, err
}

// RefreshNow queues an immediate run.
func (s *Service) RefreshNow(ctx context.Context, id uuid.UUID) error {
	if _, err := s.loadRefresh(ctx, id); err != nil {
		return err
	}
	if s.jobs == nil {
		return errors.New("schedule: job queue unavailable")
	}
	if _, err := s.jobs.Insert(ctx, RefreshArgs{JobID: id}, nil); err != nil {
		return err
	}
	return s.record(ctx, nil, s.actor(ctx), "refresh.run", "refresh_job", id, map[string]any{"trigger": "manual"})
}

// ExecuteRefresh runs a refresh job.
func (s *Service) ExecuteRefresh(ctx context.Context, id uuid.UUID) error {
	j, err := s.q.GetRefreshJob(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	var (
		status, detail string
		rows           *int64
	)
	switch j.Kind {
	case RefreshCacheWarm:
		status, detail = s.warm(ctx, j)
	case RefreshMaterialise:
		status, detail, rows = s.materialise(ctx, j)
	}
	if err := s.q.FinishRefreshJob(ctx, queries.FinishRefreshJobParams{ID: id, LastStatus: status, LastDetail: detail, LastRows: rows, LastRunAt: tsOfTime(s.deps.Now())}); err != nil {
		return err
	}
	out := audit.Success
	if status == "failed" {
		out = audit.Failure
	}
	_ = s.deps.Audit.Record(ctx, audit.Event{
		Actor: audit.Actor{Type: audit.ActorSystem}, Action: "refresh.complete", Target: audit.Target{Type: "refresh_job", ID: id.String()},
		Outcome: out, Details: map[string]any{"kind": j.Kind, "status": status, "detail": detail},
	})
	return nil
}

// warm refreshes the cached result for each listed user, as that user, so
// the cache never holds something they could not have fetched themselves.
func (s *Service) warm(ctx context.Context, j queries.RefreshJob) (status, detail string) {
	w, ok := s.deps.Runner.(Warmer)
	if !ok {
		return "failed", reasonUnsupported
	}
	ttl := time.Duration(j.CacheTtlMinutes) * time.Minute
	var okN, skipped, failed int
	for _, uid := range j.WarmUserIds {
		u, err := s.deps.Directory.User(ctx, uid)
		if err != nil || !u.Active {
			skipped++
			continue
		}
		sctx := s.deps.Directory.As(ctx, u)
		if s.deps.Checker.Require(sctx, authz.ContentRead) != nil {
			skipped++
			continue
		}
		item, err := s.deps.Content.GetItem(sctx, content.KindQuestion, j.TargetID)
		if err != nil {
			skipped++
			continue
		}
		switch err := w.Warm(sctx, item, ttl); {
		case err == nil:
			okN++
		case errors.Is(err, authz.ErrDenied), errors.Is(err, ErrUnsupported):
			skipped++
		default:
			failed++
		}
	}
	detail = fmt.Sprintf("warmed=%d skipped=%d failed=%d", okN, skipped, failed)
	switch {
	case failed > 0 && okN > 0:
		return "partial", detail
	case failed > 0 || okN == 0:
		return "failed", detail
	}
	return "ok", detail
}

// materialise runs the question as the job owner (who must still administer
// schedules and data sources) and loads the result into the table.
func (s *Service) materialise(ctx context.Context, j queries.RefreshJob) (status, detail string, rows *int64) {
	if s.deps.Materialiser == nil || j.DestSourceID == nil {
		return "failed", reasonUnavailable, nil
	}
	owner, err := s.deps.Directory.User(ctx, j.OwnerID)
	if err != nil || !owner.Active {
		return "failed", reasonInactive, nil
	}
	sctx := s.deps.Directory.As(ctx, owner)
	if s.deps.Checker.Require(sctx, authz.SchedulesAdmin) != nil || s.deps.Checker.Require(sctx, authz.DataSourcesManage) != nil {
		return "failed", reasonNoAccess, nil
	}
	tbl, st, why := s.evaluateMax(sctx, j.TargetID, false, MaterialiseMaxRows)
	if st != "" {
		return "failed", why, nil
	}
	if tbl.Truncated {
		return "failed", "too_large", nil
	}
	data, err := tbl.rawCSV()
	if err != nil {
		return "failed", "encode_failed", nil
	}
	if err := s.deps.Materialiser.Materialise(sctx, *j.DestSourceID, j.DestTable, int(j.RetentionDays), data); err != nil {
		logging.FromContext(ctx).WarnContext(ctx, "materialise failed", "job", j.ID.String())
		return "failed", "load_failed", nil
	}
	n := int64(tbl.rowCount())
	return "ok", fmt.Sprintf("rows=%d", n), &n
}

func tsOfTime(t time.Time) pgtype.Timestamptz { return pgtype.Timestamptz{Time: t, Valid: true} }
