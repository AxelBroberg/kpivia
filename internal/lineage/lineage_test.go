// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package lineage

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/AxelBroberg/kpivia/internal/semantic"
)

func TestParseSQLTables(t *testing.T) {
	cases := []struct {
		name string
		sql  string
		want []TableRef
		low  bool // score below the plain value
	}{
		{"simple", "SELECT * FROM orders", []TableRef{{Name: "orders"}}, false},
		{"schema and join", `select o.id from public.orders o join "Sales"."customers" c on c.id = o.cid`,
			[]TableRef{{Schema: "public", Name: "orders"}, {Schema: "Sales", Name: "customers"}}, false},
		{"comma join", "select * from a x, b y, c", []TableRef{{Name: "a"}, {Name: "b"}, {Name: "c"}}, false},
		{"comments and strings", "-- from hidden\nselect 'from fake' as x /* join nope */ from real_t", []TableRef{{Name: "real_t"}}, false},
		{"cte", "with recent as (select * from orders) select * from recent", []TableRef{{Name: "orders"}}, true},
		{"subquery", "select * from (select * from orders) t", []TableRef{{Name: "orders"}}, true},
		{"extract", "select extract(year from created_at) from orders", []TableRef{{Name: "orders"}}, false},
		{"function", "select * from generate_series(1, 3) g", nil, true},
		{"template", "select * from orders where d > {{start}}", []TableRef{{Name: "orders"}}, true},
		{"bracket and backtick", "select 1 from [dbo].[t1] join `p`.`t2` on 1=1", []TableRef{{Schema: "dbo", Name: "t1"}, {Schema: "p", Name: "t2"}}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, score := ParseSQLTables(c.sql)
			if !reflect.DeepEqual(got, c.want) {
				t.Fatalf("tables = %v, want %v", got, c.want)
			}
			if c.low != (score < 0.9) {
				t.Fatalf("score = %v, low = %v", score, c.low)
			}
		})
	}
}

func fixture(t *testing.T) Inputs {
	t.Helper()
	orders := &semantic.Model{
		Name: "orders", Label: "Orders", DataSource: "warehouse",
		Table: &semantic.TableRef{Schema: "public", Name: "orders"},
		Dimensions: []*semantic.Dimension{
			{Name: "status", Type: "string"},
			{Name: "region", Type: "string", Expr: "upper(${region_code})"},
		},
		Measures: []*semantic.Measure{
			{Name: "revenue", Agg: "sum", Column: "amount"},
			{Name: "orders", Agg: "count"},
			{Name: "paid_revenue", Agg: "sum", Column: "amount", Filters: []*semantic.Filter{{Dimension: "status", Op: "eq", Values: []any{"paid"}}}},
		},
		Metrics: []*semantic.Metric{
			{Name: "aov", Type: semantic.MetricRatio, Numerator: "revenue", Denominator: "orders"},
			{Name: "net", Type: semantic.MetricDerived, Expr: "${revenue} - ${customers.refunds}"},
		},
		Segments: []*semantic.Segment{{Name: "paid", Filters: []*semantic.Filter{{Dimension: "status", Op: "eq", Values: []any{"paid"}}}}},
		Joins:    []*semantic.Join{{Model: "customers", Relationship: semantic.ManyToOne}},
	}
	customers := &semantic.Model{
		Name: "customers", DataSource: "warehouse", Table: &semantic.TableRef{Schema: "public", Name: "customers"},
		Measures: []*semantic.Measure{{Name: "refunds", Agg: "sum", Column: "refund_total"}},
	}
	sqlModel := &semantic.Model{
		Name: "legacy", DataSource: "warehouse", SQL: "select * from public.orders join archive",
		Dimensions: []*semantic.Dimension{{Name: "id", Type: "string"}},
	}
	q := func(s string) json.RawMessage { return json.RawMessage(s) }
	return Inputs{
		DataSources: []DataSource{{ID: "ds1", Name: "warehouse"}},
		Models:      []Model{{ID: "m1", Model: orders}, {ID: "m2", Model: customers}, {ID: "m3", Model: sqlModel}},
		Questions: []Content{
			{ID: "q1", Name: "Revenue by status", Definition: q(`{"kind":"semantic","modelId":"m1","query":{"measures":["revenue"],"dimensions":[{"field":"status"}]}}`)},
			{ID: "q2", Name: "Raw orders", Definition: q(`{"kind":"sql","dataSourceId":"ds1","sql":"select * from public.orders"}`)},
			{ID: "q3", Name: "Paid", Definition: q(`{"kind":"semantic","modelId":"m1","query":{"measures":["orders"],"segments":["paid"]}}`)},
		},
		Dashboards: []Content{
			{ID: "d1", Name: "Sales", Definition: q(`{"cards":[{"type":"question","questionId":"q1"},{"type":"text"}],"filters":[{"mappings":[{"modelId":"m1","field":"region"}]}]}`)},
		},
		Extracts:      []Extract{{ID: "e1", Name: "Orders extract", DataSourceID: "ds1", SourceKind: "table", SourceSchema: "public", SourceTable: "orders", Columns: []string{"amount"}}},
		Alerts:        []Scheduled{{ID: "a1", Name: "Revenue drop", TargetKind: "question", TargetID: "q1"}, {ID: "a2", Name: "Hidden target", TargetKind: "question", TargetID: "gone"}},
		Subscriptions: []Scheduled{{ID: "s1", Name: "Weekly", TargetKind: "question", TargetID: "q1"}},
	}
}

