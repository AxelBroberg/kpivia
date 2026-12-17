// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/AxelBroberg/kpivia/internal/authz"
	"github.com/AxelBroberg/kpivia/internal/content"
	"github.com/AxelBroberg/kpivia/internal/query"
)

const filterQueryDoc = `{"schemaVersion":1,"queries":[
 {"id":"inner","name":"Inner","query":{"dimensions":[{"field":"c.region"},{"field":"c.tier"}],"measures":["c.total"]}},
 {"id":"outer","name":"Outer","query":{"dimensions":[{"field":"s.region"}],"measures":["s.total"],
   "filters":[{"field":"s.year","op":"eq","values":[2025]},{"field":"s.region","op":"in_query","query":"inner","column":"c.tier"}]}},
 {"id":"outer2","name":"Outer2","query":{"measures":["s.total"],"filters":[{"field":"s.region","op":"not_in_query","query":"inner"}]}},
 {"id":"mid","name":"Mid","query":{"dimensions":[{"field":"m.k"}],"filters":[{"field":"m.k","op":"in_query","query":"inner"}]}},
 {"id":"top","name":"Top","query":{"dimensions":[{"field":"t.k"}],"filters":[{"field":"t.k","op":"in_query","query":"mid"}]}},
 {"id":"top3","name":"Top3","query":{"dimensions":[{"field":"t.k"}],"filters":[{"field":"t.k","op":"in_query","query":"top"}]}},
 {"id":"sq","name":"SQL","query":{"kind":"sql","dataSourceId":"d","sql":"select 1"}},
 {"id":"cmb","name":"Cmb","query":{"kind":"combine","op":"union","left":"inner","right":"inner"}},
 {"id":"onsql","name":"OnSQL","query":{"filters":[{"field":"x.k","op":"in_query","query":"sq"}]}},
 {"id":"oncmb","name":"OnCmb","query":{"filters":[{"field":"x.k","op":"in_query","query":"cmb"}]}},
 {"id":"gone","name":"Gone","query":{"filters":[{"field":"x.k","op":"in_query","query":"zz"}]}},
 {"id":"selfq","name":"Self","query":{"filters":[{"field":"x.k","op":"in_query","query":"selfq"}]}},
 {"id":"badcol","name":"BadCol","query":{"filters":[{"field":"x.k","op":"in_query","query":"inner","column":"nope"}]}}
],"reports":[]}`

func cells(typ string, vals ...any) *storedPart {
	p := &storedPart{columns: []query.Column{{Name: "c.tier", Type: typ}, {Name: "c.total", Type: "integer"}}}
	p.data = [][]any{vals, make([]any, len(vals))}
	return p
}

// filtersOf returns the filters of a resolved stored query.
func filtersOf(t *testing.T, raw json.RawMessage) []map[string]any {
	t.Helper()
	var q struct {
		Filters []map[string]any `json:"filters"`
	}
	if err := json.Unmarshal(raw, &q); err != nil {
		t.Fatal(err)
	}
	return q.Filters
}

func resolveOf(t *testing.T, id string, fetch filterQueryFetch) (json.RawMessage, error) {
	t.Helper()
	def := json.RawMessage(filterQueryDoc)
	stored := findStoredQuery(def, id)
	if stored == nil {
		t.Fatalf("no query %s", id)
	}
	return resolveQueryFilters(stored.Query, def, []string{id}, fetch)
}

