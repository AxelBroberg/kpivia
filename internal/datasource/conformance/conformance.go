// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Package conformance is the connector conformance suite. Every connector
// runs it from its own tests (integration tests for server engines) to show
// that it honours the datasource SDK contract: logical types and values,
// batching, row limits, bound parameters, read-only sessions, cancellation,
// timeouts, concurrency limits and introspection.
//
// A connector test builds a Harness, creates the fixture tables with
// Dialect.Statements on a writable connection and calls Run.
package conformance

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/apache/arrow-go/v18/arrow"
	"github.com/apache/arrow-go/v18/arrow/array"

	"github.com/AxelBroberg/kpivia/internal/datasource"
)

// Harness describes the connector under test.
type Harness struct {
	Connector datasource.Connector
	// Config points at a source holding the fixture tables, with
	// read-only credentials where the engine has them.
	Config  datasource.Config
	Options datasource.OpenOptions
	Dialect Dialect
	// Placeholder renders the n-th (1-based) bind parameter.
	Placeholder func(n int) string
	// SleepQuery runs for at least 30 seconds without writing; used for
	// cancellation and timeout tests.
	SleepQuery string
	// RunningQueries, if set, counts executions of SleepQuery still running
	// at the source, so the suite can prove cancellation reaches it.
	RunningQueries func(ctx context.Context) (int, error)
	// Schema is the namespace the fixture tables live in, as reported by
	// Introspect; empty for engines without schemas.
	Schema string
	// SessionEscapes are statements that try to make the session
	// writable (for example "SET SESSION TRANSACTION READ WRITE"); the
	// read-only test runs its writes after each of them. The empty
	// statement is always tried first.
	SessionEscapes []string
	// Expect overrides the expected logical type of kp_types columns for
	// engines without a native type (for example SQLite has no DECIMAL).
	Expect map[string]datasource.Type
	// ExpectValue overrides the expected value of kp_types columns, for
	// engines whose native type differs (an Oracle DATE has a time of day,
	// so it comes back as a timestamp).
	ExpectValue map[string]any
	// CaseInsensitiveNames makes Introspect checks compare names without
	// regard to case, for engines that fold unquoted names (Oracle stores
	// them in upper case).
	CaseInsensitiveNames bool
}

// same reports whether two identifiers are the same name for this engine.
func (h Harness) same(a, b string) bool {
	if h.CaseInsensitiveNames {
		return strings.EqualFold(a, b)
	}
	return a == b
}

func (h Harness) table(name string) string { return h.Dialect.Qualifier + name }

func (h Harness) open(t *testing.T, limits datasource.Limits) *datasource.Source {
	t.Helper()
	cfg := h.Config
	cfg.Limits = limits
	src, err := datasource.Open(t.Context(), h.Connector, cfg, h.Options)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = src.Close() })
	return src
}

