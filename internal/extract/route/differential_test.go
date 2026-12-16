// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

//go:build cgo

package route_test

// The differential harness (issue #141): for every policy type and a corpus
// of semantic queries, a query answered from a fresh extract must return the
// same rows as the live source. The live source is a real PostgreSQL server
// reached through the PostgreSQL connector, so differences between the
// PostgreSQL and DuckDB dialects show up here.

import (
	"context"
	"fmt"
	"math"
	"math/big"
	"net"
	"net/url"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/AxelBroberg/kpivia/internal/audit"
	"github.com/AxelBroberg/kpivia/internal/authz"
	"github.com/AxelBroberg/kpivia/internal/crypto"
	"github.com/AxelBroberg/kpivia/internal/datasource"
	"github.com/AxelBroberg/kpivia/internal/datasource/connectors/postgres"
	"github.com/AxelBroberg/kpivia/internal/extract"
	"github.com/AxelBroberg/kpivia/internal/extract/route"
	"github.com/AxelBroberg/kpivia/internal/extract/store"
	"github.com/AxelBroberg/kpivia/internal/query"
	"github.com/AxelBroberg/kpivia/internal/semantic"
	postgresdialect "github.com/AxelBroberg/kpivia/internal/semantic/dialect/postgres"
	"github.com/AxelBroberg/kpivia/internal/testutil/pgtest"
)

func TestMain(m *testing.M) { pgtest.Main(m) }

// allowAll grants everything: authorisation is not what this package tests.
type allowAll struct{}

func (allowAll) Require(context.Context, authz.Permission) error { return nil }
func (allowAll) RequireResource(context.Context, authz.Level, authz.Resource) error {
	return nil
}
func (allowAll) Filter(_ context.Context, _ authz.Level, _ string, ids []uuid.UUID) ([]uuid.UUID, error) {
	return ids, nil
}

// testDialer reaches the test server, which may listen on a unix socket.
type testDialer struct{ socketDir string }

func (d testDialer) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	var nd net.Dialer
	if d.socketDir != "" {
		_, port, _ := net.SplitHostPort(address)
		return nd.DialContext(ctx, "unix", filepath.Join(d.socketDir, ".s.PGSQL."+port))
	}
	return nd.DialContext(ctx, network, address)
}

func liveConfig(t testing.TB, db *pgtest.DB) (datasource.Config, testDialer) {
	t.Helper()
	u, err := url.Parse(db.URL)
	if err != nil {
		t.Fatal(err)
	}
	cfg := datasource.Config{Database: db.Name, Username: u.User.Username(), Host: u.Hostname(), TLS: datasource.TLSConfig{Mode: datasource.TLSDisable}}
	cfg.Password, _ = u.User.Password()
	port := u.Port()
	var d testDialer
	if h := u.Query().Get("host"); strings.HasPrefix(h, "/") {
		d.socketDir, cfg.Host = h, "localhost"
		port = u.Query().Get("port")
	}
	if port != "" {
		n, _ := strconv.Atoi(port)
		cfg.Port = n
	}
	return cfg, d
}

const fixtureSQL = `
CREATE TABLE public.diff_sales (
    id         bigint PRIMARY KEY,
    region     text,
    customer   text,
    status     text,
    qty        integer,
    price      double precision,
    amount     numeric(12,2),
    paid       boolean,
    ship_date  date,
    ordered_at timestamptz,
    secret     text
);
INSERT INTO public.diff_sales
SELECT i,
       (ARRAY['EU','US','APAC', NULL])[1 + i % 4],
       CASE WHEN i % 11 = 0 THEN NULL ELSE 'customer ' || (i % 17) END,
       (ARRAY['new','paid','shipped','returned'])[1 + i % 4],
       CASE WHEN i % 13 = 0 THEN NULL ELSE (i * 7) % 50 END,
       CASE WHEN i % 9 = 0 THEN NULL ELSE ((i * 37) % 1000) / 8.0 END,
       CASE WHEN i % 10 = 0 THEN NULL ELSE ((i * 913) % 100000) / 100.0 END,
       CASE WHEN i % 7 = 0 THEN NULL ELSE i % 2 = 0 END,
       DATE '2023-12-20' + (i % 70),
       TIMESTAMPTZ '2023-12-31 22:30:00+00' + make_interval(hours => (i * 29) % 2000, mins => i % 60),
       'secret-' || i
FROM generate_series(1, 400) AS i;`

