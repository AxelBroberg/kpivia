// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package semantic_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/AxelBroberg/kpivia/internal/semantic"
	"github.com/AxelBroberg/kpivia/internal/semantic/dialect"
	"github.com/AxelBroberg/kpivia/internal/semantic/dialect/postgres"
)

func leaf(field string, op semantic.FilterOp, vals ...any) *semantic.QueryFilter {
	return &semantic.QueryFilter{Field: field, Op: op, Values: vals}
}

func group(op semantic.FilterOp, kids ...*semantic.QueryFilter) *semantic.QueryFilter {
	return &semantic.QueryFilter{Op: op, Filters: kids}
}

func TestFilterGroupErrors(t *testing.T) {
	p := compileFixture(t)
	rev := []string{"orders.revenue"}
	deep := leaf("orders.status", semantic.OpEq, "a")
	for i := 0; i < semantic.MaxFilterDepth; i++ {
		deep = group(semantic.OpAnd, deep)
	}
	var wide []*semantic.QueryFilter
	for i := 0; i <= semantic.MaxFilterNodes; i++ {
		wide = append(wide, leaf("orders.status", semantic.OpEq, "a"))
	}
	cases := map[string]struct {
		q    semantic.Query
		want string
	}{
		"empty group":        {semantic.Query{Measures: rev, Where: group(semantic.OpOr)}, "needs at least one filter"},
		"too deep":           {semantic.Query{Measures: rev, Where: group(semantic.OpOr, deep)}, "nest at most 3 levels"},
		"too many":           {semantic.Query{Measures: rev, Where: group(semantic.OpOr, wide...)}, "at most 200 filters"},
		"where is a leaf":    {semantic.Query{Measures: rev, Where: leaf("orders.status", semantic.OpEq, "a")}, "where must be an and or or group"},
		"group with field":   {semantic.Query{Measures: rev, Where: &semantic.QueryFilter{Op: semantic.OpOr, Field: "orders.status", Filters: []*semantic.QueryFilter{leaf("orders.status", semantic.OpEq, "a")}}}, "takes filters, not a field"},
		"group with values":  {semantic.Query{Measures: rev, Where: &semantic.QueryFilter{Op: semantic.OpOr, Values: []any{"x"}, Filters: []*semantic.QueryFilter{leaf("orders.status", semantic.OpEq, "a")}}}, "takes filters, not a field"},
		"leaf with children": {semantic.Query{Measures: rev, Where: group(semantic.OpAnd, &semantic.QueryFilter{Field: "orders.status", Op: semantic.OpEq, Values: []any{"a"}, Filters: []*semantic.QueryFilter{leaf("orders.status", semantic.OpEq, "b")}})}, "only an and or or group has filters"},
		"nil child":          {semantic.Query{Measures: rev, Where: group(semantic.OpOr, nil)}, "empty filter"},
		"unknown op":         {semantic.Query{Measures: rev, Where: group(semantic.OpOr, leaf("orders.status", "xor", "a"))}, "unknown operator"},
		"unknown field":      {semantic.Query{Measures: rev, Where: group(semantic.OpOr, leaf("orders.nope", semantic.OpEq, "a"))}, "unknown field"},
		"bad value in group": {semantic.Query{Measures: rev, Where: group(semantic.OpOr, leaf("orders.amount", semantic.OpGt, "1; DROP TABLE x"))}, "expected a number"},
		"or mixes row and measure": {semantic.Query{Measures: rev, Where: group(semantic.OpOr,
			leaf("orders.status", semantic.OpEq, "a"), leaf("orders.revenue", semantic.OpGt, 1))}, "cannot mix filters on dimensions and on measures"},
		"or child group mixes": {semantic.Query{Measures: rev, Where: group(semantic.OpOr,
			leaf("orders.status", semantic.OpEq, "a"),
			group(semantic.OpAnd, leaf("orders.status", semantic.OpEq, "b"), leaf("orders.revenue", semantic.OpGt, 1)))}, "cannot mix filters on dimensions and on measures"},
		"unselected measure in group": {semantic.Query{Measures: rev, Where: group(semantic.OpAnd, leaf("orders.order_count", semantic.OpGt, 1))}, "requires selecting it"},
		"ends_with number":            {semantic.Query{Measures: rev, Where: group(semantic.OpAnd, leaf("orders.amount", semantic.OpEndsWith, "1"))}, "applies to strings"},
		"not_between one value":       {semantic.Query{Measures: rev, Filters: []*semantic.QueryFilter{leaf("orders.amount", semantic.OpNotBetween, 1)}}, "exactly 2 values"},
		"not_between on boolean":      {semantic.Query{Measures: rev, Filters: []*semantic.QueryFilter{leaf("orders.big", semantic.OpNotBetween, true, false)}}, "does not apply to boolean"},
		"distinct with measures":      {semantic.Query{Measures: rev, Distinct: true}, "dimensions only"},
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

// The deepest allowed tree compiles.
func TestFilterGroupMaxDepthCompiles(t *testing.T) {
	p := compileFixture(t)
	n := leaf("orders.status", semantic.OpEq, "a")
	for i := 0; i < semantic.MaxFilterDepth; i++ {
		n = group(semantic.OpOr, n)
	}
	if _, err := semantic.Compile(p, postgres.New(), &semantic.Query{Measures: []string{"orders.revenue"}, Where: n}, semantic.CompileOptions{}); err != nil {
		t.Fatal(err)
	}
}

// A flat filters list is an implicit AND group: the same SQL as an explicit
// AND group of the same filters, and unchanged for old queries.
func TestFlatFiltersAreAnImplicitAndGroup(t *testing.T) {
	p := compileFixture(t)
	a, b := leaf("orders.status", semantic.OpNeq, "cancelled"), leaf("orders.amount", semantic.OpGt, 10)
	flat := &semantic.Query{Measures: []string{"orders.revenue"}, Filters: []*semantic.QueryFilter{a, b}}
	grouped := &semantic.Query{Measures: []string{"orders.revenue"}, Where: group(semantic.OpAnd, a, b)}
	for _, d := range dialect.All() {
		cf, err := semantic.Compile(p, d, flat, semantic.CompileOptions{})
		if err != nil {
			t.Fatal(err)
		}
		cg, err := semantic.Compile(p, d, grouped, semantic.CompileOptions{})
		if err != nil {
			t.Fatal(err)
		}
		// Group parentheses differ in text only; the arguments and their
		// order are the same.
		if fmt.Sprint(cf.Args) != fmt.Sprint(cg.Args) {
			t.Errorf("%s: args %v vs %v", d.Name(), cf.Args, cg.Args)
		}
	}
}

// Filter values travel as bound parameters inside groups too: the SQL text
// does not depend on them, whatever they contain.
func TestFilterGroupInjectionAttempts(t *testing.T) {
	p := compileFixture(t)
	build := func(v string) *semantic.Query {
		return &semantic.Query{
			Measures:   []string{"orders.revenue"},
			Dimensions: []semantic.QueryDim{{Field: "customers.country"}},
			Where: group(semantic.OpOr,
				leaf("customers.name", semantic.OpEndsWith, v),
				leaf("customers.name", semantic.OpContains, v),
				group(semantic.OpAnd, leaf("orders.status", semantic.OpIn, v, v), leaf("orders.status", semantic.OpNotBetween, v, v)),
				leaf("customers.country", semantic.OpEq, v),
			),
		}
	}
	for _, d := range dialect.All() {
		ref, err := semantic.Compile(p, d, build("x"), semantic.CompileOptions{})
		if err != nil {
			t.Fatal(err)
		}
		for _, v := range []string{
			"'; DROP TABLE shop.orders; --", `" OR 1=1 --`, "') OR ('1'='1", "$1", "?", ":1", "@p1",
			"%", "_", `\`, "[a-z]", "x' ESCAPE '!", ")) OR ((1=1",
		} {
			c, err := semantic.Compile(p, d, build(v), semantic.CompileOptions{})
			if err != nil {
				t.Fatalf("%s %q: %v", d.Name(), v, err)
			}
			if c.SQL != ref.SQL {
				t.Errorf("%s %q: SQL depends on the value:\n%s\n%s", d.Name(), v, c.SQL, ref.SQL)
			}
			if len(c.Args) != len(ref.Args) {
				t.Errorf("%s %q: %d args, want %d", d.Name(), v, len(c.Args), len(ref.Args))
			}
		}
	}
}

// ends_with escapes LIKE metacharacters in the value, in every dialect, and
// puts the wildcard only in front.
func TestEndsWithEscapesLike(t *testing.T) {
	p := compileFixture(t)
	for _, d := range dialect.All() {
		c, err := semantic.Compile(p, d, &semantic.Query{
			Measures: []string{"orders.order_count"},
			Filters:  []*semantic.QueryFilter{leaf("customers.name", semantic.OpEndsWith, "50%_[x]")},
		}, semantic.CompileOptions{})
		if err != nil {
			t.Fatalf("%s: %v", d.Name(), err)
		}
		want := "%" + semantic.EscapeLikeFor(d, "50%_[x]")
		var found bool
		for _, a := range c.Args {
			if s, ok := a.(string); ok && s == want {
				found = true
			}
		}
		if !found || want == "%50%_[x]" {
			t.Errorf("%s: args %q, want pattern %q (escaped)", d.Name(), c.Args, want)
		}
	}
}

// whereTopLevel returns the top-level text of the first WHERE of sql: what
// sits at parenthesis depth 0 up to the closing parenthesis of its subquery.
func whereTopLevel(t *testing.T, sql string) string {
	t.Helper()
	i := strings.Index(sql, " WHERE ")
	if i < 0 {
		t.Fatalf("no WHERE in %s", sql)
	}
	var top strings.Builder
	depth := 0
	for _, r := range sql[i+len(" WHERE "):] {
		switch r {
		case '(':
			depth++
		case ')':
			depth--
		}
		if depth < 0 {
			break
		}
		if depth == 0 {
			top.WriteRune(r)
		}
	}
	return top.String()
}

// Row policies are ANDed outside the user's filter tree: no OR can reach the
// top level of the WHERE, so an OR group cannot widen policy access.
func TestPolicyIsOutsideTheOrGroup(t *testing.T) {
	p, ps := policyFixture(t)
	q := &semantic.Query{
		Measures: []string{"orders.revenue"},
		Filters:  []*semantic.QueryFilter{leaf("orders.amount", semantic.OpGt, 0)},
		Where: group(semantic.OpOr,
			leaf("orders.status", semantic.OpEq, "cancelled"),
			leaf("customers.country", semantic.OpEq, "IT"),
			group(semantic.OpAnd, leaf("orders.status", semantic.OpIsNull), leaf("orders.amount", semantic.OpGt, 1))),
	}
	for _, d := range dialect.All() {
		for _, pol := range []*semantic.Principal{salesNordic, {UserID: "u3", Groups: []string{"finance"}}} {
			c, err := semantic.Compile(p, d, q, semantic.CompileOptions{Policies: ps, Principal: pol})
			if err != nil {
				t.Fatalf("%s: %v", d.Name(), err)
			}
			top := whereTopLevel(t, c.SQL)
			if strings.Contains(top, " OR ") {
				t.Errorf("%s: an OR is outside any parenthesis, it could widen the policy:\n%s", d.Name(), c.SQL)
			}
			if pol == salesNordic && strings.Count(top, " AND ") < 3 {
				t.Errorf("%s: policies and filters are not ANDed at the top level: %q", d.Name(), top)
			}
		}
	}
}

// The cache key follows the SQL and arguments, so groups and distinct are part
// of it: two queries differing only in them never share a result.
func TestCacheKeyCoversGroupsAndDistinct(t *testing.T) {
	p := compileFixture(t)
	key := func(q *semantic.Query) string {
		c, err := semantic.Compile(p, postgres.New(), q, semantic.CompileOptions{})
		if err != nil {
			t.Fatal(err)
		}
		return c.CacheKey()
	}
	a, b := leaf("orders.status", semantic.OpEq, "a"), leaf("orders.status", semantic.OpEq, "b")
	keys := map[string]string{
		"and":      key(&semantic.Query{Measures: []string{"orders.revenue"}, Where: group(semantic.OpAnd, a, b)}),
		"or":       key(&semantic.Query{Measures: []string{"orders.revenue"}, Where: group(semantic.OpOr, a, b)}),
		"flat":     key(&semantic.Query{Measures: []string{"orders.revenue"}, Filters: []*semantic.QueryFilter{a, b}}),
		"single":   key(&semantic.Query{Measures: []string{"orders.revenue"}, Where: group(semantic.OpOr, a)}),
		"plain":    key(&semantic.Query{Dimensions: []semantic.QueryDim{{Field: "orders.status"}}}),
		"distinct": key(&semantic.Query{Dimensions: []semantic.QueryDim{{Field: "orders.status"}}, Distinct: true}),
	}
	if keys["and"] == keys["or"] {
		t.Error("and and or share a cache key")
	}
	if keys["plain"] == keys["distinct"] {
		t.Error("distinct shares a cache key with plain")
	}
	if keys["single"] == keys["and"] {
		t.Error("different filters share a cache key")
	}
}

func TestQueryLeaves(t *testing.T) {
	q := &semantic.Query{
		Filters: []*semantic.QueryFilter{leaf("a.x", semantic.OpEq, 1)},
		Where:   group(semantic.OpOr, leaf("a.y", semantic.OpEq, 1), group(semantic.OpAnd, leaf("b.z", semantic.OpEq, 1))),
	}
	var got []string
	for _, f := range q.AllFilters() {
		got = append(got, f.Field)
	}
	if fmt.Sprint(got) != "[a.x a.y b.z]" {
		t.Errorf("leaves = %v", got)
	}
}
