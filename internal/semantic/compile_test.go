// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package semantic_test

import (
	"errors"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/AxelBroberg/kpivia/internal/semantic"
	"github.com/AxelBroberg/kpivia/internal/semantic/dialect"
	"github.com/AxelBroberg/kpivia/internal/semantic/dialect/postgres"
)

var update = flag.Bool("update", false, "rewrite golden files")

func compileFixture(t testing.TB) *semantic.Project {
	t.Helper()
	p, issues := semantic.LoadFiles([]string{"testdata/compile/shop.yaml"}, semantic.ValidateOptions{})
	if issues.HasErrors() || p == nil {
		t.Fatalf("fixture invalid: %v", issues)
	}
	return p
}

// compileCases are shared by the golden tests (SQL text per dialect) and the
// live tests (results against PostgreSQL).
var compileCases = map[string]*semantic.Query{
	"revenue_by_status": {
		Measures:   []string{"orders.revenue", "orders.order_count"},
		Dimensions: []semantic.QueryDim{{Field: "orders.status"}},
		Sort:       []semantic.QuerySort{{Field: "orders.status"}},
	},
	"totals_only": {
		Measures: []string{"orders.revenue", "orders.order_count", "orders.avg_amount", "orders.max_amount", "orders.buyers"},
	},
	"dimension_only": {
		Dimensions: []semantic.QueryDim{{Field: "customers.country"}},
	},
	"monthly_stockholm": {
		Measures:   []string{"orders.order_count"},
		Dimensions: []semantic.QueryDim{{Field: "orders.ordered_at", Grain: semantic.GrainMonth}},
		TimeZone:   "Europe/Stockholm",
	},
	"monthly_utc": {
		Measures:   []string{"orders.order_count"},
		Dimensions: []semantic.QueryDim{{Field: "orders.ordered_at", Grain: semantic.GrainMonth}},
	},
	"revenue_by_product_fanout": {
		Measures:   []string{"orders.revenue", "orders.order_count", "orders.completed_count"},
		Dimensions: []semantic.QueryDim{{Field: "order_items.product"}},
		Sort:       []semantic.QuerySort{{Field: "order_items.product"}},
	},
	"customers_by_status_fanout": {
		Measures:   []string{"customers.customer_count"},
		Dimensions: []semantic.QueryDim{{Field: "orders.status"}},
		Sort:       []semantic.QuerySort{{Field: "orders.status"}},
	},
	"multi_model_by_country": {
		Measures:   []string{"orders.revenue", "order_items.quantity", "customers.customer_count"},
		Dimensions: []semantic.QueryDim{{Field: "customers.country"}},
		Sort:       []semantic.QuerySort{{Field: "customers.country"}},
	},
	"measure_filters": {
		Measures:   []string{"orders.completed_revenue", "orders.revenue"},
		Dimensions: []semantic.QueryDim{{Field: "customers.country"}},
		Sort:       []semantic.QuerySort{{Field: "customers.country"}},
	},
	"filters": {
		Measures: []string{"orders.order_count"},
		Filters: []*semantic.QueryFilter{
			{Field: "orders.status", Op: semantic.OpNeq, Values: []any{"cancelled"}},
			{Field: "orders.ordered_at", Op: semantic.OpBetween, Values: []any{"2024-01-01", "2024-12-31T23:59:59Z"}},
			{Field: "customers.name", Op: semantic.OpContains, Values: []any{"100%"}},
		},
	},
	"segment_and_having": {
		Measures:   []string{"orders.revenue"},
		Dimensions: []semantic.QueryDim{{Field: "customers.name"}},
		Segments:   []string{"customers.nordic"},
		Filters:    []*semantic.QueryFilter{{Field: "orders.revenue", Op: semantic.OpGt, Values: []any{100}}},
		Sort:       []semantic.QuerySort{{Field: "orders.revenue", Desc: true}},
		Limit:      2,
		Offset:     1,
	},
	"ratio_metrics": {
		Measures:   []string{"orders.aov", "orders.revenue_per_customer"},
		Dimensions: []semantic.QueryDim{{Field: "customers.country"}},
		Sort:       []semantic.QuerySort{{Field: "customers.country"}},
	},
	"derived_metrics": {
		Measures: []string{"orders.net_revenue", "orders.aov_doubled"},
	},
	"cumulative_monthly": {
		Measures:   []string{"orders.revenue", "orders.revenue_running"},
		Dimensions: []semantic.QueryDim{{Field: "orders.ordered_at", Grain: semantic.GrainMonth}},
	},
	"cumulative_partitioned": {
		Measures:   []string{"orders.revenue_running"},
		Dimensions: []semantic.QueryDim{{Field: "orders.status"}, {Field: "orders.ordered_at", Grain: semantic.GrainMonth}},
	},
	"month_over_month": {
		Measures:   []string{"orders.revenue", "orders.revenue_mom"},
		Dimensions: []semantic.QueryDim{{Field: "orders.ordered_at", Grain: semantic.GrainMonth}},
	},
	"year_over_year_filtered": {
		Measures:   []string{"orders.revenue", "orders.revenue_prev_year", "orders.revenue_yoy_diff"},
		Dimensions: []semantic.QueryDim{{Field: "orders.ordered_at", Grain: semantic.GrainYear}},
		Filters:    []*semantic.QueryFilter{{Field: "orders.ordered_at", Op: semantic.OpGte, Values: []any{"2025-01-01"}}},
	},
	"distinct_dimensions": {
		Dimensions: []semantic.QueryDim{{Field: "customers.country"}},
		Distinct:   true,
	},
	"or_group": {
		Measures: []string{"orders.order_count"},
		Where: &semantic.QueryFilter{Op: semantic.OpOr, Filters: []*semantic.QueryFilter{
			{Field: "orders.status", Op: semantic.OpEq, Values: []any{"cancelled"}},
			{Field: "orders.amount", Op: semantic.OpGte, Values: []any{70}},
		}},
	},
	"nested_groups_with_flat_filters": {
		Measures: []string{"orders.revenue"},
		Filters:  []*semantic.QueryFilter{{Field: "orders.amount", Op: semantic.OpGt, Values: []any{0}}},
		Where: &semantic.QueryFilter{Op: semantic.OpOr, Filters: []*semantic.QueryFilter{
			{Field: "orders.status", Op: semantic.OpEq, Values: []any{"cancelled"}},
			{Op: semantic.OpAnd, Filters: []*semantic.QueryFilter{
				{Field: "orders.status", Op: semantic.OpEq, Values: []any{"completed"}},
				{Field: "orders.amount", Op: semantic.OpBetween, Values: []any{40, 110}},
			}},
		}},
	},
	"or_group_on_measures": {
		Measures:   []string{"orders.revenue"},
		Dimensions: []semantic.QueryDim{{Field: "customers.country"}},
		Where: &semantic.QueryFilter{Op: semantic.OpOr, Filters: []*semantic.QueryFilter{
			{Field: "orders.revenue", Op: semantic.OpGt, Values: []any{100}},
			{Field: "orders.revenue", Op: semantic.OpLt, Values: []any{40}},
		}},
		Sort: []semantic.QuerySort{{Field: "customers.country"}},
	},
	"and_group_rows_and_measures": {
		Measures:   []string{"orders.revenue"},
		Dimensions: []semantic.QueryDim{{Field: "customers.country"}},
		Where: &semantic.QueryFilter{Op: semantic.OpAnd, Filters: []*semantic.QueryFilter{
			{Field: "customers.country", Op: semantic.OpNotNull},
			{Field: "orders.revenue", Op: semantic.OpGt, Values: []any{100}},
		}},
		Sort: []semantic.QuerySort{{Field: "customers.country"}},
	},
	"ends_with_not_between": {
		Measures: []string{"orders.order_count"},
		Where: &semantic.QueryFilter{Op: semantic.OpOr, Filters: []*semantic.QueryFilter{
			{Field: "customers.name", Op: semantic.OpEndsWith, Values: []any{"100% Pure"}},
			{Field: "orders.amount", Op: semantic.OpNotBetween, Values: []any{40, 150}},
		}},
	},
	// A measure grouped by: its column is the dimension, also in filters.
	"measure_as_dimension": {
		Measures:   []string{"orders.order_count"},
		Dimensions: []semantic.QueryDim{{Field: "orders.revenue"}},
		Filters:    []*semantic.QueryFilter{{Field: "orders.revenue", Op: semantic.OpGte, Values: []any{100}}},
		Sort:       []semantic.QuerySort{{Field: "orders.revenue"}},
	},
	"expression_dimension": {
		Measures:   []string{"orders.order_count"},
		Dimensions: []semantic.QueryDim{{Field: "orders.big"}},
		Filters:    []*semantic.QueryFilter{{Field: "orders.big", Op: semantic.OpEq, Values: []any{true}}},
	},
}

