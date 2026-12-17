// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package content

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

func inQuery(op, field, query, column string) string {
	col := ""
	if column != "" {
		col = fmt.Sprintf(`,"column":%q`, column)
	}
	return fmt.Sprintf(`{"dimensions":[{"field":"s.day","grain":"month"}],"measures":["s.total"],"filters":[{"field":%q,"op":%q,"query":%q%s}]}`, field, op, query, col)
}

func TestValidateFilterQueries(t *testing.T) {
	inner := [2]string{"inner", qSales}
	top := func(id, op, query, column string) [2]string {
		return [2]string{id, inQuery(op, "s.region", query, column)}
	}
	ok := map[string]string{
		"in":               combineDoc(inner, top("a", OpInQuery, "inner", "")),
		"not in":           combineDoc(inner, top("a", OpNotInQuery, "inner", "")),
		"dimension column": combineDoc(inner, top("a", OpInQuery, "inner", "s.region")),
		"grain column":     combineDoc(inner, top("a", OpInQuery, "inner", "s.day__month")),
		"measure column":   combineDoc(inner, top("a", OpInQuery, "inner", "s.total")),
		"declared after":   combineDoc(top("a", OpInQuery, "inner", ""), inner),
		"depth two":        combineDoc(inner, top("mid", OpInQuery, "inner", ""), top("a", OpNotInQuery, "mid", "")),
		"two filters":      combineDoc(inner, [2]string{"a", `{"dimensions":[{"field":"s.region"}],"filters":[{"field":"s.region","op":"in_query","query":"inner"},{"field":"s.country","op":"not_in_query","query":"inner"}]}`}),
	}
	for name, doc := range ok {
		if err := ValidateDocument([]byte(doc)); err != nil {
			t.Errorf("%s: rejected: %v", name, err)
		}
	}
	bad := map[string]string{
		"unknown query":    combineDoc(inner, top("a", OpInQuery, "zz", "")),
		"sql query":        combineDoc(inner, [2]string{"s", qSQL}, top("a", OpInQuery, "s", "")),
		"combined query":   combineDoc(inner, [2]string{"c", combo("union", "inner", "inner")}, top("a", OpInQuery, "c", "")),
		"self":             combineDoc(inner, top("a", OpInQuery, "a", "")),
		"cycle":            combineDoc(inner, top("a", OpInQuery, "b", ""), top("b", OpInQuery, "a", "")),
		"long cycle":       combineDoc(top("a", OpInQuery, "b", ""), top("b", OpInQuery, "c", ""), top("c", OpInQuery, "a", "")),
		"depth three":      combineDoc(inner, top("m1", OpInQuery, "inner", ""), top("m2", OpInQuery, "m1", ""), top("a", OpInQuery, "m2", "")),
		"bad column":       combineDoc(inner, top("a", OpInQuery, "inner", "s.nope")),
		"no column at all": combineDoc([2]string{"inner", `{"kind":"semantic"}`}, top("a", OpInQuery, "inner", "")),
		"no field":         combineDoc(inner, [2]string{"a", inQuery(OpInQuery, "", "inner", "")}),
		"no query":         combineDoc(inner, [2]string{"a", `{"dimensions":[{"field":"s.region"}],"filters":[{"field":"s.region","op":"in_query"}]}`}),
		"with values":      combineDoc(inner, [2]string{"a", `{"dimensions":[{"field":"s.region"}],"filters":[{"field":"s.region","op":"in_query","query":"inner","values":["x"]}]}`}),
		"with prompt":      combineDoc(inner, [2]string{"a", `{"dimensions":[{"field":"s.region"}],"filters":[{"field":"s.region","op":"in_query","query":"inner","prompt":"p"}]}`}),
		"in where":         combineDoc(inner, [2]string{"a", `{"dimensions":[{"field":"s.region"}],"where":{"op":"or","filters":[{"field":"s.region","op":"in_query","query":"inner"}]}}`}),
		"in filter group":  combineDoc(inner, [2]string{"a", `{"dimensions":[{"field":"s.region"}],"filters":[{"op":"and","filters":[{"field":"s.region","op":"not_in_query","query":"inner"}]}]}`}),
		"on a sql query":   combineDoc(inner, [2]string{"s", `{"kind":"sql","dataSourceId":"d","sql":"select 1","filters":[{"field":"x","op":"in_query","query":"inner"}]}`}),
		"on a combination": combineDoc(inner, [2]string{"c", `{"kind":"combine","op":"union","left":"inner","right":"inner","filters":[{"field":"x","op":"in_query","query":"inner"}]}`}),
		"too many":         combineDoc(inner, [2]string{"a", `{"dimensions":[{"field":"s.region"}],"filters":[` + manyInQuery(MaxFilterQueriesPerQuery+1) + `]}`}),
	}
	for name, doc := range bad {
		err := ValidateDocument([]byte(doc))
		if !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: err = %v, want ErrInvalid", name, err)
		}
	}
}

