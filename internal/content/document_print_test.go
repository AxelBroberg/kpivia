// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package content

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/AxelBroberg/kpivia/internal/report/layout"
	"github.com/AxelBroberg/kpivia/internal/report/pdf"
)

const printDocument = `{"schemaVersion":1,
"queries":[{"id":"q1","name":"Sales","query":{"measures":["s.revenue"],"dimensions":[{"field":"s.region"},{"field":"s.product"}]}},
 {"id":"q2","name":"Regions","query":{"measures":["s.revenue"],"dimensions":[{"field":"s.region"}]}}],
"reports":[{"id":"r1","name":"Sales","layout":"print",
 "print":{"page":{"size":"A4","orientation":"landscape","margins":{"top":12,"right":12,"bottom":12,"left":12}},"header":{"text":"Sales review"},"footer":{"text":"Page {page} of {pages}"}},
 "sections":[{"id":"s1","dimension":"region","queryId":"q2","break":true,"sort":"asc"}],
 "blocks":[
  {"id":"title","type":"cell","kind":"blank","x":0,"y":0,"w":400,"h":30,"text":"Quarterly sales"},
  {"id":"total","type":"cell","kind":"number","queryId":"q2","x":0,"y":40,"w":200,"h":30,"assignment":{"values":["revenue"]}},
  {"id":"tbl","type":"table","kind":"vertical","queryId":"q1","sectionId":"s1","x":0,"y":0,"w":600,"h":200,"assignment":{"fields":["region","product","revenue","v:x"]},
   "sorts":[{"field":"revenue","dir":"desc"}]},
  {"id":"col","type":"chart","kind":"column","queryId":"q1","sectionId":"s1","x":0,"y":210,"w":500,"h":200,"assignment":{"category":["product"],"values":["revenue"]}},
  {"id":"pie","type":"chart","kind":"pie","queryId":"q1","sectionId":"s1","x":0,"y":420,"w":300,"h":200,"assignment":{"category":["product"],"values":["revenue"]}}
 ]}]}`

func printResults() map[string]PrintResult {
	cols := []PrintColumn{{Name: "region", Type: "string"}, {Name: "product", Type: "string"}, {Name: "revenue", Label: "Revenue", Type: "decimal"}}
	var rows []map[string]any
	for _, r := range []string{"North", "South", "West"} {
		for i, p := range []string{"Apples", "Pears", "Plums"} {
			rows = append(rows, map[string]any{"region": r, "product": p, "revenue": float64(100*(i+1) + len(r))})
		}
	}
	return map[string]PrintResult{
		"q1": {Columns: cols, Rows: rows},
		"q2": {Columns: []PrintColumn{{Name: "region", Type: "string"}, {Name: "revenue", Type: "decimal"}}, Rows: []map[string]any{
			{"region": "South", "revenue": 2.0}, {"region": "North", "revenue": 1.0}, {"region": "West", "revenue": 3.0}, {"region": "North", "revenue": 4.0}}},
	}
}

func layoutPrint(t *testing.T, definition string, results map[string]PrintResult) (*PrintDocument, []layout.Page) {
	t.Helper()
	pd, err := BuildPrint([]byte(definition), "r1", results)
	if err != nil {
		t.Fatal(err)
	}
	rows := make([]layout.Row, len(pd.Rows))
	for i, r := range pd.Rows {
		rows[i] = layout.Row(r)
	}
	sub := func(id, _ string, link any) (layout.SubReport, error) {
		def, sr, err := pd.Subreport(id, link)
		if err != nil {
			return layout.SubReport{}, err
		}
		out := make([]layout.Row, len(sr))
		for i, r := range sr {
			out[i] = layout.Row(r)
		}
		return layout.SubReport{Def: def, Rows: out}, nil
	}
	pages, err := layout.WithRegion(pd.Definition, rows, nil, sub, "en-US")
	if err != nil {
		t.Fatal(err)
	}
	return pd, pages
}

func pageText(p layout.Page) string {
	var b strings.Builder
	for _, it := range p.Items {
		b.WriteString(it.Text + "|")
	}
	return b.String()
}

func TestPrintMappingDefinitionsAreValidReports(t *testing.T) {
	pd, _ := layoutPrint(t, printDocument, printResults())
	if err := ValidateReport(pd.Definition); err != nil {
		t.Fatalf("main definition: %v", err)
	}
	for id := range pd.subs {
		def, _, err := pd.Subreport(id, "North")
		if err != nil {
			t.Fatal(err)
		}
		if err := ValidateReport(def); err != nil {
			t.Errorf("subreport %s: %v", id, err)
		}
	}
}

