// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package report

import (
	"encoding/json"
	"errors"
	"testing"
)

const def = `{"parameters":[
{"name":"year","type":"number","default":2025},
{"name":"region","type":"string"},
{"name":"since","type":"date"},
{"name":"all","type":"boolean","default":false}]}`

func TestResolveParams(t *testing.T) {
	got, err := ResolveParams([]byte(def), []string{"year=2026", "since=2026-01-31", "all=true"})
	if err != nil {
		t.Fatal(err)
	}
	if got["year"] != 2026.0 || got["since"] != "2026-01-31" || got["all"] != true || got["region"] != nil {
		t.Fatalf("got %v", got)
	}
	d, _ := ResolveParams([]byte(def), nil)
	if d["year"] != 2025.0 || d["all"] != false {
		t.Fatalf("defaults: %v", d)
	}
	for _, bad := range [][]string{{"nope=1"}, {"year=abc"}, {"since=31/01/2026"}, {"all=maybe"}, {"year"}, {"year=1", "year=2"}} {
		if _, err := ResolveParams([]byte(def), bad); !errors.Is(err, ErrParam) {
			t.Errorf("%v: want ErrParam, got %v", bad, err)
		}
	}
}

func TestBind(t *testing.T) {
	q := `{"measures":["sales.total"],"filters":[{"field":"sales.year","op":"eq","values":["@year"]},
{"field":"sales.region","op":"eq","values":["@region","@unknown"]}],"parameters":{"sales.growth":"@year"}}`
	out, err := Bind([]byte(q), map[string]any{"year": 2026.0, "region": "Åre"})
	if err != nil {
		t.Fatal(err)
	}
	var m struct {
		Filters []struct {
			Values []any `json:"values"`
		} `json:"filters"`
		Parameters map[string]any `json:"parameters"`
	}
	if err := json.Unmarshal(out, &m); err != nil {
		t.Fatal(err)
	}
	if m.Filters[0].Values[0] != 2026.0 || m.Filters[1].Values[0] != "Åre" || m.Filters[1].Values[1] != "@unknown" || m.Parameters["sales.growth"] != 2026.0 {
		t.Fatalf("bound = %s", out)
	}
	if _, err := Bind([]byte(`{`), nil); !errors.Is(err, ErrParam) {
		t.Fatal("bad json accepted")
	}
}