func hasEdge(g *Graph, from, to string) (Edge, bool) {
	for _, e := range g.edges {
		if e.From == from && e.To == to {
			return e, true
		}
	}
	return Edge{}, false
}

func TestBuildEdges(t *testing.T) {
	g := Build(fixture(t))
	exact := [][2]string{
		{"datasource:ds1", "table:ds1:public.orders"},
		{"table:ds1:public.orders", "model:m1"},
		{"table:ds1:public.orders", "column:ds1:public.orders#amount"},
		{"column:ds1:public.orders#amount", "measure:m1.revenue"},
		{"column:ds1:public.orders#region_code", "dimension:m1.region"},
		{"dimension:m1.status", "measure:m1.paid_revenue"},
		{"measure:m1.revenue", "metric:m1.aov"},
		{"measure:m1.orders", "metric:m1.aov"},
		{"measure:m2.refunds", "metric:m1.net"}, // qualified reference
		{"model:m2", "model:m1"},                // join
		{"measure:m1.revenue", "question:q1"},
		{"dimension:m1.status", "question:q3"}, // through the segment
		{"question:q1", "dashboard:d1"},
		{"dimension:m1.region", "dashboard:d1"}, // dashboard filter
		{"question:q1", "alert:a1"},
		{"question:q1", "subscription:s1"},
		{"table:ds1:public.orders", "extract:e1"},
		{"column:ds1:public.orders#amount", "extract:e1"},
	}
	for _, p := range exact {
		e, ok := hasEdge(g, p[0], p[1])
		if !ok {
			t.Errorf("missing edge %s -> %s", p[0], p[1])
		} else if e.Confidence != Exact || e.Score != 1 {
			t.Errorf("edge %s -> %s should be exact, got %v", p[0], p[1], e)
		}
	}
	if _, ok := g.Node("alert:a2"); ok {
		t.Error("an alert on an invisible question must not appear")
	}
	// Saved SQL is best effort with a confidence.
	e, ok := hasEdge(g, "table:ds1:public.orders", "question:q2")
	if !ok || e.Confidence != BestEffort || e.Score <= 0 || e.Score >= 1 {
		t.Errorf("SQL question edge = %v, %v", e, ok)
	}
	// A SQL model reads an unknown table, which becomes a node.
	if _, ok := hasEdge(g, "table:ds1:.archive", "model:m3"); !ok {
		t.Error("unresolved SQL table should be created and linked")
	}
}