func TestPrintSectionsBreakAndBlocks(t *testing.T) {
	pd, pages := layoutPrint(t, printDocument, printResults())
	// One row per distinct region, sorted by the engine's group.
	if len(pd.Rows) != 3 {
		t.Fatalf("section rows = %d, want 3", len(pd.Rows))
	}
	if len(pages) < 3 {
		t.Fatalf("pages = %d, want at least one per section value", len(pages))
	}
	for _, p := range pages {
		if p.Width < p.Height {
			t.Errorf("page %d is portrait, want landscape", p.Number)
		}
	}
	first := pageText(pages[0])
	for _, want := range []string{"Sales review", "Quarterly sales", "North", "Revenue", "Apples", "Page 1 of "} {
		if !strings.Contains(first, want) {
			t.Errorf("first page lacks %q: %s", want, first)
		}
	}
	// The number cell sums the rows of its query: 2+1+3+4.
	if !strings.Contains(first, "10") {
		t.Errorf("first page lacks the total 10: %s", first)
	}
	// Break: North is alone on its page, South starts the next one.
	all := ""
	for i, p := range pages {
		txt := pageText(p)
		all += txt
		if strings.Contains(txt, "North") && strings.Contains(txt, "South") {
			t.Errorf("page %d holds two sections: %s", i+1, txt)
		}
	}
	for _, want := range []string{"South", "West", "column(s) are not printed"} {
		if !strings.Contains(all, want) {
			t.Errorf("output lacks %q", want)
		}
	}
	// A section only prints its own rows: the first page has no other region in a table cell.
	if strings.Contains(first, "South") || strings.Contains(first, "West") {
		t.Errorf("first page shows other sections: %s", first)
	}
	// The column chart is drawn with boxes, no text rows of its own.
	boxes := 0
	for _, it := range pages[0].Items {
		if it.Kind == layout.KindBox && it.Fill != "" {
			boxes++
		}
	}
	if boxes < 3 {
		t.Errorf("column chart drew %d filled boxes, want at least 3 bars", boxes)
	}
	// The pie is drawn as one wedge per product, covering the full circle,
	// not as a table.
	wedges, sweep := 0, 0.0
	for _, it := range pages[0].Items {
		if it.Kind == layout.KindWedge {
			wedges++
			sweep += it.End - it.Start
		}
	}
	if wedges != 3 || math.Abs(sweep-360) > 1e-6 {
		t.Errorf("pie drew %d wedges spanning %v degrees, want 3 spanning 360", wedges, sweep)
	}
	if strings.Contains(all, "This pie chart is printed as a table.") || !strings.Contains(first, "Apples (") {
		t.Errorf("pie should be drawn with a legend, not printed as a table: %s", first)
	}
	doc, err := pdf.Render(pages, pdf.Meta{Title: "Sales"})
	if err != nil || !bytes.HasPrefix(doc, []byte("%PDF-")) {
		t.Fatalf("pdf: %v", err)
	}
	again, _ := pdf.Render(pages, pdf.Meta{Title: "Sales"})
	if !bytes.Equal(doc, again) {
		t.Error("PDF output is not deterministic")
	}
}

func TestPrintWithoutSectionsAndDefaults(t *testing.T) {
	def := `{"schemaVersion":1,"queries":[{"id":"q1","name":"S","query":{"a":1}}],"reports":[{"id":"r1","name":"R","layout":"canvas",
"blocks":[{"id":"b","type":"table","kind":"vertical","queryId":"q1","x":0,"y":0,"w":200,"h":100,"assignment":{"fields":["name","n"]}}]}]}`
	res := map[string]PrintResult{"q1": {Columns: []PrintColumn{{Name: "name"}, {Name: "n", Type: "integer"}}, Rows: []map[string]any{{"name": "a", "n": 1234.0}, {"name": "b", "n": 2.0}}}}
	_, pages := layoutPrint(t, def, res)
	if len(pages) != 1 || pages[0].Width != 210 {
		t.Fatalf("pages = %d, want one A4 portrait page", len(pages))
	}
	txt := pageText(pages[0])
	for _, want := range []string{"name", "1,234", "1 / 1"} {
		if !strings.Contains(txt, want) {
			t.Errorf("page lacks %q: %s", want, txt)
		}
	}
}

func TestPrintManyRowsPaginate(t *testing.T) {
	def := `{"schemaVersion":1,"queries":[{"id":"q1","name":"S","query":{"a":1}}],"reports":[{"id":"r1","name":"R","layout":"print",
"blocks":[{"id":"b","type":"table","kind":"vertical","queryId":"q1","x":0,"y":0,"w":200,"h":100,"assignment":{"fields":["n"]}}]}]}`
	var rows []map[string]any
	for i := 0; i < 200; i++ {
		rows = append(rows, map[string]any{"n": float64(i)})
	}
	_, pages := layoutPrint(t, def, map[string]PrintResult{"q1": {Columns: []PrintColumn{{Name: "n", Type: "integer"}}, Rows: rows}})
	if len(pages) < 4 {
		t.Errorf("pages = %d, want 200 rows over several pages", len(pages))
	}
}

