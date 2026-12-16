// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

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

// A column denied to everyone is never extracted. Administrators bypass
// policies on the live source, so a query that reads that column must run
// there; every other query still comes from the extract with the same rows.
func TestColumnsDeniedToEveryoneRunLiveAndTheRestStaysInTheExtract(t *testing.T) {
	pgtest.Skip(t)
	h := newHarness(t, func(h *harness) {
		h.pol.Columns = append(h.pol.Columns, &semantic.ColumnPolicy{
			Name: "deny-secret-for-all", Model: "sales", Dimensions: []string{"secret"}, Action: semantic.ColumnDeny,
		})
	})
	ctx := t.Context()
	secret := semantic.Query{Dimensions: []semantic.QueryDim{{Field: "sales.secret"}}, Limit: 5}
	if h.plan(t, secret) != nil {
		t.Fatal("a query on a column the extract does not hold must run live")
	}
	if got := h.runLive(ctx, &secret, principals["admin"]); got.err != "" || len(got.rows) != 5 {
		t.Fatalf("administrators can still read it on the source: %+v", got)
	}
	rd, err := h.st.Open(ctx, h.generation(t))
	if err != nil {
		t.Fatal(err)
	}
	defer rd.Close()
	if _, err := rd.DB.QueryContext(ctx, `SELECT "secret" FROM extract.main.data`); err == nil {
		t.Fatal("the extract holds the denied column")
	}
	for _, c := range corpus() {
		if c.name == "denied column" {
			continue
		}
		q := c.q
		for _, who := range []string{"admin", "eu"} {
			want := h.runLive(ctx, &q, principals[who])
			got, routed := h.runExtract(ctx, &q, principals[who])
			if !routed {
				if !strings.HasPrefix(want.err, "compile:") {
					t.Fatalf("%s/%s was not routed (live: %q)", who, c.name, want.err)
				}
				continue // the compiler rejects it for this user on both paths
			}
			compare(t, want, got)
		}
	}
}

// An extract extended by upserts must match the source after it changed: new
// rows, and rows updated inside the lookback window. This also runs the delta
// query (a bound timestamp watermark) against a real PostgreSQL source.
func TestUpsertRefreshMatchesTheChangedSource(t *testing.T) {
	pgtest.Skip(t)
	h := newHarness(t, func(h *harness) {
		h.strategy = extract.StrategyUpsert
		h.cfg = extract.StrategyConfig{WatermarkColumn: "ordered_at", KeyColumns: []string{"id"}, LookbackSeconds: 6 * 3600}
	})
	ctx := t.Context()
	if _, err := h.pool.Exec(ctx, `UPDATE diff_sales SET amount = amount + 1000, status = 'paid'
		WHERE ordered_at > (SELECT max(ordered_at) FROM diff_sales) - interval '2 hours'`); err != nil {
		t.Fatal(err)
	}
	if _, err := h.pool.Exec(ctx, `INSERT INTO diff_sales
		SELECT 1000 + i, 'EU', 'late ' || i, 'new', i, i / 4.0, i * 10.5, true, DATE '2024-03-01',
		       (SELECT max(ordered_at) FROM diff_sales) + make_interval(mins => i), 'secret-late'
		FROM generate_series(1, 25) AS i`); err != nil {
		t.Fatal(err)
	}
	if err := h.ref.Run(ctx, h.extID); err != nil {
		t.Fatal(err)
	}
	g, err := h.st.Promoted(ctx, h.extID)
	if err != nil || g.FullRefresh || g.RowCount != 425 {
		t.Fatalf("expected a delta generation of 425 rows: %+v %v", g, err)
	}
	for _, c := range corpus() {
		if c.name == "denied column" {
			continue
		}
		q := c.q
		for _, who := range []string{"admin", "eu"} {
			want := h.runLive(ctx, &q, principals[who])
			got, routed := h.runExtract(ctx, &q, principals[who])
			if !routed {
				if !strings.HasPrefix(want.err, "compile:") {
					t.Fatalf("%s/%s was not routed", who, c.name)
				}
				continue
			}
			if msg := diff(want, got); msg != "" {
				t.Fatalf("%s/%s: %s", who, c.name, msg)
			}
		}
	}
}
