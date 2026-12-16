// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package audit

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/AxelBroberg/kpivia/internal/audit/queries"
)

// MinRetention is the shortest retention the database accepts
// (audit_prune refuses younger cutoffs).
const MinRetention = 30 * 24 * time.Hour

// RetentionPolicy says how long audit data is kept. Zero durations
// disable the step.
type RetentionPolicy struct {
	// PseudonymiseAfter removes personal data (actor name, client IP, user
	// agent) from events older than this.
	PseudonymiseAfter time.Duration
	// DeleteAfter removes events older than this, as a prefix of the chain
	// with a checkpoint; at least MinRetention.
	DeleteAfter time.Duration
}

// Maintainer applies a RetentionPolicy periodically. Running it on several
// replicas is safe: both steps are idempotent and pruning is serialised in
// the database.
type Maintainer struct {
	pool     *pgxpool.Pool
	rec      Recorder
	policy   RetentionPolicy
	logger   *slog.Logger
	interval time.Duration
	now      func() time.Time
}

// NewMaintainer returns a Maintainer that runs every hour. Its own actions
// are recorded with rec.
func NewMaintainer(pool *pgxpool.Pool, rec Recorder, policy RetentionPolicy, logger *slog.Logger) *Maintainer {
	return &Maintainer{pool: pool, rec: rec, policy: policy, logger: logger, interval: time.Hour, now: time.Now}
}

// Run applies the policy at start and then every interval until ctx ends.
func (m *Maintainer) Run(ctx context.Context) error {
	for {
		if _, _, err := m.RunOnce(ctx); err != nil && ctx.Err() == nil {
			m.logger.WarnContext(ctx, "audit retention failed", "error", err)
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(m.interval):
		}
	}
}

// RunOnce applies the policy and returns how many events were
// pseudonymised and deleted.
func (m *Maintainer) RunOnce(ctx context.Context) (pseudonymised, deleted int64, err error) {
	q := queries.New(m.pool)
	now := m.now()
	if d := m.policy.PseudonymiseAfter; d > 0 {
		pseudonymised, err = q.Pseudonymise(ctx, now.Add(-d))
		if err != nil {
			return 0, 0, fmt.Errorf("pseudonymise: %w", err)
		}
		if pseudonymised > 0 {
			if err := m.record(ctx, "audit.pseudonymise", map[string]any{"events": pseudonymised, "olderThanDays": days(d)}); err != nil {
				return pseudonymised, 0, err
			}
		}
	}
	if d := m.policy.DeleteAfter; d > 0 {
		if d < MinRetention {
			return pseudonymised, 0, fmt.Errorf("retention %s is shorter than the minimum %s", d, MinRetention)
		}
		deleted, err = q.Prune(ctx, now.Add(-d))
		if err != nil {
			return pseudonymised, 0, fmt.Errorf("prune: %w", err)
		}
		if deleted > 0 {
			if err := m.record(ctx, "audit.prune", map[string]any{"events": deleted, "olderThanDays": days(d)}); err != nil {
				return pseudonymised, deleted, err
			}
		}
	}
	if pseudonymised > 0 || deleted > 0 {
		m.logger.InfoContext(ctx, "audit retention applied", "pseudonymised", pseudonymised, "deleted", deleted)
	}
	return pseudonymised, deleted, nil
}

func days(d time.Duration) int64 { return int64(d / (24 * time.Hour)) }

func (m *Maintainer) record(ctx context.Context, action string, details map[string]any) error {
	return m.rec.Record(ctx, Event{
		Actor: Actor{Type: ActorSystem}, Action: action, Target: Target{Type: "audit_log"},
		Outcome: Success, Details: details,
	})
}
