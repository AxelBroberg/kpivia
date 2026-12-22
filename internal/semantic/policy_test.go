// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package semantic_test

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/AxelBroberg/kpivia/internal/semantic"
	"github.com/AxelBroberg/kpivia/internal/semantic/dialect"
	"github.com/AxelBroberg/kpivia/internal/semantic/dialect/postgres"
	"github.com/AxelBroberg/kpivia/internal/semantic/dialecttest"
	"github.com/AxelBroberg/kpivia/internal/testutil/pgtest"
)

func policyFixture(t testing.TB) (*semantic.Project, *semantic.PolicySet) {
	t.Helper()
	p := compileFixture(t)
	data, err := os.ReadFile("testdata/policy/policies.yaml")
	if err != nil {
		t.Fatal(err)
	}
	ps, err := semantic.ParsePolicies(data)
	if err != nil {
		t.Fatal(err)
	}
	if issues := semantic.ValidatePolicies(p, ps); issues.HasErrors() {
		t.Fatalf("policies invalid: %v", issues)
	}
	return p, ps
}

var salesNordic = &semantic.Principal{UserID: "u1", Groups: []string{"sales"}, Attributes: map[string][]string{"country": {"SE", "NO"}}}

// policyCases are compiled with policies for a principal; want are the
// rows against the shop data (see compile_live_test.go).
var policyCases = map[string]struct {
	who  *semantic.Principal
	q    *semantic.Query
	want []string
}{
	// own_orders joins customers in, so own_customers applies too, and
	// no_cancelled drops order 12.
	"policy_revenue_by_status": {salesNordic, &semantic.Query{
		Measures:   []string{"orders.revenue", "orders.order_count"},
		Dimensions: []semantic.QueryDim{{Field: "orders.status"}},
		Sort:       []semantic.QuerySort{{Field: "orders.status"}},
	}, []string{"completed|150|2"}},
	// contact reads the email column, so mask_emails masks it.
	"policy_masked_contact": {salesNordic, &semantic.Query{
		Measures:   []string{"customers.customer_count"},
		Dimensions: []semantic.QueryDim{{Field: "customers.country"}, {Field: "customers.contact"}},
		Sort:       []semantic.QuerySort{{Field: "customers.country"}},
	}, []string{"NO|NULL|1", "SE|NULL|1"}},
	"policy_missing_attribute": {&semantic.Principal{UserID: "u2", Groups: []string{"sales"}}, &semantic.Query{
		Measures: []string{"orders.revenue", "orders.order_count"},
	}, []string{"NULL|0"}},
	"policy_fanout": {salesNordic, &semantic.Query{
		Measures:   []string{"orders.revenue", "orders.order_count"},
		Dimensions: []semantic.QueryDim{{Field: "order_items.product"}},
		Sort:       []semantic.QuerySort{{Field: "order_items.product"}},
	}, []string{"apple|150|2", "pear|100|1"}},
	"policy_month_over_month": {salesNordic, &semantic.Query{
		Measures:   []string{"orders.revenue", "orders.revenue_mom"},
		Dimensions: []semantic.QueryDim{{Field: "orders.ordered_at", Grain: semantic.GrainMonth}},
	}, []string{"2024-01-01 00:00:00|150|NULL"}},
	// An OR group that is true for every row cannot widen what the policies
	// allow: they are ANDed outside the user's tree.
	"policy_or_always_true": {salesNordic, &semantic.Query{
		Measures:   []string{"orders.revenue", "orders.order_count"},
		Dimensions: []semantic.QueryDim{{Field: "orders.status"}},
		Where: &semantic.QueryFilter{Op: semantic.OpOr, Filters: []*semantic.QueryFilter{
			{Field: "orders.status", Op: semantic.OpEq, Values: []any{"cancelled"}},
			{Field: "orders.status", Op: semantic.OpNeq, Values: []any{"cancelled"}},
			{Field: "orders.amount", Op: semantic.OpGte, Values: []any{0}},
		}},
		Sort: []semantic.QuerySort{{Field: "orders.status"}},
	}, []string{"completed|150|2"}},
	// Asking for a country the policy hides returns nothing for it.
	"policy_or_on_policy_column": {salesNordic, &semantic.Query{
		Measures:   []string{"orders.revenue"},
		Dimensions: []semantic.QueryDim{{Field: "customers.country"}},
		Where: &semantic.QueryFilter{Op: semantic.OpOr, Filters: []*semantic.QueryFilter{
			{Field: "customers.country", Op: semantic.OpEq, Values: []any{"IT"}},
			{Field: "customers.country", Op: semantic.OpEq, Values: []any{"SE"}},
			{Field: "customers.country", Op: semantic.OpIsNull},
		}},
		Sort: []semantic.QuerySort{{Field: "customers.country"}},
	}, []string{"SE|150"}},
	// Exempt from no_cancelled and not in sales: every order.
	"policy_exempt": {&semantic.Principal{UserID: "u3", Groups: []string{"finance"}}, &semantic.Query{
		Measures: []string{"orders.revenue"},
	}, []string{"450"}},
}

