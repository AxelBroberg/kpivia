// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package api

import (
	"fmt"
	"testing"
	"time"

	"github.com/AxelBroberg/kpivia/internal/content"
	"github.com/AxelBroberg/kpivia/internal/query"
	"github.com/AxelBroberg/kpivia/internal/schedule"
)

func choiceTable(typ string, values ...any) *schedule.Table {
	return &schedule.Table{Columns: []query.Column{{Name: "v", Type: typ}}, Data: [][]any{values}}
}

func TestPageFilterChoices(t *testing.T) {
	// One column: the value is also the label; nulls and repeats are dropped.
	got, trunc, err := pageFilterChoices(choiceTable("string", "North", nil, "South", "North"), "")
	if err != nil || trunc || len(got) != 2 || string(got[0].Value) != `"North"` || got[0].Label != "North" || got[1].Label != "South" {
		t.Fatalf("one column = %+v, %v, %v", got, trunc, err)
	}
	// Two columns: the second is the label, and search looks at both.
	two := &schedule.Table{
		Columns: []query.Column{{Name: "id", Type: "integer"}, {Name: "name", Type: "string"}},
		Data:    [][]any{{int64(1), int64(2), "3.50"}, {"Alpha", "Beta", nil}},
	}
	got, _, _ = pageFilterChoices(two, "")
	if len(got) != 3 || string(got[0].Value) != "1" || got[0].Label != "Alpha" || got[2].Label != "3.50" {
		t.Fatalf("two columns = %+v", got)
	}
	if got, _, _ = pageFilterChoices(two, "BET"); len(got) != 1 || string(got[0].Value) != "2" {
		t.Errorf("case-insensitive search on the label = %+v", got)
	}
	if got, _, _ = pageFilterChoices(two, "2"); len(got) != 1 || got[0].Label != "Beta" {
		t.Errorf("search on the value = %+v", got)
	}
	// Dates, booleans and decimals become filter values.
	day := time.Date(2026, 3, 4, 0, 0, 0, 0, time.UTC)
	if got, _, _ = pageFilterChoices(choiceTable("date", day), ""); string(got[0].Value) != `"2026-03-04"` {
		t.Errorf("date = %s", got[0].Value)
	}
	if got, _, _ = pageFilterChoices(choiceTable("boolean", true), ""); string(got[0].Value) != `true` {
		t.Errorf("boolean = %s", got[0].Value)
	}
	if got, _, _ = pageFilterChoices(choiceTable("decimal", "12.50"), ""); string(got[0].Value) != `12.50` {
		t.Errorf("decimal = %s", got[0].Value)
	}
	// A text that merely looks like a number in a numeric column stays valid JSON.
	if got, _, _ = pageFilterChoices(choiceTable("decimal", "NaN", "Inf"), ""); len(got) != 2 || string(got[0].Value) != `"NaN"` {
		t.Errorf("non-JSON numbers = %+v", got)
	}
	// No rows, no columns.
	if got, trunc, _ = pageFilterChoices(&schedule.Table{}, ""); len(got) != 0 || trunc {
		t.Errorf("empty = %+v, %v", got, trunc)
	}
}

func TestPageFilterChoicesCap(t *testing.T) {
	n := content.MaxPageFilterChoices
	vals := make([]any, n)
	for i := range vals {
		vals[i] = fmt.Sprintf("v%d", i)
	}
	got, trunc, _ := pageFilterChoices(choiceTable("string", vals...), "")
	if len(got) != n || trunc {
		t.Errorf("exactly the cap = %d, truncated %v", len(got), trunc)
	}
	got, trunc, _ = pageFilterChoices(choiceTable("string", append(vals, "one more", "and another")...), "")
	if len(got) != n || !trunc {
		t.Errorf("over the cap = %d, truncated %v, want %d, true", len(got), trunc, n)
	}
	// Repeats do not count against the cap.
	got, trunc, _ = pageFilterChoices(choiceTable("string", append(vals, "v0", "v1")...), "")
	if len(got) != n || trunc {
		t.Errorf("repeats = %d, truncated %v", len(got), trunc)
	}
	// A result the engine cut short is reported as truncated.
	cut := choiceTable("string", "a")
	cut.Truncated = true
	if _, trunc, _ = pageFilterChoices(cut, ""); !trunc {
		t.Error("engine truncation not reported")
	}
}

// The search is matched in Go: statement text, quotes and wildcards are
// plain characters, and match only values that contain them.
func TestPageFilterChoicesSearchIsPlainText(t *testing.T) {
	tbl := choiceTable("string", "O'Brien", `x"; DROP TABLE t; --`, "100% sure", "a_b", "plain", `back\slash`)
	cases := map[string][]string{
		"'":                 {"O'Brien"},
		`"; DROP TABLE t;`:  {`x"; DROP TABLE t; --`},
		"' OR '1'='1":       nil,
		"%":                 {"100% sure"},
		"100%":              {"100% sure"},
		"_":                 {"a_b"},
		"a_b":               {"a_b"},
		`\`:                 {`back\slash`},
		"; drop table T; -": {`x"; DROP TABLE t; --`},
		".*":                nil,
	}
	for search, want := range cases {
		got, _, _ := pageFilterChoices(tbl, search)
		if len(got) != len(want) {
			t.Errorf("search %q = %+v, want %v", search, got, want)
			continue
		}
		for i := range want {
			if got[i].Label != want[i] {
				t.Errorf("search %q[%d] = %q, want %q", search, i, got[i].Label, want[i])
			}
		}
	}
}
