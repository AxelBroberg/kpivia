// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package api

import (
	"encoding/json"
	"net/http"
	"reflect"
	"testing"
)

const pageDef = `{"schemaVersion":1,"queries":[],"reports":[
 {"id":"r1","name":"One","layout":"canvas","blocks":[],"pageFilters":[
  {"id":"region","field":"sales.region","op":"in","type":"text","control":"multiselect","label":"Region"},
  {"id":"year","field":"sales.year","op":"gte","type":"number","control":"dropdown","value":[2025]},
  {"id":"span","field":"sales.day","op":"between","type":"date","control":"daterange"},
  {"id":"fixed","field":"sales.active","op":"eq","type":"boolean","value":[true]},
  {"id":"cust","field":"customers.country","op":"eq","type":"text","control":"text","value":["SE"]}]},
 {"id":"r2","name":"Two","layout":"canvas","blocks":[]}]}`

func TestResolvePageFilters(t *testing.T) {
	def := json.RawMessage(pageDef)
	ans := func(id string, vals ...string) pageFilterAnswer {
		a := pageFilterAnswer{ID: id}
		for _, v := range vals {
			a.Values = append(a.Values, json.RawMessage(v))
		}
		return a
	}
	got, err := resolvePageFilters(def, "r1", "", []pageFilterAnswer{ans("region", `"N"`, `"S"`), ans("year", `2020`)})
	if err != nil {
		t.Fatal(err)
	}
	want := []pageCondition{
		{"sales.region", "in", []any{"N", "S"}},
		{"sales.year", "gte", []any{json.Number("2020")}},
		{"sales.active", "eq", []any{true}},
		{"customers.country", "eq", []any{"SE"}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("conditions = %+v, want %+v", got, want)
	}
	// No answer: the author's values; filters with none are left out.
	got, err = resolvePageFilters(def, "r1", "", nil)
	if err != nil || len(got) != 3 || got[0].Field != "sales.year" {
		t.Errorf("defaults = %+v, %v", got, err)
	}
	// An empty answer means the author's value.
	if got, err = resolvePageFilters(def, "r1", "", []pageFilterAnswer{ans("year")}); err != nil || got[0].Values[0] != json.Number("2025") {
		t.Errorf("empty answer = %+v, %v", got, err)
	}
	// No report: nothing applies.
	if got, err = resolvePageFilters(def, "", "", nil); err != nil || got != nil {
		t.Errorf("no report = %+v, %v", got, err)
	}
	if got, err = resolvePageFilters(def, "r2", "", nil); err != nil || len(got) != 0 {
		t.Errorf("report without filters = %+v, %v", got, err)
	}
	fails := map[string]struct {
		report string
		given  []pageFilterAnswer
		status int
	}{
		"no report":     {"", []pageFilterAnswer{ans("year", `1`)}, http.StatusBadRequest},
		"unknown":       {"zz", nil, http.StatusNotFound},
		"unknown id":    {"r1", []pageFilterAnswer{ans("nope", `1`)}, http.StatusBadRequest},
		"other tab":     {"r2", []pageFilterAnswer{ans("year", `1`)}, http.StatusBadRequest},
		"fixed":         {"r1", []pageFilterAnswer{ans("fixed", `false`)}, http.StatusBadRequest},
		"twice":         {"r1", []pageFilterAnswer{ans("year", `1`), ans("year", `2`)}, http.StatusBadRequest},
		"twice, empty":  {"r1", []pageFilterAnswer{ans("year"), ans("year", `2`)}, http.StatusBadRequest},
		"wrong type":    {"r1", []pageFilterAnswer{ans("year", `"x"`)}, http.StatusBadRequest},
		"two for one":   {"r1", []pageFilterAnswer{ans("year", `1`, `2`)}, http.StatusBadRequest},
		"between one":   {"r1", []pageFilterAnswer{ans("span", `"2026-01-01"`)}, http.StatusBadRequest},
		"between three": {"r1", []pageFilterAnswer{ans("span", `"2026-01-01"`, `"2026-01-02"`, `"2026-01-03"`)}, http.StatusBadRequest},
		"bad date":      {"r1", []pageFilterAnswer{ans("span", `"a"`, `"b"`)}, http.StatusBadRequest},
		"object":        {"r1", []pageFilterAnswer{ans("year", `{"a":1}`)}, http.StatusBadRequest},
	}
	for name, c := range fails {
		_, err := resolvePageFilters(def, c.report, "", c.given)
		if err == nil {
			t.Errorf("%s: no error", name)
			continue
		}
		if got := problemStatus(t, err); got != c.status {
			t.Errorf("%s: status %d, want %d", name, got, c.status)
		}
	}
	// Too many answers.
	many := make([]pageFilterAnswer, 21)
	if _, err := resolvePageFilters(def, "r1", "", many); err == nil {
		t.Error("21 answers accepted")
	}
}

func TestApplyPageFilters(t *testing.T) {
	conds := []pageCondition{
		{"sales.region", "in", []any{"N", "S"}},
		{"customers.country", "eq", []any{"SE"}},
	}
	type filter struct {
		Field  string `json:"field"`
		Op     string `json:"op"`
		Values []any  `json:"values"`
	}
	filtersOf := func(raw json.RawMessage) []filter {
		t.Helper()
		var q struct {
			Filters []filter `json:"filters"`
			Limit   int      `json:"limit"`
		}
		if err := json.Unmarshal(raw, &q); err != nil {
			t.Fatal(err)
		}
		return q.Filters
	}
	// A query of the sales model gets the sales condition, after its own filters.
	stored := json.RawMessage(`{"kind":"semantic","measures":["sales.total"],"limit":5,"filters":[{"field":"sales.x","op":"eq","values":[1]}]}`)
	got, err := applyPageFilters(stored, conds)
	if err != nil {
		t.Fatal(err)
	}
	f := filtersOf(got)
	if len(f) != 2 || f[0].Field != "sales.x" || f[1].Field != "sales.region" || f[1].Op != "in" || len(f[1].Values) != 2 {
		t.Errorf("filters = %+v", f)
	}
	if !json.Valid(got) || !reflect.DeepEqual(filtersOf(stored), f[:1]) {
		t.Error("the stored query was changed or the result is not JSON")
	}
	// Uses a model through a dimension only, with no filters of its own; both models via a sort.
	got, _ = applyPageFilters(json.RawMessage(`{"kind":"semantic","dimensions":[{"field":"customers.name"}],"sort":[{"field":"sales.region"}]}`), conds)
	if f := filtersOf(got); len(f) != 2 {
		t.Errorf("two models = %+v", f)
	}
	// Another model, a statement and no conditions come back as they were.
	for _, s := range []string{
		`{"kind":"semantic","measures":["stock.total"]}`,
		`{"kind":"sql","dataSourceId":"d","sql":"select 1"}`,
	} {
		if got, err := applyPageFilters(json.RawMessage(s), conds); err != nil || string(got) != s {
			t.Errorf("%s -> %s, %v", s, got, err)
		}
	}
	if got, err := applyPageFilters(stored, nil); err != nil || string(got) != string(stored) {
		t.Errorf("no conditions: %s, %v", got, err)
	}
	if _, err := applyPageFilters(json.RawMessage(`[]`), conds); err == nil {
		t.Error("a query that is not an object was accepted")
	}
}

const scopedPageDef = `{"schemaVersion":1,"queries":[],"reports":[
 {"id":"r1","name":"One","layout":"canvas","blocks":[],"sections":[{"id":"s1","dimension":"sales.region"},{"id":"s2","dimension":"sales.region"}],"pageFilters":[
  {"id":"all","field":"sales.region","op":"eq","type":"text","control":"dropdown","value":["N"]},
  {"id":"one","field":"sales.year","op":"gte","type":"number","control":"dropdown","value":[2025],"scope":{"sectionId":"s1"}},
  {"id":"two","field":"sales.units","op":"gte","type":"number","control":"dropdown","value":[5],"scope":{"sectionId":"s2"}}]},
 {"id":"r2","name":"Two","layout":"canvas","blocks":[],"sections":[{"id":"s3","dimension":"sales.region"}]}]}`

func TestResolvePageFiltersSectionScope(t *testing.T) {
	def := json.RawMessage(scopedPageDef)
	fields := func(c []pageCondition) []string {
		var out []string
		for _, x := range c {
			out = append(out, x.Field)
		}
		return out
	}
	for sec, want := range map[string][]string{
		"":   {"sales.region"},
		"s1": {"sales.region", "sales.year"},
		"s2": {"sales.region", "sales.units"},
	} {
		got, err := resolvePageFilters(def, "r1", sec, nil)
		if err != nil || !reflect.DeepEqual(fields(got), want) {
			t.Errorf("section %q: %v, %v, want %v", sec, fields(got), err, want)
		}
	}
	// An answer to a filter of another section is checked but not applied.
	ans := []pageFilterAnswer{{ID: "one", Values: []json.RawMessage{json.RawMessage(`2030`)}}}
	got, err := resolvePageFilters(def, "r1", "s2", ans)
	if err != nil || !reflect.DeepEqual(fields(got), []string{"sales.region", "sales.units"}) {
		t.Errorf("answer for other section: %v, %v", fields(got), err)
	}
	got, err = resolvePageFilters(def, "r1", "s1", ans)
	if err != nil || got[1].Values[0] != json.Number("2030") {
		t.Errorf("answer for its section: %+v, %v", got, err)
	}
	bad := ans[0]
	bad.Values = []json.RawMessage{json.RawMessage(`"x"`)}
	if _, err := resolvePageFilters(def, "r1", "s2", []pageFilterAnswer{bad}); err == nil {
		t.Error("invalid answer for a filter of another section accepted")
	}
	// The section must exist in the stored report; it needs a report.
	for name, c := range map[string]struct{ report, section string }{
		"unknown section":      {"r1", "zz"},
		"section of other tab": {"r1", "s3"},
		"section without tab":  {"", "s1"},
	} {
		_, err := resolvePageFilters(def, c.report, c.section, nil)
		if err == nil {
			t.Errorf("%s: no error", name)
		} else if got := problemStatus(t, err); got != http.StatusBadRequest {
			t.Errorf("%s: status %d, want 400", name, got)
		}
	}
}
