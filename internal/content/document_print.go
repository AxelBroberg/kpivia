// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package content

import (
	"cmp"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/google/uuid"
)

// This file maps one report tab of a document (ADR-0029) onto definitions of
// the paginated report engine (ADR-0028), so that a document prints through
// internal/report/layout and internal/report/pdf and not through a second
// renderer. It is pure: the caller runs the stored queries as the viewer and
// passes the results in, and the engine definitions come out as JSON.
//
// Mapping, in short:
//   - the report's print object sets page size, orientation, margins, header
//     and footer;
//   - blocks without a section go in the report header band, in reading order
//     (top to bottom, then left to right; blocks beside each other stack);
//   - a section becomes a group of the engine over the distinct values of its
//     dimension, with a page break before each value when Break is set; the
//     blocks of the section follow the group header band. Several sections
//     print one after another, as on screen;
//   - every block becomes a subreport of the engine: a table is a report
//     header (column titles) and a detail band per row; a cell is a text or
//     summary element; a column, bar, line or pie chart is drawn from boxes, lines
//     and text elements; other charts print as their data table with a note.
//     Every query is the dataset of the definitions that use it.

// PrintColumn describes one column of a query result for printing.
type PrintColumn struct {
	Name  string
	Label string
	// Type is string, integer, decimal, float, boolean, date, timestamp,
	// time, json or unknown, as in the query result.
	Type string
	// Format is the number pattern of the field, empty for none.
	Format string
	// Combine is how values of several rows make one: empty to add them up,
	// "min", "max", or "none" when they cannot be combined.
	Combine string
}

// PrintResult is the result of one stored query: its columns and its rows
// keyed by column name. Numbers are float64 and dates are text already.
type PrintResult struct {
	Columns []PrintColumn
	Rows    []map[string]any
}

func (r PrintResult) column(name string) (PrintColumn, bool) {
	for _, c := range r.Columns {
		if c.Name == name {
			return c, true
		}
	}
	return PrintColumn{}, false
}

// Print limits.
const (
	// MaxPrintRows caps the rows of one stored query when printing.
	MaxPrintRows = 10_000
	// MaxPrintChartPoints is the most categories a drawn chart has.
	MaxPrintChartPoints = 40
	maxPrintText        = 500
)

var printPageSizes = map[string][2]float64{
	"A3": {297, 420}, "A4": {210, 297}, "A5": {148, 210}, "Letter": {215.9, 279.4}, "Legal": {215.9, 355.6},
}

// printSetup is the print object of a report. Its page is the page setup of
// ADR-0028; header and footer are one line of text each, in which {page} and
// {pages} stand for the page number and the page count.
type printSetup struct {
	Page *struct {
		Size        string `json:"size"`
		Orientation string `json:"orientation"`
		Margins     *struct {
			Top, Right, Bottom, Left *float64
		} `json:"margins"`
	} `json:"page"`
	Header *struct {
		Text string `json:"text"`
	} `json:"header"`
	Footer *struct {
		Text string `json:"text"`
	} `json:"footer"`
}

// validatePrint checks the print object of a report. An absent or empty
// object is valid: the page is A4 portrait with 15 mm margins.
func validatePrint(raw json.RawMessage) error {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	var p printSetup
	if err := json.Unmarshal(raw, &p); err != nil {
		return fmt.Errorf("%w: document print settings have the wrong types", ErrInvalid)
	}
	bad := func(msg string) error { return fmt.Errorf("%w: document print %s", ErrInvalid, msg) }
	if p.Page != nil {
		if _, ok := printPageSizes[p.Page.Size]; !ok {
			return bad("page size must be A3, A4, A5, Letter or Legal")
		}
		if p.Page.Orientation != "portrait" && p.Page.Orientation != "landscape" {
			return bad("orientation must be portrait or landscape")
		}
		if m := p.Page.Margins; m != nil {
			for _, v := range []*float64{m.Top, m.Right, m.Bottom, m.Left} {
				if v != nil && (*v < 0 || *v > 100) {
					return bad("margins must be between 0 and 100 mm")
				}
			}
		}
	}
	for _, t := range []*struct {
		Text string `json:"text"`
	}{p.Header, p.Footer} {
		if t != nil && len(t.Text) > maxPrintText {
			return bad("header and footer text is limited to 500 characters")
		}
	}
	return nil
}

type printBlock struct {
	ID         string                     `json:"id"`
	Type       string                     `json:"type"`
	Kind       string                     `json:"kind"`
	QueryID    string                     `json:"queryId"`
	Formula    string                     `json:"formula"`
	Text       string                     `json:"text"`
	SectionID  string                     `json:"sectionId"`
	X          float64                    `json:"x"`
	Y          float64                    `json:"y"`
	W          float64                    `json:"w"`
	H          float64                    `json:"h"`
	Assignment map[string]json.RawMessage `json:"assignment"`
	Format     json.RawMessage            `json:"format"`
	Sorts      []struct {
		Field string `json:"field"`
		Dir   string `json:"dir"`
	} `json:"sorts"`
	Ranking *struct {
		Measure string   `json:"measure"`
		N       int      `json:"n"`
		Order   string   `json:"order"`
		By      string   `json:"by"`
		Min     *float64 `json:"min"`
		Others  bool     `json:"others"`
	} `json:"ranking"`
}

