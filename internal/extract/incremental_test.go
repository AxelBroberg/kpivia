// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

//go:build cgo

package extract_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/apache/arrow-go/v18/arrow"

	"github.com/AxelBroberg/kpivia/internal/extract"
)

func (e *refreshEnv) strategy(t *testing.T, strategy string, cfg extract.StrategyConfig) {
	t.Helper()
	in := e.input()
	in.Strategy, in.StrategyCfg, in.Version = strategy, cfg, e.get(t).Version
	if _, err := e.svc.Update(t.Context(), e.id, in); err != nil {
		t.Fatal(err)
	}
}

func (e *refreshEnv) amount(t *testing.T, id int) string {
	t.Helper()
	r, err := e.st.OpenPromoted(t.Context(), e.id)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	var v string
	if err := r.DB.QueryRowContext(t.Context(), "SELECT CAST(amount AS VARCHAR) FROM extract.main.data WHERE id = ?", id).Scan(&v); err != nil {
		t.Fatal(err)
	}
	return v
}

func (e *refreshEnv) lastArgs() []any {
	e.src.mu.Lock()
	defer e.src.mu.Unlock()
	return e.src.args[len(e.src.args)-1]
}

func TestAppendReadsOnlyRowsPastTheWatermark(t *testing.T) {
	e := newRefreshEnv(t, nil)
	ctx := t.Context()
	e.strategy(t, extract.StrategyAppend, extract.StrategyConfig{WatermarkColumn: "id"})
	if err := e.ref.Run(ctx, e.id); err != nil { // no generation yet: a full load
		t.Fatal(err)
	}
	if got := e.src.lastSQL(); got != `SELECT * FROM "public"."orders"` || e.count(t) != 10 {
		t.Fatalf("first load: %s", got)
	}
	e.src.batches = func() []arrow.RecordBatch { return ordersRange(10, 15) }
	if err := e.ref.Run(ctx, e.id); err != nil {
		t.Fatal(err)
	}
	if got := e.src.lastSQL(); got != `SELECT * FROM "public"."orders" WHERE "id" > $1` {
		t.Fatalf("delta query: %s", got)
	}
	if a := e.lastArgs(); len(a) != 1 || a[0] != int64(10) {
		t.Fatalf("watermark argument: %v", a)
	}
	x := e.get(t)
	if e.count(t) != 15 || x.Serving.RowCount != 15 || x.Status != extract.StatusIdle {
		t.Fatalf("after append: rows=%d %+v", e.count(t), x)
	}
	if e.amount(t, 3) != "3.75" || e.amount(t, 15) != "18.75" {
		t.Fatalf("old and new rows: %s %s", e.amount(t, 3), e.amount(t, 15))
	}
	// Nothing new at the source: the generation is rebuilt unchanged.
	e.src.batches = func() []arrow.RecordBatch { return []arrow.RecordBatch{emptyOrders()} }
	if err := e.ref.Run(ctx, e.id); err != nil {
		t.Fatal(err)
	}
	if e.count(t) != 15 {
		t.Fatalf("empty delta: %d rows", e.count(t))
	}
}

func TestUpsertReplacesRowsByKeyWithLookback(t *testing.T) {
	e := newRefreshEnv(t, nil)
	ctx := t.Context()
	e.strategy(t, extract.StrategyUpsert, extract.StrategyConfig{WatermarkColumn: "id", KeyColumns: []string{"id"}, LookbackSeconds: 2})
	if err := e.ref.Run(ctx, e.id); err != nil {
		t.Fatal(err)
	}
	before := e.amount(t, 9)
	// Rows 9 and 10 changed at the source (here: their amounts), 11 is new.
	e.src.batches = func() []arrow.RecordBatch { return ordersRange(8, 11) }
	if err := e.ref.Run(ctx, e.id); err != nil {
		t.Fatal(err)
	}
	if got := e.src.lastSQL(); got != `SELECT * FROM "public"."orders" WHERE "id" >= $1` {
		t.Fatalf("delta query: %s", got)
	}
	if a := e.lastArgs(); len(a) != 1 || a[0] != int64(8) {
		t.Fatalf("the watermark minus the lookback: %v", a)
	}
	if e.count(t) != 11 || e.amount(t, 9) != before || e.amount(t, 11) != "13.75" {
		t.Fatalf("rows=%d row9=%s row11=%s", e.count(t), e.amount(t, 9), e.amount(t, 11))
	}
	// The re-read rows replaced the old ones instead of duplicating them.
	r, err := e.st.OpenPromoted(ctx, e.id)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	var distinct int64
	if err := r.DB.QueryRowContext(ctx, "SELECT count(DISTINCT id) FROM extract.main.data").Scan(&distinct); err != nil || distinct != 11 {
		t.Fatalf("distinct ids: %d %v", distinct, err)
	}
}