func TestImpact(t *testing.T) {
	g := Build(fixture(t))
	imp, ok := g.ImpactOf("column:ds1:public.orders#amount")
	if !ok {
		t.Fatal("column not found")
	}
	got := map[string]Affected{}
	for _, a := range imp.Affected {
		got[a.Node.ID] = a
	}
	for _, id := range []string{"measure:m1.revenue", "metric:m1.aov", "question:q1", "dashboard:d1", "alert:a1", "subscription:s1", "extract:e1"} {
		if _, ok := got[id]; !ok {
			t.Errorf("%s should be affected", id)
		}
	}
	if got["dashboard:d1"].Distance != 3 || got["dashboard:d1"].Confidence != Exact {
		t.Errorf("dashboard impact = %+v", got["dashboard:d1"])
	}
	if imp.Counts[KindQuestion] != 1 {
		t.Errorf("question count = %d", imp.Counts[KindQuestion])
	}
	// The table feeds a best-effort SQL question too.
	tab, _ := g.ImpactOf("table:ds1:public.orders")
	for _, a := range tab.Affected {
		if a.Node.ID == "question:q2" && (a.Confidence != BestEffort || a.Score >= 1) {
			t.Errorf("q2 should be best effort: %+v", a)
		}
	}
	if _, ok := g.ImpactOf("question:nope"); ok {
		t.Error("unknown node")
	}
}

func TestAround(t *testing.T) {
	g := Build(fixture(t))
	v, ok := g.Around("question:q1", 1, 1)
	if !ok {
		t.Fatal("focus missing")
	}
	ids := map[string]bool{}
	for _, n := range v.Nodes {
		ids[n.ID] = true
	}
	for _, id := range []string{"question:q1", "measure:m1.revenue", "dimension:m1.status", "dashboard:d1", "alert:a1"} {
		if !ids[id] {
			t.Errorf("%s missing from view", id)
		}
	}
	if ids["column:ds1:public.orders#amount"] {
		t.Error("two steps away must not be included at depth 1")
	}
	if _, ok := g.Around("question:zzz", 1, 1); ok {
		t.Error("unknown focus")
	}
}

func TestOverviewOmitsColumns(t *testing.T) {
	v := Build(fixture(t)).Overview()
	for _, n := range v.Nodes {
		if n.Kind == KindColumn {
			t.Fatalf("overview has column %s", n.ID)
		}
	}
	for _, e := range v.Edges {
		if e.From[:6] == "column" || e.To[:6] == "column" {
			t.Fatalf("overview has column edge %v", e)
		}
	}
}

// Dropping an object from the input removes it and every edge to it: lineage
// cannot reveal what the caller was not given.
func TestHiddenObjectsAreAbsent(t *testing.T) {
	in := fixture(t)
	in.Questions = in.Questions[1:] // q1 hidden
	g := Build(in)
	for _, id := range []string{"question:q1", "alert:a1", "subscription:s1"} {
		if _, ok := g.Node(id); ok {
			t.Errorf("%s should be absent", id)
		}
	}
	for _, e := range g.edges {
		if e.From == "question:q1" || e.To == "question:q1" {
			t.Errorf("edge to hidden question: %v", e)
		}
	}
	// The dashboard card for the hidden question yields no edge.
	if _, ok := hasEdge(g, "question:q1", "dashboard:d1"); ok {
		t.Error("card edge to hidden question")
	}
}