// blockFormat is the block's format; one that cannot be read prints with the
// defaults, as the print engine never refuses a saved document.
func (b printBlock) blockFormat() blockFormat {
	f, _ := parseBlockFormat(b.Format)
	return f
}

// slot is the column names assigned to a slot of a block.
func (b printBlock) slot(id string) []string {
	var out []string
	_ = json.Unmarshal(b.Assignment[id], &out)
	return out
}

type printReport struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Sections []struct {
		ID        string `json:"id"`
		Dimension string `json:"dimension"`
		QueryID   string `json:"queryId"`
		Break     bool   `json:"break"`
		Sort      string `json:"sort"`
	} `json:"sections"`
	Blocks []printBlock    `json:"blocks"`
	Print  json.RawMessage `json:"print"`
}

type printSection struct {
	id, dimension, queryID, sort string
	pageBreak                    bool
	body                         []printBlock
}

// printPlan is the report tab with its sections resolved.
type printPlan struct {
	report   printReport
	setup    printSetup
	sections []*printSection // those with blocks, in the report's order
	head     []printBlock    // blocks above the bands
}

func (p *printPlan) section(id string) *printSection {
	for _, s := range p.sections {
		if s.id == id {
			return s
		}
	}
	return nil
}

func readPrintPlan(definition json.RawMessage, reportID string) (*printPlan, error) {
	var d struct {
		Reports []printReport `json:"reports"`
	}
	if err := json.Unmarshal(definition, &d); err != nil {
		return nil, fmt.Errorf("%w: document definition: fields have the wrong types", ErrInvalid)
	}
	var rep *printReport
	for i := range d.Reports {
		if d.Reports[i].ID == reportID {
			rep = &d.Reports[i]
		}
	}
	if rep == nil {
		return nil, fmt.Errorf("%w: the document has no such report", ErrNotFound)
	}
	p := &printPlan{report: *rep}
	if len(rep.Print) > 0 && string(rep.Print) != "null" {
		if err := json.Unmarshal(rep.Print, &p.setup); err != nil {
			return nil, fmt.Errorf("%w: document print settings have the wrong types", ErrInvalid)
		}
	}
	blocks := append([]printBlock(nil), rep.Blocks...)
	sort.SliceStable(blocks, func(i, j int) bool {
		if blocks[i].Y != blocks[j].Y {
			return blocks[i].Y < blocks[j].Y
		}
		return blocks[i].X < blocks[j].X
	})
	used := map[string]bool{}
	for _, b := range blocks {
		if b.SectionID != "" {
			used[b.SectionID] = true
		}
	}
	for _, s := range rep.Sections {
		if !used[s.ID] {
			continue
		}
		if strings.HasPrefix(s.Dimension, mergedItemPrefix) {
			return nil, fmt.Errorf("%w: a section over a merged dimension cannot be printed yet", ErrInvalid)
		}
		q := s.QueryID
		if q == "" {
			for _, b := range blocks {
				if b.SectionID == s.ID && b.QueryID != "" {
					q = b.QueryID
					break
				}
			}
		}
		if q == "" {
			return nil, fmt.Errorf("%w: the section has no query", ErrInvalid)
		}
		p.sections = append(p.sections, &printSection{id: s.ID, dimension: s.Dimension, queryID: q, sort: s.Sort, pageBreak: s.Break})
	}
	for _, b := range blocks {
		if b.SectionID == "" {
			p.head = append(p.head, b)
		} else if s := p.section(b.SectionID); s != nil {
			s.body = append(s.body, b)
		}
	}
	return p, nil
}

// PrintQueryRef names one run of a stored query that printing needs: the
// query, and the section of the blocks that show it ("" for the blocks above
// the section), because a page filter may apply to one section only.
type PrintQueryRef struct {
	QueryID   string
	SectionID string
}

// Key is the key of the run's result in the map BuildPrint takes.
func (r PrintQueryRef) Key() string { return printResultKey(r.QueryID, r.SectionID) }

func printResultKey(queryID, sectionID string) string {
	if sectionID == "" {
		return queryID
	}
	return queryID + "@" + sectionID
}

// printResult finds the result of a query for blocks of a section: the one run
// for that section, else the one run without a section.
func printResult(results map[string]PrintResult, queryID, sectionID string) (PrintResult, bool) {
	if r, ok := results[printResultKey(queryID, sectionID)]; ok {
		return r, true
	}
	r, ok := results[queryID]
	return r, ok
}

// WithPrintSetup returns the definition with setup as the print object of the
// named tabs, for one export. Nothing is stored.
func WithPrintSetup(definition json.RawMessage, reportIDs []string, setup json.RawMessage) (json.RawMessage, error) {
	if err := validatePrint(setup); err != nil {
		return nil, err
	}
	var d map[string]json.RawMessage
	var reports []map[string]json.RawMessage
	if err := json.Unmarshal(definition, &d); err != nil {
		return nil, fmt.Errorf("%w: document definition: fields have the wrong types", ErrInvalid)
	}
	if err := json.Unmarshal(d["reports"], &reports); err != nil {
		return nil, fmt.Errorf("%w: document definition: fields have the wrong types", ErrInvalid)
	}
	for _, r := range reports {
		var id string
		if json.Unmarshal(r["id"], &id) == nil && slices.Contains(reportIDs, id) {
			r["print"] = setup
		}
	}
	var err error
	if d["reports"], err = json.Marshal(reports); err != nil {
		return nil, err
	}
	return json.Marshal(d)
}