func TestResolveQueryFiltersTyped(t *testing.T) {
	var asked []string
	var paths [][]string
	fetchOf := func(p *storedPart) filterQueryFetch {
		return func(q storedDocQuery, path []string) (*storedPart, error) {
			asked, paths = append(asked, q.ID), append(paths, path)
			cp := *p
			return &cp, nil
		}
	}
	cases := []struct {
		name string
		id   string
		part *storedPart
		want []any
	}{
		{"strings deduped in order, nulls dropped", "outer", cells("string", "B", nil, "A", "B", "A"), []any{"B", "A"}},
		{"integers", "outer", cells("integer", int64(3), int64(1), int64(3)), []any{json.Number("3"), json.Number("1")}},
		{"large integers as text", "outer", cells("integer", "9007199254740993", int64(1)), []any{json.Number("9007199254740993"), json.Number("1")}},
		{"decimals as text", "outer", cells("decimal", "12.50", "0.1"), []any{json.Number("12.50"), json.Number("0.1")}},
		{"floats", "outer", cells("float", 1.5, 2.0, 1.5), []any{json.Number("1.5"), json.Number("2")}},
		{"booleans", "outer", cells("boolean", true, false, true), []any{true, false}},
		{"dates stay text", "outer", cells("date", "2025-01-02", "2025-01-03"), []any{"2025-01-02", "2025-01-03"}},
		{"timestamps stay text", "outer", cells("timestamp", "2025-01-02T03:04:05Z"), []any{"2025-01-02T03:04:05Z"}},
		// Injection-style values are plain strings in a typed value: they are bound
		// as parameters at compile time and never become SQL.
		{"injection", "outer", cells("string", `'; DROP TABLE users; --`, `x" OR 1=1`, `%`, `{"op":"eq"}`),
			[]any{`'; DROP TABLE users; --`, `x" OR 1=1`, `%`, `{"op":"eq"}`}},
	}
	for _, c := range cases {
		asked, paths = nil, nil
		got, err := resolveOf(t, c.id, fetchOf(c.part))
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		fs := filtersOf(t, got)
		if len(fs) != 2 {
			t.Errorf("%s: filters = %v", c.name, fs)
			continue
		}
		// The ordinary filter is untouched, and the other one is now a typed in.
		if fs[0]["op"] != "eq" || fs[1]["op"] != "in" || fs[1]["field"] != "s.region" {
			t.Errorf("%s: filters = %v", c.name, fs)
		}
		if strings.Contains(string(got), "in_query") || strings.Contains(string(got), `"query"`) || strings.Contains(string(got), `"column"`) {
			t.Errorf("%s: the stored shape leaked into %s", c.name, got)
		}
		var typed struct {
			Filters []struct {
				Values []json.RawMessage `json:"values"`
			} `json:"filters"`
		}
		_ = json.Unmarshal(got, &typed)
		var vals []any
		for _, raw := range typed.Filters[1].Values {
			dec := json.NewDecoder(strings.NewReader(string(raw)))
			dec.UseNumber()
			var v any
			if err := dec.Decode(&v); err != nil {
				t.Fatalf("%s: %v", c.name, err)
			}
			vals = append(vals, v)
		}
		if !reflect.DeepEqual(vals, c.want) {
			t.Errorf("%s: values = %#v, want %#v", c.name, vals, c.want)
		}
		if !reflect.DeepEqual(asked, []string{"inner"}) || !reflect.DeepEqual(paths, [][]string{{"outer", "inner"}}) {
			t.Errorf("%s: asked %v %v", c.name, asked, paths)
		}
	}
}

func TestResolveQueryFiltersColumn(t *testing.T) {
	p := &storedPart{
		columns: []query.Column{{Name: "c.region", Type: "string"}, {Name: "c.tier", Type: "string"}},
		data:    [][]any{{"N", "S"}, {"gold", "gold"}},
	}
	fetch := func(storedDocQuery, []string) (*storedPart, error) { return p, nil }
	// The named column, and the first one by default.
	got, err := resolveOf(t, "outer", fetch)
	if err != nil || !strings.Contains(string(got), `"values":["gold"]`) {
		t.Errorf("named column: %s %v", got, err)
	}
	got, err = resolveOf(t, "outer2", fetch)
	fs := filtersOf(t, got)
	if err != nil || len(fs) != 1 || fs[0]["op"] != "not_in" || !strings.Contains(string(got), `"values":["N","S"]`) {
		t.Errorf("default column: %s %v", got, err)
	}
	// A column the result does not have.
	if _, err = resolveOf(t, "badcol", fetch); err == nil || problemStatus(t, err) != http.StatusUnprocessableEntity {
		t.Errorf("bad column: %v", err)
	}
}