func project() *semantic.Project {
	dim := func(name string, t semantic.DataType) *semantic.Dimension {
		return &semantic.Dimension{Name: name, Type: t}
	}
	customer := dim("customer", semantic.TypeString)
	customer.PII = semantic.PIIName
	return &semantic.Project{Version: 1, Models: []*semantic.Model{{
		Name: "sales", DataSource: "warehouse", Table: &semantic.TableRef{Schema: "public", Name: "diff_sales"},
		PrimaryKey: []string{"id"},
		Dimensions: []*semantic.Dimension{
			dim("id", semantic.TypeInteger), dim("region", semantic.TypeString), customer, dim("status", semantic.TypeString),
			dim("qty", semantic.TypeInteger), dim("price", semantic.TypeFloat), dim("amount", semantic.TypeDecimal),
			dim("paid", semantic.TypeBoolean), dim("ship_date", semantic.TypeDate), dim("ordered_at", semantic.TypeTimestampTZ),
			dim("secret", semantic.TypeString),
		},
		Measures: []*semantic.Measure{
			{Name: "orders", Agg: semantic.AggCount},
			{Name: "revenue", Agg: semantic.AggSum, Column: "amount"},
			{Name: "avg_amount", Agg: semantic.AggAvg, Column: "amount"},
			{Name: "units", Agg: semantic.AggSum, Column: "qty"},
			{Name: "avg_price", Agg: semantic.AggAvg, Column: "price"},
			{Name: "max_qty", Agg: semantic.AggMax, Column: "qty"},
			{Name: "first_ship", Agg: semantic.AggMin, Column: "ship_date"},
			{Name: "customers", Agg: semantic.AggCountDistinct, Column: "customer"},
			{Name: "paid_revenue", Agg: semantic.AggSum, Column: "amount", Filters: []*semantic.Filter{
				{Dimension: "paid", Op: semantic.OpEq, Values: []any{true}}}},
		},
		Metrics: []*semantic.Metric{
			{Name: "revenue_per_order", Type: semantic.MetricRatio, Numerator: "revenue", Denominator: "orders"},
			{Name: "revenue_per_unit", Type: semantic.MetricDerived, Expr: "${revenue} / ${units}"},
		},
		Segments: []*semantic.Segment{{Name: "big", Filters: []*semantic.Filter{
			{Dimension: "amount", Op: semantic.OpGte, Values: []any{500}}}}},
	}}}
}

func policies() *semantic.PolicySet {
	return &semantic.PolicySet{
		Rows: []*semantic.RowPolicy{{
			Name: "region-scope", Model: "sales", ExemptGroups: []string{"admins"},
			Filters: []*semantic.PolicyFilter{{Dimension: "region", Op: semantic.OpIn, UserAttribute: "region"}},
		}},
		Columns: []*semantic.ColumnPolicy{
			{Name: "mask-pii", PII: []semantic.PIIKind{semantic.PIIName}, Action: semantic.ColumnMask, ExemptGroups: []string{"admins"}},
			{Name: "deny-secret", Model: "sales", Dimensions: []string{"secret"}, Action: semantic.ColumnDeny, ExemptGroups: []string{"admins"}},
		},
	}
}

var principals = map[string]*semantic.Principal{
	"admin":    {UserID: "u-admin", Groups: []string{"admins"}, Unrestricted: true},
	"eu":       {UserID: "u-eu", Groups: []string{"analysts"}, Attributes: map[string][]string{"region": {"EU"}}},
	"two":      {UserID: "u-two", Groups: []string{"analysts"}, Attributes: map[string][]string{"region": {"US", "APAC"}}},
	"no-scope": {UserID: "u-none", Groups: []string{"analysts"}},
}

