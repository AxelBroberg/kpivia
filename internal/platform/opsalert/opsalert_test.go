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