func TestDiffModelAndPreview(t *testing.T) {
	in := fixture(t)
	old := in.Models[0].Model
	next := *old
	next.Dimensions = []*semantic.Dimension{
		{Name: "status", Type: "string", Label: "Order status"}, // label only: not breaking
		// region removed
	}
	next.Measures = []*semantic.Measure{
		{Name: "revenue", Agg: "avg", Column: "amount"}, // aggregation changed
		old.Measures[1], old.Measures[2],
	}
	next.Metrics = old.Metrics
	changes := DiffModel("m1", old, &next)
	got := map[string]string{}
	for _, c := range changes {
		got[c.Node] = c.Change
	}
	want := map[string]string{"dimension:m1.region": ChangeRemoved, "measure:m1.revenue": ChangeChanged}
	if len(got) != len(want) {
		t.Fatalf("changes = %v, want %v", got, want)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %q, want %q", k, got[k], v)
		}
	}
	p := Build(in).PreviewChanges(changes)
	ids := map[string]bool{}
	for _, a := range p.Affected {
		ids[a.Node.ID] = true
	}
	for _, id := range []string{"question:q1", "dashboard:d1", "alert:a1", "subscription:s1", "metric:m1.aov"} {
		if !ids[id] {
			t.Errorf("%s should be affected", id)
		}
	}
	// A source change on the model reaches everything on it.
	next2 := *old
	next2.Table = &semantic.TableRef{Schema: "public", Name: "orders_v2"}
	c2 := DiffModel("m1", old, &next2)
	if len(c2) != 1 || c2[0].Change != ChangeSource || c2[0].Node != "model:m1" {
		t.Errorf("source change = %v", c2)
	}
	if len(DiffModel("m1", old, old)) != 0 {
		t.Error("identical models have no changes")
	}
}

func TestQualitySignals(t *testing.T) {
	in := fixture(t)
	in.Models[0].Model.Certified = true
	in.Models[0].Model.Owner = "finance@example.com"
	in.Models[0].Model.Measures[0].Deprecated = true // revenue
	g := Build(in)

	q := func(id string) *Quality {
		n, ok := g.Node(id)
		if !ok {
			t.Fatalf("no node %s", id)
		}
		return n.Quality
	}
	if m := q("model:m1"); !m.Certified || m.Contact != "finance@example.com" {
		t.Errorf("model quality = %+v", m)
	}
	if f := q("measure:m1.revenue"); !f.Certified || !f.Deprecated {
		t.Errorf("field quality = %+v", f)
	}
	// Everything built on the deprecated measure says so; the measure itself does not.
	for _, id := range []string{"metric:m1.aov", "question:q1", "dashboard:d1", "alert:a1", "subscription:s1"} {
		got := q(id)
		if got == nil || len(got.DeprecatedUpstream) == 0 || got.DeprecatedUpstream[0] != "measure:m1.revenue" {
			t.Errorf("%s upstream flags = %+v", id, got)
		}
	}
	if len(q("measure:m1.revenue").DeprecatedUpstream) != 0 {
		t.Error("an object is not downstream of itself")
	}
	// Unrelated content is unflagged.
	if f, _ := g.FlagsOf("question:q3"); f.DeprecatedUpstream != 0 {
		t.Errorf("q3 flags = %+v", f)
	}
}

func TestStaleExtractFlagsDependantsOnlyWhenServing(t *testing.T) {
	for _, serving := range []bool{true, false} {
		in := fixture(t)
		in.Extracts[0].Stale, in.Extracts[0].Serving = StaleOverdue, serving
		g := Build(in)
		f, _ := g.FlagsOf("question:q1")
		if serving && f.StaleUpstream == 0 {
			t.Error("a stale extract that serves queries must flag content on its table")
		}
		if !serving && f.StaleUpstream != 0 {
			t.Error("an extract that serves nothing must not flag content")
		}
		own, _ := g.FlagsOf("extract:e1")
		if !own.Stale {
			t.Error("the stale extract itself is stale")
		}
	}
}

func TestSchemaStalenessDoesNotSpread(t *testing.T) {
	in := fixture(t)
	in.DataSources[0].SchemaStale = true
	g := Build(in)
	if f, _ := g.FlagsOf("datasource:ds1"); !f.Stale {
		t.Error("data source should be stale")
	}
	if f, _ := g.FlagsOf("question:q1"); f.StaleUpstream != 0 {
		t.Error("old catalogue must not flag questions")
	}
}