// PrintEmpty reports that the report tab has no block to print, so that it
// would come out as blank paper.
func PrintEmpty(definition json.RawMessage, reportID string) (bool, error) {
	p, err := readPrintPlan(definition, reportID)
	if err != nil {
		return false, err
	}
	return len(p.head)+len(p.sections) == 0, nil
}

// PrintQueryRefs returns the runs of stored queries that printing the report
// needs: the section's and those of the blocks that show data.
func PrintQueryRefs(definition json.RawMessage, reportID string) ([]PrintQueryRef, error) {
	p, err := readPrintPlan(definition, reportID)
	if err != nil {
		return nil, err
	}
	var refs []PrintQueryRef
	seen := map[PrintQueryRef]bool{}
	add := func(id, section string) {
		r := PrintQueryRef{id, section}
		if id != "" && !seen[r] {
			seen[r] = true
			refs = append(refs, r)
		}
	}
	blocks := append([]printBlock(nil), p.head...)
	for _, s := range p.sections {
		add(s.queryID, s.id)
		blocks = append(blocks, s.body...)
	}
	for _, b := range blocks {
		if b.Type != "cell" || b.Kind == "number" {
			add(b.QueryID, b.SectionID)
		}
	}
	return refs, nil
}

// PrintQueryIDs returns the ids of the stored queries that printing the
// report needs, each once.
func PrintQueryIDs(definition json.RawMessage, reportID string) ([]string, error) {
	refs, err := PrintQueryRefs(definition, reportID)
	if err != nil {
		return nil, err
	}
	var ids []string
	seen := map[string]bool{}
	for _, r := range refs {
		if !seen[r.QueryID] {
			seen[r.QueryID] = true
			ids = append(ids, r.QueryID)
		}
	}
	return ids, nil
}

// PrintDocument is a report tab ready for the layout engine: the main
// definition and its rows, and the subreports the main definition names.
type PrintDocument struct {
	// Definition is the engine definition of the whole report and Rows the
	// rows of its dataset: one per value of each section, or one empty row.
	Definition json.RawMessage
	Rows       []map[string]any

	plan    *printPlan
	results map[string]PrintResult
	width   float64 // content width, mm
	page    json.RawMessage
	subs    map[string]printBlock
	parts   map[string]printPart // the rows of a report with several sections
}

// printPart is one value of one section of a report with several.
type printPart struct {
	section string
	value   any
}

// BuildPrint maps the report tab reportID of a document onto engine
// definitions, given the results of the queries PrintQueryIDs names.
func BuildPrint(definition json.RawMessage, reportID string, results map[string]PrintResult) (*PrintDocument, error) {
	p, err := readPrintPlan(definition, reportID)
	if err != nil {
		return nil, err
	}
	pd := &PrintDocument{plan: p, results: results, subs: map[string]printBlock{}}
	size, orient := "A4", "portrait"
	margins := map[string]float64{"top": 15, "right": 15, "bottom": 15, "left": 15}
	if pg := p.setup.Page; pg != nil {
		size, orient = pg.Size, pg.Orientation
		if m := pg.Margins; m != nil {
			for k, v := range map[string]*float64{"top": m.Top, "right": m.Right, "bottom": m.Bottom, "left": m.Left} {
				if v != nil {
					margins[k] = *v
				}
			}
		}
	}
	dims, ok := printPageSizes[size]
	if !ok || (orient != "portrait" && orient != "landscape") {
		return nil, fmt.Errorf("%w: document print needs a supported page size and orientation", ErrInvalid)
	}
	w := dims[0]
	if orient == "landscape" {
		w = dims[1]
	}
	pd.width = w - margins["left"] - margins["right"]
	if pd.width < 40 {
		return nil, fmt.Errorf("%w: the page is too small for its margins", ErrInvalid)
	}
	pd.page, _ = json.Marshal(map[string]any{"size": size, "orientation": orient, "margins": map[string]float64{
		"top": margins["top"], "right": margins["right"], "bottom": margins["bottom"], "left": margins["left"],
	}})

	var bands []map[string]any
	if h := p.setup.Header; h != nil && h.Text != "" {
		bands = append(bands, map[string]any{"id": "page_header", "type": "pageHeader", "height": 8, "elements": []any{
			printText(0, 1, pd.width, 6, h.Text, 9, "left", false, "", "")}})
	}
	footer := "{page} / {pages}"
	if f := p.setup.Footer; f != nil {
		footer = f.Text
	}
	if footer != "" {
		bands = append(bands, map[string]any{"id": "page_footer", "type": "pageFooter", "height": 8, "elements": []any{
			printText(0, 1, pd.width, 6, footer, 8, "centre", false, "#64748b", "")}})
	}
	rows := []map[string]any{{}}
	datasetQuery := ""
	var groups []any
	if len(p.head) > 0 {
		bands = append(bands, map[string]any{"id": "report_header", "type": "reportHeader", "height": 0, "elements": pd.subElements(p.head, "")})
	}
	switch len(p.sections) {
	case 0:
	case 1:
		sec := p.sections[0]
		values, err := sec.values(results)
		if err != nil {
			return nil, err
		}
		rows = rows[:0]
		for _, v := range values {
			rows = append(rows, map[string]any{sec.dimension: v})
		}
		datasetQuery = sec.queryID
		order := sec.sort
		if order == "" {
			order = "asc"
		}
		groups = []any{map[string]any{"name": "section", "field": sec.dimension, "sort": order, "pageBreakBefore": sec.pageBreak}}
		elems := []any{sectionHeading(sec.dimension, pd.width)}
		elems = append(elems, pd.subElements(sec.body, sec.dimension)...)
		bands = append(bands, map[string]any{"id": "section_header", "type": "groupHeader", "group": "section", "height": 9, "elements": elems})
	default:
		var err error
		if rows, err = pd.partRows(results); err != nil {
			return nil, err
		}
		datasetQuery = p.sections[0].queryID
		// The engine breaks pages by group, so an outer group counts the pages
		// that sections asking for breaks start.
		groups = []any{
			map[string]any{"name": "page", "field": "page", "sort": "asc", "pageBreakBefore": true},
			map[string]any{"name": "section", "field": "part", "sort": "asc"},
		}
		elems := []any{sectionHeading("value", pd.width)}
		for _, sec := range p.sections {
			elems = append(elems, pd.subElements(sec.body, "part")...)
		}
		bands = append(bands, map[string]any{"id": "section_header", "type": "groupHeader", "group": "section", "height": 9, "elements": elems})
	}
	pd.Rows = rows
	def := map[string]any{
		"schemaVersion": 1,
		"page":          pd.page,
		"datasets":      []any{pd.dataset(datasetQuery)},
		"groups":        groups,
		"bands":         bands,
	}
	if groups == nil {
		delete(def, "groups")
	}
	pd.Definition, err = json.Marshal(def)
	if err != nil {
		return nil, err
	}
	return pd, nil
}

