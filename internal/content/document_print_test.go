// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package content

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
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
  {"id":"pie","type":"chart","kind":"pie","queryId":"q1","sectionId":"s1","x":0,"y":420,"w":300,"h":200,"assignment":{"category":["product"],"values":["revenue"]}},
  {"id":"sc","type":"chart","kind":"scatter","queryId":"q1","sectionId":"s1","x":0,"y":630,"w":300,"h":200,"assignment":{"category":["product"],"values":["revenue"]}}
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
	for _, want := range []string{"South", "West", "This scatter chart is printed as a table.", "column(s) are not printed"} {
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

func pieDoc(kind, assignment string) string {
	return `{"schemaVersion":1,"queries":[{"id":"q1","name":"S","query":{"a":1}}],"reports":[{"id":"r1","name":"R","layout":"print",
"blocks":[{"id":"p","type":"chart","kind":"` + kind + `","queryId":"q1","x":0,"y":0,"w":400,"h":200,"assignment":` + assignment + `}]}]}`
}

func pieResult(vals ...any) map[string]PrintResult {
	var rows []map[string]any
	for i, v := range vals {
		rows = append(rows, map[string]any{"c": fmt.Sprintf("Cat%d", i), "v": v})
	}
	return map[string]PrintResult{"q1": {Columns: []PrintColumn{{Name: "c"}, {Name: "v", Type: "decimal"}}, Rows: rows}}
}

const pieAssign = `{"category":["c"],"values":["v"]}`

func filledBoxes(p layout.Page) []layout.Item {
	var out []layout.Item
	for _, it := range p.Items {
		if it.Kind == layout.KindBox && it.Fill != "" {
			out = append(out, it)
		}
	}
	return out
}

func TestPrintPieDrawsWedges(t *testing.T) {
	for _, kind := range []string{"pie", "donut"} {
		_, pages := layoutPrint(t, pieDoc(kind, pieAssign), pieResult(50.0, 25.0, 0.0, nil, 25.0))
		txt := pageText(pages[0])
		if strings.Contains(txt, "printed as a table") {
			t.Fatalf("%s fell back to a table: %s", kind, txt)
		}
		for _, want := range []string{"Cat0", "Cat4", "50.0%", "25.0%", "0.0%"} {
			if !strings.Contains(txt, want) {
				t.Errorf("%s: page lacks %q: %s", kind, want, txt)
			}
		}
		// A swatch per slice (5).
		if n := len(filledBoxes(pages[0])); n != 5 {
			t.Errorf("%s: filled boxes = %d, want 5 swatches", kind, n)
		}
		// Three non-zero wedges tile the circle: 180, 90 and 90 degrees.
		var w []layout.Item
		for _, it := range pages[0].Items {
			if it.Kind == layout.KindWedge {
				w = append(w, it)
			}
		}
		if len(w) != 3 {
			t.Fatalf("%s: wedges = %d, want 3", kind, len(w))
		}
		want := [][2]float64{{0, 180}, {180, 270}, {270, 360}}
		for i, it := range w {
			if math.Abs(it.Start-want[i][0]) > 1e-6 || math.Abs(it.End-want[i][1]) > 1e-6 {
				t.Errorf("%s: wedge %d spans %v-%v, want %v", kind, i, it.Start, it.End, want[i])
			}
			if (kind == "donut") != (it.Inner > 0) {
				t.Errorf("%s: wedge inner = %v", kind, it.Inner)
			}
		}
	}
}

func TestPrintPieIsDeterministic(t *testing.T) {
	render := func() []byte {
		_, pages := layoutPrint(t, pieDoc("pie", pieAssign), pieResult(3.0, 2.0, 1.0))
		out, err := pdf.Render(pages, pdf.Meta{Title: "Pie"})
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	if !bytes.Equal(render(), render()) {
		t.Error("pie PDF output is not deterministic")
	}
}

func TestPrintPieFallsBackToTable(t *testing.T) {
	many := make([]any, MaxPrintPieSlices+1)
	for i := range many {
		many[i] = 1.0
	}
	exactly := many[:MaxPrintPieSlices]
	cases := map[string]struct {
		assign string
		res    map[string]PrintResult
	}{
		"negative":   {pieAssign, pieResult(5.0, -1.0)},
		"zero total": {pieAssign, pieResult(0.0, 0.0)},
		"all null":   {pieAssign, pieResult(nil, nil)},
		"text value": {pieAssign, pieResult(1.0, "x")},
		"too many":   {pieAssign, pieResult(many...)},
		"two values": {`{"category":["c"],"values":["v","v"]}`, pieResult(1.0, 2.0)},
		"series":     {`{"category":["c"],"series":["c"],"values":["v"]}`, pieResult(1.0, 2.0)},
		"no values":  {`{"category":["c"],"values":[]}`, pieResult(1.0, 2.0)},
	}
	for name, c := range cases {
		_, pages := layoutPrint(t, pieDoc("pie", c.assign), c.res)
		if txt := pageText(pages[0]); !strings.Contains(txt, "This pie chart is printed as a table.") {
			t.Errorf("%s: no table note: %s", name, txt)
		}
	}
	// Exactly the limit still draws.
	_, pages := layoutPrint(t, pieDoc("pie", pieAssign), pieResult(exactly...))
	if txt := pageText(pages[0]); strings.Contains(txt, "printed as a table") {
		t.Errorf("12 slices fell back: %s", txt)
	}
}

func TestPrintCrossTableIsPivoted(t *testing.T) {
	cross := func(format string) string {
		return strings.Replace(printDocument, `  {"id":"sc",`,
			`  {"id":"xt","type":"table","kind":"cross","queryId":"q1","x":0,"y":900,"w":600,"h":200,"assignment":{"rows":["region"],"columns":["product"],"values":["revenue"]}`+format+`},
  {"id":"sc",`, 1)
	}
	text := func(def string) string {
		_, pages := layoutPrint(t, def, printResults())
		var b strings.Builder
		for _, p := range pages {
			b.WriteString(pageText(p))
		}
		return b.String()
	}
	plain := text(cross(""))
	for _, want := range []string{"Apples", "Pears", "Plums", "Total", "615", "612"} {
		if !strings.Contains(plain, want) {
			t.Errorf("pivot is missing %q", want)
		}
	}
	if strings.Contains(plain, "printed as a list") && strings.Contains(plain, "cross table is printed") {
		t.Error("a cross table is printed as a list")
	}
	// Column totals add a Total row with the sum of every column.
	withRules := text(cross(`,"format":{"crossStyle":{"totals":"both","borders":"grid","zones":{"header":{"italic":true}}}}`))
	if !strings.Contains(withRules, "1,842") {
		t.Errorf("grand total missing: %s", withRules)
	}
	_, pages := layoutPrint(t, cross(`,"format":{"crossStyle":{"totals":"column"}}`), printResults())
	lined := 0
	for _, p := range pages {
		for _, it := range p.Items {
			if strings.Contains(it.Border, "t") && it.Bold {
				lined++
			}
		}
	}
	if lined == 0 {
		t.Error("no line above the totals row")
	}
	if strings.Contains(plain, "1,842") {
		t.Error("totals row printed without the rule")
	}
	// No totals at all drops the Total column.
	none := text(cross(`,"format":{"crossStyle":{"totals":"none"}}`))
	if strings.Contains(none, "615|") && strings.Contains(none, "Total|") {
		t.Error("totals none still prints totals")
	}
	// Two row dimensions are two label columns, not one joined "a / b" column.
	two := text(strings.Replace(cross(""), `"rows":["region"],"columns":["product"]`, `"rows":["region","product"],"columns":[]`, 1))
	if strings.Contains(two, "North / Apples") || !strings.Contains(two, "North") {
		t.Errorf("row dimensions are not separate columns: %s", two)
	}
	// Two column dimensions are stacked headers, not one joined "a / b" header.
	stacked := text(strings.Replace(cross(""), `"rows":["region"],"columns":["product"]`, `"rows":[],"columns":["region","product"]`, 1))
	if strings.Contains(stacked, "North / Apples") || !strings.Contains(stacked, "Apples") {
		t.Errorf("column dimensions are not stacked: %s", stacked)
	}
	// An unusable cross table (a variable as the measure) falls back to a list.
	fallback := text(strings.Replace(cross(""), `"columns":["product"],"values":["revenue"]`, `"columns":["product"],"values":["v:x"]`, 1))
	if !strings.Contains(fallback, "printed as a list") {
		t.Error("fallback list note missing")
	}
	pd, _ := layoutPrint(t, cross(""), printResults())
	if err := ValidateReport(pd.Definition); err != nil {
		t.Fatalf("definition: %v", err)
	}
}

func TestModelPattern(t *testing.T) {
	for in, want := range map[string]string{
		"":         "",
		"currency": "#,##0.00",
		"Percent":  "0.0%",
		"#,##0.0":  "#,##0.0",
		"nonsense": "",
		" number ": "#,##0.##",
	} {
		if got := modelPattern(in); got != want {
			t.Errorf("modelPattern(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestPrintQueryRefsBySection(t *testing.T) {
	refs, err := PrintQueryRefs([]byte(printDocument), "r1")
	if err != nil {
		t.Fatal(err)
	}
	want := []PrintQueryRef{{"q2", "s1"}, {"q2", ""}, {"q1", "s1"}}
	if len(refs) != len(want) {
		t.Fatalf("refs = %+v, want %+v", refs, want)
	}
	for i := range want {
		if refs[i] != want[i] {
			t.Errorf("refs[%d] = %+v, want %+v", i, refs[i], want[i])
		}
	}
	// A result run for a section is used by the blocks of that section, else the plain one.
	results := map[string]PrintResult{"q1": {Rows: []map[string]any{{"a": 1}}}, "q1@s1": {Rows: []map[string]any{{"a": 2}}}}
	if r, _ := printResult(results, "q1", "s1"); r.Rows[0]["a"] != 2 {
		t.Error("section result not used")
	}
	if r, _ := printResult(results, "q1", ""); r.Rows[0]["a"] != 1 {
		t.Error("plain result not used")
	}
	if r, ok := printResult(map[string]PrintResult{"q1": results["q1"]}, "q1", "s1"); !ok || r.Rows[0]["a"] != 1 {
		t.Error("fallback to the plain result")
	}
}

func TestPrintThousandsSwitch(t *testing.T) {
	results := printResults()
	q1 := results["q1"]
	q1.Rows = []map[string]any{
		{"region": "North", "product": "Apples", "revenue": 1234567.891},
		{"region": "North", "product": "Pears", "revenue": -9876.5},
	}
	results["q1"] = q1
	cases := []struct {
		name, format string
		want, absent []string
	}{
		{"absent groups", `{"format":{"revenue":{"decimals":2}}}`, []string{"North|Apples|1,234,567.89|North|Pears|-9,876.50"}, nil},
		{"on groups", `{"format":{"revenue":{"decimals":2,"thousands":true}}}`, []string{"North|Apples|1,234,567.89|North|Pears|-9,876.50"}, nil},
		{"off", `{"format":{"revenue":{"decimals":2,"thousands":false}}}`, []string{"North|Apples|1234567.89|North|Pears|-9876.50"}, []string{"North|Apples|1,"}},
		{"off default", `{"format":{"revenue":{"thousands":false}}}`, []string{"North|Apples|1234567.89|North|Pears|-9876.5"}, []string{"North|Apples|1,"}},
		{"off currency", `{"format":{"revenue":{"style":"currency","currency":"SEK","decimals":0,"thousands":false}}}`, []string{"1234568 SEK"}, []string{"North|Apples|1,"}},
		{"off percent", `{"format":{"revenue":{"style":"percent","decimals":1,"thousands":false}}}`, []string{"123456789.1%"}, []string{"North|Apples|1,"}},
		{"pattern wins", `{"format":{"revenue":{"pattern":"#,##0","thousands":false}}}`, []string{"1,234,568"}, nil},
	}
	for _, c := range cases {
		def := strings.Replace(printDocument, `"assignment":{"fields":["region","product","revenue","v:x"]},`,
			`"assignment":{"fields":["region","product","revenue","v:x"]},"format":`+c.format+`,`, 1)
		if def == printDocument {
			t.Fatal("fixture was not changed")
		}
		_, pages := layoutPrint(t, def, results)
		var text string
		for _, p := range pages {
			text += pageText(p)
		}
		for _, w := range c.want {
			if !strings.Contains(text, w) {
				t.Errorf("%s: missing %q in %s", c.name, w, text)
			}
		}
		for _, a := range c.absent {
			if strings.Contains(text, a) {
				t.Errorf("%s: unexpected %q in %s", c.name, a, text)
			}
		}
	}
}

func TestPrintUnfinishedBlocksSayWhatIsMissing(t *testing.T) {
	def := `{"schemaVersion":1,
"queries":[{"id":"q1","name":"Sales","query":{"measures":["s.revenue"],"dimensions":[{"field":"s.product"}]}}],
"reports":[{"id":"r1","name":"Draft","layout":"canvas","blocks":[
 {"id":"t","type":"table","kind":"vertical","x":0,"y":0,"w":300,"h":100},
 {"id":"c","type":"chart","kind":"column","x":0,"y":110,"w":300,"h":100},
 {"id":"n","type":"cell","kind":"number","x":0,"y":220,"w":200,"h":30}
]}]}`
	_, pages := layoutPrint(t, def, printResults())
	var text string
	for _, p := range pages {
		text += pageText(p)
	}
	for _, want := range []string{
		"This table is empty: no data has been chosen for it.",
		"This chart is empty: no data has been chosen for it.",
		"This number is empty: no data has been chosen for it.",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in %q", want, text)
		}
	}
}

func TestColumnBoxes(t *testing.T) {
	cols := []PrintColumn{{Name: "a"}, {Name: "b"}}
	px := func(v int) *int { return &v }
	_, even := columnBoxes(cols, 0, 100, blockFormat{})
	if even[0] != 50 || even[1] != 50 {
		t.Errorf("even widths = %v", even)
	}
	resized := blockFormat{ColumnStyle: map[string]blockColumnStyle{"a": {Width: px(60)}}}
	lefts, widths := columnBoxes(cols, 10, 100, resized)
	if widths[0] != 60*pxToMM || widths[1] != defaultColumnPx*pxToMM || lefts[1] != 10+widths[0] {
		t.Errorf("resized = %v %v", lefts, widths)
	}
	_, scaled := columnBoxes(cols, 0, 20, resized)
	if sum := scaled[0] + scaled[1]; sum > 20.001 || sum < 19.999 {
		t.Errorf("too wide a table = %v", scaled)
	}
}

func TestCrossRowOrder(t *testing.T) {
	values := [][]any{{4.0, "ANTWERP"}, {1.0, "BALTIMORE"}, {10.0, "ANTWERP"}, {1.0, "ANTWERP"}}
	var sorted printBlock
	if err := json.Unmarshal([]byte(`{"sorts":[{"field":"year","dir":"asc"},{"field":"pol","dir":"desc"}]}`), &sorted); err != nil {
		t.Fatal(err)
	}
	rows, columns := []string{"month", "pol"}, []string{"year"}
	for _, c := range []struct {
		block printBlock
		want  []int
	}{{printBlock{}, []int{3, 1, 0, 2}}, {sorted, []int{1, 3, 0, 2}}} {
		if got := crossRowOrder(c.block, rows, columns, values); !slices.Equal(got, c.want) {
			t.Errorf("order = %v, want %v", got, c.want)
		}
	}
}

func TestShapeRowsRanking(t *testing.T) {
	res := PrintResult{Columns: []PrintColumn{{Name: "port", Type: "string"}, {Name: "year", Type: "string"}, {Name: "teu", Type: "integer"}}}
	for _, r := range [][]any{
		{"A", "2025", 9.0}, {"B", "2025", 6.0}, {"B", "2026", 6.0}, {"C", "2025", 1.0}, {"D", "2025", nil},
	} {
		res.Rows = append(res.Rows, map[string]any{"port": r[0], "year": r[1], "teu": r[2]})
	}
	for _, tc := range []struct{ name, block, want string }{
		{"cross table by sum", `{"type":"table","kind":"cross","assignment":{"rows":["port"],"columns":["year"]},"ranking":{"measure":"teu","n":1,"order":"top"}}`, "B2025 B2026"},
		{"table by its dimensions", `{"type":"table","kind":"vertical","assignment":{"fields":["port","teu"]},"ranking":{"measure":"teu","n":2,"order":"top"}}`, "B2025 B2026 A2025"},
		{"chart bottom by category", `{"type":"chart","kind":"column","assignment":{"category":["port"],"series":["year"]},"ranking":{"measure":"teu","n":2,"order":"bottom"}}`, "C2025 A2025"},
		{"rows", `{"type":"table","kind":"cross","assignment":{"rows":["port"]},"ranking":{"measure":"teu","n":2,"order":"top","by":"rows"}}`, "A2025 B2025"},
		{"bottom rows skip empty values", `{"type":"table","kind":"vertical","assignment":{"fields":["teu"]},"ranking":{"measure":"teu","n":1,"order":"bottom"}}`, "C2025"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var b printBlock
			if err := json.Unmarshal([]byte(tc.block), &b); err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, r := range shapeRows(res, res.Rows, b) {
				got = append(got, fmt.Sprint(r["port"], r["year"]))
			}
			if s := strings.Join(got, " "); s != tc.want {
				t.Errorf("got %q, want %q", s, tc.want)
			}
		})
	}
}

func TestPrintSeveralSections(t *testing.T) {
	const def = `{"schemaVersion":1,"queries":[{"id":"q1"}],"reports":[{"id":"r1","name":"R",
	 "sections":[{"id":"s1","dimension":"region","queryId":"q1","sort":"desc"},{"id":"s2","dimension":"product","queryId":"q1","break":true}],
	 "blocks":[
	  {"id":"a","type":"table","kind":"vertical","queryId":"q1","sectionId":"s1","x":0,"y":0,"w":400,"h":100,"assignment":{"fields":["product","revenue"]}},
	  {"id":"b","type":"table","kind":"vertical","queryId":"q1","sectionId":"s2","x":0,"y":0,"w":400,"h":100,"assignment":{"fields":["region","revenue"]}}]}]}`
	pd, pages := layoutPrint(t, def, printResults())
	if len(pd.Rows) != 6 {
		t.Fatalf("rows = %d, want 3 regions and 3 products", len(pd.Rows))
	}
	// The second section starts each of its values on a new page.
	if len(pages) != 4 {
		t.Fatalf("pages = %d, want 4", len(pages))
	}
	first := pageText(pages[0])
	w, s, n := strings.Index(first, "West|"), strings.Index(first, "South|"), strings.Index(first, "North|")
	if w < 0 || s < w || n < s {
		t.Errorf("regions are not all there in descending order: %s", first)
	}
	// Each heading shows the blocks of its own section only.
	if got := strings.Count(first, "Apples|"); got != 3 {
		t.Errorf("Apples rows on the first page = %d, want one per region: %s", got, first)
	}
	for i, want := range []string{"Apples|", "Pears|", "Plums|"} {
		if !strings.HasPrefix(strings.TrimLeft(pageText(pages[i+1]), "|"), want) {
			t.Errorf("page %d does not start with %s: %s", i+2, want, pageText(pages[i+1]))
		}
	}
}

func TestSumByCategory(t *testing.T) {
	res := PrintResult{Columns: []PrintColumn{{Name: "day", Type: "date"}, {Name: "n", Type: "integer"}}}
	rows := []map[string]any{{"day": "2026-02-01", "n": 1.0}, {"day": "2026-01-01", "n": nil}, {"day": "2026-02-01", "n": 2.0}, {"day": "2026-01-01", "n": 5.0}}
	got := sumByCategory(res, rows, "day", []string{"n"})
	if fmt.Sprint(got) != "[map[day:2026-01-01 n:5] map[day:2026-02-01 n:3]]" {
		t.Errorf("got %v", got)
	}
	if rows[0]["n"] != 1.0 {
		t.Error("the rows given are not changed")
	}
}

func TestShapeRowsOthers(t *testing.T) {
	res := PrintResult{Columns: []PrintColumn{
		{Name: "port", Type: "string"}, {Name: "year", Type: "string"}, {Name: "teu", Type: "integer"},
		{Name: "rate", Type: "decimal", Combine: "none"}, {Name: "peak", Type: "integer", Combine: "max"},
	}}
	for _, r := range [][]any{
		{"A", "2025", 90.0, 1.0, 5.0}, {"B", "2025", 6.0, 2.0, 7.0}, {"C", "2025", 3.0, 3.0, 9.0}, {"C", "2026", 1.0, 3.0, 2.0},
	} {
		res.Rows = append(res.Rows, map[string]any{"port": r[0], "year": r[1], "teu": r[2], "rate": r[3], "peak": r[4]})
	}
	var b printBlock
	def := `{"type":"table","kind":"cross","assignment":{"rows":["port"],"columns":["year"],"values":["teu"]},` +
		`"sorts":[{"field":"port","dir":"desc"}],"ranking":{"measure":"teu","n":10,"order":"atLeast","min":10,"others":true}}`
	if err := json.Unmarshal([]byte(def), &b); err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, r := range shapeRows(res, res.Rows, b) {
		got = append(got, fmt.Sprint(r["port"], " ", r["year"], " ", r["teu"], " ", r["rate"], " ", r["peak"]))
	}
	want := "A 2025 90 1 5|Others 2025 9 <nil> 9|Others 2026 1 <nil> 2"
	if s := strings.Join(got, "|"); s != want {
		t.Errorf("got %q, want %q", s, want)
	}
}
