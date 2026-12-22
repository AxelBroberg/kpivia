// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package content_test

import (
	"encoding/json"
	"testing"

	"github.com/AxelBroberg/kpivia/internal/content"
	"github.com/AxelBroberg/kpivia/internal/report/layout"
)

// printItems lays out a one-block report and returns what its pages draw.
func printItems(t *testing.T, block string, rows []map[string]any) []layout.Item {
	t.Helper()
	def := json.RawMessage(`{"reports":[{"id":"r1","name":"R","blocks":[` + block + `]}]}`)
	pd, err := content.BuildPrint(def, "r1", map[string]content.PrintResult{"q1": {
		Columns: []content.PrintColumn{{Name: "pol", Type: "string"}, {Name: "year", Type: "integer"}, {Name: "teu", Type: "decimal"}},
		Rows:    rows,
	}})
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
	var out []layout.Item
	for _, p := range pages {
		out = append(out, p.Items...)
	}
	return out
}

func itemOf(t *testing.T, items []layout.Item, text string) layout.Item {
	t.Helper()
	for _, it := range items {
		if it.Text == text {
			return it
		}
	}
	t.Fatalf("nothing prints %q", text)
	return layout.Item{}
}

func TestPrintConditionalColours(t *testing.T) {
	rows := []map[string]any{{"pol": "LOW", "year": 2025.0, "teu": 10.0}, {"pol": "HIGH", "year": 2025.0, "teu": 90.0}}
	const rule = `"format":{"conditional":[{"id":"c","kind":"threshold","column":"teu","operator":">","value":50,"status":"critical","wholeRow":true}]},`
	// The colours the screen gives the same rule.
	const fill, text = "#f8e6e6", "#191919"

	for kind, slots := range map[string]string{
		"vertical":   `"fields":["pol","teu"]`,
		"horizontal": `"fields":["pol","teu"]`,
		"cross":      `"rows":["pol"],"columns":["year"],"values":["teu"]`,
	} {
		items := printItems(t, `{"id":"b1","type":"table","kind":"`+kind+`","queryId":"q1","w":500,`+rule+`"assignment":{`+slots+`}}`, rows)
		high, low := itemOf(t, items, "90"), itemOf(t, items, "10")
		if high.Fill != fill || high.Colour != text || high.Icon != "critical" {
			t.Errorf("%s: matching cell = %q %q %q", kind, high.Fill, high.Colour, high.Icon)
		}
		if low.Fill == fill || low.Icon != "" {
			t.Errorf("%s: other cell is coloured: %q %q", kind, low.Fill, low.Icon)
		}
		// The whole row takes the colour, but not the icon; not in a cross table.
		name := itemOf(t, items, "HIGH")
		if got := name.Fill == fill; got != (kind != "cross") || name.Icon != "" {
			t.Errorf("%s: row label fill %q icon %q", kind, name.Fill, name.Icon)
		}
	}

	items := printItems(t, `{"id":"b1","type":"cell","kind":"number","queryId":"q1","w":300,`+rule+`"assignment":{"values":["teu"]}}`, rows)
	if total := itemOf(t, items, "100"); total.Fill != fill || total.Icon != "critical" {
		t.Errorf("number = %q %q", total.Fill, total.Icon)
	}
}

func TestPrintColourScaleAndDataBar(t *testing.T) {
	rows := []map[string]any{{"pol": "A", "teu": 0.0}, {"pol": "B", "teu": 5.0}, {"pol": "C", "teu": 10.0}}
	block := func(rule string) string {
		return `{"id":"b1","type":"table","kind":"vertical","queryId":"q1","w":500,"format":{"conditional":[` + rule + `]},"assignment":{"fields":["pol","teu"]}}`
	}
	items := printItems(t, block(`{"id":"c","kind":"scale","column":"teu","scale":"sequential"}`), rows)
	for text, fill := range map[string]string{"0": "#cce3fd", "10": "#1757ac"} {
		if got := itemOf(t, items, text).Fill; got != fill {
			t.Errorf("scale fill of %s = %q, want %q", text, got, fill)
		}
	}

	items = printItems(t, block(`{"id":"c","kind":"bar","column":"teu"}`), rows)
	half, full := itemOf(t, items, "5"), itemOf(t, items, "10")
	bars := map[float64]float64{}
	for _, it := range items {
		if it.Text == "" && it.Fill != "" && it.X == full.X {
			bars[it.Y] = it.W
		}
	}
	for text, it := range map[string]layout.Item{"5": half, "10": full} {
		want := it.W
		if text == "5" {
			want /= 2
		}
		if got := bars[it.Y]; got < want-0.01 || got > want+0.01 {
			t.Errorf("bar of %s is %.2f mm wide, want %.2f", text, got, want)
		}
	}
}
