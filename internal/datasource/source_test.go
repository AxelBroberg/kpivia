// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package datasource_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/apache/arrow-go/v18/arrow"

	"github.com/AxelBroberg/kpivia/internal/datasource"
)

// fake is a connector whose connection dials its address on Ping and
// whose queries block until cancelled.
type fake struct{ kind datasource.Kind }

func (f fake) Info() datasource.Info {
	return datasource.Info{
		Kind: f.kind, DisplayName: "Fake", Dialect: "fake", DefaultPort: 1,
		Capabilities: datasource.Capabilities{Network: true},
		Options:      []datasource.Option{{Key: "app_name"}},
	}
}

func (f fake) Open(_ context.Context, cfg datasource.Config, env datasource.Env) (datasource.Conn, error) {
	return &fakeConn{addr: cfg.Address(1), env: env}, nil
}

type fakeConn struct {
	addr string
	env  datasource.Env
}

func (c *fakeConn) Ping(ctx context.Context) error {
	conn, err := c.env.Dialer.DialContext(ctx, "tcp", c.addr)
	if err != nil {
		return err
	}
	return conn.Close()
}

func (c *fakeConn) Introspect(context.Context, datasource.Scope) (*datasource.Schema, error) {
	return &datasource.Schema{}, nil
}

func (c *fakeConn) Query(ctx context.Context, _ datasource.Query) (datasource.ResultStream, error) {
	return &blockingStream{ctx: ctx}, nil
}

func (c *fakeConn) Close() error { return nil }

type blockingStream struct {
	ctx context.Context
	err error
}

func (s *blockingStream) Schema() *arrow.Schema          { return arrow.NewSchema(nil, nil) }
func (s *blockingStream) RecordBatch() arrow.RecordBatch { return nil }
func (s *blockingStream) Truncated() bool                { return false }
func (s *blockingStream) Err() error                     { return s.err }
func (s *blockingStream) Close() error                   { return nil }
func (s *blockingStream) Next() bool {
	<-s.ctx.Done()
	s.err = s.ctx.Err()
	return false
}

func TestRegistry(t *testing.T) {
	r := datasource.NewRegistry(fake{"b"}, fake{"a"})
	infos := r.Infos()
	if len(infos) != 2 || infos[0].Kind != "a" || infos[1].Kind != "b" {
		t.Fatalf("Infos = %+v", infos)
	}
	if _, err := r.Lookup("nope"); !errors.Is(err, datasource.ErrUnknownKind) {
		t.Fatalf("Lookup: %v", err)
	}
	defer func() {
		if recover() == nil {
			t.Fatal("duplicate registration did not panic")
		}
	}()
	r.Register(fake{"a"})
}

func TestOpenRejectsBadConfig(t *testing.T) {
	ctx := t.Context()
	if _, err := datasource.Open(ctx, fake{"f"}, datasource.Config{}, datasource.OpenOptions{}); !errors.Is(err, datasource.ErrInvalidConfig) {
		t.Errorf("missing host: %v", err)
	}
	cfg := datasource.Config{Host: "db", Options: map[string]string{"evil": "1"}}
	if _, err := datasource.Open(ctx, fake{"f"}, cfg, datasource.OpenOptions{}); !errors.Is(err, datasource.ErrInvalidConfig) {
		t.Errorf("unknown option: %v", err)
	}
	cfg = datasource.Config{Host: "db", Options: map[string]string{"app_name": "kpivia"}}
	src, err := datasource.Open(ctx, fake{"f"}, cfg, datasource.OpenOptions{})
	if err != nil {
		t.Fatalf("known option: %v", err)
	}
	_ = src.Close()
}