func TestPrintQueryIDsAndErrors(t *testing.T) {
	ids, err := PrintQueryIDs([]byte(printDocument), "r1")
	if err != nil || fmt.Sprint(ids) != "[q2 q1]" {
		t.Fatalf("ids = %v, %v", ids, err)
	}
	if _, err := PrintQueryIDs([]byte(printDocument), "nope"); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown report: %v", err)
	}
	two := strings.Replace(printDocument, `"sections":[{"id":"s1","dimension":"region","queryId":"q2","break":true,"sort":"asc"}`,
		`"sections":[{"id":"s1","dimension":"region","queryId":"q2","break":true,"sort":"asc"},{"id":"s2","dimension":"product","queryId":"q1"}`, 1)
	two = strings.Replace(two, `{"id":"pie","type":"chart","kind":"pie","queryId":"q1","sectionId":"s1"`, `{"id":"pie","type":"chart","kind":"pie","queryId":"q1","sectionId":"s2"`, 1)
	if _, err := PrintQueryIDs([]byte(two), "r1"); !errors.Is(err, ErrInvalid) {
		t.Errorf("two sections with blocks: %v", err)
	}
	merged := strings.Replace(printDocument, `"dimension":"region"`, `"dimension":"m:Region"`, 1)
	if _, err := PrintQueryIDs([]byte(merged), "r1"); !errors.Is(err, ErrInvalid) {
		t.Errorf("merged dimension: %v", err)
	}
	// A section column the query does not return is a clear error, not a blank report.
	bad := printResults()
	bad["q2"] = PrintResult{Columns: []PrintColumn{{Name: "other"}}}
	if _, err := BuildPrint([]byte(printDocument), "r1", bad); !errors.Is(err, ErrInvalid) {
		t.Errorf("missing dimension: %v", err)
	}
}

func TestValidatePrintSettings(t *testing.T) {
	doc := func(setup string) []byte {
		return []byte(`{"schemaVersion":1,"queries":[],"reports":[{"id":"r","name":"R","layout":"print","blocks":[],"print":` + setup + `}]}`)
	}
	for _, ok := range []string{
		`{}`, `{"page":{"size":"Letter","orientation":"landscape","margins":{"top":0,"left":10}}}`,
		`{"header":{"text":"x"},"footer":{"text":""}}`,
	} {
		if err := ValidateDocument(doc(ok)); err != nil {
			t.Errorf("%s rejected: %v", ok, err)
		}
	}
	for name, bad := range map[string]string{
		"size":        `{"page":{"size":"B9","orientation":"portrait"}}`,
		"orientation": `{"page":{"size":"A4","orientation":"diagonal"}}`,
		"margin":      `{"page":{"size":"A4","orientation":"portrait","margins":{"top":101}}}`,
		"negative":    `{"page":{"size":"A4","orientation":"portrait","margins":{"left":-1}}}`,
		"long text":   `{"header":{"text":"` + strings.Repeat("x", 501) + `"}}`,
		"types":       `{"page":"A4"}`,
	} {
		if err := ValidateDocument(doc(bad)); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: err = %v, want ErrInvalid", name, err)
		}
	}
}

func TestPrintSubreportCannotBeNamedByTheCaller(t *testing.T) {
	pd, _ := layoutPrint(t, printDocument, printResults())
	if _, _, err := pd.Subreport("not-a-block", nil); !errors.Is(err, ErrInvalid) {
		t.Errorf("unknown block: %v", err)
	}
	// The definitions never carry a query, only the id of the stored one.
	if strings.Contains(string(pd.Definition), "measures") || strings.Contains(string(pd.Definition), "select") {
		t.Errorf("definition holds query text: %s", pd.Definition)
	}
	var d struct {
		Datasets []struct{ Query map[string]any } `json:"datasets"`
	}
	if err := json.Unmarshal(pd.Definition, &d); err != nil || len(d.Datasets) != 1 {
		t.Fatalf("datasets: %v %v", d, err)
	}
}

func TestPrintPieFallsBackToTable(t *testing.T) {
	res := printResults()
	q := res["q1"]
	q.Rows = append([]map[string]any(nil), q.Rows...)
	q.Rows[0] = map[string]any{"region": "North", "product": "Apples", "revenue": -5.0}
	res["q1"] = q
	_, pages := layoutPrint(t, printDocument, res)
	for _, it := range pages[0].Items {
		if it.Kind == layout.KindWedge {
			t.Fatal("a pie with a negative value must print as a table, not wedges")
		}
	}
	all := ""
	for _, p := range pages {
		all += pageText(p)
	}
	if !strings.Contains(all, "This pie chart is printed as a table.") {
		t.Error("expected the table fallback note")
	}
}
