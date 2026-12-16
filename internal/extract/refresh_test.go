// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

//go:build cgo

package extract_test

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/apache/arrow-go/v18/arrow"
	"github.com/apache/arrow-go/v18/arrow/array"
	"github.com/apache/arrow-go/v18/arrow/decimal128"
	"github.com/apache/arrow-go/v18/arrow/memory"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/AxelBroberg/kpivia/internal/audit"
	"github.com/AxelBroberg/kpivia/internal/authz"
	"github.com/AxelBroberg/kpivia/internal/crypto"
	"github.com/AxelBroberg/kpivia/internal/datasource"
	"github.com/AxelBroberg/kpivia/internal/extract"
	"github.com/AxelBroberg/kpivia/internal/extract/store"
	"github.com/AxelBroberg/kpivia/internal/semantic"
)

// fakeSource is a connector whose queries return programmable batches.
type fakeSource struct {
	mu      sync.Mutex
	sqls    []string
	args    [][]any
	batches func() []arrow.RecordBatch
	// each batch waits for gate (when set) before it is returned
	gate   chan struct{}
	failAt int // fail with an error after this many batches (0: never)
	// honourColumns makes the source return only the columns a
	// SELECT "a", "b" FROM list names, as a real database does.
	honourColumns bool
}

func (f *fakeSource) Info() datasource.Info {
	return datasource.Info{Kind: "fake", DisplayName: "Fake", Dialect: "postgres", Capabilities: datasource.Capabilities{}}
}

func (f *fakeSource) Open(context.Context, datasource.Config, datasource.Env) (datasource.Conn, error) {
	return f, nil
}
func (f *fakeSource) Ping(context.Context) error { return nil }
func (f *fakeSource) Introspect(context.Context, datasource.Scope) (*datasource.Schema, error) {
	return &datasource.Schema{}, nil
}
func (f *fakeSource) Close() error { return nil }

func (f *fakeSource) Query(_ context.Context, q datasource.Query) (datasource.ResultStream, error) {
	f.mu.Lock()
	f.sqls = append(f.sqls, q.SQL)
	f.args = append(f.args, q.Args)
	f.mu.Unlock()
	b := f.batches()
	if f.honourColumns {
		b = project(b, q.SQL)
	}
	return &fakeStream{b: b, f: f, schema: b[0].Schema()}, nil
}

// project keeps the columns named in a SELECT "a", "b" FROM ... statement.
func project(batches []arrow.RecordBatch, sql string) []arrow.RecordBatch {
	list, _, ok := strings.Cut(strings.TrimPrefix(sql, "SELECT "), " FROM ")
	if !ok || list == "*" {
		return batches
	}
	var idx []int
	var fields []arrow.Field
	sch := batches[0].Schema()
	for _, name := range strings.Split(list, ", ") {
		i := sch.FieldIndices(strings.Trim(name, `"`))
		idx = append(idx, i[0])
		fields = append(fields, sch.Field(i[0]))
	}
	out := make([]arrow.RecordBatch, len(batches))
	for n, b := range batches {
		cols := make([]arrow.Array, len(idx))
		for j, i := range idx {
			cols[j] = b.Column(i)
		}
		out[n] = array.NewRecordBatch(arrow.NewSchema(fields, nil), cols, b.NumRows())
	}
	return out
}

func (f *fakeSource) lastSQL() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.sqls[len(f.sqls)-1]
}

type fakeStream struct {
	b      []arrow.RecordBatch
	i      int
	f      *fakeSource
	schema *arrow.Schema
	err    error
}

func (s *fakeStream) Schema() *arrow.Schema { return s.schema }
func (s *fakeStream) Next() bool {
	if s.i >= len(s.b) {
		return false
	}
	if s.f.failAt > 0 && s.i >= s.f.failAt {
		s.err = errors.New("connection reset: password=hunter2")
		return false
	}
	if s.f.gate != nil {
		<-s.f.gate
	}
	s.i++
	return true
}
func (s *fakeStream) RecordBatch() arrow.RecordBatch { return s.b[s.i-1] }
func (s *fakeStream) Err() error                     { return s.err }
func (s *fakeStream) Truncated() bool                { return false }
func (s *fakeStream) Close() error                   { return nil }

