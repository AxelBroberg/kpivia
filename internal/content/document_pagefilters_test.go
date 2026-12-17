// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package content

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
)

const pageFilterDoc = `{"schemaVersion":1,"queries":[],"reports":[
 {"id":"r1","name":"One","layout":"canvas","blocks":[],"pageFilters":[
  {"id":"f1","field":"sales.region","op":"in","type":"text","control":"multiselect","value":["North"],"label":"Region"},
  {"id":"f2","field":"sales.day","op":"between","type":"date","control":"daterange","value":["2026-01-01","2026-02-01"]},
  {"id":"f3","field":"sales.name","op":"contains","type":"text","control":"text"},
  {"id":"f4","field":"sales.year","op":"eq","type":"number","control":"dropdown","value":[2026]},
  {"id":"f5","field":"sales.active","op":"eq","type":"boolean","value":[true]}]},
 {"id":"r2","name":"Two","layout":"canvas","blocks":[]}]}`

func TestValidateDocumentPageFilters(t *testing.T) {
	if err := ValidateDocument([]byte(pageFilterDoc)); err != nil {
		t.Fatalf("valid page filters rejected: %v", err)
	}
	rep := func(from, to string) string {
		if !strings.Contains(pageFilterDoc, from) {
			t.Fatalf("test setup: %q not in document", from)
		}
		return strings.Replace(pageFilterDoc, from, to, 1)
	}
	many := func(n int, item string) string { return strings.TrimSuffix(strings.Repeat(item+",", n), ",") }
	cases := map[string]string{
		"id":                rep(`"id":"f3"`, `"id":"f 3"`),
		"duplicate id":      rep(`"id":"f3"`, `"id":"f1"`),
		"id in other tab":   rep(`"id":"r2","name":"Two","layout":"canvas","blocks":[]`, `"id":"r2","name":"Two","layout":"canvas","blocks":[],"pageFilters":[{"id":"f1","field":"a.b","op":"eq","type":"text"}]`),
		"no model":          rep(`"field":"sales.name"`, `"field":"name"`),
		"empty field part":  rep(`"field":"sales.name"`, `"field":"sales."`),
		"long field":        rep(`"field":"sales.name"`, `"field":"sales.`+strings.Repeat("a", 200)+`"`),
		"long label":        rep(`"label":"Region"`, `"label":"`+strings.Repeat("a", 201)+`"`),
		"type":              rep(`"type":"text","control":"text"`, `"type":"blob","control":"text"`),
		"operator":          rep(`"op":"contains"`, `"op":"is_null"`),
		"operator for type": rep(`"op":"contains","type":"text"`, `"op":"contains","type":"number"`),
		"gt on boolean":     rep(`"op":"eq","type":"boolean"`, `"op":"gt","type":"boolean"`),
		"control":           rep(`"control":"text"`, `"control":"slider"`),
		"control op":        rep(`"op":"in","type":"text","control":"multiselect"`, `"op":"eq","type":"text","control":"multiselect"`),
		"daterange type":    rep(`"op":"between","type":"date"`, `"op":"between","type":"number"`),
		"dropdown on list":  rep(`"op":"in","type":"text","control":"multiselect"`, `"op":"in","type":"text","control":"dropdown"`),
		"value type":        rep(`"value":[2026]`, `"value":["2026"]`),
		"value date":        rep(`"2026-02-01"`, `"someday"`),
		"between one":       rep(`["2026-01-01","2026-02-01"]`, `["2026-01-01"]`),
		"between three":     rep(`["2026-01-01","2026-02-01"]`, `["2026-01-01","2026-02-01","2026-03-01"]`),
		"two for one":       rep(`"value":[2026]`, `"value":[2026,2027]`),
		"not a list":        rep(`"value":[2026]`, `"value":2026`),
		"too many values":   rep(`"value":["North"]`, `"value":[`+many(MaxPromptValues+1, `"a"`)+`]`),
		"long text value":   rep(`"value":["North"]`, `"value":["`+strings.Repeat("a", MaxPromptValueChars+1)+`"]`),
		"too many filters": `{"schemaVersion":1,"queries":[],"reports":[{"id":"r","name":"R","layout":"canvas","blocks":[],"pageFilters":[` +
			func() string {
				items := make([]string, MaxReportPageFilters+1)
				for i := range items {
					items[i] = `{"id":"f` + string(rune('a'+i)) + `","field":"a.b","op":"eq","type":"text"}`
				}
				return strings.Join(items, ",")
			}() + `]}]}`,
	}
	for name, doc := range cases {
		err := ValidateDocument([]byte(doc))
		if !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: %v, want ErrInvalid", name, err)
		}
	}
}