func TestResolveQueryFiltersEmptyAndNulls(t *testing.T) {
	fetchOf := func(p *storedPart) filterQueryFetch {
		return func(storedDocQuery, []string) (*storedPart, error) { return p, nil }
	}
	for name, p := range map[string]*storedPart{"no rows": cells("string"), "only nulls": cells("string", nil, nil)} {
		// in_query with nothing to match: a condition that is never true.
		got, err := resolveOf(t, "outer", fetchOf(p))
		fs := filtersOf(t, got)
		if err != nil || len(fs) != 3 || fs[1]["op"] != "is_null" || fs[2]["op"] != "not_null" || fs[1]["field"] != "s.region" || fs[2]["field"] != "s.region" {
			t.Errorf("%s in_query: %s %v", name, got, err)
		}
		for _, f := range fs {
			if _, has := f["values"]; has && f["op"] != "eq" {
				t.Errorf("%s: an empty values list reaches the compiler: %v", name, f)
			}
		}
		// not_in_query with nothing to exclude: no filter.
		got, err = resolveOf(t, "outer2", fetchOf(p))
		if err != nil || len(filtersOf(t, got)) != 0 {
			t.Errorf("%s not_in_query: %s %v", name, got, err)
		}
	}
	// NULLs next to values are dropped, so NOT IN stays safe.
	got, err := resolveOf(t, "outer2", fetchOf(cells("string", nil, "A")))
	if err != nil || !strings.Contains(string(got), `"values":["A"]`) {
		t.Errorf("nulls: %s %v", got, err)
	}
}

func TestResolveQueryFiltersCap(t *testing.T) {
	many := func(n int) *storedPart {
		vals := make([]any, 0, n*2)
		for i := range n {
			// Each value twice: the cap counts distinct values.
			vals = append(vals, fmt.Sprint("v", i), fmt.Sprint("v", i))
		}
		return cells("string", vals...)
	}
	fetchOf := func(p *storedPart) filterQueryFetch {
		return func(storedDocQuery, []string) (*storedPart, error) { return p, nil }
	}
	if got, err := resolveOf(t, "outer", fetchOf(many(content.MaxFilterQueryValues))); err != nil || len(filtersOf(t, got)) != 2 {
		t.Errorf("at the cap: %v", err)
	}
	_, err := resolveOf(t, "outer", fetchOf(many(content.MaxFilterQueryValues+1)))
	if err == nil || problemStatus(t, err) != http.StatusUnprocessableEntity {
		t.Fatalf("over the cap: %v", err)
	}
	if !strings.Contains(err.Error(), "1000") && !strings.Contains(fmt.Sprint(err), "distinct") {
		t.Errorf("the message should say why: %v", err)
	}
	// An inner result the engine cut short is refused, never read as the whole list.
	cut := cells("string", "A")
	cut.truncated = true
	if _, err := resolveOf(t, "outer", fetchOf(cut)); err == nil || problemStatus(t, err) != http.StatusUnprocessableEntity {
		t.Errorf("truncated: %v", err)
	}
}