var orderSchema = arrow.NewSchema([]arrow.Field{
	{Name: "id", Type: arrow.PrimitiveTypes.Int64},
	{Name: "customer", Type: arrow.BinaryTypes.String, Nullable: true},
	{Name: "amount", Type: &arrow.Decimal128Type{Precision: 12, Scale: 2}, Nullable: true},
	{Name: "ratio", Type: arrow.PrimitiveTypes.Float64, Nullable: true},
	{Name: "paid", Type: arrow.FixedWidthTypes.Boolean, Nullable: true},
	{Name: "day", Type: arrow.FixedWidthTypes.Date32, Nullable: true},
	{Name: "at", Type: &arrow.TimestampType{Unit: arrow.Microsecond, TimeZone: "UTC"}, Nullable: true},
}, nil)

// orders builds n rows in batches of at most 3 rows.
func orders(n int) []arrow.RecordBatch { return ordersRange(0, n) }

// ordersRange builds the rows with ids lo+1 to hi.
func ordersRange(lo, hi int) []arrow.RecordBatch {
	var out []arrow.RecordBatch
	for start := lo; start < hi; start += 3 {
		rb := array.NewRecordBuilder(memory.DefaultAllocator, orderSchema)
		for i := start; i < min(start+3, hi); i++ {
			rb.Field(0).(*array.Int64Builder).Append(int64(i + 1))
			if i%4 == 3 {
				rb.Field(1).(*array.StringBuilder).AppendNull()
			} else {
				rb.Field(1).(*array.StringBuilder).Append("cust-" + string(rune('a'+i%26)))
			}
			rb.Field(2).(*array.Decimal128Builder).Append(decimal128.FromI64(int64(i+1) * 125)) // x.25 steps
			rb.Field(3).(*array.Float64Builder).Append(float64(i) / 4)
			rb.Field(4).(*array.BooleanBuilder).Append(i%2 == 0)
			rb.Field(5).(*array.Date32Builder).Append(arrow.Date32(19000 + i))
			rb.Field(6).(*array.TimestampBuilder).Append(arrow.Timestamp(int64(1_700_000_000+i) * 1_000_000))
		}
		out = append(out, rb.NewRecordBatch())
		rb.Release()
	}
	return out
}

type refreshEnv struct {
	*env
	dir string
	src *fakeSource
	st  *store.Manager
	ref *extract.Refresher
	rec *recorder
	id  uuid.UUID
}

type opener struct{ s *datasource.Source }

func (o opener) Open(context.Context, uuid.UUID) (*datasource.Source, func(), error) {
	return o.s, func() {}, nil
}

func newRefreshEnv(t *testing.T, mod func(*extract.RefresherDeps)) *refreshEnv {
	t.Helper()
	e, rec := newEnv(t)
	kr, err := crypto.ParseKeyring("k1:" + strings.Repeat("A", 43) + "=")
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "extracts")
	m, err := store.New(store.Config{
		Dir: dir, QuotaBytes: 1 << 30, MaxExtractBytes: 1 << 30, MemoryLimitMB: 256, Threads: 2,
		Grace: time.Minute, Encryption: store.EncryptionMbedTLS,
	}, e.db.Pool, crypto.NewService(kr), audit.Nop{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = m.Close() })
	src := &fakeSource{batches: func() []arrow.RecordBatch { return orders(10) }}
	ds, err := datasource.Open(t.Context(), src, datasource.Config{}, datasource.OpenOptions{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ds.Close() })
	deps := extract.RefresherDeps{
		DB: e.db.Pool, Audit: rec, Sources: opener{ds}, Generations: m,
		Config:        extract.RefreshConfig{Timeout: time.Minute, MaxConcurrentPerSource: 1, MaxShrinkPercent: 50},
		ProgressEvery: time.Millisecond,
	}
	if mod != nil {
		mod(&deps)
	}
	x, err := e.svc.Create(t.Context(), e.input())
	if err != nil {
		t.Fatal(err)
	}
	return &refreshEnv{env: e, dir: dir, src: src, st: m, ref: extract.NewRefresher(deps), rec: rec, id: x.ID}
}

func (e *refreshEnv) get(t *testing.T) extract.Extract {
	t.Helper()
	x, err := e.svc.Get(t.Context(), e.id)
	if err != nil {
		t.Fatal(err)
	}
	return x
}

