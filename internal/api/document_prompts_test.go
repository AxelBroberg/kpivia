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

func problemStatus(t *testing.T, err error) int {
	t.Helper()
	he, ok := asHTTPError(err)
	if !ok {
		t.Fatalf("not a client error: %v", err)
	}
	return he.status
}

func TestSubstitutePrompts(t *testing.T) {
	prompts := []content.DocumentPrompt{
		{ID: "pn", Label: "Minimum", Type: "number"},
		{ID: "po", Label: "Upper", Type: "number", Optional: true},
		{ID: "pm", Label: "Regions", Type: "text", Multi: true, Optional: true},
		{ID: "pd", Label: "Range", Type: "date", Multi: true},
	}
	stored := json.RawMessage(`{"kind":"semantic","measures":["t.total"],"limit":10,"filters":[
		{"field":"t.x","op":"gte","prompt":"pn"},{"field":"t.x","op":"lte","prompt":"po"},
		{"field":"t.r","op":"in","prompt":"pm"},{"field":"t.k","op":"eq","values":["keep"]}]}`)
	type filter struct {
		Field  string `json:"field"`
		Op     string `json:"op"`
		Values []any  `json:"values"`
		Prompt string `json:"prompt"`
	}
	filters := func(raw json.RawMessage) []filter {
		t.Helper()
		var q struct {
			Filters []filter `json:"filters"`
		}
		if err := json.Unmarshal(raw, &q); err != nil {
			t.Fatal(err)
		}
		return q.Filters
	}

	got, err := substitutePrompts(stored, prompts, []promptAnswer{{ID: "pn", Values: raws(`5`)}, {ID: "pm", Values: raws(`"a"`, `"b"`)}})
	if err != nil {
		t.Fatal(err)
	}
	fs := filters(got)
	// po is optional and unanswered: dropped. The constant filter stays.
	if len(fs) != 3 || fs[0].Field != "t.x" || fs[0].Op != "gte" || fs[0].Prompt != "" || len(fs[0].Values) != 1 {
		t.Fatalf("filters = %+v", fs)
	}
	if fs[1].Field != "t.r" || len(fs[1].Values) != 2 || fs[1].Values[1] != "b" {
		t.Errorf("list filter = %+v", fs[1])
	}
	if fs[2].Field != "t.k" || fs[2].Values[0] != "keep" {
		t.Errorf("constant filter = %+v", fs[2])
	}
	if !strings.Contains(string(got), `"values":[5]`) || strings.Contains(string(got), "prompt") {
		t.Errorf("number kept exact and no prompt left: %s", got)
	}
	// An empty answer counts as none: optional is dropped.
	got, err = substitutePrompts(stored, prompts, []promptAnswer{{ID: "pn", Values: raws(`1`)}, {ID: "pm", Values: nil}})
	if err != nil || len(filters(got)) != 2 {
		t.Errorf("empty optional answer: %s %v", got, err)
	}
	// All filters dropped removes the key.
	only := json.RawMessage(`{"measures":["t.total"],"filters":[{"field":"t.r","op":"in","prompt":"pm"}]}`)
	got, err = substitutePrompts(only, prompts, nil)
	if err != nil || strings.Contains(string(got), "filters") {
		t.Errorf("all dropped: %s %v", got, err)
	}
	// No prompt filters: the query is returned unchanged.
	plain := json.RawMessage(`{"measures":["t.total"],"filters":[{"field":"t.k","op":"eq","values":["x"]}]}`)
	if got, err = substitutePrompts(plain, prompts, nil); err != nil || string(got) != string(plain) {
		t.Errorf("plain query changed: %s %v", got, err)
	}

	bad := map[string][]promptAnswer{
		"required missing": nil,
		"required empty":   {{ID: "pn", Values: nil}},
		"wrong type":       {{ID: "pn", Values: raws(`"x"`)}},
		"unknown":          {{ID: "zz", Values: raws(`1`)}},
		"twice":            {{ID: "pn", Values: raws(`1`)}, {ID: "pn", Values: raws(`2`)}},
		"two for single":   {{ID: "pn", Values: raws(`1`, `2`)}},
		"too many":         {{ID: "pn", Values: raws(`1`)}, {ID: "pm", Values: raws(strings.Split(strings.Repeat(`"a",`, 1001), ",")[:1001]...)}},
		"long text":        {{ID: "pn", Values: raws(`1`)}, {ID: "pm", Values: raws(`"` + strings.Repeat("a", 1001) + `"`)}},
	}
	for name, ans := range bad {
		_, err := substitutePrompts(stored, prompts, ans)
		if err == nil {
			t.Errorf("%s: accepted", name)
			continue
		}
		if st := problemStatus(t, err); st != http.StatusBadRequest {
			t.Errorf("%s: status %d, want 400", name, st)
		}
	}
	// A between filter needs exactly two values.
	between := json.RawMessage(`{"measures":["t.total"],"filters":[{"field":"t.d","op":"between","prompt":"pd"}]}`)
	if _, err := substitutePrompts(between, prompts, []promptAnswer{{ID: "pd", Values: raws(`"2026-01-01"`)}}); err == nil {
		t.Error("between with one value accepted")
	}
	got, err = substitutePrompts(between, prompts, []promptAnswer{{ID: "pd", Values: raws(`"2026-01-01"`, `"2026-02-01"`)}})
	if err != nil || len(filters(got)[0].Values) != 2 {
		t.Errorf("between: %s %v", got, err)
	}
	// A stored filter that names a missing prompt is the author's fault: 422.
	ghost := json.RawMessage(`{"measures":["t.total"],"filters":[{"field":"t.d","op":"eq","prompt":"ghost"}]}`)
	if _, err := substitutePrompts(ghost, prompts, nil); err == nil || problemStatus(t, err) != http.StatusUnprocessableEntity {
		t.Errorf("ghost prompt: %v", err)
	}
	// Answers are checked even for a query without prompt filters.
	if _, err := substitutePrompts(plain, prompts, []promptAnswer{{ID: "zz", Values: raws(`1`)}}); err == nil {
		t.Error("unknown prompt answer accepted for a plain query")
	}
}