func TestEgressPolicyApplies(t *testing.T) {
	src, err := datasource.Open(t.Context(), fake{"f"}, datasource.Config{Host: "169.254.169.254", Port: 80}, datasource.OpenOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer src.Close()
	if err := src.Ping(t.Context()); !errors.Is(err, datasource.ErrEgressDenied) {
		t.Fatalf("Ping metadata address: %v, want ErrEgressDenied", err)
	}
}

func TestQueryLimits(t *testing.T) {
	src, err := datasource.Open(t.Context(), fake{"f"}, datasource.Config{
		Host:   "db",
		Limits: datasource.Limits{StatementTimeout: 50 * time.Millisecond, MaxConcurrentQueries: 1, QueueTimeout: 20 * time.Millisecond},
	}, datasource.OpenOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer src.Close()

	rs, err := src.Query(t.Context(), datasource.Query{SQL: "x"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := src.Query(t.Context(), datasource.Query{SQL: "y"}); !errors.Is(err, datasource.ErrBusy) {
		t.Fatalf("second query: %v, want ErrBusy", err)
	}
	if rs.Next() {
		t.Fatal("Next = true")
	}
	if !errors.Is(rs.Err(), datasource.ErrTimeout) {
		t.Fatalf("Err = %v, want ErrTimeout", rs.Err())
	}
	_ = rs.Close()
	_ = rs.Close() // idempotent: must not release the slot twice

	// The slot is free again; a caller's own cancellation is not a timeout.
	ctx, cancel := context.WithCancel(t.Context())
	rs, err = src.Query(ctx, datasource.Query{SQL: "z"})
	if err != nil {
		t.Fatal(err)
	}
	cancel()
	rs.Next()
	if err := rs.Err(); !errors.Is(err, context.Canceled) || errors.Is(err, datasource.ErrTimeout) {
		t.Fatalf("Err = %v, want context.Canceled", err)
	}
	_ = rs.Close()

	// A cancelled caller stops waiting for a slot.
	held, err := src.Query(t.Context(), datasource.Query{SQL: "hold"})
	if err != nil {
		t.Fatal(err)
	}
	defer held.Close()
	ctx, cancel = context.WithCancel(t.Context())
	cancel()
	if _, err := src.Query(ctx, datasource.Query{SQL: "w"}); !errors.Is(err, context.Canceled) && !errors.Is(err, datasource.ErrBusy) {
		t.Fatalf("cancelled wait: %v", err)
	}
}

// rowsConn returns n one-column rows regardless of the query.
type rowsConn struct{ n int }

func (c rowsConn) Ping(context.Context) error { return nil }
func (c rowsConn) Introspect(context.Context, datasource.Scope) (*datasource.Schema, error) {
	return &datasource.Schema{}, nil
}
func (c rowsConn) Close() error { return nil }
func (c rowsConn) Query(_ context.Context, q datasource.Query) (datasource.ResultStream, error) {
	n := c.n
	if q.MaxRows > 0 && int64(n) > q.MaxRows {
		n = int(q.MaxRows)
	}
	return &countStream{n: n}, nil
}

type countStream struct{ n, i int }

func (s *countStream) Schema() *arrow.Schema { return arrow.NewSchema(nil, nil) }
func (s *countStream) Next() bool            { s.i++; return s.i <= s.n }
func (s *countStream) RecordBatch() arrow.RecordBatch {
	return nil
}
func (s *countStream) Err() error      { return nil }
func (s *countStream) Truncated() bool { return false }
func (s *countStream) Close() error    { return nil }

type rowsConnector struct{ rowsConn }

func (rowsConnector) Info() datasource.Info {
	return datasource.Info{Kind: "rows", DisplayName: "Rows", Dialect: "fake"}
}
func (c rowsConnector) Open(context.Context, datasource.Config, datasource.Env) (datasource.Conn, error) {
	return c.rowsConn, nil
}

func TestBulkQueriesAreNotCappedByTheRowLimit(t *testing.T) {
	ctx := t.Context()
	cfg := datasource.Config{Limits: datasource.Limits{MaxRows: 5}}
	src, err := datasource.Open(ctx, rowsConnector{rowsConn{n: 50}}, cfg, datasource.OpenOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer src.Close()
	count := func(q datasource.Query) int {
		rs, err := src.Query(ctx, q)
		if err != nil {
			t.Fatal(err)
		}
		defer rs.Close()
		n := 0
		for rs.Next() {
			n++
		}
		return n
	}
	if got := count(datasource.Query{SQL: "x", MaxRows: 1000}); got != 5 {
		t.Fatalf("live query is capped by the source limit, got %d rows", got)
	}
	if got := count(datasource.Query{SQL: "x", Bulk: true}); got != 50 {
		t.Fatalf("bulk query must not be capped, got %d rows", got)
	}
	if got := count(datasource.Query{SQL: "x", Bulk: true, MaxRows: 20}); got != 20 {
		t.Fatalf("bulk query keeps its own limit, got %d rows", got)
	}
}