func TestCompileGolden(t *testing.T) {
	p := compileFixture(t)
	for _, d := range dialect.All() {
		for name, q := range compileCases {
			t.Run(d.Name()+"/"+name, func(t *testing.T) {
				checkGolden(t, p, d, name, q, semantic.CompileOptions{})
			})
		}
	}
}

// checkGolden compares the SQL for q with testdata/golden/<dialect>/<name>.sql.
func checkGolden(t *testing.T, p *semantic.Project, d semantic.Dialect, name string, q *semantic.Query, opts semantic.CompileOptions) {
	t.Helper()
	var got string
	c, err := semantic.Compile(p, d, q, opts)
	switch {
	case errors.Is(err, semantic.ErrInvalidQuery):
		got = "-- error: " + err.Error() + "\n" // e.g. no time zones in SQLite
	case err != nil:
		t.Fatal(err)
	default:
		got = c.SQL + "\n"
	}
	path := filepath.Join("testdata", "golden", d.Name(), name+".sql")
	if *update {
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(got), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (run with -update to create)", err)
	}
	if got != string(want) {
		t.Errorf("SQL changed (run with -update to accept):\ngot:  %s\nwant: %s", got, want)
	}
}

func TestCompileErrors(t *testing.T) {
	p := compileFixture(t)
	cases := map[string]struct {
		q    semantic.Query
		want string
	}{
		"empty":                     {semantic.Query{}, "at least one measure or dimension"},
		"unqualified":               {semantic.Query{Measures: []string{"revenue"}}, "must be qualified"},
		"unknown model":             {semantic.Query{Measures: []string{"order.revenue"}}, `unknown model "order" (did you mean "orders"?)`},
		"unknown field":             {semantic.Query{Measures: []string{"orders.revenu"}}, `(did you mean "revenue"?)`},
		"dim as measure":            {semantic.Query{Measures: []string{"orders.status"}}, "is a dimension"},
		"count as dim":              {semantic.Query{Dimensions: []semantic.QueryDim{{Field: "orders.order_count"}}}, "cannot be used as a dimension"},
		"filtered measure as dim":   {semantic.Query{Dimensions: []semantic.QueryDim{{Field: "orders.completed_revenue"}}}, "cannot be used as a dimension"},
		"max as dim":                {semantic.Query{Dimensions: []semantic.QueryDim{{Field: "orders.max_amount"}}}, "cannot be used as a dimension"},
		"metric as dim":             {semantic.Query{Dimensions: []semantic.QueryDim{{Field: "orders.aov"}}}, "cannot be used as a dimension"},
		"dim and measure":           {semantic.Query{Dimensions: []semantic.QueryDim{{Field: "orders.revenue"}}, Measures: []string{"orders.revenue"}}, "both as a dimension and as a measure"},
		"grain on string":           {semantic.Query{Dimensions: []semantic.QueryDim{{Field: "orders.status", Grain: "month"}}}, "has no time grains"},
		"hour on date":              {semantic.Query{Dimensions: []semantic.QueryDim{{Field: "customers.signup_date", Grain: "hour"}}}, "no hour grain"},
		"bad tz":                    {semantic.Query{Measures: []string{"orders.revenue"}, TimeZone: "Mars/Olympus"}, "unknown time zone"},
		"local tz":                  {semantic.Query{Measures: []string{"orders.revenue"}, TimeZone: "Local"}, "unknown time zone"},
		"arity":                     {semantic.Query{Measures: []string{"orders.revenue"}, Filters: []*semantic.QueryFilter{{Field: "orders.status", Op: "eq"}}}, "eq takes exactly one value"},
		"type":                      {semantic.Query{Measures: []string{"orders.revenue"}, Filters: []*semantic.QueryFilter{{Field: "orders.amount", Op: "gt", Values: []any{"1; DROP TABLE x"}}}}, "expected a number"},
		"bad date":                  {semantic.Query{Measures: []string{"orders.revenue"}, Filters: []*semantic.QueryFilter{{Field: "orders.ordered_at", Op: "gt", Values: []any{"yesterday"}}}}, "invalid date"},
		"contains number":           {semantic.Query{Measures: []string{"orders.revenue"}, Filters: []*semantic.QueryFilter{{Field: "orders.amount", Op: "contains", Values: []any{"1"}}}}, "applies to strings"},
		"nul":                       {semantic.Query{Measures: []string{"orders.revenue"}, Filters: []*semantic.QueryFilter{{Field: "orders.status", Op: "eq", Values: []any{"a\x00b"}}}}, "NUL"},
		"object value":              {semantic.Query{Measures: []string{"orders.revenue"}, Filters: []*semantic.QueryFilter{{Field: "orders.status", Op: "eq", Values: []any{[]any{"x"}}}}}, "string, number or boolean"},
		"unselected measure filter": {semantic.Query{Measures: []string{"orders.revenue"}, Filters: []*semantic.QueryFilter{{Field: "orders.order_count", Op: "gt", Values: []any{1}}}}, "requires selecting it"},
		"sort unselected":           {semantic.Query{Measures: []string{"orders.revenue"}, Sort: []semantic.QuerySort{{Field: "orders.status"}}}, "not selected"},
		"unknown segment":           {semantic.Query{Measures: []string{"orders.revenue"}, Segments: []string{"customers.vip"}}, "unknown segment"},
		"negative limit":            {semantic.Query{Measures: []string{"orders.revenue"}, Limit: -1}, "must not be negative"},
		"duplicate":                 {semantic.Query{Measures: []string{"orders.revenue", "orders.revenue"}}, "selected twice"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := semantic.Compile(p, postgres.New(), &c.q, semantic.CompileOptions{})
			if !errors.Is(err, semantic.ErrInvalidQuery) || !strings.Contains(err.Error(), c.want) {
				t.Errorf("err = %v, want ErrInvalidQuery containing %q", err, c.want)
			}
		})
	}
}