func dims(fields ...string) []semantic.QueryDim {
	var out []semantic.QueryDim
	for _, f := range fields {
		out = append(out, semantic.QueryDim{Field: f})
	}
	return out
}

func grain(field string, g semantic.TimeGrain) semantic.QueryDim {
	return semantic.QueryDim{Field: field, Grain: g}
}

type diffCase struct {
	name string
	q    semantic.Query
	// denied: the compiler rejects the query for restricted users; both
	// paths must reject it the same way.
}

func corpus() []diffCase {
	m := func(names ...string) []string {
		var out []string
		for _, n := range names {
			out = append(out, "sales."+n)
		}
		return out
	}
	return []diffCase{
		{"count", semantic.Query{Measures: m("orders")}},
		{"sum and avg", semantic.Query{Measures: m("revenue", "avg_amount", "units", "avg_price", "max_qty")}},
		{"by region", semantic.Query{Measures: m("orders", "revenue"), Dimensions: dims("sales.region"), Sort: []semantic.QuerySort{{Field: "sales.region"}}}},
		{"by status and region", semantic.Query{Measures: m("orders", "units"), Dimensions: dims("sales.status", "sales.region")}},
		{"count distinct", semantic.Query{Measures: m("customers", "orders"), Dimensions: dims("sales.status")}},
		{"by customer", semantic.Query{Measures: m("orders"), Dimensions: dims("sales.customer")}},
		{"ratio metric", semantic.Query{Measures: m("revenue_per_order"), Dimensions: dims("sales.status")}},
		{"derived metric", semantic.Query{Measures: m("revenue_per_unit"), Dimensions: dims("sales.region")}},
		{"filtered measure", semantic.Query{Measures: m("paid_revenue", "revenue"), Dimensions: dims("sales.status")}},
		{"by month", semantic.Query{Measures: m("orders", "revenue"), Dimensions: []semantic.QueryDim{grain("sales.ordered_at", semantic.GrainMonth)}}},
		{"by week", semantic.Query{Measures: m("orders"), Dimensions: []semantic.QueryDim{grain("sales.ordered_at", semantic.GrainWeek)}}},
		{"by day in zone", semantic.Query{TimeZone: "Europe/Stockholm", Measures: m("orders"), Dimensions: []semantic.QueryDim{grain("sales.ordered_at", semantic.GrainDay)}}},
		{"by hour in zone", semantic.Query{TimeZone: "America/New_York", Measures: m("orders"), Dimensions: []semantic.QueryDim{grain("sales.ordered_at", semantic.GrainHour)}, Limit: 50}},
		{"by ship month", semantic.Query{Measures: m("orders", "first_ship"), Dimensions: []semantic.QueryDim{grain("sales.ship_date", semantic.GrainMonth)}}},
		{"by quarter", semantic.Query{Measures: m("revenue"), Dimensions: []semantic.QueryDim{grain("sales.ship_date", semantic.GrainQuarter)}}},
		{"by paid", semantic.Query{Measures: m("orders"), Dimensions: dims("sales.paid")}},
		{"filter eq", semantic.Query{Measures: m("orders"), Filters: []*semantic.QueryFilter{{Field: "sales.status", Op: semantic.OpEq, Values: []any{"paid"}}}}},
		{"filter in", semantic.Query{Measures: m("orders"), Dimensions: dims("sales.region"), Filters: []*semantic.QueryFilter{{Field: "sales.status", Op: semantic.OpIn, Values: []any{"paid", "new"}}}}},
		{"filter between", semantic.Query{Measures: m("orders"), Filters: []*semantic.QueryFilter{{Field: "sales.qty", Op: semantic.OpBetween, Values: []any{10, 30}}}}},
		{"filter contains", semantic.Query{Measures: m("orders"), Filters: []*semantic.QueryFilter{{Field: "sales.customer", Op: semantic.OpContains, Values: []any{"er 1"}}}}},
		{"filter starts with", semantic.Query{Measures: m("orders"), Filters: []*semantic.QueryFilter{{Field: "sales.customer", Op: semantic.OpStartsWith, Values: []any{"customer 1"}}}}},
		{"filter null", semantic.Query{Measures: m("orders"), Dimensions: dims("sales.status"), Filters: []*semantic.QueryFilter{{Field: "sales.region", Op: semantic.OpIsNull}}}},
		{"filter not null", semantic.Query{Measures: m("orders"), Filters: []*semantic.QueryFilter{{Field: "sales.price", Op: semantic.OpNotNull}}}},
		{"filter date", semantic.Query{Measures: m("orders"), Filters: []*semantic.QueryFilter{{Field: "sales.ship_date", Op: semantic.OpGte, Values: []any{"2024-01-15"}}}}},
		{"filter timestamp", semantic.Query{Measures: m("orders"), Filters: []*semantic.QueryFilter{{Field: "sales.ordered_at", Op: semantic.OpLt, Values: []any{"2024-01-10T00:00:00Z"}}}}},
		{"filter decimal", semantic.Query{Measures: m("orders"), Filters: []*semantic.QueryFilter{{Field: "sales.amount", Op: semantic.OpGt, Values: []any{123.45}}}}},
		{"having", semantic.Query{Measures: m("revenue"), Dimensions: dims("sales.status"), Filters: []*semantic.QueryFilter{{Field: "sales.revenue", Op: semantic.OpGt, Values: []any{1000}}}}},
		{"segment", semantic.Query{Measures: m("orders"), Segments: m("big"), Dimensions: dims("sales.region")}},
		{"sort and limit", semantic.Query{Measures: m("revenue"), Dimensions: dims("sales.customer"), Sort: []semantic.QuerySort{{Field: "sales.revenue", Desc: true}, {Field: "sales.customer"}}, Limit: 5}},
		{"offset", semantic.Query{Measures: m("orders"), Dimensions: dims("sales.id"), Sort: []semantic.QuerySort{{Field: "sales.id"}}, Limit: 10, Offset: 20}},
		{"raw rows", semantic.Query{Dimensions: dims("sales.id", "sales.region", "sales.customer", "sales.amount", "sales.price", "sales.paid", "sales.ship_date", "sales.ordered_at"), Sort: []semantic.QuerySort{{Field: "sales.id"}}, Limit: 100}},
		{"denied column", semantic.Query{Dimensions: dims("sales.secret"), Limit: 5}},
	}
}