func (e *refreshEnv) count(t *testing.T) int64 {
	t.Helper()
	r, err := e.st.OpenPromoted(t.Context(), e.id)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	var n int64
	if err := r.DB.QueryRowContext(t.Context(), "SELECT count(*) FROM "+store.Alias+".main."+extract.TableName).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestFullRefreshLoadsAndPromotes(t *testing.T) {
	e := newRefreshEnv(t, nil)
	ctx := t.Context()
	if err := e.ref.Run(ctx, e.id); err != nil {
		t.Fatal(err)
	}
	x := e.get(t)
	if x.Status != extract.StatusIdle || x.Serving == nil || x.Serving.RowCount != 10 || x.LastRefresh == nil || x.NextRefresh == nil || x.ConsecutiveFailures != 0 {
		t.Fatalf("after refresh: %+v", x)
	}
	if got := e.src.lastSQL(); got != `SELECT * FROM "public"."orders"` {
		t.Fatalf("extract query: %s", got)
	}
	r, err := e.st.OpenPromoted(ctx, e.id)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	var (
		id            int64
		cust          *string
		amount        string
		ratio         float64
		paid          bool
		day, at, kind string
	)
	row := r.DB.QueryRowContext(ctx, `SELECT id, customer, CAST(amount AS VARCHAR), ratio, paid, CAST(day AS VARCHAR), CAST("at" AS VARCHAR), typeof("at") FROM extract.main.data WHERE id = 4`)
	if err := row.Scan(&id, &cust, &amount, &ratio, &paid, &day, &at, &kind); err != nil {
		t.Fatal(err)
	}
	if id != 4 || cust != nil || amount != "5.00" || ratio != 0.75 || paid || day != "2022-01-11" || kind != "TIMESTAMP" || !strings.HasPrefix(at, "2023-11-14 22:13:23") {
		t.Fatalf("row: %d %v %s %v %v %s %s %s", id, cust, amount, ratio, paid, day, at, kind)
	}
	if !slices.Contains(e.rec.actions, "extract.refresh.success") {
		t.Fatalf("audit: %v", e.rec.actions)
	}
}

func TestRefreshReplacesServingGenerationAtomically(t *testing.T) {
	e := newRefreshEnv(t, nil)
	ctx := t.Context()
	if err := e.ref.Run(ctx, e.id); err != nil {
		t.Fatal(err)
	}
	first := e.get(t).Serving.GenerationID
	e.src.batches = func() []arrow.RecordBatch { return orders(12) }
	if err := e.ref.Run(ctx, e.id); err != nil {
		t.Fatal(err)
	}
	x := e.get(t)
	if x.Serving.GenerationID == first || x.Serving.RowCount != 12 || e.count(t) != 12 {
		t.Fatalf("serving: %+v", x.Serving)
	}
}

func TestFailedRefreshKeepsServingGenerationAndBacksOff(t *testing.T) {
	e := newRefreshEnv(t, nil)
	ctx := t.Context()
	if err := e.ref.Run(ctx, e.id); err != nil {
		t.Fatal(err)
	}
	before := e.get(t).Serving.GenerationID
	e.src.failAt = 2
	if err := e.ref.Run(ctx, e.id); err != nil {
		t.Fatalf("a failed refresh is recorded, not returned: %v", err)
	}
	x := e.get(t)
	if x.Status != extract.StatusFailed || x.ConsecutiveFailures != 1 || x.Serving.GenerationID != before || e.count(t) != 10 {
		t.Fatalf("after failure: %+v", x)
	}
	if strings.Contains(x.LastError, "hunter2") || x.LastError == "" {
		t.Fatalf("error message must be safe and set: %q", x.LastError)
	}
	if x.NextRefresh == nil || !x.NextRefresh.After(time.Now().Add(4*time.Minute)) {
		t.Fatalf("no backoff: %v", x.NextRefresh)
	}
	// The failed generation was discarded: only the serving one is live.
	gens, _ := e.svc.Generations(ctx, e.id)
	for _, g := range gens {
		if g.State == "staging" {
			t.Fatalf("staging generation left behind: %+v", g)
		}
	}
	// A later success clears the failure state.
	e.src.failAt = 0
	if err := e.ref.Run(ctx, e.id); err != nil {
		t.Fatal(err)
	}
	if x = e.get(t); x.Status != extract.StatusIdle || x.ConsecutiveFailures != 0 || x.LastError != "" {
		t.Fatalf("recovery: %+v", x)
	}
}

func TestShrinkGuardRefusesNearlyEmptyCopy(t *testing.T) {
	e := newRefreshEnv(t, nil)
	ctx := t.Context()
	if err := e.ref.Run(ctx, e.id); err != nil {
		t.Fatal(err)
	}
	e.src.batches = func() []arrow.RecordBatch { return orders(3) }
	if err := e.ref.Run(ctx, e.id); err != nil {
		t.Fatal(err)
	}
	x := e.get(t)
	if x.Status != extract.StatusFailed || x.Serving.RowCount != 10 || !strings.Contains(x.LastError, "fewer rows") {
		t.Fatalf("shrink guard: %+v", x)
	}
}

func TestRowLimitFailsInsteadOfLoadingPartialData(t *testing.T) {
	e := newRefreshEnv(t, nil)
	in := e.input()
	in.MaxRows, in.Version = 5, 1
	if _, err := e.svc.Update(t.Context(), e.id, in); err != nil {
		t.Fatal(err)
	}
	if err := e.ref.Run(t.Context(), e.id); err != nil {
		t.Fatal(err)
	}
	x := e.get(t)
	if x.Status != extract.StatusFailed || x.Serving != nil || !strings.Contains(x.LastError, "row limit") {
		t.Fatalf("row limit: %+v", x)
	}
}

func TestColumnListAndFilterBuildTheSourceQuery(t *testing.T) {
	e := newRefreshEnv(t, nil)
	in := e.input()
	in.Columns, in.Filter, in.Version = []string{"id", "customer"}, "id > 2", 1
	if _, err := e.svc.Update(t.Context(), e.id, in); err != nil {
		t.Fatal(err)
	}
	if err := e.ref.Run(t.Context(), e.id); err != nil {
		t.Fatal(err)
	}
	if got := e.src.lastSQL(); got != `SELECT "id", "customer" FROM "public"."orders" WHERE (id > 2)` {
		t.Fatalf("query: %s", got)
	}
	// The fake still returns all seven columns, which no longer match the list.
	if x := e.get(t); x.Status != extract.StatusFailed || !strings.Contains(x.LastError, "columns") {
		t.Fatalf("column validation: %+v", x)
	}
}

func TestModelExtractReadsTheModelSource(t *testing.T) {
	var model *semantic.Model
	e := newRefreshEnv(t, func(d *extract.RefresherDeps) {
		d.Models = func(context.Context, uuid.UUID) (*semantic.Model, error) { return model, nil }
	})
	ctx := t.Context()
	mid := uuid.New()
	if _, err := e.db.Pool.Exec(ctx, "INSERT INTO semantic_models (id, name, data_source, definition) VALUES ($1, 'sales', 'warehouse', '{}')", mid); err != nil {
		t.Fatal(err)
	}
	x, err := e.svc.Create(ctx, extract.Input{Name: "sales", SourceKind: extract.SourceModel, ModelID: &mid, Strategy: extract.StrategyFull,
		Cron: "0 3 * * *", Timezone: "UTC", MaxStaleness: 24 * time.Hour, Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	model = &semantic.Model{Name: "sales", Table: &semantic.TableRef{Schema: "dw", Name: "fact_sales"}}
	if err := e.ref.Run(ctx, x.ID); err != nil {
		t.Fatal(err)
	}
	if got := e.src.lastSQL(); got != `SELECT * FROM "dw"."fact_sales"` {
		t.Fatalf("table model: %s", got)
	}
	model = &semantic.Model{Name: "sales", SQL: "SELECT a, b FROM t;\n"}
	if err := e.ref.Run(ctx, x.ID); err != nil {
		t.Fatal(err)
	}
	if got := e.src.lastSQL(); got != `SELECT * FROM (SELECT a, b FROM t) AS "kpivia_model"` {
		t.Fatalf("sql model: %s", got)
	}
}

func TestCancelStopsRefreshAndKeepsServingGeneration(t *testing.T) {
	e := newRefreshEnv(t, nil)
	ctx := t.Context()
	if err := e.ref.Run(ctx, e.id); err != nil {
		t.Fatal(err)
	}
	before := e.get(t).Serving.GenerationID
	e.src.gate = make(chan struct{})
	e.src.batches = func() []arrow.RecordBatch { return orders(30) }
	done := make(chan error, 1)
	go func() { done <- e.ref.Run(ctx, e.id) }()
	e.src.gate <- struct{}{} // first batch loaded, the refresh is running
	var running extract.Extract
	for range 200 {
		if running = e.get(t); running.Status == extract.StatusRefreshing {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if running.Status != extract.StatusRefreshing {
		t.Fatalf("not refreshing: %+v", running)
	}
	if _, err := e.svc.CancelRefresh(ctx, e.id); err != nil {
		t.Fatal(err)
	}
	go func() {
		for range 20 {
			select {
			case e.src.gate <- struct{}{}:
			case <-time.After(2 * time.Second):
				return
			}
		}
	}()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	x := e.get(t)
	if x.Status != extract.StatusIdle || x.Serving.GenerationID != before || !strings.Contains(x.LastError, "cancelled") || e.count(t) != 10 {
		t.Fatalf("after cancel: %+v", x)
	}
	if _, err := e.svc.CancelRefresh(ctx, e.id); !errors.Is(err, extract.ErrConflict) {
		t.Fatalf("cancel when idle: %v", err)
	}
}

func TestProgressIsVisibleWhileRunning(t *testing.T) {
	e := newRefreshEnv(t, nil)
	ctx := t.Context()
	e.src.gate = make(chan struct{})
	e.src.batches = func() []arrow.RecordBatch { return orders(12) }
	done := make(chan error, 1)
	go func() { done <- e.ref.Run(ctx, e.id) }()
	e.src.gate <- struct{}{}
	e.src.gate <- struct{}{} // the second batch means the first one was recorded
	var rows int64
	for range 200 {
		if rows = e.get(t).ProgressRows; rows >= 3 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if rows < 3 {
		t.Fatalf("progress rows: %d", rows)
	}
	close(e.src.gate)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestSourceConcurrencyLimitSnoozes(t *testing.T) {
	e := newRefreshEnv(t, nil)
	ctx := t.Context()
	conn, err := e.db.Pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var got bool
	if err := conn.QueryRow(ctx, "SELECT pg_try_advisory_lock(hashtext($1), 0)", "kpivia.extract.source."+e.ds.String()).Scan(&got); err != nil || !got {
		t.Fatalf("take the slot: %v %v", got, err)
	}
	err = e.ref.Run(ctx, e.id)
	var snooze *rivertype.JobSnoozeError
	if !errors.As(err, &snooze) {
		t.Fatalf("want a snooze while the source is busy, got %v", err)
	}
	if x := e.get(t); x.Status != extract.StatusQueued {
		t.Fatalf("status after snooze: %s", x.Status)
	}
	if _, err := conn.Exec(ctx, "SELECT pg_advisory_unlock(hashtext($1), 0)", "kpivia.extract.source."+e.ds.String()); err != nil {
		t.Fatal(err)
	}
	conn.Release()
	if err := e.ref.Run(ctx, e.id); err != nil {
		t.Fatalf("after the slot is free: %v", err)
	}
	if x := e.get(t); x.Status != extract.StatusIdle {
		t.Fatalf("status: %s", x.Status)
	}
}

type fakeEnqueuer struct{ ids []uuid.UUID }

func (f *fakeEnqueuer) Insert(_ context.Context, a river.JobArgs, _ *river.InsertOpts) (*rivertype.JobInsertResult, error) {
	f.ids = append(f.ids, a.(extract.RefreshArgs).ExtractID)
	return nil, nil
}

func (f *fakeEnqueuer) InsertTx(ctx context.Context, _ pgx.Tx, a river.JobArgs, o *river.InsertOpts) (*rivertype.JobInsertResult, error) {
	return f.Insert(ctx, a, o)
}

func TestTickEnqueuesDueExtractsOnce(t *testing.T) {
	now := time.Now()
	e := newRefreshEnv(t, func(d *extract.RefresherDeps) { d.Now = func() time.Time { return now.Add(48 * time.Hour) } })
	enq := &fakeEnqueuer{}
	n, err := e.ref.Tick(t.Context(), enq)
	if err != nil || n != 1 || len(enq.ids) != 1 || enq.ids[0] != e.id {
		t.Fatalf("tick: %d %v %v", n, enq.ids, err)
	}
	if x := e.get(t); x.Status != extract.StatusQueued {
		t.Fatalf("status: %s", x.Status)
	}
	// Queued extracts are not enqueued again.
	if n, _ = e.ref.Tick(t.Context(), enq); n != 0 {
		t.Fatalf("second tick enqueued %d", n)
	}
}

func TestTickHonoursMaintenanceWindow(t *testing.T) {
	// 12:00 UTC is outside a 01:00-05:00 window.
	noon := time.Date(2030, 1, 10, 12, 0, 0, 0, time.UTC)
	e := newRefreshEnv(t, func(d *extract.RefresherDeps) { d.Now = func() time.Time { return noon } })
	ctx := t.Context()
	in := e.input()
	in.Timezone, in.WindowStart, in.WindowEnd, in.Version = "UTC", "01:00", "05:00", 1
	if _, err := e.svc.Update(ctx, e.id, in); err != nil {
		t.Fatal(err)
	}
	if _, err := e.db.Pool.Exec(ctx, "UPDATE extract_definitions SET next_refresh_at = $1", noon.Add(-time.Minute)); err != nil {
		t.Fatal(err)
	}
	enq := &fakeEnqueuer{}
	if n, err := e.ref.Tick(ctx, enq); err != nil || n != 0 || len(enq.ids) != 0 {
		t.Fatalf("outside window: %d %v", n, err)
	}
	x := e.get(t)
	if want := time.Date(2030, 1, 11, 1, 0, 0, 0, time.UTC); x.NextRefresh == nil || !x.NextRefresh.Equal(want) {
		t.Fatalf("next refresh %v, want %v", x.NextRefresh, want)
	}
}

func TestTickFailsRefreshesWhoseWorkerDied(t *testing.T) {
	now := time.Now()
	e := newRefreshEnv(t, func(d *extract.RefresherDeps) { d.Now = func() time.Time { return now.Add(time.Hour) } })
	ctx := t.Context()
	if _, err := e.db.Pool.Exec(ctx, "UPDATE extract_definitions SET status = 'refreshing', updated_at = now() - interval '30 minutes'"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.ref.Tick(ctx, &fakeEnqueuer{}); err != nil {
		t.Fatal(err)
	}
	if x := e.get(t); x.Status != extract.StatusFailed || x.ConsecutiveFailures != 1 {
		t.Fatalf("stuck refresh: %+v", x)
	}
}

func TestNextRunAddsStableJitter(t *testing.T) {
	id := uuid.MustParse("01935c5e-0000-7000-8000-0000000000ff")
	t0 := time.Date(2030, 1, 1, 0, 30, 0, 0, time.UTC)
	a, err := extract.NextRun(id, "0 * * * *", "UTC", t0)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := extract.NextRun(id, "0 * * * *", "UTC", t0)
	base := time.Date(2030, 1, 1, 1, 0, 0, 0, time.UTC)
	if !a.Equal(b) || a.Before(base) || a.After(base.Add(2*time.Minute)) {
		t.Fatalf("jitter: %v %v", a, b)
	}
}

func TestRefreshAuthorisationUnaffectedByWorker(t *testing.T) {
	// The pipeline runs as the system and never consults the caller's rights;
	// starting a refresh through the API is what needs manage rights.
	e := newRefreshEnv(t, nil)
	e.chk.levels[e.ds] = authz.LevelView
	if _, err := e.svc.RequestRefresh(t.Context(), e.id); !errors.Is(err, authz.ErrDenied) {
		t.Fatalf("request without manage rights: %v", err)
	}
	if err := e.ref.Run(t.Context(), e.id); err != nil {
		t.Fatalf("worker: %v", err)
	}
}

// emptyOrders is a batch of no rows with the orders schema.
func emptyOrders() arrow.RecordBatch {
	rb := array.NewRecordBuilder(memory.DefaultAllocator, orderSchema)
	defer rb.Release()
	return rb.NewRecordBatch()
}