// Run runs the whole suite.
func Run(t *testing.T, h Harness) {
	info := h.Connector.Info()
	t.Run("Info", func(t *testing.T) {
		if info.Kind == "" || info.DisplayName == "" || info.Dialect == "" {
			t.Fatalf("incomplete Info: %+v", info)
		}
	})
	src := h.open(t, h.Config.Limits)
	t.Run("Ping", func(t *testing.T) {
		if err := src.Ping(t.Context()); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("Types", func(t *testing.T) { testTypes(t, h, src) })
	t.Run("Batches", func(t *testing.T) { testBatches(t, h, src) })
	t.Run("RowLimit", func(t *testing.T) { testRowLimit(t, h, src) })
	t.Run("Parameters", func(t *testing.T) { testParameters(t, h, src) })
	t.Run("SyntaxError", func(t *testing.T) {
		if _, err := collect(t.Context(), src, datasource.Query{SQL: "SELEC nonsense FROM"}); err == nil {
			t.Fatal("invalid SQL succeeded")
		}
	})
	t.Run("Introspect", func(t *testing.T) { testIntrospect(t, h, src) })
	if info.Capabilities.ReadOnly {
		t.Run("ReadOnly", func(t *testing.T) { testReadOnly(t, h, src) })
	}
	if info.Capabilities.Cancel {
		t.Run("Cancel", func(t *testing.T) { testCancel(t, h, src) })
		t.Run("StatementTimeout", func(t *testing.T) { testTimeout(t, h) })
	}
	t.Run("ConcurrencyLimit", func(t *testing.T) { testConcurrency(t, h) })
	t.Run("Close", func(t *testing.T) {
		s := h.open(t, h.Config.Limits)
		if err := s.Close(); err != nil {
			t.Fatal(err)
		}
		if err := s.Close(); err != nil {
			t.Fatalf("second Close: %v", err)
		}
		if _, err := collect(t.Context(), s, datasource.Query{SQL: "SELECT n FROM " + h.table(TableNumbers)}); err == nil {
			t.Fatal("query after Close succeeded")
		}
	})
}

// result is a fully read stream.
type result struct {
	schema    *arrow.Schema
	columns   [][]any // column-major Go values
	rows      int
	batches   int
	truncated bool
}

func collect(ctx context.Context, src *datasource.Source, q datasource.Query) (*result, error) {
	rs, err := src.Query(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	res := &result{schema: rs.Schema(), columns: make([][]any, rs.Schema().NumFields())}
	for rs.Next() {
		rec := rs.RecordBatch()
		res.batches++
		res.rows += int(rec.NumRows())
		for c := range res.columns {
			col := rec.Column(c)
			for r := 0; r < col.Len(); r++ {
				res.columns[c] = append(res.columns[c], value(col, r))
			}
		}
	}
	if err := rs.Err(); err != nil {
		return nil, err
	}
	res.truncated = rs.Truncated()
	return res, nil
}

// value returns a comparable Go value for one cell.
func value(col arrow.Array, i int) any {
	if col.IsNull(i) {
		return nil
	}
	switch a := col.(type) {
	case *array.Boolean:
		return a.Value(i)
	case *array.Int64:
		return a.Value(i)
	case *array.Float64:
		return a.Value(i)
	case *array.Decimal128:
		dt := a.DataType().(*arrow.Decimal128Type)
		return a.Value(i).ToString(dt.Scale)
	case *array.String:
		return a.Value(i)
	case *array.Binary:
		return string(a.Value(i))
	case *array.Date32:
		return a.Value(i).FormattedString()
	case *array.Time64:
		return a.Value(i).FormattedString(arrow.Microsecond)
	case *array.Timestamp:
		return a.Value(i).ToTime(arrow.Microsecond).UTC().Format("2006-01-02T15:04:05.000Z07:00")
	}
	return col.ValueStr(i)
}

func columnIndex(t *testing.T, res *result, name string) int {
	t.Helper()
	for i, f := range res.schema.Fields() {
		if strings.EqualFold(f.Name, name) {
			return i
		}
	}
	t.Fatalf("result has no column %q (columns: %v)", name, res.schema)
	return -1
}

func testTypes(t *testing.T, h Harness, src *datasource.Source) {
	res, err := collect(t.Context(), src, datasource.Query{SQL: "SELECT i, f, d, s, b, dt, ts, n FROM " + h.table(TableTypes)})
	if err != nil {
		t.Fatal(err)
	}
	if res.rows != 1 {
		t.Fatalf("rows = %d, want 1", res.rows)
	}
	want := []struct {
		col   string
		typ   datasource.Type
		value any
	}{
		{"i", datasource.TypeInteger, int64(42)},
		{"f", datasource.TypeFloat, 1.5},
		{"d", datasource.TypeDecimal, "12.34"},
		{"s", datasource.TypeString, "héllo, wörld"},
		{"b", datasource.TypeBoolean, true},
		{"dt", datasource.TypeDate, "2024-02-29"},
		{"ts", datasource.TypeTimestamp, "2024-02-29T12:34:56.789Z"},
		{"n", datasource.TypeInteger, nil},
	}
	for _, w := range want {
		i := columnIndex(t, res, w.col)
		typ := w.typ
		if o, ok := h.Expect[w.col]; ok {
			typ = o
		}
		if got := datasource.FieldType(res.schema.Field(i)); got != typ {
			t.Errorf("column %s: type %s, want %s", w.col, got, typ)
			continue
		}
		got := res.columns[i][0]
		wantV := w.value
		switch {
		case typ == datasource.TypeFloat && w.typ == datasource.TypeDecimal:
			wantV = 12.34
		case typ == datasource.TypeInteger && w.typ == datasource.TypeBoolean:
			wantV = int64(1)
		}
		if o, ok := h.ExpectValue[w.col]; ok {
			wantV = o
		}
		if got != wantV {
			t.Errorf("column %s: value %#v, want %#v", w.col, got, wantV)
		}
	}
}

func testBatches(t *testing.T, h Harness, src *datasource.Source) {
	res, err := collect(t.Context(), src, datasource.Query{
		SQL: "SELECT n FROM " + h.table(TableNumbers) + " ORDER BY n", BatchSize: 1000,
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.rows != NumberRows || res.truncated {
		t.Fatalf("rows = %d truncated = %v, want %d, false", res.rows, res.truncated, NumberRows)
	}
	if res.batches < NumberRows/1000 {
		t.Errorf("batches = %d, want at least %d with BatchSize 1000", res.batches, NumberRows/1000)
	}
	var sum int64
	for _, v := range res.columns[0] {
		sum += v.(int64)
	}
	if want := int64(NumberRows * (NumberRows + 1) / 2); sum != want {
		t.Errorf("sum = %d, want %d", sum, want)
	}
}

func testRowLimit(t *testing.T, h Harness, src *datasource.Source) {
	q := "SELECT n FROM " + h.table(TableNumbers) + " ORDER BY n"
	res, err := collect(t.Context(), src, datasource.Query{SQL: q, MaxRows: 100, BatchSize: 64})
	if err != nil {
		t.Fatal(err)
	}
	if res.rows != 100 || !res.truncated {
		t.Fatalf("MaxRows 100: rows = %d truncated = %v, want 100, true", res.rows, res.truncated)
	}
	res, err = collect(t.Context(), src, datasource.Query{SQL: q, MaxRows: NumberRows})
	if err != nil {
		t.Fatal(err)
	}
	if res.rows != NumberRows || res.truncated {
		t.Fatalf("MaxRows = row count: rows = %d truncated = %v, want %d, false", res.rows, res.truncated, NumberRows)
	}
	// The source-wide limit applies when the query asks for more.
	limited := h.open(t, datasource.Limits{MaxRows: 10})
	res, err = collect(t.Context(), limited, datasource.Query{SQL: q, MaxRows: 1000})
	if err != nil {
		t.Fatal(err)
	}
	if res.rows != 10 || !res.truncated {
		t.Fatalf("source MaxRows 10: rows = %d truncated = %v", res.rows, res.truncated)
	}
}

func testParameters(t *testing.T, h Harness, src *datasource.Source) {
	q := "SELECT id FROM " + h.table(TableCustomers) + " WHERE name = " + h.Placeholder(1)
	for _, tc := range []struct {
		arg  string
		rows int
	}{
		{"Ada", 1},
		{"x' OR '1'='1", 0},
		{"Ada'; DROP TABLE kp_customers; --", 0},
	} {
		res, err := collect(t.Context(), src, datasource.Query{SQL: q, Args: []any{tc.arg}})
		if err != nil {
			t.Fatalf("arg %q: %v", tc.arg, err)
		}
		if res.rows != tc.rows {
			t.Errorf("arg %q: rows = %d, want %d", tc.arg, res.rows, tc.rows)
		}
	}
}

func testReadOnly(t *testing.T, h Harness, src *datasource.Source) {
	stmts := []string{
		"INSERT INTO " + h.table(TableCustomers) + " (id, name) VALUES (99, 'Mallory')",
		"DELETE FROM " + h.table(TableCustomers),
		"CREATE TABLE " + h.table("kp_evil") + " (x " + h.Dialect.Integer + ")" + h.Dialect.TableSuffix,
	}
	// Try to weaken the session first: the next statements may reuse the
	// same pooled connection.
	for _, weaken := range append([]string{""}, h.SessionEscapes...) {
		if weaken != "" {
			_, _ = collect(t.Context(), src, datasource.Query{SQL: weaken})
		}
		for _, s := range stmts {
			res, err := collect(t.Context(), src, datasource.Query{SQL: s})
			if err == nil {
				t.Errorf("after %q: write succeeded on a read-only source: %q (rows %d)", weaken, s, res.rows)
			}
		}
	}
	res, err := collect(t.Context(), src, datasource.Query{SQL: "SELECT id FROM " + h.table(TableCustomers)})
	if err != nil {
		t.Fatal(err)
	}
	if res.rows != 3 {
		t.Fatalf("customers = %d after write attempts, want 3", res.rows)
	}
}

func testCancel(t *testing.T, h Harness, src *datasource.Source) {
	if h.SleepQuery == "" {
		t.Skip("no SleepQuery")
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	start := time.Now()
	go func() {
		_, err := collect(ctx, src, datasource.Query{SQL: h.SleepQuery})
		done <- err
	}()
	if h.RunningQueries != nil {
		waitFor(t, "the query to start at the source", func() bool {
			n, err := h.RunningQueries(t.Context())
			return err == nil && n > 0
		})
	} else {
		time.Sleep(300 * time.Millisecond)
	}
	cancel()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("cancelled query returned no error")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("query did not return within 10s of cancellation")
	}
	if time.Since(start) > 20*time.Second {
		t.Fatal("cancellation took too long")
	}
	if h.RunningQueries != nil {
		waitFor(t, "the query to stop at the source", func() bool {
			n, err := h.RunningQueries(t.Context())
			return err == nil && n == 0
		})
	}
	// The source is still usable.
	if err := src.Ping(t.Context()); err != nil {
		t.Fatalf("Ping after cancel: %v", err)
	}
}

func testTimeout(t *testing.T, h Harness) {
	if h.SleepQuery == "" {
		t.Skip("no SleepQuery")
	}
	src := h.open(t, datasource.Limits{StatementTimeout: 500 * time.Millisecond})
	start := time.Now()
	_, err := collect(t.Context(), src, datasource.Query{SQL: h.SleepQuery})
	if !errors.Is(err, datasource.ErrTimeout) {
		t.Fatalf("err = %v, want ErrTimeout", err)
	}
	if d := time.Since(start); d > 10*time.Second {
		t.Fatalf("timeout took %v", d)
	}
}

func testConcurrency(t *testing.T, h Harness) {
	src := h.open(t, datasource.Limits{MaxConcurrentQueries: 1, QueueTimeout: 200 * time.Millisecond})
	q := datasource.Query{SQL: "SELECT n FROM " + h.table(TableNumbers), BatchSize: 10}
	held, err := src.Query(t.Context(), q)
	if err != nil {
		t.Fatal(err)
	}
	if !held.Next() {
		t.Fatalf("first query: no rows: %v", held.Err())
	}
	if _, err := src.Query(t.Context(), q); !errors.Is(err, datasource.ErrBusy) {
		t.Fatalf("second concurrent query: err = %v, want ErrBusy", err)
	}
	if err := held.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := collect(t.Context(), src, q); err != nil {
		t.Fatalf("query after the slot was released: %v", err)
	}
}

func testIntrospect(t *testing.T, h Harness, src *datasource.Source) {
	sch, err := src.Introspect(t.Context(), datasource.Scope{})
	if err != nil {
		t.Fatal(err)
	}
	find := func(name string) *datasource.Table {
		for i := range sch.Tables {
			if h.same(sch.Tables[i].Name, name) && h.same(sch.Tables[i].Schema, h.Schema) {
				return &sch.Tables[i]
			}
		}
		return nil
	}
	for _, name := range []string{TableCustomers, TableOrders, TableNumbers, TableTypes} {
		if find(name) == nil {
			t.Fatalf("table %s.%s not introspected; got %d tables", h.Schema, name, len(sch.Tables))
		}
	}
	orders := find(TableOrders)
	wantCols := map[string]datasource.Type{
		"id": datasource.TypeInteger, "customer_id": datasource.TypeInteger,
		"amount": datasource.TypeDecimal, "ordered_at": datasource.TypeTimestamp,
		"shipped": datasource.TypeBoolean,
	}
	if o, ok := h.Expect["d"]; ok {
		wantCols["amount"] = o
	}
	if o, ok := h.Expect["b"]; ok {
		wantCols["shipped"] = o
	}
	if len(orders.Columns) != len(wantCols) {
		t.Fatalf("kp_orders has %d columns, want %d", len(orders.Columns), len(wantCols))
	}
	for i, c := range orders.Columns {
		if c.Position != i+1 {
			t.Errorf("column %s position %d, want %d", c.Name, c.Position, i+1)
		}
		want, ok := wantCols[strings.ToLower(c.Name)]
		if !h.CaseInsensitiveNames {
			want, ok = wantCols[c.Name]
		}
		if !ok || c.Type != want {
			t.Errorf("column %s type %s, want %s", c.Name, c.Type, want)
		}
		if c.DatabaseType == "" {
			t.Errorf("column %s has no database type", c.Name)
		}
	}
	if orders.Columns[0].Nullable {
		t.Error("kp_orders.id reported nullable")
	}
	if !orders.Columns[2].Nullable {
		t.Error("kp_orders.amount reported not nullable")
	}
	if !h.Dialect.NoConstraints {
		if len(orders.PrimaryKey) != 1 || !h.same(orders.PrimaryKey[0], "id") {
			t.Errorf("primary key = %v, want [id]", orders.PrimaryKey)
		}
		if h.Connector.Info().Capabilities.ForeignKeys {
			if len(orders.ForeignKeys) != 1 {
				t.Fatalf("foreign keys = %+v, want one", orders.ForeignKeys)
			}
			fk := orders.ForeignKeys[0]
			if !h.same(fk.ReferencedTable, TableCustomers) || len(fk.Columns) != 1 || !h.same(fk.Columns[0], "customer_id") {
				t.Errorf("foreign key = %+v", fk)
			}
		}
	}
	scoped, err := src.Introspect(t.Context(), datasource.Scope{Tables: []string{TableCustomers}})
	if err != nil {
		t.Fatal(err)
	}
	if len(scoped.Tables) != 1 || !h.same(scoped.Tables[0].Name, TableCustomers) {
		names := make([]string, 0, len(scoped.Tables))
		for _, tb := range scoped.Tables {
			names = append(names, tb.Name)
		}
		t.Fatalf("scoped introspection returned %v, want [%s]", names, TableCustomers)
	}
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}