func TestPolicyGolden(t *testing.T) {
	p, ps := policyFixture(t)
	for _, d := range dialect.All() {
		for name, c := range policyCases {
			t.Run(d.Name()+"/"+name, func(t *testing.T) {
				checkGolden(t, p, d, name, c.q, semantic.CompileOptions{Policies: ps, Principal: c.who})
			})
		}
	}
}

func TestPolicyLive(t *testing.T) {
	db := pgtest.New(t)
	if _, err := db.Pool.Exec(t.Context(), shopSchema); err != nil {
		t.Fatal(err)
	}
	p, ps := policyFixture(t)
	for name, c := range policyCases {
		t.Run(name, func(t *testing.T) {
			comp, err := semantic.Compile(p, postgres.New(), c.q, semantic.CompileOptions{Policies: ps, Principal: c.who})
			if err != nil {
				t.Fatal(err)
			}
			_, rows, err := pgQuerier{db}.Query(t.Context(), comp.SQL, comp.Args...)
			if err != nil {
				t.Fatalf("%v\n%s", err, comp.SQL)
			}
			got := make([]string, len(rows))
			for i, r := range rows {
				vals := make([]string, len(r))
				for j, v := range r {
					vals[j] = dialecttest.Normalise(v)
				}
				got[i] = strings.Join(vals, "|")
			}
			if fmt.Sprint(got) != fmt.Sprint(c.want) {
				t.Errorf("rows = %q, want %q\nSQL: %s\nargs: %v", got, c.want, comp.SQL, comp.Args)
			}
		})
	}
}