type harness struct {
	live   *datasource.Source
	router *route.Router
	proj   *semantic.Project
	pol    *semantic.PolicySet
	svc    *extract.Service
	st     *store.Manager
	ref    *extract.Refresher
	pool   *pgxpool.Pool
	extID  uuid.UUID
	// strategy overrides the extract's refresh strategy when set.
	strategy string
	// rows overrides the number of fixture rows (default 400).
	rows int
	cfg  extract.StrategyConfig
}

type opener struct{ s *datasource.Source }

func (o opener) Open(context.Context, uuid.UUID) (*datasource.Source, func(), error) {
	return o.s, func() {}, nil
}

func newHarness(t testing.TB, opts ...func(*harness)) *harness {
	t.Helper()
	h := &harness{proj: project(), pol: policies()}
	for _, o := range opts {
		o(h)
	}
	db := pgtest.New(t)
	ctx := t.Context()
	fixture := fixtureSQL
	if h.rows > 0 {
		fixture = strings.Replace(fixture, "generate_series(1, 400)", fmt.Sprintf("generate_series(1, %d)", h.rows), 1)
	}
	if _, err := db.Pool.Exec(ctx, fixture); err != nil {
		t.Fatal(err)
	}
	cfg, dialer := liveConfig(t, db)
	live, err := datasource.Open(ctx, postgres.New(), cfg, datasource.OpenOptions{Dialer: dialer})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = live.Close() })

	ds := uuid.New()
	if _, err := db.Pool.Exec(ctx, "INSERT INTO data_sources (id, name, kind) VALUES ($1, 'warehouse', 'postgres')", ds); err != nil {
		t.Fatal(err)
	}
	kr, err := crypto.ParseKeyring("k1:" + strings.Repeat("A", 43) + "=")
	if err != nil {
		t.Fatal(err)
	}
	st, err := store.New(store.Config{
		Dir: filepath.Join(t.TempDir(), "extracts"), QuotaBytes: 1 << 30, MaxExtractBytes: 1 << 30, MemoryLimitMB: 256, Threads: 2,
		Grace: time.Minute, Encryption: store.EncryptionMbedTLS,
	}, db.Pool, crypto.NewService(kr), audit.Nop{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	svc := extract.New(extract.Deps{DB: db.Pool, Checker: allowAll{}, Audit: audit.Nop{}, Enabled: true})
	strategy := extract.StrategyFull
	if h.strategy != "" {
		strategy = h.strategy
	}
	x, err := svc.Create(ctx, extract.Input{
		Name: "Sales", DataSourceID: ds, SourceKind: extract.SourceTable, SourceSchema: "public", SourceTable: "diff_sales",
		Strategy: strategy, StrategyCfg: h.cfg, Cron: "0 * * * *", Timezone: "UTC", MaxStaleness: time.Hour, Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	ref := extract.NewRefresher(extract.RefresherDeps{
		DB: db.Pool, Audit: audit.Nop{}, Sources: opener{live}, Generations: st,
		Protected: func(context.Context, extract.SourceRef) ([]string, error) {
			return semantic.DeniedForEveryone(h.pol, h.proj.Models[0]), nil
		},
		Config: extract.RefreshConfig{Timeout: time.Minute, MaxConcurrentPerSource: 1, MaxShrinkPercent: 50},
	})
	if err := ref.Run(ctx, x.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetMode(ctx, extract.ScopeDataSource, ds, extract.ModeExtract); err != nil {
		t.Fatal(err)
	}
	h.live, h.router, h.svc, h.st, h.ref, h.extID = live, &route.Router{Lookup: svc, Opener: st}, svc, st, ref, x.ID
	h.pool = db.Pool
	return h
}

// result is a query result in the API's lossless encoding.
type result struct {
	cols []query.Column
	rows [][]any
	err  string
}

func drain(rs datasource.ResultStream, err error) result {
	if err != nil {
		return result{err: err.Error()}
	}
	defer rs.Close()
	cols := query.Columns(rs.Schema())
	data := make([][]any, len(cols))
	for rs.Next() {
		data = query.AppendColumns(data, rs.RecordBatch())
	}
	if err := rs.Err(); err != nil {
		return result{err: err.Error()}
	}
	var rows [][]any
	if len(data) > 0 {
		for r := range data[0] {
			row := make([]any, len(cols))
			for c := range cols {
				row[c] = data[c][r]
			}
			rows = append(rows, row)
		}
	}
	return result{cols: cols, rows: rows}
}

func (h *harness) runLive(ctx context.Context, q *semantic.Query, p *semantic.Principal) result {
	c, err := semantic.Compile(h.proj, postgresdialect.New(), q, semantic.CompileOptions{Policies: h.pol, Principal: p})
	if err != nil {
		return result{err: "compile: " + err.Error()}
	}
	return drain(h.live.Query(ctx, datasource.Query{SQL: c.SQL, Args: c.Args}))
}

func (h *harness) runExtract(ctx context.Context, q *semantic.Query, p *semantic.Principal) (result, bool) {
	dec := h.router.Plan(ctx, route.Input{
		Project: h.proj, Query: q, DataSourceID: h.dsID(ctx), DataSourceName: "warehouse",
		Options: semantic.CompileOptions{Policies: h.pol, Principal: p},
	})
	if dec == nil {
		return result{}, false
	}
	return drain(dec.Route.Open(ctx, datasource.Query{SQL: dec.Compiled.SQL, Args: dec.Compiled.Args})), true
}

func (h *harness) dsID(ctx context.Context) uuid.UUID {
	list, err := h.svc.List(ctx, nil)
	if err != nil || len(list) == 0 {
		return uuid.Nil
	}
	return list[0].DataSourceID
}

func TestExtractMatchesLiveSource(t *testing.T) {
	pgtest.Skip(t)
	h := newHarness(t)
	ctx := t.Context()
	for who, p := range principals {
		for _, c := range corpus() {
			t.Run(who+"/"+c.name, func(t *testing.T) {
				q := c.q
				want := h.runLive(ctx, &q, p)
				got, routed := h.runExtract(ctx, &q, p)
				if !routed {
					// The compiler may reject the query (a denied column) before
					// routing; the live path must reject it too.
					if !strings.HasPrefix(want.err, "compile:") {
						t.Fatalf("query was not routed to the extract; live result: %+v", want.err)
					}
					return
				}
				compare(t, want, got)
			})
		}
	}
}

func compare(t *testing.T, want, got result) {
	t.Helper()
	if msg := diff(want, got); msg != "" {
		t.Fatal(msg)
	}
}

// diff describes the first difference between two results, or "".
func diff(want, got result) string {
	if want.err != "" || got.err != "" {
		if want.err != got.err {
			return fmt.Sprintf("errors differ:\n live:    %q\n extract: %q", want.err, got.err)
		}
		return ""
	}
	if len(want.cols) != len(got.cols) {
		return fmt.Sprintf("columns: live %v, extract %v", want.cols, got.cols)
	}
	for i := range want.cols {
		if want.cols[i].Name != got.cols[i].Name || !sameType(want.cols[i].Type, got.cols[i].Type) {
			return fmt.Sprintf("column %d: live %+v, extract %+v", i, want.cols[i], got.cols[i])
		}
	}
	if len(want.rows) != len(got.rows) {
		return fmt.Sprintf("row count: live %d, extract %d", len(want.rows), len(got.rows))
	}
	w, g := canonical(want), canonical(got)
	for i := range w {
		for c := range w[i] {
			if !sameCell(w[i][c], g[i][c]) {
				return fmt.Sprintf("row %d column %s: live %v (%T), extract %v (%T)\n live row:    %v\n extract row: %v",
					i, want.cols[c].Name, w[i][c], w[i][c], g[i][c], g[i][c], w[i], g[i])
			}
		}
	}
	return ""
}

// sameType allows numbers to differ in kind. SUM over integers is a decimal
// in some engines and an integer in others, and AVG over a decimal column is
// a decimal in PostgreSQL but a float in DuckDB. The values are compared
// numerically (see sameCell); this known difference is documented in
// docs/operations/extracts.md.
func sameType(a, b string) bool {
	num := func(s string) bool { return s == "integer" || s == "decimal" || s == "float" }
	return a == b || (num(a) && num(b))
}

// canonical orders rows so queries without a total order compare equal.
func canonical(r result) [][]any {
	rows := slices.Clone(r.rows)
	sort.SliceStable(rows, func(i, j int) bool { return fmt.Sprint(rows[i]) < fmt.Sprint(rows[j]) })
	return rows
}

func sameCell(a, b any) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	if reflectEqual(a, b) {
		return true
	}
	x, okx := number(a)
	y, oky := number(b)
	if !okx || !oky {
		return false
	}
	if x.IsInt() && y.IsInt() || x.Cmp(y) == 0 {
		return x.Cmp(y) == 0
	}
	fx, _ := x.Float64()
	fy, _ := y.Float64()
	return math.Abs(fx-fy) <= 1e-9*math.Max(1, math.Max(math.Abs(fx), math.Abs(fy)))
}

func reflectEqual(a, b any) bool { return fmt.Sprintf("%T:%v", a, a) == fmt.Sprintf("%T:%v", b, b) }

func number(v any) (*big.Rat, bool) {
	switch x := v.(type) {
	case int64:
		return new(big.Rat).SetInt64(x), true
	case float64:
		r := new(big.Rat)
		if r.SetFloat64(x) == nil {
			return nil, false
		}
		return r, true
	case string:
		return new(big.Rat).SetString(x)
	}
	return nil, false
}

// generation returns the generation serving the harness's extract.
func (h *harness) generation(t *testing.T) uuid.UUID {
	t.Helper()
	rt, err := h.svc.Routing(t.Context(), h.dsID(t.Context()), "warehouse")
	if err != nil || len(rt.Candidates) != 1 {
		t.Fatalf("routing: %v %v", rt, err)
	}
	return rt.Candidates[0].GenerationID
}
