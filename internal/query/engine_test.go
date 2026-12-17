// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package query_test

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	_ "modernc.org/sqlite"

	"github.com/AxelBroberg/kpivia/internal/audit"
	"github.com/AxelBroberg/kpivia/internal/datasource"
	"github.com/AxelBroberg/kpivia/internal/datasource/connectors/sqlite"
	"github.com/AxelBroberg/kpivia/internal/query"
)

// fakeSources opens one SQLite database for every ID.
type fakeSources struct{ src *datasource.Source }

func (f fakeSources) Open(context.Context, uuid.UUID) (*datasource.Source, func(), error) {
	return f.src, func() {}, nil
}

type recorder struct {
	mu     sync.Mutex
	events []audit.Event
}

func (r *recorder) Record(_ context.Context, e audit.Event) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.events = append(r.events, e)
	return nil
}

func (r *recorder) last(t *testing.T) audit.Event {
	t.Helper()
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.events) == 0 {
		t.Fatal("no audit event")
	}
	return r.events[len(r.events)-1]
}

func newEngine(t *testing.T, opts query.Options) (*query.Engine, *recorder) {
	t.Helper()
	rec := &recorder{}
	return query.New(sqliteSources(t), nil, rec, nil, opts), rec
}

// sqliteSources serves a fresh SQLite database with t(x) = 1, 2, 3.
func sqliteSources(t *testing.T) fakeSources {
	t.Helper()
	dir := t.TempDir()
	db, err := sql.Open("sqlite", filepath.Join(dir, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(t.Context(), "CREATE TABLE t (x INTEGER); INSERT INTO t VALUES (1), (2), (3)"); err != nil {
		t.Fatal(err)
	}
	_ = db.Close()
	src, err := datasource.Open(t.Context(), sqlite.New(), datasource.Config{Database: "t.db"},
		datasource.OpenOptions{DataDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = src.Close() })
	return fakeSources{src}
}

var (
	ada  = query.Principal{Key: "ada", Actor: audit.Actor{Type: audit.ActorUser, ID: "ada"}}
	bob  = query.Principal{Key: "bob", Actor: audit.Actor{Type: audit.ActorUser, ID: "bob"}}
	dsID = uuid.MustParse("01940000-0000-7000-8000-000000000001")
)

const endless = "WITH RECURSIVE c(x) AS (SELECT 1 UNION ALL SELECT x + 1 FROM c) SELECT x FROM c"

func TestRunRecordsAudit(t *testing.T) {
	e, rec := newEngine(t, query.Options{})
	x, err := e.Run(t.Context(), ada, query.Request{DataSourceID: dsID, SQL: "SELECT x FROM t", MaxRows: 2})
	if err != nil {
		t.Fatal(err)
	}
	for x.Stream.Next() {
	}
	if err := x.Close(t.Context()); err != nil {
		t.Fatal(err)
	}
	if x.Rows() != 2 || !x.Stream.Truncated() {
		t.Fatalf("rows = %d, truncated = %v", x.Rows(), x.Stream.Truncated())
	}
	ev := rec.last(t)
	if ev.Action != "query.execute" || ev.Outcome != audit.Success || ev.Actor.ID != "ada" ||
		ev.Details["queryHash"] != query.Hash("SELECT x FROM t") || ev.Details["status"] != "success" {
		t.Fatalf("audit event: %+v", ev)
	}
	if _, ok := ev.Details["sql"]; ok {
		t.Fatal("audit event must not contain the SQL text")
	}
	if len(e.Running(ada)) != 0 {
		t.Fatal("execution still registered after Close")
	}
}

func TestValidate(t *testing.T) {
	e, _ := newEngine(t, query.Options{MaxSQLBytes: 10})
	for _, r := range []query.Request{
		{SQL: "SELECT 1"},
		{DataSourceID: dsID, SQL: "  "},
		{DataSourceID: dsID, SQL: "SELECT 1 + 1 + 1"},
		{DataSourceID: dsID, SQL: "SELECT \x00"},
		{DataSourceID: dsID, SQL: "SELECT 1", MaxRows: -1},
	} {
		if _, err := e.Run(t.Context(), ada, r); !errors.Is(err, query.ErrInvalid) {
			t.Errorf("%+v: err = %v", r, err)
		}
	}
}

func TestFailureIsRecorded(t *testing.T) {
	e, rec := newEngine(t, query.Options{})
	x, err := e.Run(t.Context(), ada, query.Request{DataSourceID: dsID, SQL: "SELECT nope FROM t"})
	if err == nil {
		_ = x.Close(t.Context())
		t.Fatal("expected an error")
	}
	if ev := rec.last(t); ev.Outcome != audit.Failure || ev.Details["status"] != "failure" {
		t.Fatalf("audit event: %+v", ev)
	}
}

func TestPerPrincipalLimit(t *testing.T) {
	e, rec := newEngine(t, query.Options{MaxPerPrincipal: 1, QueueTimeout: 20 * time.Millisecond})
	first, err := e.Run(t.Context(), ada, query.Request{DataSourceID: dsID, SQL: "SELECT x FROM t"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.Run(t.Context(), ada, query.Request{DataSourceID: dsID, SQL: "SELECT 1"}); !errors.Is(err, query.ErrBusy) {
		t.Fatalf("second query of ada: err = %v, want ErrBusy", err)
	}
	if ev := rec.last(t); ev.Outcome != audit.Failure {
		t.Fatalf("busy rejection not audited as failure: %+v", ev)
	}
	other, err := e.Run(t.Context(), bob, query.Request{DataSourceID: dsID, SQL: "SELECT 1"})
	if err != nil {
		t.Fatalf("bob is not limited by ada: %v", err)
	}
	_ = other.Close(t.Context())
	_ = first.Close(t.Context())
	again, err := e.Run(t.Context(), ada, query.Request{DataSourceID: dsID, SQL: "SELECT 1"})
	if err != nil {
		t.Fatalf("slot not released: %v", err)
	}
	_ = again.Close(t.Context())
}

func TestCancel(t *testing.T) {
	e, rec := newEngine(t, query.Options{})
	id := uuid.Must(uuid.NewV7())
	x, err := e.Run(t.Context(), ada, query.Request{DataSourceID: dsID, SQL: endless, ID: id})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.Run(t.Context(), ada, query.Request{DataSourceID: dsID, SQL: "SELECT 1", ID: id}); !errors.Is(err, query.ErrDuplicateID) {
		t.Fatalf("duplicate ID: err = %v", err)
	}
	if !x.Stream.Next() {
		t.Fatalf("first batch: %v", x.Stream.Err())
	}
	if err := e.Cancel(bob, id); !errors.Is(err, query.ErrNotFound) {
		t.Fatalf("bob cancels ada's query: err = %v, want ErrNotFound", err)
	}
	if err := e.Cancel(ada, id); err != nil {
		t.Fatal(err)
	}
	for x.Stream.Next() {
	}
	_ = x.Close(t.Context())
	if ev := rec.last(t); ev.Details["status"] != "cancelled" || ev.Details["queryId"] != id.String() {
		t.Fatalf("audit event: %+v", ev)
	}
	if err := e.Cancel(ada, id); !errors.Is(err, query.ErrNotFound) {
		t.Fatalf("cancel after close: err = %v", err)
	}
}

func TestCloseStopsUnreadQuery(t *testing.T) {
	e, rec := newEngine(t, query.Options{})
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	x, err := e.Run(ctx, ada, query.Request{DataSourceID: dsID, SQL: endless})
	if err != nil {
		t.Fatal(err)
	}
	x.Stream.Next()
	if err := x.Close(ctx); err != nil {
		t.Fatalf("close: %v", err)
	}
	if ctx.Err() != nil {
		t.Fatal("close did not return promptly")
	}
	if ev := rec.last(t); ev.Details["status"] != "success" {
		t.Fatalf("a client that stops reading is not a failure: %+v", ev)
	}
}

// A client that abandons a request (a grid edit that was superseded by a newer
// one) cancels the request context; the running statement must stop at the
// source rather than run to the end (#151).
func TestRequestCancelStopsStatementAtSource(t *testing.T) {
	e, rec := newEngine(t, query.Options{})
	ctx, cancel := context.WithCancel(t.Context())
	x, err := e.Run(ctx, ada, query.Request{DataSourceID: dsID, SQL: endless})
	if err != nil {
		t.Fatal(err)
	}
	if !x.Stream.Next() {
		t.Fatalf("first batch: %v", x.Stream.Err())
	}
	cancel()
	done := make(chan struct{})
	go func() {
		for x.Stream.Next() {
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("the statement kept running after its request was cancelled")
	}
	if err := x.Stream.Err(); err == nil {
		t.Fatal("an endless query cannot finish without an error")
	}
	_ = x.Close(context.WithoutCancel(ctx))
	if ev := rec.last(t); ev.Details["status"] != "cancelled" {
		t.Fatalf("audit event: %+v", ev)
	}
}
