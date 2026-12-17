// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/AxelBroberg/kpivia/internal/content"
)

func TestDrillQuery(t *testing.T) {
	geo := content.DocumentHierarchy{ID: "geo", Name: "Geography", Levels: []string{"s.region", "s.country", "s.city"}}
	other := content.DocumentHierarchy{ID: "o", Name: "Other", Levels: []string{"s.a", "s.b"}}
	hs := []content.DocumentHierarchy{geo, other}
	stored := json.RawMessage(`{"kind":"semantic","measures":["s.total"],"limit":50,
		"dimensions":[{"field":"s.kind"},{"field":"s.region"}],
		"filters":[{"field":"s.year","op":"gte","values":[2020]}],
		"sort":[{"field":"s.region","desc":true},{"field":"s.total","desc":true}]}`)
	type out struct {
		Dimensions []struct {
			Field string `json:"field"`
		} `json:"dimensions"`
		Filters []struct {
			Field  string `json:"field"`
			Op     string `json:"op"`
			Values []any  `json:"values"`
		} `json:"filters"`
		Sort []struct {
			Field string `json:"field"`
		} `json:"sort"`
		Limit int `json:"limit"`
	}
	run := func(q json.RawMessage, id string, vals ...string) (out, error) {
		raw, err := drillQuery(q, hs, drillRequest{HierarchyID: id, Values: raws(vals...)})
		var o out
		if err == nil {
			if e := json.Unmarshal(raw, &o); e != nil {
				t.Fatal(e)
			}
		}
		return o, err
	}

	o, err := run(stored, "geo", `"North"`)
	if err != nil {
		t.Fatal(err)
	}
	if o.Dimensions[0].Field != "s.kind" || o.Dimensions[1].Field != "s.country" {
		t.Errorf("dimensions = %+v", o.Dimensions)
	}
	if len(o.Filters) != 2 || o.Filters[0].Field != "s.year" || o.Filters[1].Field != "s.region" || o.Filters[1].Op != "eq" || o.Filters[1].Values[0] != "North" {
		t.Errorf("filters = %+v", o.Filters)
	}
	if o.Sort[0].Field != "s.country" || o.Sort[1].Field != "s.total" || o.Limit != 50 {
		t.Errorf("sort = %+v limit %d", o.Sort, o.Limit)
	}
	// Two levels down: a filter per level, in order, and the last level shown.
	o, err = run(stored, "geo", `"North"`, `7`)
	if err != nil || o.Dimensions[1].Field != "s.city" || len(o.Filters) != 3 || o.Filters[2].Field != "s.country" || o.Filters[2].Values[0] != json.Number("7") && o.Filters[2].Values[0] != float64(7) {
		t.Errorf("two levels: %+v %v", o, err)
	}
	// A query that starts at the middle level drills from there.
	mid := json.RawMessage(`{"measures":["s.total"],"dimensions":[{"field":"s.country"}]}`)
	if o, err = run(mid, "geo", `"SE"`); err != nil || o.Dimensions[0].Field != "s.city" || o.Filters[0].Field != "s.country" {
		t.Errorf("from the middle: %+v %v", o, err)
	}
	// No filters or sort in the stored query is fine.
	if _, err = run(mid, "geo", `true`); err != nil {
		t.Errorf("boolean value: %v", err)
	}

	for name, c := range map[string]struct {
		q    json.RawMessage
		id   string
		vals []string
	}{
		"unknown hierarchy":  {stored, "nope", []string{`"a"`}},
		"no values":          {stored, "geo", nil},
		"past the last":      {stored, "geo", []string{`"a"`, `"b"`, `"c"`}},
		"already last":       {json.RawMessage(`{"dimensions":[{"field":"s.city"}]}`), "geo", []string{`"a"`}},
		"query not in it":    {stored, "o", []string{`"a"`}},
		"no dimensions":      {json.RawMessage(`{"measures":["s.total"]}`), "geo", []string{`"a"`}},
		"two levels grouped": {json.RawMessage(`{"dimensions":[{"field":"s.region"},{"field":"s.country"}]}`), "geo", []string{`"a"`}},
		"object value":       {stored, "geo", []string{`{"a":1}`}},
		"list value":         {stored, "geo", []string{`["a"]`}},
		"null value":         {stored, "geo", []string{`null`}},
		"long value":         {stored, "geo", []string{`"` + strings.Repeat("a", 1001) + `"`}},
		"not json":           {stored, "geo", []string{`a`}},
	} {
		if _, err := run(c.q, c.id, c.vals...); err == nil || problemStatus(t, err) != http.StatusBadRequest {
			t.Errorf("%s: err = %v, want 400", name, err)
		}
	}
	if _, err := run(json.RawMessage(`[1]`), "geo", `"a"`); err == nil || problemStatus(t, err) != http.StatusUnprocessableEntity {
		t.Errorf("not a query: err = %v, want 422", err)
	}
}