// values are the distinct values the section repeats over, as they first appear.
func (s *printSection) values(results map[string]PrintResult) ([]any, error) {
	res, ok := printResult(results, s.queryID, s.id)
	if !ok {
		return nil, fmt.Errorf("%w: a query the section needs was not run", ErrInvalid)
	}
	if _, ok := res.column(s.dimension); !ok {
		return nil, fmt.Errorf("%w: the section's dimension %q is not a column of its query", ErrInvalid, s.dimension)
	}
	var out []any
	seen := map[string]bool{}
	for _, r := range res.Rows {
		k := fmt.Sprint(r[s.dimension])
		if !seen[k] {
			seen[k] = true
			out = append(out, r[s.dimension])
		}
	}
	return out, nil
}

// partRows is one row per value of each section, one section after another,
// each in its own order.
func (pd *PrintDocument) partRows(results map[string]PrintResult) ([]map[string]any, error) {
	pd.parts = map[string]printPart{}
	var rows []map[string]any
	page := 0
	for _, s := range pd.plan.sections {
		values, err := s.values(results)
		if err != nil {
			return nil, err
		}
		sort.SliceStable(values, func(i, j int) bool {
			c := compareCells(values[i], values[j])
			if s.sort == "desc" {
				return c > 0
			}
			return c < 0
		})
		for _, v := range values {
			if s.pageBreak && len(rows) > 0 {
				page++
			}
			part := fmt.Sprintf("%06d", len(rows))
			pd.parts[part] = printPart{section: s.id, value: v}
			rows = append(rows, map[string]any{"page": fmt.Sprintf("%06d", page), "part": part, "value": v})
		}
	}
	return rows, nil
}

func sectionHeading(field string, width float64) map[string]any {
	return map[string]any{"type": "field", "field": field, "x": 0, "y": 1, "w": width, "h": 7, "size": 12, "bold": true}
}

var datasetNameChars = regexp.MustCompile(`[^a-z0-9_]`)

// dataset names the stored query that feeds a definition. The engine never
// runs it: the viewer's results are passed in, so the marker holds no query.
func (pd *PrintDocument) dataset(queryID string) map[string]any {
	name := "q_" + datasetNameChars.ReplaceAllString(strings.ToLower(queryID), "_")
	if len(name) > 60 {
		name = name[:60]
	}
	return map[string]any{"name": name, "query": map[string]any{"documentQuery": queryID}}
}

// subElements makes one subreport element per block, linked to the section
// value when there is a section.
func (pd *PrintDocument) subElements(blocks []printBlock, linkField string) []any {
	var out []any
	for _, b := range blocks {
		id := subreportID(b.ID)
		pd.subs[id] = b
		el := map[string]any{"type": "subreport", "reportId": id, "x": 0, "y": 0, "w": pd.width, "h": 0}
		if linkField != "" {
			el["linkField"], el["linkParam"] = linkField, "section"
		}
		out = append(out, el)
	}
	return out
}

// printNamespace derives the stable ids that name blocks as subreports: the
// engine names a subreport by a report id (a UUID), here the block's.
var printNamespace = uuid.MustParse("6f1c1b0e-9a54-5a52-8f0e-4b1f6d1c7a10")

func subreportID(blockID string) string {
	return uuid.NewSHA1(printNamespace, []byte(blockID)).String()
}

