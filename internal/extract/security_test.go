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
	"testing"
	"time"

	"github.com/apache/arrow-go/v18/arrow"

	"github.com/AxelBroberg/kpivia/internal/authz"
	"github.com/AxelBroberg/kpivia/internal/extract"
	"github.com/AxelBroberg/kpivia/internal/extract/store"
)

func protect(cols ...string) func(*extract.RefresherDeps) {
	return func(d *extract.RefresherDeps) {
		d.Protected = func(_ context.Context, _ extract.SourceRef) ([]string, error) { return cols, nil }
	}
}

func TestColumnsDeniedToEveryoneAreNeverExtracted(t *testing.T) {
	e := newRefreshEnv(t, protect("Customer"))
	e.src.honourColumns = true
	ctx := t.Context()
	if err := e.ref.Run(ctx, e.id); err != nil {
		t.Fatal(err)
	}
	x := e.get(t)
	if x.Status != extract.StatusIdle || x.Serving == nil {
		t.Fatalf("refresh: %+v", x)
	}
	if got := e.src.lastSQL(); strings.Contains(got, "customer") || !strings.HasPrefix(got, `SELECT "id", "amount", "ratio", "paid", "day", "at" FROM`) {
		t.Fatalf("query: %s", got)
	}
	r, err := e.st.OpenPromoted(ctx, e.id)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if _, err := r.DB.QueryContext(ctx, "SELECT customer FROM extract.main.data"); err == nil {
		t.Fatal("the denied column is in the extract")
	}
	if slices.Contains(r.Gen.Columns, "customer") || len(r.Gen.Columns) != 6 {
		t.Fatalf("stored columns: %v", r.Gen.Columns)
	}
	if !slices.Contains(e.rec.actions, "extract.refresh.columns_excluded") {
		t.Fatalf("audit: %v", e.rec.actions)
	}

	// An explicit selection loses the denied column too; one that only names
	// denied columns cannot be extracted.
	in := e.input()
	in.Columns, in.Version = []string{"id", "customer"}, x.Version
	if _, err := e.svc.Update(ctx, e.id, in); err != nil {
		t.Fatal(err)
	}
	if err := e.ref.Run(ctx, e.id); err != nil {
		t.Fatal(err)
	}
	if got := e.src.lastSQL(); got != `SELECT "id" FROM "public"."orders"` {
		t.Fatalf("explicit selection: %s", got)
	}
	in.Columns, in.Version = []string{"customer"}, e.get(t).Version
	if _, err := e.svc.Update(ctx, e.id, in); err != nil {
		t.Fatal(err)
	}
	if err := e.ref.Run(ctx, e.id); err != nil {
		t.Fatal(err)
	}
	if x := e.get(t); x.Status != extract.StatusFailed {
		t.Fatalf("an extract of denied columns only must fail: %+v", x)
	}
}

func TestErasureReplacesDataAndDestroysOldGenerations(t *testing.T) {
	e := newRefreshEnv(t, nil)
	ctx := t.Context()
	if err := e.ref.Run(ctx, e.id); err != nil {
		t.Fatal(err)
	}
	old, err := e.st.OpenPromoted(ctx, e.id)
	if err != nil {
		t.Fatal(err)
	}
	oldGen := old.Gen.ID
	old.Close()

	ids, err := e.svc.Erase(ctx, extract.EraseScope{DataSourceID: e.ds, Schema: "public", Table: "orders"})
	if err != nil || len(ids) != 1 || ids[0] != e.id {
		t.Fatalf("erase: %v %v", ids, err)
	}
	// Not served while the erased data may still be in it.
	rt, err := e.svc.Routing(ctx, e.ds, "warehouse")
	if err != nil || len(rt.Candidates) != 0 {
		t.Fatalf("an extract pending erasure must not serve: %+v %v", rt.Candidates, err)
	}

	e.src.batches = func() []arrow.RecordBatch { return orders(8) } // the erased rows are gone
	if err := e.ref.Run(ctx, e.id); err != nil {
		t.Fatal(err)
	}
	if got := e.count(t); got != 8 {
		t.Fatalf("rows after erasure refresh: %d", got)
	}
	// The old generation is gone at once: key destroyed, file removed, and
	// the shrink guard did not block the smaller copy.
	if _, err := e.st.Open(ctx, oldGen); !errors.Is(err, store.ErrGone) {
		t.Fatalf("old generation: %v", err)
	}
	files, _ := filepath.Glob(filepath.Join(e.dir, "*"+oldGen.String()+"*"))
	if len(files) != 0 {
		t.Fatalf("old generation file still there: %v", files)
	}
	rt, err = e.svc.Routing(ctx, e.ds, "warehouse")
	if err != nil {
		t.Fatal(err)
	}
	_ = rt // serving again needs a mode; the marker is cleared:
	if !slices.Contains(e.rec.actions, "extract.erase.complete") || !slices.Contains(e.rec.actions, "extract.erase.request") {
		t.Fatalf("audit: %v", e.rec.actions)
	}
	var pending bool
	if err := e.db.Pool.QueryRow(ctx, "SELECT erase_requested_at IS NOT NULL FROM extract_definitions WHERE id = $1", e.id).Scan(&pending); err != nil || pending {
		t.Fatalf("erasure marker: %v %v", pending, err)
	}
}

