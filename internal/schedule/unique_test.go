// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package schedule_test

import (
	"log/slog"
	"testing"

	"github.com/google/uuid"
	"github.com/riverqueue/river"

	"github.com/AxelBroberg/kpivia/internal/extract"
	"github.com/AxelBroberg/kpivia/internal/platform/jobs"
	"github.com/AxelBroberg/kpivia/internal/schedule"
	"github.com/AxelBroberg/kpivia/internal/testutil/pgtest"
)

// River counts completed jobs as duplicates unless told otherwise, which
// would drop every later run of the same item until the row is cleaned up.
func TestIntegrationCompletedJobDoesNotBlockTheNextRun(t *testing.T) {
	pgtest.Skip(t)
	db := pgtest.New(t)
	c, err := jobs.New(db.Pool, nil, slog.New(slog.DiscardHandler), jobs.Options{})
	if err != nil {
		t.Fatal(err)
	}
	id := uuid.New()
	for _, args := range []river.JobArgs{
		schedule.AlertArgs{AlertID: id},
		schedule.RefreshArgs{JobID: id},
		extract.RefreshArgs{ExtractID: id},
	} {
		insert := func() bool {
			t.Helper()
			res, err := c.Insert(t.Context(), args, nil)
			if err != nil {
				t.Fatal(err)
			}
			return !res.UniqueSkippedAsDuplicate
		}
		if !insert() {
			t.Fatalf("%s: first insert skipped", args.Kind())
		}
		if insert() {
			t.Errorf("%s: a second pending run was inserted", args.Kind())
		}
		if _, err := db.Pool.Exec(t.Context(),
			`UPDATE river_job SET state = 'completed', finalized_at = now() WHERE kind = $1`, args.Kind()); err != nil {
			t.Fatal(err)
		}
		if !insert() {
			t.Errorf("%s: a run after a completed one was skipped", args.Kind())
		}
	}
}