func TestIncrementalFallsBackToAFullLoad(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(t *testing.T, e *refreshEnv)
		reason string
	}{
		{"definition changed", func(t *testing.T, e *refreshEnv) {
			in := e.input()
			in.Strategy, in.StrategyCfg, in.Filter, in.Version = extract.StrategyAppend, extract.StrategyConfig{WatermarkColumn: "id"}, "id > 0", e.get(t).Version
			if _, err := e.svc.Update(t.Context(), e.id, in); err != nil {
				t.Fatal(err)
			}
		}, "definition changed"},
		{"source columns changed", func(_ *testing.T, e *refreshEnv) {
			e.src.honourColumns = false
			e.src.batches = func() []arrow.RecordBatch { return project(ordersRange(0, 10), `SELECT "id", "amount" FROM x`) }
		}, "columns changed"},
		{"erasure", func(t *testing.T, e *refreshEnv) {
			if _, err := e.svc.Erase(t.Context(), extract.EraseScope{DataSourceID: e.ds}); err != nil {
				t.Fatal(err)
			}
		}, "erased"},
		{"repeated failures", func(t *testing.T, e *refreshEnv) {
			if _, err := e.db.Pool.Exec(t.Context(), "UPDATE extract_definitions SET consecutive_failures = 2 WHERE id = $1", e.id); err != nil {
				t.Fatal(err)
			}
		}, "failed repeatedly"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := newRefreshEnv(t, nil)
			ctx := t.Context()
			e.strategy(t, extract.StrategyAppend, extract.StrategyConfig{WatermarkColumn: "id"})
			if err := e.ref.Run(ctx, e.id); err != nil {
				t.Fatal(err)
			}
			c.mutate(t, e)
			if err := e.ref.Run(ctx, e.id); err != nil {
				t.Fatal(err)
			}
			if strings.Contains(e.src.lastSQL(), "$1") {
				t.Fatalf("a delta query was the last: %s", e.src.lastSQL())
			}
			if !slices.Contains(e.rec.actions, "extract.refresh.full_forced") {
				t.Fatalf("audit: %v", e.rec.actions)
			}
			if x := e.get(t); x.Status != extract.StatusIdle || x.Serving == nil {
				t.Fatalf("after the fallback: %+v", x)
			}
		})
	}
}

func TestPeriodicFullRefreshCatchesDeletes(t *testing.T) {
	now := time.Now()
	e := newRefreshEnv(t, func(d *extract.RefresherDeps) { d.Now = func() time.Time { return now } })
	ctx := t.Context()
	e.strategy(t, extract.StrategyAppend, extract.StrategyConfig{WatermarkColumn: "id", FullRefreshEverySeconds: 3600})
	if err := e.ref.Run(ctx, e.id); err != nil {
		t.Fatal(err)
	}
	e.src.batches = func() []arrow.RecordBatch { return ordersRange(10, 11) }
	if err := e.ref.Run(ctx, e.id); err != nil || !strings.Contains(e.src.lastSQL(), "$1") {
		t.Fatalf("before the period: %v %s", err, e.src.lastSQL())
	}
	// A real clock jump of two hours: the stored generations are older than
	// the period, so the next refresh reads everything again.
	if _, err := e.db.Pool.Exec(ctx, "UPDATE extract_generations SET created_at = created_at - interval '2 hours' WHERE extract_id = $1", e.id); err != nil {
		t.Fatal(err)
	}
	e.src.batches = func() []arrow.RecordBatch { return orders(7) } // rows 8 to 10 were deleted at the source
	if err := e.ref.Run(ctx, e.id); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(e.src.lastSQL(), "$1") || e.count(t) != 7 {
		t.Fatalf("periodic full refresh: %s rows=%d", e.src.lastSQL(), e.count(t))
	}
}

func TestWatermarkMustBeMonotonic(t *testing.T) {
	e := newRefreshEnv(t, nil)
	ctx := t.Context()
	e.strategy(t, extract.StrategyAppend, extract.StrategyConfig{WatermarkColumn: "ratio"})
	if err := e.ref.Run(ctx, e.id); err != nil {
		t.Fatal(err)
	}
	if err := e.ref.Run(ctx, e.id); err != nil {
		t.Fatal(err)
	}
	if x := e.get(t); x.Status != extract.StatusFailed || !strings.Contains(x.LastError, "watermark") {
		t.Fatalf("a float watermark must fail the refresh: %+v", x)
	}
	if e.count(t) != 10 {
		t.Fatal("the serving generation changed")
	}
}