func TestResolveQueryFiltersRefused(t *testing.T) {
	ran := 0
	fetch := func(storedDocQuery, []string) (*storedPart, error) { ran++; return cells("string", "A"), nil }
	// Stored definitions an older or hostile client may hold: none of them runs an inner query.
	for _, id := range []string{"onsql", "oncmb", "gone", "selfq"} {
		if _, err := resolveOf(t, id, fetch); err == nil || problemStatus(t, err) != http.StatusUnprocessableEntity {
			t.Errorf("%s: %v", id, err)
		}
	}
	if ran != 0 {
		t.Errorf("%d inner queries ran for refused filters", ran)
	}
	// Unsupported value types are refused.
	for name, p := range map[string]*storedPart{
		"json column":  cells("json", "{}"),
		"nan":          cells("float", math.NaN()),
		"inf as text":  cells("float", "Infinity"),
		"text as num":  cells("integer", "12abc"),
		"unknown type": cells("unknown", "AAAA"),
		"odd cell":     cells("string", []any{1}),
	} {
		_, err := resolveOf(t, "outer", func(storedDocQuery, []string) (*storedPart, error) { return p, nil })
		if err == nil || problemStatus(t, err) != http.StatusUnprocessableEntity {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// TestResolveQueryFiltersDepth walks the chain top -> mid -> inner: two levels
// resolve, a third (top3 -> top -> mid -> inner) is refused when it would run.
func TestResolveQueryFiltersDepth(t *testing.T) {
	def := json.RawMessage(filterQueryDoc)
	var fetch filterQueryFetch
	fetch = func(q storedDocQuery, path []string) (*storedPart, error) {
		// What the server does for an inner query: resolve its own filters first.
		if _, err := resolveQueryFilters(q.Query, def, path, fetch); err != nil {
			return nil, err
		}
		return cells("string", "A"), nil
	}
	if _, err := resolveQueryFilters(findStoredQuery(def, "top").Query, def, []string{"top"}, fetch); err != nil {
		t.Errorf("two levels: %v", err)
	}
	_, err := resolveQueryFilters(findStoredQuery(def, "top3").Query, def, []string{"top3"}, fetch)
	if err == nil || problemStatus(t, err) != http.StatusUnprocessableEntity {
		t.Errorf("three levels: %v", err)
	}
	// A cycle in a stored definition is refused at run time too.
	cyc := json.RawMessage(`{"schemaVersion":1,"queries":[
	 {"id":"a","name":"A","query":{"filters":[{"field":"x","op":"in_query","query":"b"}]}},
	 {"id":"b","name":"B","query":{"filters":[{"field":"x","op":"in_query","query":"a"}]}}],"reports":[]}`)
	var fetchC filterQueryFetch
	fetchC = func(q storedDocQuery, path []string) (*storedPart, error) {
		if _, err := resolveQueryFilters(q.Query, cyc, path, fetchC); err != nil {
			return nil, err
		}
		return cells("string", "A"), nil
	}
	if _, err := resolveQueryFilters(findStoredQuery(cyc, "a").Query, cyc, []string{"a"}, fetchC); err == nil || problemStatus(t, err) != http.StatusUnprocessableEntity {
		t.Errorf("cycle: %v", err)
	}
}

// TestResolveQueryFiltersPolicies: the inner query's own error (no access to
// its data source, a policy refusal) is the error of the outer query, and the
// outer query never runs on a list it could not read.
func TestResolveQueryFiltersPolicies(t *testing.T) {
	denied := clientError(http.StatusForbidden, "denied")
	for _, err := range []error{denied, authz.ErrDenied} {
		fetch := func(storedDocQuery, []string) (*storedPart, error) { return nil, err }
		got, rerr := resolveOf(t, "outer", fetch)
		if got != nil || !errors.Is(rerr, err) {
			t.Errorf("got %s, err %v; want the inner query's own error", got, rerr)
		}
	}
}

// A query without such filters is returned as it is.
func TestResolveQueryFiltersNone(t *testing.T) {
	def := json.RawMessage(filterQueryDoc)
	raw := findStoredQuery(def, "inner").Query
	got, err := resolveQueryFilters(raw, def, []string{"inner"}, func(storedDocQuery, []string) (*storedPart, error) {
		t.Error("an inner query ran")
		return nil, nil
	})
	if err != nil || string(got) != string(raw) {
		t.Errorf("got %s %v", got, err)
	}
}
