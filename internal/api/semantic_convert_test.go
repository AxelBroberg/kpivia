// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package api

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/AxelBroberg/kpivia/internal/api/gen"
	"github.com/AxelBroberg/kpivia/internal/semantic"
)

func TestQueryFromAPIFilterTree(t *testing.T) {
	var sq gen.SemanticQuery
	body := `{"dimensions":[{"field":"o.a"}],"distinct":true,
		"filters":[{"field":"o.k","op":"ends_with","values":["x"]}],
		"where":{"op":"or","filters":[
			{"field":"o.x","op":"not_between","values":[1,2]},
			{"op":"and","filters":[{"field":"o.y","op":"eq","values":["a"]},{"field":"o.z","op":"is_null"}]}]}}`
	if err := json.Unmarshal([]byte(body), &sq); err != nil {
		t.Fatal(err)
	}
	q, err := queryFromAPI(sq)
	if err != nil {
		t.Fatal(err)
	}
	if !q.Distinct || q.Where == nil || q.Where.Op != semantic.OpOr || len(q.Where.Filters) != 2 {
		t.Fatalf("query = %+v", q)
	}
	if g := q.Where.Filters[1]; !g.IsGroup() || len(g.Filters) != 2 || g.Filters[0].Field != "o.y" {
		t.Errorf("nested group = %+v", g)
	}
	var fields []string
	for _, f := range q.AllFilters() {
		fields = append(fields, f.Field)
	}
	if strings.Join(fields, ",") != "o.k,o.x,o.y,o.z" {
		t.Errorf("leaves = %v", fields)
	}
}

func TestQueryFromAPIFilterTreeTooDeep(t *testing.T) {
	node := `{"field":"o.x","op":"eq","values":[1]}`
	for i := 0; i < semantic.MaxFilterDepth+1; i++ {
		node = `{"op":"and","filters":[` + node + `]}`
	}
	var sq gen.SemanticQuery
	if err := json.Unmarshal([]byte(`{"measures":["o.m"],"where":`+node+`}`), &sq); err != nil {
		t.Fatal(err)
	}
	if _, err := queryFromAPI(sq); err == nil || !strings.Contains(err.Error(), "nest at most") {
		t.Errorf("err = %v", err)
	}
}

func TestQueryModelsSeeGroups(t *testing.T) {
	q := &semantic.Query{
		Measures: []string{"a.m"},
		Where:    &semantic.QueryFilter{Op: semantic.OpOr, Filters: []*semantic.QueryFilter{{Field: "b.x", Op: semantic.OpEq, Values: []any{1}}}},
	}
	if m := queryModels(q); !m["a"] || !m["b"] {
		t.Errorf("models = %v", m)
	}
}
