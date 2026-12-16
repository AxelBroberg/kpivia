// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package content

import (
	"encoding/json"
	"testing"
)

func TestDiff(t *testing.T) {
	t.Parallel()
	a := Version{VersionSummary: VersionSummary{Name: "A"}, Definition: json.RawMessage(`{"sql":"select 1","viz":{"type":"bar","opts":{"x":1}},"tags":["a"]}`)}
	b := Version{VersionSummary: VersionSummary{Name: "B"}, Definition: json.RawMessage(`{"viz":{"opts":{"x":1},"type":"line"},"tags":["a","b"],"limit":10}`)}
	got := map[string]Change{}
	for _, c := range Diff(a, b) {
		got[c.Path] = c
	}
	want := []string{"name", "definition.sql", "definition.viz.type", "definition.tags", "definition.limit"}
	if len(got) != len(want) {
		t.Fatalf("changes %v, want paths %v", got, want)
	}
	for _, p := range want {
		if _, ok := got[p]; !ok {
			t.Errorf("missing change %q", p)
		}
	}
	if got["definition.sql"].After != nil || got["definition.limit"].Before != nil {
		t.Errorf("removed/added values wrong: %+v %+v", got["definition.sql"], got["definition.limit"])
	}
	if len(Diff(a, a)) != 0 {
		t.Error("identical versions differ")
	}
}

func TestJSONEqual(t *testing.T) {
	t.Parallel()
	if !jsonEqual(json.RawMessage(`{"a":1,"b":[1,2]}`), json.RawMessage(`{ "b": [1,2], "a": 1 }`)) {
		t.Error("reordered objects should be equal")
	}
	if jsonEqual(json.RawMessage(`{"a":1}`), json.RawMessage(`{"a":2}`)) {
		t.Error("different values should differ")
	}
}
