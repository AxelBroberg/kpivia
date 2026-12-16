//go:build cgo

package route_test

import (
	"strings"
	"testing"
	"time"

	"github.com/AxelBroberg/kpivia/internal/datasource"
	"github.com/AxelBroberg/kpivia/internal/extract"
	"github.com/AxelBroberg/kpivia/internal/extract/route"
	"github.com/AxelBroberg/kpivia/internal/semantic"
	"github.com/AxelBroberg/kpivia/internal/testutil/pgtest"
)

func (h *harness) plan(t *testing.T, q semantic.Query) *route.Decision {
	t.Helper()
	return h.router.Plan(t.Context(), route.Input{
		Project: h.proj, Query: &q, DataSourceID: h.dsID(t.Context()), DataSourceName: "warehouse",
		Options: semantic.CompileOptions{Policies: h.pol, Principal: principals["admin"]},
	})
}

var countQuery = semantic.Query{Measures: []string{"sales.orders"}}

func TestModesDecideRouting(t *testing.T) {
	pgtest.Skip(t)
	h := newHarness(t)
	ctx := t.Context()
	ds := h.dsID(ctx)

	if h.plan(t, countQuery) == nil {
		t.Fatal("extract mode with a fresh extract must route")
	}
	if _, err := h.svc.SetMode(ctx, extract.ScopeDataSource, ds, extract.ModeLive); err != nil {
		t.Fatal(err)
	}
	if h.plan(t, countQuery) != nil {
		t.Fatal("live mode must not route")
	}

	// auto: fresh extracts serve, stale ones do not; extract mode always serves.
	if _, err := h.svc.SetMode(ctx, extract.ScopeDataSource, ds, extract.ModeAuto); err != nil {
		t.Fatal(err)
	}
	d := h.plan(t, countQuery)
	if d == nil || d.Route.Generation != 1 || d.Route.MaxStaleness != time.Hour || d.Route.RefreshedAt.IsZero() {
		t.Fatalf("auto mode with a fresh extract: %+v", d)
	}
	h.router.Now = func() time.Time { return time.Now().Add(2 * time.Hour) }
	if h.plan(t, countQuery) != nil {
		t.Fatal("auto mode must not use an extract older than its maximum staleness")
	}
	if _, err := h.svc.SetMode(ctx, extract.ScopeDataSource, ds, extract.ModeExtract); err != nil {
		t.Fatal(err)
	}
	if h.plan(t, countQuery) == nil {
		t.Fatal("extract mode serves stale data, with its freshness shown")
	}
}

func TestQueriesThePlannerCannotServeRunLive(t *testing.T) {
	pgtest.Skip(t)
	h := newHarness(t)

	two := semantic.Query{Measures: []string{"sales.orders"}, Dimensions: []semantic.QueryDim{{Field: "other.name"}}}
	if h.plan(t, two) != nil {
		t.Fatal("queries over several models run live")
	}

	// A raw SQL expression is source SQL, not DuckDB SQL.
	h.proj.Models[0].Dimensions = append(h.proj.Models[0].Dimensions,
		&semantic.Dimension{Name: "shout", Type: semantic.TypeString, Expr: "upper(${region})"})
	if h.plan(t, countQuery) != nil {
		t.Fatal("a model with raw SQL expressions runs live")
	}
}

func TestEndpointsOfTheRouteReadOnlyTheGeneration(t *testing.T) {
	pgtest.Skip(t)
	h := newHarness(t)
	d := h.plan(t, countQuery)
	if d == nil {
		t.Fatal("not routed")
	}
	if got := d.Compiled.SQL; !strings.Contains(got, `"extract"."main"."data"`) {
		t.Fatalf("SQL does not read the extract table: %s", got)
	}
	res := drain(d.Route.Open(t.Context(), datasource.Query{SQL: d.Compiled.SQL, Args: d.Compiled.Args}))
	if res.err != "" || len(res.rows) != 1 || res.rows[0][0] != int64(400) {
		t.Fatalf("result: %+v", res)
	}
}

// The harness must be able to fail: a result that differs is reported.
func TestHarnessDetectsDifferences(t *testing.T) {
	pgtest.Skip(t)
	h := newHarness(t)
	q := semantic.Query{Measures: []string{"sales.orders"}}
	want := h.runLive(t.Context(), &q, principals["admin"])
	got, ok := h.runExtract(t.Context(), &q, principals["admin"])
	if !ok {
		t.Fatal("not routed")
	}
	if msg := diff(want, got); msg != "" {
		t.Fatalf("results differ: %s", msg)
	}
	got.rows[0][0] = int64(399)
	if diff(want, got) == "" {
		t.Fatal("a different count was accepted")
	}
}
