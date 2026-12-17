// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package content

import (
	"errors"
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
