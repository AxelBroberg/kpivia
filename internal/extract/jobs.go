// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package extract

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/AxelBroberg/kpivia/internal/platform/jobs"
)

// Enqueuer inserts River jobs (internal/platform/jobs.Client).
type Enqueuer interface {
	Insert(ctx context.Context, args river.JobArgs, opts *river.InsertOpts) (*rivertype.JobInsertResult, error)
	InsertTx(ctx context.Context, tx pgx.Tx, args river.JobArgs, opts *river.InsertOpts) (*rivertype.JobInsertResult, error)
}

// RefreshArgs runs one extract refresh. It carries an ID only.
type RefreshArgs struct {
	ExtractID uuid.UUID `json:"extract_id"`
}

// Kind implements river.JobArgs.
func (RefreshArgs) Kind() string { return "extract.refresh" }

// InsertOpts collapses duplicate pending runs of one extract.
func (RefreshArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{MaxAttempts: 3, UniqueOpts: river.UniqueOpts{ByArgs: true}}
}

// TickArgs is the periodic job that enqueues due refreshes.
type TickArgs struct{}

// Kind implements river.JobArgs.
func (TickArgs) Kind() string { return "extract.tick" }

// SweepArgs is the periodic job that destroys retired generations.
type SweepArgs struct{}

// Kind implements river.JobArgs.
func (SweepArgs) Kind() string { return "extract.sweep" }

// TickInterval is how often due extracts are looked for.
const TickInterval = time.Minute

// SweepInterval is how often retired generations are destroyed.
const SweepInterval = 5 * time.Minute

// RegisterJobs adds the refresh workers and periodic jobs to reg, sharing
// the River queue and scheduler with the other modules.
func RegisterJobs(reg *jobs.Registry, r *Refresher) {
	jobs.Register(reg, &tickWorker{r: r})
	jobs.Register(reg, &refreshWorker{r: r})
	jobs.Register(reg, &sweepWorker{r: r})
	reg.Periodic(TickInterval, func() river.JobArgs { return TickArgs{} }, true)
	reg.Periodic(SweepInterval, func() river.JobArgs { return SweepArgs{} }, false)
}

type tickWorker struct {
	river.WorkerDefaults[TickArgs]
	r *Refresher
}

func (w *tickWorker) Work(ctx context.Context, _ *river.Job[TickArgs]) error {
	rc, err := river.ClientFromContextSafely[pgx.Tx](ctx)
	if err != nil {
		return err
	}
	_, err = w.r.Tick(ctx, riverEnqueuer{rc})
	return err
}

type refreshWorker struct {
	river.WorkerDefaults[RefreshArgs]
	r *Refresher
}

func (w *refreshWorker) Timeout(*river.Job[RefreshArgs]) time.Duration {
	return w.r.deps.Config.Timeout + 5*time.Minute
}

func (w *refreshWorker) Work(ctx context.Context, j *river.Job[RefreshArgs]) error {
	return w.r.Run(ctx, j.Args.ExtractID)
}

type sweepWorker struct {
	river.WorkerDefaults[SweepArgs]
	r *Refresher
}

func (w *sweepWorker) Work(ctx context.Context, _ *river.Job[SweepArgs]) error {
	// Retention first, so what it retires is destroyed after the grace
	// period by this and later sweeps.
	retErr := w.r.EnforceRetention(ctx)
	_, err := w.r.deps.Generations.Sweep(ctx)
	return errors.Join(retErr, err)
}

// riverEnqueuer adapts the River client found in a worker's context.
type riverEnqueuer struct{ c *river.Client[pgx.Tx] }

func (e riverEnqueuer) Insert(ctx context.Context, a river.JobArgs, o *river.InsertOpts) (*rivertype.JobInsertResult, error) {
	return e.c.Insert(ctx, a, o)
}

func (e riverEnqueuer) InsertTx(ctx context.Context, tx pgx.Tx, a river.JobArgs, o *river.InsertOpts) (*rivertype.JobInsertResult, error) {
	return e.c.InsertTx(ctx, tx, a, o)
}
