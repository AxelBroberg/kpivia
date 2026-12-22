// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package content_test

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/AxelBroberg/kpivia/internal/content"
	"github.com/AxelBroberg/kpivia/internal/report/layout"
)

// printPages lays out a one-block report and returns the texts of each page.
func printPages(t *testing.T, block string, rows []map[string]any) [][]string {
	t.Helper()
	def := json.RawMessage(`{"reports":[{"id":"r1","name":"R","blocks":[` + block + `]}]}`)
	res := map[string]content.PrintResult{"q1": {
		Columns: []content.PrintColumn{{Name: "pol", Label: "POL", Type: "string"}, {Name: "year", Label: "Year", Type: "integer"}, {Name: "teu", Label: "Teu", Type: "decimal"}},
		Rows:    rows,
	}}
	pd, err := content.BuildPrint(def, "r1", res)
	if err != nil {
		t.Fatal(err)
	}
	conv := func(in []map[string]any) []layout.Row {
		out := make([]layout.Row, len(in))
		for i, r := range in {
			out[i] = r
		}
		return out
	}
	pages, err := layout.WithRegion(pd.Definition, conv(pd.Rows), nil, func(id, _ string, link any) (layout.SubReport, error) {
		d, r, err := pd.Subreport(id, link)
		return layout.SubReport{Def: d, Rows: conv(r)}, err
	}, "")
	if err != nil {
		t.Fatal(err)
	}
	out := make([][]string, len(pages))
	for i, p := range pages {
		for _, it := range p.Items {
			out[i] = append(out[i], it.Text)
		}
	}
	return out
}

func TestPrintCrossTableLooksLikeTheScreen(t *testing.T) {
	var rows []map[string]any
	for i := range 80 {
		rows = append(rows, map[string]any{"pol": string(rune('A'+i/26)) + string(rune('a'+i%26)), "year": float64(2025), "teu": 1234.56})
	}
	rows = append(rows, map[string]any{"pol": "Aa", "year": float64(2026), "teu": 7.25})
	pages := printPages(t, `{"id":"b1","type":"table","kind":"cross","queryId":"q1","w":500,"assignment":{"rows":["pol"],"columns":["year"],"values":["teu"]}}`, rows)
	if len(pages) < 2 {
		t.Fatalf("pages = %d, want the table to continue", len(pages))
	}
	for i, p := range pages {
		if !slices.Contains(p, "POL") || !slices.Contains(p, "2026") {
			t.Errorf("page %d has no column titles: %q", i+1, p)
		}
	}
	// No decimals from 100 up, and a dash where there is no data.
	for _, want := range []string{"1,235", "7.25", "–"} {
		if !slices.Contains(pages[0], want) {
			t.Errorf("first page lacks %q", want)
		}
	}
}

func TestPrintHorizontalTableAndForm(t *testing.T) {
	rows := []map[string]any{{"pol": "ANTWERP", "teu": 10.0}, {"pol": "BALTIMORE", "teu": nil}}
	for kind, want := range map[string][]string{
		"horizontal": {"POL", "Teu", "ANTWERP", "BALTIMORE", "10", "–"},
		"form":       {"POL", "Teu", "ANTWERP", "10"},
	} {
		pages := printPages(t, `{"id":"b1","type":"table","kind":"`+kind+`","queryId":"q1","w":500,"assignment":{"fields":["pol","teu"]}}`, rows)
		got := slices.DeleteFunc(pages[0], func(s string) bool { return s == "" || s == "1 / 1" })
		slices.Sort(got)
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Errorf("%s prints %q, want %q", kind, got, want)
		}
	}
}

func TestPrintCrossTableKeepsDraggedWidths(t *testing.T) {
	def := json.RawMessage(`{"reports":[{"id":"r1","name":"R","blocks":[{"id":"b1","type":"table","kind":"cross","queryId":"q1","w":600,
"format":{"columnStyle":{"$row:pol":{"width":300},"$col:2025":{"width":60}}},
"assignment":{"rows":["pol"],"columns":["year"],"values":["teu"]}}]}]}`)
	pd, err := content.BuildPrint(def, "r1", map[string]content.PrintResult{"q1": {
		Columns: []content.PrintColumn{{Name: "pol", Type: "string"}, {Name: "year", Type: "integer"}, {Name: "teu", Type: "integer"}},
		Rows:    []map[string]any{{"pol": "A", "year": 2025.0, "teu": 1.0}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	var sub map[string]any
	pages, err := layout.WithRegion(pd.Definition, []layout.Row{{}}, nil, func(id, _ string, link any) (layout.SubReport, error) {
		d, r, err := pd.Subreport(id, link)
		rows := make([]layout.Row, len(r))
		for i := range r {
			rows[i] = r[i]
		}
		_ = json.Unmarshal(d, &sub)
		return layout.SubReport{Def: d, Rows: rows}, err
	}, "")
	if err != nil {
		t.Fatal(err)
	}
	widths := map[string]float64{}
	for _, it := range pages[0].Items {
		widths[it.Text] = it.W
	}
	// Pixels at 96 per inch; the total column has no saved width and takes 120.
	for text, px := range map[string]float64{"A": 300, "2025": 60, "Total": 120} {
		if want := px * 25.4 / 96; widths[text] < want-0.01 || widths[text] > want+0.01 {
			t.Errorf("width of %q = %.2f mm, want %.2f", text, widths[text], want)
		}
	}
}
