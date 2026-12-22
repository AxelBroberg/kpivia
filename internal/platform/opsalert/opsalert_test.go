// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package opsalert_test

import (
	"testing"
	"time"

	"github.com/AxelBroberg/kpivia/internal/platform/opsalert"
	"github.com/AxelBroberg/kpivia/internal/testutil/pgtest"
)

func TestMain(m *testing.M) { pgtest.Main(m) }

func TestRecentReportsDiscardedJobsOnly(t *testing.T) {
	pgtest.Skip(t)
	db := pgtest.New(t)
	ctx := t.Context()
	now := time.Now()
	for _, j := range []struct {
		state, kind string
		age         time.Duration
	}{
		{"discarded", "extract.refresh", time.Hour},
		{"discarded", "extract.refresh", 2 * time.Hour},
		{"discarded", "schedule.run", 3 * time.Hour},
		{"discarded", "old.kind", 30 * 24 * time.Hour}, // outside the window
		{"completed", "fine.kind", time.Hour},          // not a problem
	} {
		if _, err := db.Pool.Exec(ctx,
			`INSERT INTO river_job (state, max_attempts, kind, args, finalized_at) VALUES ($1::river_job_state, 3, $2, '{}', $3)`,
			j.state, j.kind, now.Add(-j.age)); err != nil {
			t.Fatal(err)
		}
	}
	got, err := opsalert.Recent(ctx, db.Pool, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Code != "job_failed" || got[0].Subject != "extract.refresh" || got[0].Count != 2 || got[1].Subject != "schedule.run" {
		t.Fatalf("got %+v", got)
	}
}

func TestResolvedAndDismissedProblemsStopCounting(t *testing.T) {
	pgtest.Skip(t)
	db := pgtest.New(t)
	ctx := t.Context()
	now := time.Now().UTC()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := db.Pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	const synced, broken = "0199b000-0000-7000-8000-000000000001", "0199b000-0000-7000-8000-000000000002"
	for _, id := range []string{synced, broken} {
		exec(`INSERT INTO data_sources (id, name, kind) VALUES ($1::text::uuid, 'source ' || right($1::text, 1), 'uploads')`, id)
		exec(`INSERT INTO river_job (state, max_attempts, kind, args, finalized_at)
			VALUES ('discarded', 3, 'catalog.sync', jsonb_build_object('dataSourceId', $1::text), $2)`, id, now.Add(-time.Hour))
	}
	// A later sync of the first source succeeded.
	exec(`INSERT INTO catalog_syncs (data_source_id, status, requested_at, finished_at)
		VALUES ($1, 'succeeded', $2, $2)`, synced, now)

	got, err := opsalert.Recent(ctx, db.Pool, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Target != broken || got[0].Name != "source 2" || got[0].Count != 1 {
		t.Fatalf("got %+v", got)
	}

	// Dismissing only up to an earlier time leaves the failure.
	n, err := opsalert.Dismiss(ctx, db.Pool, now, "job_failed", "catalog.sync", broken, got[0].Last.Add(-time.Second))
	if err != nil || n != 0 {
		t.Fatalf("early dismiss: %d, %v", n, err)
	}
	n, err = opsalert.Dismiss(ctx, db.Pool, now, "job_failed", "catalog.sync", broken, got[0].Last)
	if err != nil || n != 1 {
		t.Fatalf("dismiss: %d, %v", n, err)
	}
	if got, err = opsalert.Recent(ctx, db.Pool, now); err != nil || len(got) != 0 {
		t.Fatalf("after dismiss: %+v, %v", got, err)
	}
	// A new failure of the same source is reported again.
	exec(`INSERT INTO river_job (state, max_attempts, kind, args, finalized_at)
		VALUES ('discarded', 3, 'catalog.sync', jsonb_build_object('dataSourceId', $1::text), $2)`, broken, now)
	if got, err = opsalert.Recent(ctx, db.Pool, now); err != nil || len(got) != 1 || got[0].Count != 1 {
		t.Fatalf("new failure: %+v, %v", got, err)
	}
}

func TestDeliveryFailures(t *testing.T) {
	pgtest.Skip(t)
	db := pgtest.New(t)
	ctx := t.Context()
	now := time.Now().UTC()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := db.Pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO users (id, email, display_name, status) VALUES ('0199b000-0000-7000-8000-00000000000a', 'o@example.com', 'O', 'active')`)
	exec(`INSERT INTO content_items (id, kind, name, definition) VALUES ('0199b000-0000-7000-8000-00000000000b', 'question', 'Q', '{}')`)
	exec(`INSERT INTO report_subscriptions (id, owner_id, name, target_kind, target_id, cron, timezone)
		VALUES ('0199b000-0000-7000-8000-00000000000c', '0199b000-0000-7000-8000-00000000000a', 'Weekly', 'question',
			'0199b000-0000-7000-8000-00000000000b', '0 7 * * 1', 'UTC')`)
	const recipient = "0199b000-0000-7000-8000-00000000000d"
	deliver := func(run, status string, at time.Time) {
		t.Helper()
		exec(`INSERT INTO report_runs (id, subscription_id, scheduled_for, trigger, status)
			VALUES ($1, '0199b000-0000-7000-8000-00000000000c', $2, 'manual', 'failed')`, run, at)
		exec(`INSERT INTO report_deliveries (id, run_id, recipient_id, status, created_at)
			VALUES ($1, $1, $2, $3, $4)`, run, recipient, status, at)
	}
	recent := func() []opsalert.Alert {
		t.Helper()
		got, err := opsalert.Recent(ctx, db.Pool, now)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}

	deliver("0199b000-0000-7000-8000-000000000101", "failed", now.Add(-3*time.Hour))
	got := recent()
	if len(got) != 1 || got[0].Code != "delivery_failed" || got[0].Name != "Weekly" {
		t.Fatalf("got %+v", got)
	}
	// The recipient is served later: resolved.
	deliver("0199b000-0000-7000-8000-000000000102", "sent", now.Add(-2*time.Hour))
	if got = recent(); len(got) != 0 {
		t.Fatalf("after success: %+v", got)
	}
	// A new failure can be dismissed.
	deliver("0199b000-0000-7000-8000-000000000103", "failed", now.Add(-time.Hour))
	got = recent()
	if len(got) != 1 {
		t.Fatalf("new failure: %+v", got)
	}
	n, err := opsalert.Dismiss(ctx, db.Pool, now, got[0].Code, got[0].Subject, got[0].Target, got[0].Last)
	if err != nil || n != 1 {
		t.Fatalf("dismiss: %d, %v", n, err)
	}
	if got = recent(); len(got) != 0 {
		t.Fatalf("after dismiss: %+v", got)
	}
}
