// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Package jobs runs background work on River, the Postgres-backed job
// queue, using the metadata database pool. There is no extra service to
// operate: River's tables come in through the regular goose migrations.
//
// Modules register workers and periodic jobs on a Registry while the app
// is built (app.WithJobs, or directly in app.New for internal modules).
// Every process can enqueue jobs; only processes with the worker role
// (KPIVIA_ROLES) work them.
//
// Job arguments are stored in the database and shown in River's admin
// tooling: they must never contain secrets or personal data. Pass IDs and
// let the worker load what it needs.
package jobs

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/riverqueue/river/rivertype"

	"github.com/AxelBroberg/kpivia/internal/platform/logging"
)

// Registry collects workers and periodic jobs before the client starts.
type Registry struct {
	workers  *river.Workers
	periodic []*river.PeriodicJob
	count    int
	sealed   bool
}

// NewRegistry returns an empty registry.
func NewRegistry() *Registry { return &Registry{workers: river.NewWorkers()} }

// Register adds the worker for job kind T. It panics on a duplicate kind or
// after the client was created, both programming errors.
func Register[T river.JobArgs](r *Registry, w river.Worker[T]) {
	if r.sealed {
		panic("jobs: Register after the client was created")
	}
	river.AddWorker(r.workers, w)
	r.count++
}

// Periodic schedules a job every interval, constructed by args. The first
// run happens one interval after start unless runOnStart is set. Every
// worker process schedules it, and River's leader election ensures only
// one inserts it.
func (r *Registry) Periodic(interval time.Duration, args func() river.JobArgs, runOnStart bool) {
	if r.sealed {
		panic("jobs: Periodic after the client was created")
	}
	r.periodic = append(r.periodic, river.NewPeriodicJob(
		river.PeriodicInterval(interval),
		func() (river.JobArgs, *river.InsertOpts) { return args(), nil },
		&river.PeriodicJobOpts{RunOnStart: runOnStart},
	))
}

// Options configure the client.
type Options struct {
	// Work enables working jobs in this process (the worker role).
	Work bool
	// MaxWorkers bounds the jobs this process works at once.
	MaxWorkers int
	// JobTimeout bounds one attempt of a job; zero uses River's default
	// (one minute). Workers can override it with Timeout.
	JobTimeout time.Duration
}

// Client enqueues jobs and, with Options.Work, works them.
type Client struct {
	river  *river.Client[pgx.Tx]
	pool   *pgxpool.Pool
	work   bool
	logger *slog.Logger
	// running is true between a successful Start and the end of Run.
	running atomic.Bool
}

// New creates the client. The registry is sealed: no more workers can be
// added afterwards.
func New(pool *pgxpool.Pool, reg *Registry, logger *slog.Logger, opts Options) (*Client, error) {
	if reg == nil {
		reg = NewRegistry()
	}
	reg.sealed = true
	if opts.MaxWorkers <= 0 {
		opts.MaxWorkers = 10
	}
	work := opts.Work && (reg.count > 0 || len(reg.periodic) > 0)
	cfg := &river.Config{
		Logger:       logger,
		ErrorHandler: errorHandler{},
		Middleware:   []rivertype.Middleware{&resolver{pool: pool}},
		JobTimeout:   opts.JobTimeout,
	}
	if work {
		cfg.Queues = map[string]river.QueueConfig{river.QueueDefault: {MaxWorkers: opts.MaxWorkers}}
		cfg.Workers = reg.workers
		cfg.PeriodicJobs = reg.periodic
	}
	rc, err := river.NewClient(riverpgxv5.New(pool), cfg)
	if err != nil {
		return nil, fmt.Errorf("jobs: %w", err)
	}
	return &Client{river: rc, pool: pool, work: work, logger: logger}, nil
}

// Works reports whether this process works jobs.
func (c *Client) Works() bool { return c.work }

// Running reports whether the workers are running.
func (c *Client) Running() bool { return c.running.Load() }

// Insert enqueues a job.
func (c *Client) Insert(ctx context.Context, args river.JobArgs, opts *river.InsertOpts) (*rivertype.JobInsertResult, error) {
	return c.river.Insert(ctx, args, opts)
}

// InsertTx enqueues a job in tx, so that it only exists if tx commits.
func (c *Client) InsertTx(ctx context.Context, tx pgx.Tx, args river.JobArgs, opts *river.InsertOpts) (*rivertype.JobInsertResult, error) {
	return c.river.InsertTx(ctx, tx, args, opts)
}