// Subreport returns the engine definition and rows of one block, for the
// section value link (nil outside a section). It matches the engine's
// subreport resolver, so a block with nothing to print gives an empty report.
func (pd *PrintDocument) Subreport(id string, link any) (json.RawMessage, []map[string]any, error) {
	b, ok := pd.subs[id]
	if !ok {
		return nil, nil, fmt.Errorf("%w: unknown block", ErrInvalid)
	}
	sec := pd.plan.section(b.SectionID)
	if pd.parts != nil && sec != nil {
		// Every block is placed under every heading; only its own section's show.
		part := pd.parts[fmt.Sprint(link)]
		if part.section != sec.id {
			def, err := json.Marshal(map[string]any{
				"schemaVersion": 1, "page": pd.page, "datasets": []any{pd.dataset(b.QueryID)}, "bands": []any{},
			})
			return def, nil, err
		}
		link = part.value
	}
	var res PrintResult
	if b.QueryID != "" {
		res, _ = printResult(pd.results, b.QueryID, b.SectionID)
	}
	rows := res.Rows
	if sec != nil {
		if _, has := res.column(sec.dimension); has {
			want := fmt.Sprint(link)
			var kept []map[string]any
			for _, r := range rows {
				if fmt.Sprint(r[sec.dimension]) == want {
					kept = append(kept, r)
				}
			}
			rows = kept
		}
	}
	rows = shapeRows(res, rows, b)
	if b.Type != "cell" && (b.Type != "table" || b.Kind != "cross") {
		rows = styledRows(rows, res.Columns, b.blockFormat().Conditional)
	}
	bands, notes := pd.blockBands(b, res, rows)
	if b.Type == "table" && (b.Kind == "horizontal" || b.Kind == "form") && unfinishedNote(b) == "" {
		records := maxPrintHorizontalRecords
		if b.Kind == "form" {
			records = maxPrintFormRecords
		}
		width, left := pd.blockBox(b)
		bands, rows, notes = transposedBands(res, rows, b.slot("fields"), records, left, width, pd.width, b.blockFormat())
	}
	if b.Type == "table" && b.Kind == "cross" {
		width, left := pd.blockBox(b)
		if cp, ok := crossPrintOf(b, res, rows, left, width, pd.width); ok {
			rows, bands, notes = cp.rows, cp.bands, nil
		}
	}
	// The engine allows one reportFooter: the notes and the space below the block share it.
	footer := []any{}
	y := 0.0
	for _, n := range notes {
		footer = append(footer, printText(0, y, pd.width, 4, n, 7, "left", true, "#64748b", ""))
		y += 4
	}
	bands = append(bands, map[string]any{"id": "spacer", "type": "reportFooter", "height": y + 3, "elements": footer})
	def, err := json.Marshal(map[string]any{
		"schemaVersion": 1,
		"page":          pd.page,
		"datasets":      []any{pd.dataset(b.QueryID)},
		"bands":         bands,
	})
	return def, rows, err
}

// shapeRows applies the block's ranking and then its sorts.
func shapeRows(res PrintResult, rows []map[string]any, b printBlock) []map[string]any {
	out, left := rankRows(res, rows, b)
	if len(b.Sorts) > 0 {
		sort.SliceStable(out, func(i, j int) bool {
			for _, s := range b.Sorts {
				c := compareCells(out[i][s.Field], out[j][s.Field])
				if c == 0 {
					continue
				}
				if s.Dir == "desc" {
					return c > 0
				}
				return c < 0
			}
			return false
		})
	}
	// Others stays last, whatever the sorts say.
	if len(left) > 0 {
		out = append(out, othersRows(res, left, b)...)
	}
	return out
}

// rankRows keeps the top or bottom N groups of the block's ranking by the sum
// of its measure, or every group from its smallest value up; single rows are
// ranked when the ranking says so or there is nothing to group by. The best
// comes first; a group keeps all its rows. left is what Others gathers. It
// matches applyRanking in the web app.
func rankRows(res PrintResult, rows []map[string]any, b printBlock) (kept, left []map[string]any) {
	r := b.Ranking
	if r == nil || (r.Order == "atLeast" && r.Min == nil) || (r.Order != "atLeast" && r.N < 1) {
		return append([]map[string]any(nil), rows...), nil
	}
	if _, ok := res.column(r.Measure); !ok {
		return append([]map[string]any(nil), rows...), nil
	}
	var keys []string
	if r.By != "rows" {
		keys = rankGroups(res, b, r.Measure)
	}
	type group struct {
		sum    float64
		valued bool
		rows   []map[string]any
	}
	var groups []*group
	index := map[string]*group{}
	for i, row := range rows {
		key := rowKey(i, row, keys)
		g := index[key]
		if g == nil {
			g = &group{}
			index[key] = g
			groups = append(groups, g)
		}
		g.rows = append(g.rows, row)
		if v, ok := cellFloat(row[r.Measure]); ok {
			g.sum, g.valued = g.sum+v, true
		}
	}
	atLeast := r.Order == "atLeast"
	groups = slices.DeleteFunc(groups, func(g *group) bool { return !g.valued || (atLeast && g.sum < *r.Min) })
	sign := -1
	if r.Order == "bottom" {
		sign = 1
	}
	slices.SortStableFunc(groups, func(x, y *group) int { return sign * cmp.Compare(x.sum, y.sum) })
	n := len(groups)
	if !atLeast {
		n = min(n, r.N)
	}
	inKept := map[*group]bool{}
	for _, g := range groups[:n] {
		inKept[g] = true
		kept = append(kept, g.rows...)
	}
	if !r.Others {
		return kept, nil
	}
	for i, row := range rows {
		if !inKept[index[rowKey(i, row, keys)]] {
			left = append(left, row)
		}
	}
	return kept, left
}