func TestValidateScalarFilterQueries(t *testing.T) {
	inner := [2]string{"inner", qSales}
	cmp := func(id, cmpOp, query, extra string) [2]string {
		return [2]string{id, `{"dimensions":[{"field":"s.region"}],"filters":[{"field":"s.total","op":"cmp_query","cmp":` + fmt.Sprintf("%q", cmpOp) + `,"query":` + fmt.Sprintf("%q", query) + extra + `}]}`}
	}
	for _, op := range CmpOps {
		if err := ValidateDocument([]byte(combineDoc(inner, cmp("a", op, "inner", "")))); err != nil {
			t.Errorf("cmp %s: rejected: %v", op, err)
		}
	}
	ok := map[string]string{
		"column":   combineDoc(inner, cmp("a", "gt", "inner", `,"column":"s.total"`)),
		"depth 2":  combineDoc(inner, cmp("mid", "eq", "inner", ""), cmp("a", "lt", "mid", "")),
		"mixed":    combineDoc(inner, [2]string{"a", `{"dimensions":[{"field":"s.region"}],"filters":[{"field":"s.region","op":"in_query","query":"inner"},{"field":"s.total","op":"cmp_query","cmp":"gte","query":"inner"}]}`}),
		"declared": combineDoc(cmp("a", "gt", "inner", ""), inner),
	}
	for name, doc := range ok {
		if err := ValidateDocument([]byte(doc)); err != nil {
			t.Errorf("%s: rejected: %v", name, err)
		}
	}
	bad := map[string]string{
		"unknown query": combineDoc(inner, cmp("a", "gt", "zz", "")),
		"sql query":     combineDoc(inner, [2]string{"s", qSQL}, cmp("a", "gt", "s", "")),
		"combined":      combineDoc(inner, [2]string{"c", combo("union", "inner", "inner")}, cmp("a", "gt", "c", "")),
		"self":          combineDoc(inner, cmp("a", "gt", "a", "")),
		"cycle":         combineDoc(inner, cmp("a", "gt", "b", ""), cmp("b", "lt", "a", "")),
		"depth three":   combineDoc(inner, cmp("m1", "eq", "inner", ""), cmp("m2", "eq", "m1", ""), cmp("a", "eq", "m2", "")),
		"depth shared":  combineDoc(inner, cmp("m1", "eq", "inner", ""), [2]string{"m2", inQuery(OpInQuery, "s.region", "m1", "")}, cmp("a", "eq", "m2", "")),
		"bad op":        combineDoc(inner, cmp("a", "like", "inner", "")),
		"no op":         combineDoc(inner, cmp("a", "", "inner", "")),
		"eq as neq":     combineDoc(inner, cmp("a", "neq", "inner", "")),
		"bad column":    combineDoc(inner, cmp("a", "gt", "inner", `,"column":"nope"`)),
		"with values":   combineDoc(inner, cmp("a", "gt", "inner", `,"values":[1]`)),
		"with prompt":   combineDoc(inner, cmp("a", "gt", "inner", `,"prompt":"p"`)),
		"in where":      combineDoc(inner, [2]string{"a", `{"dimensions":[{"field":"s.region"}],"where":{"op":"or","filters":[{"field":"s.total","op":"cmp_query","cmp":"gt","query":"inner"}]}}`}),
		"in group":      combineDoc(inner, [2]string{"a", `{"dimensions":[{"field":"s.region"}],"filters":[{"op":"and","filters":[{"field":"s.total","op":"cmp_query","cmp":"gt","query":"inner"}]}]}`}),
		"cmp on in":     combineDoc(inner, [2]string{"a", `{"dimensions":[{"field":"s.region"}],"filters":[{"field":"s.region","op":"in_query","cmp":"gt","query":"inner"}]}`}),
		"too many": combineDoc(inner, [2]string{"a", `{"dimensions":[{"field":"s.region"}],"filters":[` +
			strings.TrimSuffix(strings.Repeat(`{"field":"s.f","op":"cmp_query","cmp":"gt","query":"inner"},`, MaxFilterQueriesPerQuery+1), ",") + `]}`}),
	}
	for name, doc := range bad {
		if err := ValidateDocument([]byte(doc)); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: err = %v, want ErrInvalid", name, err)
		}
	}
}

func manyInQuery(n int) string {
	s := ""
	for i := range n {
		if i > 0 {
			s += ","
		}
		s += fmt.Sprintf(`{"field":"s.f%d","op":"in_query","query":"inner"}`, i)
	}
	return s
}

func TestStoredQueryFilterRefs(t *testing.T) {
	got := StoredQueryFilterRefs([]byte(`{"filters":[{"field":"a","op":"eq","values":[1]},{"field":"s.r","op":"not_in_query","query":"q","column":"c"}]}`))
	if len(got) != 1 || got[0] != (QueryFilterRef{Field: "s.r", Op: OpNotInQuery, Query: "q", Column: "c"}) {
		t.Errorf("refs = %+v", got)
	}
	if got := StoredQueryFilterRefs([]byte(`not json`)); got != nil {
		t.Errorf("refs of junk = %+v", got)
	}
}