// stopTimeout bounds how long running jobs may finish on shutdown before
// they are cancelled (they are retried later).
const stopTimeout = 30 * time.Second

// Run works jobs until ctx is cancelled, then stops gracefully. Without the
// worker role it only waits for ctx.
func (c *Client) Run(ctx context.Context) error {
	if !c.work {
		<-ctx.Done()
		return nil
	}
	if err := c.river.Start(ctx); err != nil {
		return fmt.Errorf("jobs: start: %w", err)
	}
	c.running.Store(true)
	defer c.running.Store(false)
	c.logger.InfoContext(ctx, "job workers started")
	<-ctx.Done()
	stopCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), stopTimeout)
	defer cancel()
	if err := c.river.Stop(stopCtx); err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return c.river.StopAndCancel(context.WithoutCancel(ctx))
		}
		return fmt.Errorf("jobs: stop: %w", err)
	}
	return nil
}

// Ping is the readiness check: the queue must be reachable. Whether the
// workers run is not part of it: a process with both roles must keep
// serving the API while its workers start or stop, and a worker that
// cannot start makes Run fail, which stops the process.
func (c *Client) Ping(ctx context.Context) error {
	var n int
	return c.pool.QueryRow(ctx, "SELECT count(*) FROM (SELECT 1 FROM river_job LIMIT 1) AS j").Scan(&n)
}

// resolver marks earlier discarded jobs as resolved when the same job for the
// same item succeeds, so that they stop being reported as problems (see
// package opsalert). "scheduled_for" only tells periods apart and is not
// part of what makes a job the same.
type resolver struct {
	river.MiddlewareDefaults
	pool *pgxpool.Pool
}

// Work implements rivertype.WorkerMiddleware.
func (r *resolver) Work(ctx context.Context, job *rivertype.JobRow, doInner func(context.Context) error) error {
	if err := doInner(ctx); err != nil {
		return err
	}
	_, err := r.pool.Exec(context.WithoutCancel(ctx), `
		UPDATE river_job SET metadata = metadata || '{"kpivia:resolved": "succeeded"}'::jsonb
		WHERE state = 'discarded' AND finalized_at IS NOT NULL AND kind = $1
			AND args - 'scheduled_for' = $2::jsonb - 'scheduled_for'
			AND NOT jsonb_exists(metadata, 'kpivia:resolved')`, job.Kind, string(job.EncodedArgs))
	if err != nil {
		// The job itself succeeded; failing it here would run it again.
		logging.FromContext(ctx).WarnContext(ctx, "marking earlier failures resolved failed",
			slog.String("kind", job.Kind), slog.Any("error", err))
	}
	return nil
}

// UniquePending collapses jobs with the same arguments only while one is
// still waiting or running. Set it on every unique job that must run again
// later: River's default also counts completed jobs, which would drop new
// runs until the old row is cleaned up, a day later.
func UniquePending() river.UniqueOpts {
	return river.UniqueOpts{ByArgs: true, ByState: []rivertype.JobState{
		rivertype.JobStateAvailable, rivertype.JobStatePending, rivertype.JobStateScheduled,
		rivertype.JobStateRetryable, rivertype.JobStateRunning,
	}}
}

// errorHandler logs failed and panicking jobs by kind, ID and attempt,
// never their arguments.
type errorHandler struct{}

func (errorHandler) HandleError(ctx context.Context, job *rivertype.JobRow, err error) *river.ErrorHandlerResult {
	logging.FromContext(ctx).ErrorContext(ctx, "job failed",
		slog.String("kind", job.Kind), slog.Int64("job_id", job.ID),
		slog.Int("attempt", job.Attempt), slog.Int("max_attempts", job.MaxAttempts),
		slog.Any("error", err))
	return nil
}

func (errorHandler) HandlePanic(ctx context.Context, job *rivertype.JobRow, panicVal any, trace string) *river.ErrorHandlerResult {
	logging.FromContext(ctx).ErrorContext(ctx, "job panicked",
		slog.String("kind", job.Kind), slog.Int64("job_id", job.ID),
		slog.Int("attempt", job.Attempt), slog.String("panic", fmt.Sprint(panicVal)),
		slog.String("trace", trace))
	return nil
}