// rowKey names the group of a row; without keys every row is its own.
func rowKey(i int, row map[string]any, keys []string) string {
	if len(keys) == 0 {
		return strconv.Itoa(i)
	}
	parts := make([]any, len(keys))
	for k, name := range keys {
		parts[k] = row[name]
	}
	return fmt.Sprintf("%#v", parts)
}

// othersLabel names what a ranking left out.
const othersLabel = "Others"

// othersRows is one row of Others per value of the other dimensions the block
// shows: the ranked fields hold its label and measures are combined as their
// column says; what cannot be combined is left empty.
func othersRows(res PrintResult, left []map[string]any, b printBlock) []map[string]any {
	named := rankGroups(res, b, b.Ranking.Measure)
	if len(named) == 0 {
		return nil
	}
	var split []string
	switch {
	case b.Type == "chart":
		split = b.slot("series")
	case b.Kind == "cross":
		split = b.slot("columns")
	}
	split = slices.DeleteFunc(split, func(s string) bool { return slices.Contains(named, s) })
	var order []string
	buckets := map[string][]map[string]any{}
	for i, row := range left {
		key := ""
		if len(split) > 0 {
			key = rowKey(i, row, split)
		}
		if _, ok := buckets[key]; !ok {
			order = append(order, key)
		}
		buckets[key] = append(buckets[key], row)
	}
	var out []map[string]any
	for _, key := range order {
		bucket := buckets[key]
		row := map[string]any{}
		for _, c := range res.Columns {
			switch {
			case slices.Contains(named, c.Name):
				row[c.Name] = othersLabel
			case slices.Contains(split, c.Name):
				row[c.Name] = bucket[0][c.Name]
			case isMeasureColumn(c) && c.Combine != "none":
				row[c.Name] = combine(c, bucket)
			}
		}
		out = append(out, row)
	}
	return out
}

// combine adds up a column over rows, or takes its smallest or largest value
// as the column says; nil without any value.
func combine(c PrintColumn, rows []map[string]any) any {
	var out float64
	found := false
	for _, row := range rows {
		v, ok := cellFloat(row[c.Name])
		if !ok {
			continue
		}
		switch {
		case !found:
			out = v
		case c.Combine == "min":
			out = min(out, v)
		case c.Combine == "max":
			out = max(out, v)
		default:
			out += v
		}
		found = true
	}
	if !found {
		return nil
	}
	return out
}

// rankGroups is the columns whose values make one ranked group: a chart's
// categories, a cross table's rows, and the dimensions a table shows.
func rankGroups(res PrintResult, b printBlock, measure string) []string {
	var items []string
	table := false
	switch {
	case b.Type == "chart":
		if items = b.slot("category"); len(items) == 0 {
			items = b.slot("series")
		}
	case b.Type == "table" && b.Kind == "cross":
		if items = b.slot("rows"); len(items) == 0 {
			items = b.slot("columns")
		}
	case b.Type == "table":
		items, table = b.slot("fields"), true
	}
	var out []string
	for _, name := range items {
		col, ok := res.column(name)
		if !ok || name == measure || (table && isMeasureColumn(col)) {
			continue
		}
		out = append(out, name)
	}
	return out
}

// idLikeColumn and isMeasureColumn follow the web app's isMeasure for columns
// that carry no role: numbers are measures unless they are named like keys.
var idLikeColumn = regexp.MustCompile(`(^id$|_id$|Id$|^code$|_code$|^zip|postal)`)

func isMeasureColumn(c PrintColumn) bool {
	switch c.Type {
	case "integer", "decimal", "float":
		return !idLikeColumn.MatchString(c.Name)
	}
	return false
}

func compareCells(a, b any) int {
	fa, oka := cellFloat(a)
	fb, okb := cellFloat(b)
	if oka && okb {
		switch {
		case fa < fb:
			return -1
		case fa > fb:
			return 1
		}
		return 0
	}
	return strings.Compare(fmt.Sprint(a), fmt.Sprint(b))
}

func cellFloat(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case int:
		return float64(x), true
	case int32:
		return float64(x), true
	case int64:
		return float64(x), true
	case json.Number:
		f, err := x.Float64()
		return f, err == nil
	case string:
		f, err := strconv.ParseFloat(x, 64)
		return f, err == nil
	}
	return 0, false
}

// plainItems keeps the items that are columns of the block's own query and
// counts the others (merged dimensions, other queries, variables), which are
// computed in the browser and not printed.
func plainItems(items []string) (plain []string, skipped int) {
	for _, it := range items {
		if strings.HasPrefix(it, mergedItemPrefix) || strings.HasPrefix(it, "q:") || strings.HasPrefix(it, "v:") {
			skipped++
			continue
		}
		plain = append(plain, it)
	}
	return plain, skipped
}