func TestSubstitutePromptsInGroups(t *testing.T) {
	prompts := []content.DocumentPrompt{
		{ID: "pn", Label: "Minimum", Type: "number"},
		{ID: "po", Label: "Upper", Type: "number", Optional: true},
		{ID: "pr", Label: "Range", Type: "number", Multi: true, Optional: true},
	}
	stored := json.RawMessage(`{"kind":"semantic","measures":["t.total"],"filters":[{"field":"t.k","op":"eq","values":["keep"]}],
		"where":{"op":"or","filters":[
			{"field":"t.x","op":"gte","prompt":"pn"},
			{"op":"and","filters":[{"field":"t.y","op":"lte","prompt":"po"},{"field":"t.z","op":"not_between","prompt":"pr"}]},
			{"field":"t.s","op":"ends_with","values":["x"]}]}}`)
	type node struct {
		Field   string `json:"field"`
		Op      string `json:"op"`
		Values  []any  `json:"values"`
		Prompt  string `json:"prompt"`
		Filters []node `json:"filters"`
	}
	where := func(raw json.RawMessage) *node {
		t.Helper()
		var q struct {
			Where *node `json:"where"`
		}
		if err := json.Unmarshal(raw, &q); err != nil {
			t.Fatal(err)
		}
		return q.Where
	}
	// Optional prompts without an answer drop out; a group left empty goes too.
	got, err := substitutePrompts(stored, prompts, []promptAnswer{{ID: "pn", Values: raws(`5`)}})
	if err != nil {
		t.Fatal(err)
	}
	w := where(got)
	if w == nil || w.Op != "or" || len(w.Filters) != 2 || w.Filters[0].Prompt != "" || w.Filters[0].Values[0] != float64(5) || w.Filters[1].Field != "t.s" {
		t.Fatalf("where = %+v", w)
	}
	// Answers fill a nested group.
	got, err = substitutePrompts(stored, prompts, []promptAnswer{{ID: "pn", Values: raws(`5`)}, {ID: "pr", Values: raws(`1`, `9`)}})
	if err != nil {
		t.Fatal(err)
	}
	w = where(got)
	if len(w.Filters) != 3 || w.Filters[1].Op != "and" || len(w.Filters[1].Filters) != 1 || w.Filters[1].Filters[0].Op != "not_between" || len(w.Filters[1].Filters[0].Values) != 2 {
		t.Fatalf("where = %+v", w)
	}
	// A required prompt inside a group needs an answer; a wrong count is refused.
	if _, err = substitutePrompts(stored, prompts, nil); err == nil || problemStatus(t, err) != http.StatusBadRequest {
		t.Errorf("missing answer: %v", err)
	}
	if _, err = substitutePrompts(stored, prompts, []promptAnswer{{ID: "pn", Values: raws(`5`)}, {ID: "pr", Values: raws(`1`)}}); err == nil || problemStatus(t, err) != http.StatusBadRequest {
		t.Errorf("not_between with one value: %v", err)
	}
	// With every prompt optional and unanswered the whole tree drops out.
	only := json.RawMessage(`{"kind":"semantic","measures":["t.total"],"where":{"op":"and","filters":[{"field":"t.y","op":"lte","prompt":"po"}]}}`)
	got, err = substitutePrompts(only, prompts, nil)
	if err != nil || where(got) != nil {
		t.Errorf("empty group kept: %s, %v", got, err)
	}
}