func TestPolicyDenied(t *testing.T) {
	p, ps := policyFixture(t)
	f := func(field string, op semantic.FilterOp, vals ...any) []*semantic.QueryFilter {
		return []*semantic.QueryFilter{{Field: field, Op: op, Values: vals}}
	}
	cases := map[string]semantic.Query{
		"select denied":           {Dimensions: []semantic.QueryDim{{Field: "customers.name"}}},
		"filter on masked":        {Measures: []string{"customers.customer_count"}, Filters: f("customers.email", semantic.OpContains, "@example")},
		"filter on derived mask":  {Measures: []string{"customers.customer_count"}, Filters: f("customers.contact", semantic.OpIsNull)},
		"filter on denied":        {Measures: []string{"customers.customer_count"}, Filters: f("customers.name", semantic.OpStartsWith, "A")},
		"filter on masked in or":  {Measures: []string{"customers.customer_count"}, Where: &semantic.QueryFilter{Op: semantic.OpOr, Filters: []*semantic.QueryFilter{{Field: "customers.country", Op: semantic.OpEq, Values: []any{"SE"}}, {Field: "customers.email", Op: semantic.OpContains, Values: []any{"@"}}}}},
		"filter on denied nested": {Measures: []string{"customers.customer_count"}, Where: &semantic.QueryFilter{Op: semantic.OpAnd, Filters: []*semantic.QueryFilter{{Op: semantic.OpOr, Filters: []*semantic.QueryFilter{{Field: "customers.name", Op: semantic.OpEndsWith, Values: []any{"x"}}}}}}},
		"aggregate protected":     {Measures: []string{"customers.emails"}},
		"sort by denied":          {Measures: []string{"orders.revenue"}, Dimensions: []semantic.QueryDim{{Field: "customers.name"}}, Sort: []semantic.QuerySort{{Field: "customers.name"}}},
	}
	for name, q := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := semantic.Compile(p, postgres.New(), &q, semantic.CompileOptions{Policies: ps, Principal: salesNordic})
			if !errors.Is(err, semantic.ErrPolicyDenied) {
				t.Errorf("err = %v, want ErrPolicyDenied", err)
			}
		})
	}
	// Exempt groups and administrators may.
	for _, who := range []*semantic.Principal{{Groups: []string{"support"}}, {Unrestricted: true}} {
		for name, q := range cases {
			if _, err := semantic.Compile(p, postgres.New(), &q, semantic.CompileOptions{Policies: ps, Principal: who}); err != nil {
				t.Errorf("%v: %s: %v", who.Groups, name, err)
			}
		}
	}
}

func TestPolicyMeasureFilterOnProtected(t *testing.T) {
	p, ps := policyFixture(t)
	ps.Columns = append(ps.Columns, &semantic.ColumnPolicy{Name: "no_status", Model: "orders", Dimensions: []string{"status"}, Action: semantic.ColumnMask})
	q := &semantic.Query{Measures: []string{"orders.completed_revenue"}}
	if _, err := semantic.Compile(p, postgres.New(), q, semantic.CompileOptions{Policies: ps, Principal: salesNordic}); !errors.Is(err, semantic.ErrPolicyDenied) {
		t.Errorf("err = %v, want ErrPolicyDenied", err)
	}
	// A metric over that measure is denied too.
	q = &semantic.Query{Measures: []string{"orders.net_revenue"}}
	if _, err := semantic.Compile(p, postgres.New(), q, semantic.CompileOptions{Policies: ps, Principal: salesNordic}); !errors.Is(err, semantic.ErrPolicyDenied) {
		t.Errorf("metric: err = %v, want ErrPolicyDenied", err)
	}
}

// Grouping by a measure's column must not get round a column policy.
func TestPolicyMeasureAsDimensionOnProtected(t *testing.T) {
	p, ps := policyFixture(t)
	ps.Columns = append(ps.Columns, &semantic.ColumnPolicy{Name: "no_amount", Model: "orders", Dimensions: []string{"amount"}, Action: semantic.ColumnMask})
	q := &semantic.Query{Dimensions: []semantic.QueryDim{{Field: "orders.revenue"}}}
	if _, err := semantic.Compile(p, postgres.New(), q, semantic.CompileOptions{Policies: ps, Principal: salesNordic}); !errors.Is(err, semantic.ErrPolicyDenied) {
		t.Errorf("err = %v, want ErrPolicyDenied", err)
	}
}

func TestPolicyNeedsPrincipal(t *testing.T) {
	p, ps := policyFixture(t)
	q := &semantic.Query{Measures: []string{"orders.revenue"}}
	if _, err := semantic.Compile(p, postgres.New(), q, semantic.CompileOptions{Policies: ps}); err == nil {
		t.Error("compiled with policies but no principal")
	}
	if !semantic.Restricts(p, ps, nil, "dw") {
		t.Error("Restricts(nil principal) = false")
	}
}

