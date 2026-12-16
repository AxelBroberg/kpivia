// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package uploads

import (
	"context"
	"time"

	"github.com/riverqueue/river"

	"github.com/AxelBroberg/kpivia/internal/platform/jobs"
)

// ExpireArgs is the job that drops tables past their retention.
type ExpireArgs struct{}

// Kind implements river.JobArgs.
func (ExpireArgs) Kind() string { return "uploads.expire" }

// ExpireInterval is how often expired tables are dropped.
const ExpireInterval = time.Hour

// Register adds the retention job to reg.
func Register(reg *jobs.Registry, s *Service) {
	jobs.Register(reg, &expireWorker{svc: s})
	reg.Periodic(ExpireInterval, func() river.JobArgs { return ExpireArgs{} }, true)
}

type expireWorker struct {
	river.WorkerDefaults[ExpireArgs]
	svc *Service
}

func (w *expireWorker) Timeout(*river.Job[ExpireArgs]) time.Duration { return 30 * time.Minute }

func (w *expireWorker) Work(ctx context.Context, _ *river.Job[ExpireArgs]) error {
	_, err := w.svc.Expire(ctx)
	return err
}