func TestCompileFanoutNeedsPrimaryKey(t *testing.T) {
	p := compileFixture(t)
	p.Model("customers").PrimaryKey = nil
	q := compileCases["customers_by_status_fanout"]
	if _, err := semantic.Compile(p, postgres.New(), q, semantic.CompileOptions{}); err == nil || !strings.Contains(err.Error(), "set primary_key") {
		t.Errorf("err = %v", err)
	}
}

func TestCompileAmbiguousJoin(t *testing.T) {
	p := compileFixture(t)
	// order_items -> customers directly creates a second path of length 1
	// vs orders->customers... make a diamond: order_items joins customers too.
	p.Model("order_items").Joins = append(p.Model("order_items").Joins, &semantic.Join{Model: "customers", Relationship: semantic.ManyToOne, On: []semantic.JoinKey{{From: "customer_id", To: "id"}}})
	p.Model("orders").Joins = nil
	p.Models = append(p.Models, &semantic.Model{Name: "x", DataSource: "dw", Table: &semantic.TableRef{Name: "x"},
		Joins: []*semantic.Join{
			{Model: "orders", Relationship: semantic.ManyToOne, On: []semantic.JoinKey{{From: "a", To: "id"}}},
			{Model: "customers", Relationship: semantic.ManyToOne, On: []semantic.JoinKey{{From: "b", To: "id"}}},
		}})
	q := &semantic.Query{Measures: []string{"orders.revenue"}, Dimensions: []semantic.QueryDim{{Field: "customers.country"}}}
	if _, err := semantic.Compile(p, postgres.New(), q, semantic.CompileOptions{}); err == nil || !strings.Contains(err.Error(), "equally short paths") {
		t.Errorf("err = %v", err)
	}
}