const (
	printRowH  = 6.0
	printHeadH = 7.0
	pxToMM     = 25.4 / 96
)

// blockBox is the width and left edge in mm of a block on the page.
func (pd *PrintDocument) blockBox(b printBlock) (width, left float64) {
	width = pd.width
	if b.W > 0 {
		width = min(pd.width, max(b.W*pxToMM, 20))
		left = min(max(b.X*pxToMM, 0), pd.width-width)
	}
	return width, left
}

// blockBands makes the bands of the subreport of a block and the notes to
// print below it.
func (pd *PrintDocument) blockBands(b printBlock, res PrintResult, rows []map[string]any) ([]map[string]any, []string) {
	width, left := pd.blockBox(b)
	if note := unfinishedNote(b); note != "" {
		return nil, []string{note}
	}
	switch b.Type {
	case "cell":
		return pd.cellBands(b, res, left, width, b.blockFormat())
	case "chart":
		if bands, ok := chartBands(b, res, rows, left, width); ok {
			return bands, nil
		}
		items := append(append(b.slot("category"), b.slot("series")...), b.slot("values")...)
		bands, notes := tableBands(res, rows, items, left, width, b.blockFormat())
		return bands, append([]string{fmt.Sprintf("This %s chart is printed as a table.", b.Kind)}, notes...)
	default: // table
		var items []string
		if b.Kind == "cross" {
			items = append(append(b.slot("rows"), b.slot("columns")...), b.slot("values")...)
		} else {
			items = b.slot("fields")
		}
		bands, notes := tableBands(res, rows, items, left, width, b.blockFormat())
		if b.Kind != "vertical" {
			notes = append([]string{fmt.Sprintf("This %s table is printed as a list.", b.Kind)}, notes...)
		}
		return bands, notes
	}
}

// unfinishedNote says what a block still lacks before it can show anything, so
// that it does not print as unexplained blank space. It is empty for a block
// with enough data, and for text cells.
func unfinishedNote(b printBlock) string {
	var what string
	switch {
	case b.Type == "table":
		what = "table"
	case b.Type == "chart":
		what = "chart"
	case b.Type == "cell" && b.Kind == "number" && b.Formula == "" && b.Text == "":
		what = "number"
	default:
		return ""
	}
	if len(b.Assignment) == 0 {
		return fmt.Sprintf("This %s is empty: no data has been chosen for it.", what)
	}
	return ""
}

func (pd *PrintDocument) cellBands(b printBlock, res PrintResult, left, width float64, bf blockFormat) ([]map[string]any, []string) {
	switch b.Kind {
	case "number":
		vals, skipped := plainItems(b.slot("values"))
		if len(vals) == 0 || skipped > 0 {
			return nil, []string{"This number is not printed: it is not a column of the query."}
		}
		col, ok := res.column(vals[0])
		if !ok {
			return nil, []string{"This number is not printed: the query has no such column."}
		}
		el := map[string]any{"type": "summary", "fn": "sum", "field": col.Name, "scope": "report", "x": left, "y": 0, "w": width, "h": printRowH + 2, "size": 14, "bold": true}
		if p := modelPattern(col.Format); p != "" {
			el["format"] = p
		} else {
			el["format"] = bf.Format[col.Name].defaultPattern("#,##0.##")
		}
		// The block's own number format wins over the model's.
		if p := bf.Format[col.Name].printPattern(); p != "" {
			el["format"] = p
		}
		if a := bf.ColumnStyle[col.Name].Align; a != "" {
			el["align"] = a
		}
		// Rules colour the value: the total is a one-row result of its own.
		total := 0.0
		for _, r := range res.Rows {
			n, _ := cellFloat(r[col.Name])
			total += n
		}
		if st := cellStyler(bf.Conditional, resultValues([]map[string]any{{col.Name: total}}))(0, col.Name); st != nil {
			el["style"] = st
		}
		return []map[string]any{{"id": "value", "type": "reportHeader", "height": printRowH + 2, "elements": []any{el}}}, nil
	default:
		text := b.Formula
		if text == "" {
			text = b.Text
		}
		if text == "" {
			return nil, nil
		}
		return []map[string]any{{"id": "text", "type": "reportHeader", "height": printRowH, "elements": []any{
			printText(left, 0, width, printRowH, text, 10, "left", false, "", "")}}}, nil
	}
}

// printColumns is the columns named by items that print, and a note on any
// that cannot.
func printColumns(res PrintResult, items []string, bf blockFormat) ([]PrintColumn, []string) {
	plain, skipped := plainItems(items)
	var cols []PrintColumn
	for _, name := range plain {
		if bf.ColumnStyle[name].Hidden {
			continue
		}
		if c, ok := res.column(name); ok {
			cols = append(cols, c)
		} else {
			skipped++
		}
	}
	var notes []string
	if skipped > 0 {
		notes = append(notes, fmt.Sprintf("%d column(s) are not printed: merged dimensions, other queries and variables are only shown on screen.", skipped))
	}
	return cols, notes
}

// columnPattern is the number pattern of a numeric column: the block's own,
// else the model's, else one for its type.
func columnPattern(c PrintColumn, bf blockFormat) string {
	if p := bf.Format[c.Name].printPattern(); p != "" {
		return p
	}
	if p := modelPattern(c.Format); p != "" {
		return p
	}
	pattern := "#,##0.##"
	if c.Type == "integer" {
		pattern = "#,##0"
	}
	return bf.Format[c.Name].defaultPattern(pattern)
}