func TestPolicyBadAttribute(t *testing.T) {
	p, ps := policyFixture(t)
	ps.Rows = append(ps.Rows, &semantic.RowPolicy{Name: "own_ids", Model: "orders", Filters: []*semantic.PolicyFilter{{Dimension: "id", Op: semantic.OpIn, UserAttribute: "order_ids"}}})
	who := &semantic.Principal{Groups: []string{"finance"}, Attributes: map[string][]string{"order_ids": {"10", "x"}}}
	q := &semantic.Query{Measures: []string{"orders.revenue"}}
	if _, err := semantic.Compile(p, postgres.New(), q, semantic.CompileOptions{Policies: ps, Principal: who}); !errors.Is(err, semantic.ErrPolicyDenied) {
		t.Errorf("err = %v, want ErrPolicyDenied", err)
	}
	who.Attributes["order_ids"] = []string{"10", "11"}
	c, err := semantic.Compile(p, postgres.New(), q, semantic.CompileOptions{Policies: ps, Principal: who})
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(c.Args) != "[10 11]" {
		t.Errorf("args = %v", c.Args)
	}
}

// TestPolicyValuesAreBound checks that attribute values never reach the SQL
// text and that the cache key separates principals.
func TestPolicyValuesAreBound(t *testing.T) {
	p, ps := policyFixture(t)
	q := &semantic.Query{Measures: []string{"orders.revenue"}}
	evil := &semantic.Principal{Groups: []string{"sales"}, Attributes: map[string][]string{"country": {"SE') OR 1=1 --"}}}
	a, err := semantic.Compile(p, postgres.New(), q, semantic.CompileOptions{Policies: ps, Principal: salesNordic})
	if err != nil {
		t.Fatal(err)
	}
	b, err := semantic.Compile(p, postgres.New(), q, semantic.CompileOptions{Policies: ps, Principal: evil})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(b.SQL, "OR 1=1") || strings.Contains(a.SQL, "'SE'") {
		t.Errorf("value in SQL text: %s", b.SQL)
	}
	if a.CacheKey() == b.CacheKey() {
		t.Error("principals with different attributes share a cache key")
	}
	other := &semantic.Principal{UserID: "u9", Groups: []string{"sales"}, Attributes: map[string][]string{"country": {"SE", "NO"}}}
	c, err := semantic.Compile(p, postgres.New(), q, semantic.CompileOptions{Policies: ps, Principal: other})
	if err != nil {
		t.Fatal(err)
	}
	if a.CacheKey() != c.CacheKey() {
		t.Error("principals that see the same rows should share a cache key")
	}
	n, err := semantic.Compile(p, postgres.New(), q, semantic.CompileOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if n.CacheKey() == a.CacheKey() {
		t.Error("unrestricted and restricted queries share a cache key")
	}
}

func TestRestricts(t *testing.T) {
	p, ps := policyFixture(t)
	cases := []struct {
		who  *semantic.Principal
		want bool
	}{
		{salesNordic, true},
		{&semantic.Principal{Groups: []string{"finance"}}, true},             // mask_emails, no_names
		{&semantic.Principal{Groups: []string{"finance", "support"}}, false}, // exempt from all
		{&semantic.Principal{Groups: []string{"Finance", "SUPPORT"}}, false}, // group names ignore case
		{&semantic.Principal{Unrestricted: true}, false},
	}
	for _, c := range cases {
		if got := semantic.Restricts(p, ps, c.who, "dw"); got != c.want {
			t.Errorf("Restricts(%v) = %v, want %v", c.who.Groups, got, c.want)
		}
	}
	if semantic.Restricts(p, ps, salesNordic, "other") {
		t.Error("restricts an unrelated data source")
	}
	if semantic.Restricts(p, nil, nil, "dw") {
		t.Error("restricts without policies")
	}
}

func TestValidatePolicies(t *testing.T) {
	p := compileFixture(t)
	cases := map[string]struct {
		yaml string
		want string
	}{
		"unknown model":     {"row_policies: [{name: a, model: order, filters: [{dimension: status, op: eq, values: [x]}]}]", `unknown model "order"`},
		"no filters":        {"row_policies: [{name: a, model: orders, filters: []}]", "at least one filter"},
		"bad dimension":     {"row_policies: [{name: a, model: orders, filters: [{dimension: stat, op: eq, values: [x]}]}]", "stat"},
		"both":              {"row_policies: [{name: a, model: orders, filters: [{dimension: status, op: eq, values: [x], user_attribute: s}]}]", "not both"},
		"attribute op":      {"row_policies: [{name: a, model: orders, filters: [{dimension: amount, op: gt, user_attribute: s}]}]", "must be eq, in, neq or not_in"},
		"attribute name":    {"row_policies: [{name: a, model: orders, filters: [{dimension: status, op: in, user_attribute: 'a b'}]}]", "invalid attribute name"},
		"duplicate":         {"column_policies: [{name: a, model: orders, dimensions: [status], action: mask}, {name: a, pii: [email], action: deny}]", "duplicate policy name"},
		"bad action":        {"column_policies: [{name: a, model: orders, dimensions: [status], action: hide}]", "mask or deny"},
		"nothing protected": {"column_policies: [{name: a, model: orders, action: mask}]", "name dimensions or pii"},
		"bad pii":           {"column_policies: [{name: a, pii: [dna], action: mask}]", "unknown PII kind"},
		"dims need model":   {"column_policies: [{name: a, dimensions: [status], action: mask}]", "dimensions need a model"},
		"unknown dimension": {"column_policies: [{name: a, model: orders, dimensions: [stat], action: mask}]", `unknown dimension "stat"`},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			ps, err := semantic.ParsePolicies([]byte(c.yaml))
			if err != nil {
				t.Fatal(err)
			}
			issues := semantic.ValidatePolicies(p, ps)
			if !issues.HasErrors() || !strings.Contains(fmt.Sprint(issues), c.want) {
				t.Errorf("issues = %v, want %q", issues, c.want)
			}
		})
	}
	if _, err := semantic.ParsePolicies([]byte("row_policies: []\nextra: 1")); err == nil {
		t.Error("unknown field accepted")
	}
}