func TestCompileLimits(t *testing.T) {
	p := compileFixture(t)
	q := &semantic.Query{Measures: []string{"orders.revenue"}, Limit: 1_000_000}
	c, err := semantic.Compile(p, postgres.New(), q, semantic.CompileOptions{MaxRows: 500})
	if err != nil || !strings.HasSuffix(c.SQL, "LIMIT 500") {
		t.Errorf("SQL = %v, %v", c, err)
	}
}

// FuzzCompileValues checks the core injection property: the SQL text never
// depends on filter values, which only ever travel as bound parameters.
func FuzzCompileValues(f *testing.F) {
	f.Add("completed", "x", 1.5, int64(3))
	f.Add("'; DROP TABLE shop.orders; --", `" OR 1=1 --`, -1e300, int64(-9))
	f.Add("$1", "?", 0.0, int64(0))
	f.Add("\\", "%_", 1.0, int64(1))
	p := compileFixture(f)
	build := func(s1, s2 string, fl float64, n int64) *semantic.Query {
		return &semantic.Query{
			Measures:   []string{"orders.revenue", "customers.customer_count"},
			Dimensions: []semantic.QueryDim{{Field: "orders.status"}, {Field: "orders.ordered_at", Grain: semantic.GrainWeek}},
			Filters: []*semantic.QueryFilter{
				{Field: "orders.status", Op: semantic.OpIn, Values: []any{s1, s2}},
				{Field: "customers.name", Op: semantic.OpContains, Values: []any{s2}},
				{Field: "orders.amount", Op: semantic.OpBetween, Values: []any{fl, n}},
				{Field: "orders.revenue", Op: semantic.OpGt, Values: []any{n}},
			},
		}
	}
	refs := map[string]*semantic.Compiled{}
	for _, d := range dialect.All() {
		ref, err := semantic.Compile(p, d, build("a", "b", 1, 2), semantic.CompileOptions{})
		if err != nil {
			f.Fatal(err)
		}
		refs[d.Name()] = ref
	}
	f.Fuzz(func(t *testing.T, s1, s2 string, fl float64, n int64) {
		for _, d := range dialect.All() {
			c, err := semantic.Compile(p, d, build(s1, s2, fl, n), semantic.CompileOptions{})
			if err != nil {
				if errors.Is(err, semantic.ErrInvalidQuery) {
					return // e.g. NUL bytes, NaN
				}
				t.Fatal(err)
			}
			ref := refs[d.Name()]
			if c.SQL != ref.SQL {
				t.Fatalf("%s: SQL depends on values:\n%s\nvs\n%s", d.Name(), c.SQL, ref.SQL)
			}
			if len(c.Args) != len(ref.Args) {
				t.Fatalf("%s: %d args, want %d", d.Name(), len(c.Args), len(ref.Args))
			}
		}
	})
}