func TestDocumentPageFilters(t *testing.T) {
	got, ok := DocumentPageFilters([]byte(pageFilterDoc), "r1")
	if !ok || len(got) != 5 || got[0].Field != "sales.region" || got[0].Control != "multiselect" {
		t.Errorf("r1 filters = %+v, %v", got, ok)
	}
	if got, ok := DocumentPageFilters([]byte(pageFilterDoc), "r2"); !ok || len(got) != 0 {
		t.Errorf("r2 filters = %+v, %v, want none", got, ok)
	}
	if _, ok := DocumentPageFilters([]byte(pageFilterDoc), "zz"); ok {
		t.Error("unknown report found")
	}
	if PageFilterModel("sales.region") != "sales" || PageFilterModel("region") != "" || PageFilterModel(".x") != "" {
		t.Error("PageFilterModel")
	}
}

const scopedFilterDoc = `{"schemaVersion":1,"queries":[],"reports":[
 {"id":"r1","name":"One","layout":"canvas","blocks":[],"sections":[{"id":"s1","dimension":"sales.region"}],"pageFilters":[
  {"id":"f1","field":"sales.region","op":"eq","type":"text","value":["N"],"scope":"report"},
  {"id":"f2","field":"sales.year","op":"eq","type":"number","value":[2026],"scope":{"sectionId":"s1"}}]},
 {"id":"r2","name":"Two","layout":"canvas","blocks":[],"sections":[{"id":"s2","dimension":"sales.region"}]}]}`

func TestValidatePageFilterScope(t *testing.T) {
	if err := ValidateDocument([]byte(scopedFilterDoc)); err != nil {
		t.Fatalf("valid scopes rejected: %v", err)
	}
	// Absent and null scopes keep today's behaviour.
	for _, sc := range []string{``, `,"scope":null`} {
		doc := strings.Replace(scopedFilterDoc, `,"scope":{"sectionId":"s1"}`, sc, 1)
		if err := ValidateDocument([]byte(doc)); err != nil {
			t.Errorf("scope %q rejected: %v", sc, err)
		}
	}
	bad := map[string]string{
		"unknown section":       `{"sectionId":"zz"}`,
		"section of other tab":  `{"sectionId":"s2"}`,
		"empty section":         `{"sectionId":""}`,
		"bad section id":        `{"sectionId":"s 1"}`,
		"section not a string":  `{"sectionId":1}`,
		"extra field":           `{"sectionId":"s1","field":"a.b"}`,
		"no section":            `{}`,
		"unknown string":        `"section"`,
		"number":                `1`,
		"array":                 `["s1"]`,
		"boolean":               `true`,
		"report as object":      `{"report":true}`,
		"section id too long":   `{"sectionId":"` + strings.Repeat("a", 65) + `"}`,
		"section with trailing": `{"sectionId":"s1"} {"sectionId":"s1"}`,
	}
	for name, sc := range bad {
		doc := strings.Replace(scopedFilterDoc, `{"sectionId":"s1"}`, sc, 1)
		if err := ValidateDocument([]byte(doc)); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: %v, want ErrInvalid", name, err)
		}
	}
}