func TestDeniedForEveryone(t *testing.T) {
	m := &semantic.Model{Name: "sales", Dimensions: []*semantic.Dimension{
		{Name: "id", Type: semantic.TypeInteger},
		{Name: "secret", Type: semantic.TypeString, Column: "Secret_Col"},
		{Name: "email", Type: semantic.TypeString, PII: semantic.PIIEmail},
		{Name: "note", Type: semantic.TypeString, Expr: "upper(${Secret_Col})"},
	}}
	ps := &semantic.PolicySet{Columns: []*semantic.ColumnPolicy{
		{Name: "all", Model: "sales", Dimensions: []string{"secret"}, Action: semantic.ColumnDeny},
		{Name: "pii", PII: []semantic.PIIKind{semantic.PIIEmail}, Action: semantic.ColumnDeny},
		{Name: "masked", Model: "sales", Dimensions: []string{"id"}, Action: semantic.ColumnMask},
		{Name: "some", Model: "sales", Dimensions: []string{"id"}, Action: semantic.ColumnDeny, Groups: []string{"interns"}},
		{Name: "exempt", Model: "sales", Dimensions: []string{"id"}, Action: semantic.ColumnDeny, ExemptGroups: []string{"admins"}},
		{Name: "other", Model: "other", Dimensions: []string{"id"}, Action: semantic.ColumnDeny},
	}}
	got := semantic.DeniedForEveryone(ps, m)
	if len(got) != 2 || got[0] != "Secret_Col" || got[1] != "email" {
		t.Fatalf("denied for everyone: %v", got)
	}
	if semantic.DeniedForEveryone(nil, m) != nil || semantic.DeniedForEveryone(ps, nil) != nil {
		t.Fatal("nil inputs")
	}
}