func TestErasureNeedsManageRights(t *testing.T) {
	e := newRefreshEnv(t, nil)
	e.chk.levels[e.ds] = authz.LevelView
	if _, err := e.svc.Erase(t.Context(), extract.EraseScope{DataSourceID: e.ds}); !errors.Is(err, authz.ErrDenied) {
		t.Fatalf("erase without manage rights: %v", err)
	}
	if _, err := e.svc.PurgeData(t.Context(), e.id); !errors.Is(err, authz.ErrDenied) {
		t.Fatalf("purge without manage rights: %v", err)
	}
}

func TestPurgeDestroysDataAndPauses(t *testing.T) {
	e := newRefreshEnv(t, nil)
	ctx := t.Context()
	if err := e.ref.Run(ctx, e.id); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.PurgeData(ctx, e.id); err != nil {
		t.Fatal(err)
	}
	// The store's own tests prove that Purge destroys keys and files; here
	// the service must call it and pause the extract.
	if len(e.pg.ids) != 1 || e.pg.ids[0] != e.id {
		t.Fatalf("purger calls: %v", e.pg.ids)
	}
	if x := e.get(t); x.Input.Enabled || x.NextRefresh != nil {
		t.Fatalf("after purge: %+v", x)
	}
	if !slices.Contains(e.rec.actions, "extract.purge") {
		t.Fatalf("audit: %v", e.rec.actions)
	}
}

func TestIdleExtractsAreEmptiedAndPaused(t *testing.T) {
	e := newRefreshEnv(t, nil)
	ctx := t.Context()
	in := e.input()
	in.IdleDays, in.Version = 7, 1
	if _, err := e.svc.Update(ctx, e.id, in); err != nil {
		t.Fatal(err)
	}
	if err := e.ref.Run(ctx, e.id); err != nil {
		t.Fatal(err)
	}
	if err := e.ref.EnforceRetention(ctx); err != nil {
		t.Fatal(err)
	}
	if e.get(t).Serving == nil {
		t.Fatal("a fresh extract was retired")
	}
	if _, err := e.db.Pool.Exec(ctx, "UPDATE extract_definitions SET last_used_at = now() - interval '8 days' WHERE id = $1", e.id); err != nil {
		t.Fatal(err)
	}
	if err := e.ref.EnforceRetention(ctx); err != nil {
		t.Fatal(err)
	}
	x := e.get(t)
	if x.Serving != nil || x.Input.Enabled || !strings.Contains(x.LastError, "7 days") {
		t.Fatalf("idle extract: %+v", x)
	}
	if !slices.Contains(e.rec.actions, "extract.retention.idle") {
		t.Fatalf("audit: %v", e.rec.actions)
	}
}

func TestOldGenerationsAreRetiredAtTheAbsoluteLimit(t *testing.T) {
	e := newRefreshEnv(t, func(d *extract.RefresherDeps) { d.Config.MaxAge = 24 * time.Hour })
	ctx := t.Context()
	if err := e.ref.Run(ctx, e.id); err != nil {
		t.Fatal(err)
	}
	if err := e.ref.EnforceRetention(ctx); err != nil || e.get(t).Serving == nil {
		t.Fatalf("young generation: %v", err)
	}
	if _, err := e.db.Pool.Exec(ctx, "UPDATE extract_generations SET created_at = now() - interval '2 days' WHERE extract_id = $1", e.id); err != nil {
		t.Fatal(err)
	}
	if err := e.ref.EnforceRetention(ctx); err != nil {
		t.Fatal(err)
	}
	x := e.get(t)
	if x.Serving != nil || !x.Input.Enabled {
		t.Fatalf("expired generation must stop serving but stay scheduled: %+v", x)
	}
	if !slices.Contains(e.rec.actions, "extract.retention.expired") {
		t.Fatalf("audit: %v", e.rec.actions)
	}
}