func TestPageFilterScopeAndSections(t *testing.T) {
	got, _ := DocumentPageFilters([]byte(scopedFilterDoc), "r1")
	if sec, ok := got[0].PageFilterScope(); sec != "" || !ok {
		t.Errorf("report scope = %q, %v", sec, ok)
	}
	if sec, ok := got[1].PageFilterScope(); sec != "s1" || !ok {
		t.Errorf("section scope = %q, %v", sec, ok)
	}
	if !DocumentReportHasSection([]byte(scopedFilterDoc), "r1", "s1") ||
		DocumentReportHasSection([]byte(scopedFilterDoc), "r1", "s2") ||
		DocumentReportHasSection([]byte(scopedFilterDoc), "zz", "s1") {
		t.Error("DocumentReportHasSection")
	}
}

const valuesQueryDoc = `{"schemaVersion":1,"queries":[
 {"id":"q1","name":"Regions","query":{"kind":"sql","dataSourceId":"d","sql":"SELECT region FROM regions"}}],"reports":[
 {"id":"r1","name":"One","layout":"canvas","blocks":[],"pageFilters":[
  {"id":"f1","field":"sales.region","op":"in","type":"text","control":"multiselect","valuesQueryId":"q1"},
  {"id":"f2","field":"sales.region","op":"eq","type":"text","control":"dropdown","valuesQueryId":"q1"}]}]}`

func TestValidatePageFilterValuesQuery(t *testing.T) {
	if err := ValidateDocument([]byte(valuesQueryDoc)); err != nil {
		t.Fatalf("valid values queries rejected: %v", err)
	}
	if f, ok := FindDocumentPageFilter([]byte(valuesQueryDoc), "r1", "f2"); !ok || f.ValuesQueryID != "q1" {
		t.Errorf("FindDocumentPageFilter = %+v, %v", f, ok)
	}
	if _, ok := FindDocumentPageFilter([]byte(valuesQueryDoc), "r1", "zz"); ok {
		t.Error("unknown filter found")
	}
	if _, ok := FindDocumentPageFilter([]byte(valuesQueryDoc), "zz", "f1"); ok {
		t.Error("filter of an unknown report found")
	}
	rep := func(from, to string) string { return strings.Replace(valuesQueryDoc, from, to, 1) }
	cases := map[string]string{
		"unknown query":       rep(`"valuesQueryId":"q1"}`, `"valuesQueryId":"nope"}`),
		"bad id":              rep(`"valuesQueryId":"q1"}`, `"valuesQueryId":"q 1"}`),
		"filter without list": rep(`"op":"eq","type":"text","control":"dropdown","valuesQueryId":"q1"`, `"op":"eq","type":"text","control":"text","valuesQueryId":"q1"`),
		"fixed filter":        rep(`"op":"eq","type":"text","control":"dropdown","valuesQueryId":"q1"`, `"op":"eq","type":"text","valuesQueryId":"q1"`),
		"daterange":           `{"schemaVersion":1,"queries":[{"id":"q1","name":"n","query":{}}],"reports":[{"id":"r1","name":"One","layout":"canvas","blocks":[],"pageFilters":[{"id":"f1","field":"a.d","op":"between","type":"date","control":"daterange","valuesQueryId":"q1"}]}]}`,
	}
	for name, doc := range cases {
		if err := ValidateDocument([]byte(doc)); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: %v, want ErrInvalid", name, err)
		}
	}
}

func TestDocumentFilterFields(t *testing.T) {
	def := json.RawMessage(`{
	  "prompts":[
	    {"id":"p1","values":{"kind":"field","model":"orders","field":"region"}},
	    {"id":"p2","values":{"kind":"static","items":[]}},
	    {"id":"p3"}],
	  "reports":[{"id":"r","pageFilters":[
	    {"id":"a","field":"orders.category","control":"dropdown"},
	    {"id":"b","field":"orders.channel","control":"multiselect"},
	    {"id":"c","field":"orders.secret"},
	    {"id":"d","field":"orders.day","control":"daterange"}]}]}`)
	got := DocumentFilterFields(def)
	want := []string{"orders.region", "orders.category", "orders.channel"}
	if !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	if DocumentFilterFields(json.RawMessage(`not json`)) != nil {
		t.Fatal("an unreadable definition offers no fields")
	}
}
