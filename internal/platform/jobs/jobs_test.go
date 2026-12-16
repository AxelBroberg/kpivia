// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package jobs_test

import (
	"context"
	"errors"
	"log/slog"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/riverqueue/river"

	"github.com/AxelBroberg/kpivia/internal/platform/jobs"
	"github.com/AxelBroberg/kpivia/internal/testutil/pgtest"
)

func TestMain(m *testing.M) { pgtest.Main(m) }

type pingArgs struct {
	ID uuid.UUID `json:"id"`
}

func (pingArgs) Kind() string { return "test.ping" }

type pingWorker struct {
	river.WorkerDefaults[pingArgs]
	done chan uuid.UUID
	fail atomic.Bool
}

func (w *pingWorker) Work(_ context.Context, j *river.Job[pingArgs]) error {
	if w.fail.Load() {
		return river.JobCancel(errors.New("boom"))
	}
	w.done <- j.Args.ID
	return nil
}

func newClient(t *testing.T, work bool) (*jobs.Client, *pingWorker, func() context.CancelFunc) {
	t.Helper()
	db := pgtest.New(t)
	reg := jobs.NewRegistry()
	w := &pingWorker{done: make(chan uuid.UUID, 4)}
	jobs.Register(reg, w)
	c, err := jobs.New(db.Pool, reg, slog.New(slog.DiscardHandler), jobs.Options{Work: work, MaxWorkers: 2})
	if err != nil {
		t.Fatal(err)
	}
	run := func() context.CancelFunc {
		ctx, cancel := context.WithCancel(t.Context())
		errc := make(chan error, 1)
		go func() { errc <- c.Run(ctx) }()
		t.Cleanup(func() {
			cancel()
			if err := <-errc; err != nil {
				t.Errorf("Run: %v", err)
			}
		})
		return cancel
	}
	return c, w, run
}

func TestWorksInsertedJobs(t *testing.T) {
	c, w, run := newClient(t, true)
	if !c.Works() {
		t.Fatal("worker role with a registered worker should work jobs")
	}
	if err := c.Ping(t.Context()); err != nil {
		t.Fatalf("Ping: %v", err)
	}
	run()
	deadline := time.Now().Add(10 * time.Second)
	for !c.Running() {
		if time.Now().After(deadline) {
			t.Fatal("workers did not start")
		}
		time.Sleep(20 * time.Millisecond)
	}
	id := uuid.New()
	if _, err := c.Insert(t.Context(), pingArgs{ID: id}, nil); err != nil {
		t.Fatal(err)
	}
	select {
	case got := <-w.done:
		if got != id {
			t.Fatalf("worked %s, want %s", got, id)
		}
	case <-time.After(15 * time.Second):
		t.Fatal("job not worked within 15s")
	}
}

func TestInsertTxRollsBack(t *testing.T) {
	db := pgtest.New(t)
	c, err := jobs.New(db.Pool, nil, slog.New(slog.DiscardHandler), jobs.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if c.Works() {
		t.Fatal("client without workers should not work jobs")
	}
	tx, err := db.Pool.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	// An insert-only client needs no worker for the kind.
	if _, err := c.InsertTx(t.Context(), tx, pingArgs{ID: uuid.New()}, nil); err != nil {
		t.Fatal(err)
	}
	_ = tx.Rollback(t.Context())
	var n int
	if err := db.Pool.QueryRow(t.Context(), "SELECT count(*) FROM river_job").Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("%d jobs after rollback, want 0", n)
	}
}

func TestWebOnlyDoesNotWork(t *testing.T) {
	c, w, run := newClient(t, false)
	if c.Works() {
		t.Fatal("web-only process works jobs")
	}
	run()
	if _, err := c.Insert(t.Context(), pingArgs{ID: uuid.New()}, nil); err != nil {
		t.Fatal(err)
	}
	select {
	case <-w.done:
		t.Fatal("web-only process worked a job")
	case <-time.After(500 * time.Millisecond):
	}
}

func TestRegisterAfterNewPanics(t *testing.T) {
	reg := jobs.NewRegistry()
	db := pgtest.New(t)
	if _, err := jobs.New(db.Pool, reg, slog.New(slog.DiscardHandler), jobs.Options{}); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if recover() == nil {
			t.Fatal("Register after New did not panic")
		}
	}()
	jobs.Register(reg, &pingWorker{})
}