// tableBands is a list of the columns named by items: titles, then a row per
// result row.
func tableBands(res PrintResult, rows []map[string]any, items []string, left, width float64, bf blockFormat) ([]map[string]any, []string) {
	cols, notes := printColumns(res, items, bf)
	if len(cols) == 0 {
		return nil, notes
	}
	lefts, widths := columnBoxes(cols, left, width, bf)
	rowH, headH := printHeight(bf.RowHeight, printRowH), printHeight(bf.HeaderHeight, printHeadH)
	size := 9.0
	if len(cols) > 8 {
		size = 7
	}
	var head, detail []any
	for i, c := range cols {
		x, cw := lefts[i], widths[i]
		align := "left"
		el := map[string]any{"styleField": styleKeyPrefix + c.Name, "type": "field", "field": c.Name, "x": x, "y": 0, "w": cw, "h": rowH, "size": size, "border": "b", "borderColour": "#e2e8f0"}
		if numericType(c.Type) {
			align = "right"
			el["format"] = columnPattern(c, bf)
		}
		if a := bf.ColumnStyle[c.Name].Align; a != "" {
			align = a
		}
		if bf.ColumnStyle[c.Name].Bold {
			el["bold"] = true
		}
		el["align"] = align
		detail = append(detail, el)
		label := c.Label
		if label == "" {
			label = c.Name
		}
		h := printText(x, 0, cw, headH, label, size, align, true, "", "#f1f5f9")
		h["border"], h["borderColour"] = "b", "#94a3b8"
		head = append(head, h)
	}
	bands := []map[string]any{{"id": "titles", "type": "reportHeader", "height": headH, "elements": head, "repeatOnPage": true}}
	if len(rows) > 0 {
		bands = append(bands, map[string]any{"id": "rows", "type": "detail", "height": rowH, "elements": detail})
	}
	return bands, notes
}

// defaultColumnPx is the width of a column that has none when others have one,
// as in the browser.
const defaultColumnPx = 120

// columnBoxes places the columns of a table across the block. They share its
// width evenly unless a column has been resized: then the columns keep their
// widths, scaled down when together they are wider than the block.
func columnBoxes(cols []PrintColumn, left, width float64, bf blockFormat) (lefts, widths []float64) {
	resized := false
	total := 0.0
	widths = make([]float64, len(cols))
	for i, c := range cols {
		px := float64(defaultColumnPx)
		if w := bf.ColumnStyle[c.Name].Width; w != nil && *w > 0 {
			px, resized = float64(*w), true
		}
		widths[i] = px * pxToMM
		total += widths[i]
	}
	lefts = make([]float64, len(cols))
	x := left
	for i := range widths {
		switch {
		case !resized:
			widths[i] = width / float64(len(cols))
		case total > width:
			widths[i] *= width / total
		}
		lefts[i] = x
		x += widths[i]
	}
	return lefts, widths
}

// printHeight is the height in mm of a table row: the one it was resized to,
// no lower than the text needs.
func printHeight(px *int, fallback float64) float64 {
	if px == nil {
		return fallback
	}
	return max(float64(*px)*pxToMM, 4.5)
}

// modelPattern turns the format a semantic model gives a field into a number
// pattern of the print engine. Models name formats by keyword (currency,
// percent, ...) as well as by pattern; a keyword the engine cannot read as a
// pattern would print the raw number, so it is mapped, and anything without a
// digit placeholder is ignored.
func modelPattern(f string) string {
	switch strings.ToLower(strings.TrimSpace(f)) {
	case "":
		return ""
	case "currency", "money":
		return "#,##0.00"
	case "percent", "percentage", "pct":
		return "0.0%"
	case "integer", "int", "number", "decimal", "float", "compact":
		return "#,##0.##"
	}
	if strings.ContainsAny(f, "0#") {
		return f
	}
	return ""
}

func numericType(t string) bool { return t == "integer" || t == "decimal" || t == "float" }

func printText(x, y, w, h float64, text string, size float64, align string, bold bool, colour, fill string) map[string]any {
	el := map[string]any{"type": "text", "text": text, "x": x, "y": y, "w": w, "h": h, "size": size, "align": align}
	if bold {
		el["bold"] = true
	}
	if colour != "" {
		el["colour"] = colour
	}
	if fill != "" {
		el["fill"] = fill
	}
	return el
}

// BlockQuery says which report tab a block of a document is on, which section
// of it (empty for none) and which stored query it shows.
func BlockQuery(definition json.RawMessage, blockID string) (reportID, sectionID, queryID string, err error) {
	var d struct {
		Reports []printReport `json:"reports"`
	}
	if err := json.Unmarshal(definition, &d); err != nil {
		return "", "", "", fmt.Errorf("%w: document definition: fields have the wrong types", ErrInvalid)
	}
	for _, r := range d.Reports {
		for _, b := range r.Blocks {
			if b.ID == blockID && b.QueryID != "" {
				return r.ID, b.SectionID, b.QueryID, nil
			}
		}
	}
	return "", "", "", fmt.Errorf("%w: the document has no such table or chart", ErrNotFound)
}
