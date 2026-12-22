// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package layout

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/AxelBroberg/kpivia/internal/platform/numfmt"
	"github.com/AxelBroberg/kpivia/internal/report/expr"
)

// Limits that bound the work of one layout run.
const (
	MaxPages = 5000
	MaxRows  = 1_000_000
	// MaxSubreports bounds the subreport runs of one report.
	MaxSubreports = 1000
)

// ErrTooLarge is returned when a report would exceed MaxPages or MaxRows.
var ErrTooLarge = errors.New("report: result is too large to lay out")

// ErrInvalid is returned for a definition that cannot be laid out.
var ErrInvalid = errors.New("report: invalid definition")

// Row is one row of the main dataset keyed by column name.
type Row map[string]any

// Kind says what a Item draws.
type Kind string

// Item kinds.
const (
	KindText Kind = "text"
	KindLine Kind = "line"
	KindBox  Kind = "box"
	// KindWedge is a pie slice (or a donut segment when Inner > 0) inside the
	// W x H box: it spans Start to End degrees clockwise from 12 o'clock.
	KindWedge Kind = "wedge"
)

// Item is a positioned primitive on a page.
type Item struct {
	Kind   Kind    `json:"kind"`
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	W      float64 `json:"w"`
	H      float64 `json:"h"`
	Text   string  `json:"text,omitempty"`
	Align  string  `json:"align,omitempty"`
	Bold   bool    `json:"bold,omitempty"`
	Size   float64 `json:"size,omitempty"`
	Italic bool    `json:"italic,omitempty"`
	// Font is sans (default), serif or mono.
	Font string `json:"font,omitempty"`
	// Colour and Fill are "#rrggbb"; Border is a subset of "ltrb" and
	// BorderColour is "#rrggbb" (default black).
	Colour       string  `json:"colour,omitempty"`
	Fill         string  `json:"fill,omitempty"`
	Border       string  `json:"border,omitempty"`
	BorderColour string  `json:"borderColour,omitempty"`
	BorderWidth  float64 `json:"borderWidth,omitempty"`
	// Start, End (degrees) and Inner (0..1, share of the radius left empty)
	// describe a wedge.
	Start       float64 `json:"start,omitempty"`
	End         float64 `json:"end,omitempty"`
	Inner       float64 `json:"inner,omitempty"`
	pageNumbers bool
	// Icon is the status a text shows before itself: good, warning, serious or
	// critical.
	Icon string `json:"icon,omitempty"`
}

// Page is one laid-out page. Width and Height include the margins.
type Page struct {
	Number int     `json:"number"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
	Items  []Item  `json:"items"`
}

// CellStyle is how one cell looks after conditional formatting. Non-empty
// colours replace the element's own.
type CellStyle struct {
	Fill   string `json:"fill"`
	Colour string `json:"colour"`
	// Icon is the status shown before the text: see Item.Icon.
	Icon string   `json:"icon"`
	Bar  *CellBar `json:"bar"`
}

// CellBar is a data bar behind the text of a cell, from and to in [0, 1] of its
// width.
type CellBar struct {
	From   float64 `json:"from"`
	To     float64 `json:"to"`
	Colour string  `json:"colour"`
}

// barOpacity is how strongly a data bar covers the cell's own colour.
const barOpacity = 0.28

type element struct {
	Type     string  `json:"type"`
	X        float64 `json:"x"`
	Y        float64 `json:"y"`
	W        float64 `json:"w"`
	H        float64 `json:"h"`
	Text     string  `json:"text"`
	Field    string  `json:"field"`
	Fn       string  `json:"fn"`
	Scope    string  `json:"scope"`
	Decimals *int    `json:"decimals"`
	// Format is an Excel-style number pattern such as "#,##0.00" or
	// "0.0%"; it wins over Decimals and follows the viewer's region.
	Format string  `json:"format"`
	Align  string  `json:"align"`
	Bold   bool    `json:"bold"`
	Size   float64 `json:"size"`
	Italic bool    `json:"italic"`
	Font   string  `json:"font"`
	Colour string  `json:"colour"`
	Fill   string  `json:"fill"`
	Border string  `json:"border"`
	// BorderColour and BorderWidth (mm) style the border.
	BorderColour string  `json:"borderColour"`
	BorderWidth  float64 `json:"borderWidth"`
	// Style colours the element's cell; StyleField names the row value that
	// does, which only a *CellStyle set in Go can be.
	Style      *CellStyle `json:"style"`
	StyleField string     `json:"styleField"`
	// Wedge: see Item.
	Start float64 `json:"start"`
	End   float64 `json:"end"`
	Inner float64 `json:"inner"`
	// Rules restyle the element when their condition holds; the first
	// matching rule wins.
	Rules     []styleRule `json:"rules"`
	Expr      string      `json:"expr"`
	VisibleIf string      `json:"visibleIf"`
	// Subreport: the report to embed, the field of this row whose value is
	// passed to the subreport's parameter LinkParam.
	ReportID  string `json:"reportId"`
	LinkField string `json:"linkField"`
	LinkParam string `json:"linkParam"`
}

// styleRule is a conditional style: when the expression is true the
// non-empty style fields replace the element's own.
type styleRule struct {
	If     string `json:"if"`
	Colour string `json:"colour"`
	Fill   string `json:"fill"`
	Bold   *bool  `json:"bold"`
	Italic *bool  `json:"italic"`
	// Border adds sides (a subset of "ltrb") to the element's own border;
	// BorderColour replaces its colour.
	Border       string `json:"border"`
	BorderColour string `json:"borderColour"`
}

type band struct {
	ID        string  `json:"id"`
	Type      string  `json:"type"`
	Group     string  `json:"group"`
	Height    float64 `json:"height"`
	VisibleIf string  `json:"visibleIf"`
	// RepeatOnPage draws a subreport's band again at the top of every page its
	// later bands continue on, for column titles.
	RepeatOnPage bool              `json:"repeatOnPage"`
	Raw          []json.RawMessage `json:"elements"`
	elements     []element
}

type group struct {
	Name            string `json:"name"`
	Field           string `json:"field"`
	Sort            string `json:"sort"`
	PageBreakBefore bool   `json:"pageBreakBefore"`
	PageBreakAfter  bool   `json:"pageBreakAfter"`
	RepeatHeader    bool   `json:"repeatHeader"`
}

type definition struct {
	Page struct {
		Size        string `json:"size"`
		Orientation string `json:"orientation"`
		Margins     struct {
			Top, Right, Bottom, Left *float64
		} `json:"margins"`
	} `json:"page"`
	Groups []group `json:"groups"`
	Bands  []band  `json:"bands"`
}

var pageSizes = map[string][2]float64{
	"A3": {297, 420}, "A4": {210, 297}, "A5": {148, 210}, "Letter": {215.9, 279.4}, "Legal": {215.9, 355.6},
}

type scope struct {
	row  Row
	rows []Row // rows of the nearest enclosing group
	gpos int   // index of the current row within rows
	pos  int   // index of the current row within the whole sorted report
}

type engine struct {
	def       definition
	all       []Row // all rows, sorted by the group fields
	params    map[string]any
	region    string
	exprs     map[string]*expr.Expr
	pages     []*Page
	cur       *Page
	y         float64 // next free y within the page, absolute
	top, bot  float64 // content area bounds, absolute
	width     float64
	left      float64
	headers   map[string]band // by type
	detail    *band
	groupHead map[string]band
	groupFoot map[string]band
	repeat    []activeHeader
	err       error

	sub      SubreportFunc
	subCalls *int
	subCache map[string][]block
	// block mode lays a subreport out as bands of unknown page position.
	block  bool
	blocks []block
}

// block is one laid-out band of a subreport: its height and items, with Y
// relative to the top of the band.
type block struct {
	h      float64
	items  []Item
	repeat bool
}

// SubReport is a subreport ready to lay out: its definition, the rows of its
// dataset and its parameter values.
type SubReport struct {
	Def    json.RawMessage
	Rows   []Row
	Params map[string]any
}

// SubreportFunc loads and runs the subreport reportID with the parameter
// linkParam set to link (linkParam is empty for an unlinked subreport). It
// runs as the viewer, so a subreport the viewer may not open fails.
type SubreportFunc func(reportID, linkParam string, link any) (SubReport, error)

type activeHeader struct {
	b band
	s scope
}

// Layout lays out a definition (the JSON stored by the report content kind)
// over the rows of its main dataset. Rows must already be ordered by the
// caller only if there are no groups: with groups, Layout sorts them stably
// by the group fields.
func Layout(def json.RawMessage, rows []Row) ([]Page, error) {
	return With(def, rows, nil)
}

// With is Layout with the values of the report parameters, which
// expressions read as @name.
func With(def json.RawMessage, rows []Row, params map[string]any) ([]Page, error) {
	return WithSub(def, rows, params, nil)
}

// WithSub is With plus a resolver for subreport elements. Subreports do not
// nest: a subreport's own subreport elements are left out.
func WithSub(def json.RawMessage, rows []Row, params map[string]any, sub SubreportFunc) ([]Page, error) {
	return WithRegion(def, rows, params, sub, "")
}

// WithRegion is WithSub for a viewer with a format region (for example
// "sv-SE"): number patterns use that region's separators. The empty region
// is en-US.
func WithRegion(def json.RawMessage, rows []Row, params map[string]any, sub SubreportFunc, region string) ([]Page, error) {
	e, size, err := build(def, rows, params, sub)
	if err != nil {
		return nil, err
	}
	e.region = region
	return e.run(size)
}

func build(def json.RawMessage, rows []Row, params map[string]any, sub SubreportFunc) (*engine, [2]float64, error) {
	var d definition
	if err := json.Unmarshal(def, &d); err != nil {
		return nil, [2]float64{}, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	size, ok := pageSizes[d.Page.Size]
	if !ok {
		return nil, size, fmt.Errorf("%w: unknown page size", ErrInvalid)
	}
	if d.Page.Orientation == "landscape" {
		size[0], size[1] = size[1], size[0]
	}
	if len(rows) > MaxRows {
		return nil, size, ErrTooLarge
	}
	calls := 0
	e := &engine{def: d, all: rows, params: params, sub: sub, subCalls: &calls, subCache: map[string][]block{}, exprs: map[string]*expr.Expr{}, headers: map[string]band{}, groupHead: map[string]band{}, groupFoot: map[string]band{}}
	for i := range d.Bands {
		b := d.Bands[i]
		for _, raw := range b.Raw {
			var el element
			if err := json.Unmarshal(raw, &el); err != nil {
				return nil, size, fmt.Errorf("%w: band %s has an element with the wrong types", ErrInvalid, b.ID)
			}
			b.elements = append(b.elements, el)
		}
		switch b.Type {
		case "detail":
			bb := b
			e.detail = &bb
		case "groupHeader":
			e.groupHead[b.Group] = b
		case "groupFooter":
			e.groupFoot[b.Group] = b
		default:
			e.headers[b.Type] = b
		}
	}
	m := func(p *float64) float64 {
		if p == nil {
			return 15
		}
		return *p
	}
	e.left = m(d.Page.Margins.Left)
	e.width = size[0] - e.left - m(d.Page.Margins.Right)
	e.top = m(d.Page.Margins.Top)
	e.bot = size[1] - m(d.Page.Margins.Bottom)
	if e.width <= 0 || e.bot-e.top <= e.headers["pageHeader"].Height+e.headers["pageFooter"].Height {
		return nil, size, fmt.Errorf("%w: the page is too small for its margins and page bands", ErrInvalid)
	}
	return e, size, nil
}

func (e *engine) run(size [2]float64) ([]Page, error) {
	sorted := e.sorted()
	e.all = sorted
	e.newPage(size)
	if b, ok := e.headers["reportHeader"]; ok {
		e.place(b, e.reportScope(0), size, 0)
	}
	e.emitGroup(sorted, 0, 0, size)
	if b, ok := e.headers["reportFooter"]; ok && e.err == nil {
		e.place(b, e.reportScope(len(sorted)-1), size, 0)
	}
	if e.err != nil {
		return nil, e.err
	}
	return e.finish(), nil
}

// reportScope is the scope of report-level bands: the row at pos and the
// whole report as its group.
func (e *engine) reportScope(pos int) scope {
	pos = max(pos, 0)
	var row Row
	if pos < len(e.all) {
		row = e.all[pos]
	}
	return scope{row: row, rows: e.all, gpos: pos, pos: pos}
}

func (e *engine) sorted() []Row {
	if len(e.def.Groups) == 0 {
		return e.all
	}
	out := append([]Row(nil), e.all...)
	sort.SliceStable(out, func(i, j int) bool {
		for _, g := range e.def.Groups {
			c := compare(out[i][g.Field], out[j][g.Field])
			if c == 0 {
				continue
			}
			if g.Sort == "desc" {
				return c > 0
			}
			return c < 0
		}
		return false
	})
	return out
}

func compare(a, b any) int {
	fa, oka := toFloat(a)
	fb, okb := toFloat(b)
	if oka && okb {
		switch {
		case fa < fb:
			return -1
		case fa > fb:
			return 1
		}
		return 0
	}
	return strings.Compare(str(a), str(b))
}

func (e *engine) newPage(size [2]float64) {
	if len(e.pages) >= MaxPages {
		e.err = ErrTooLarge
		return
	}
	p := &Page{Number: len(e.pages) + 1, Width: size[0], Height: size[1]}
	e.pages = append(e.pages, p)
	e.cur = p
	e.y = e.top
	if e.block {
		return
	}
	if b, ok := e.headers["pageHeader"]; ok {
		e.draw(b, scope{rows: e.all}, e.y)
		e.y += b.Height
	}
}

// room is the free height left for body bands on the current page.
func (e *engine) room() float64 {
	return e.bot - e.headers["pageFooter"].Height - e.y
}

// place puts a body band on the page, starting a new page when it does not
// fit. need is extra height that must stay with it (keep with next).
func (e *engine) place(b band, s scope, size [2]float64, need float64) {
	if e.err != nil {
		return
	}
	if b.VisibleIf != "" && !e.visible(b.VisibleIf, s) {
		return
	}
	if e.block {
		before := len(e.cur.Items)
		e.draw(b, s, 0)
		items := append([]Item(nil), e.cur.Items[before:]...)
		e.cur.Items = e.cur.Items[:before]
		e.blocks = append(e.blocks, block{h: b.Height, items: items, repeat: b.RepeatOnPage})
		return
	}
	if b.Height+need > e.room()+1e-9 && e.y > e.top+e.headers["pageHeader"].Height+1e-9 {
		e.breakPage(size)
		if e.err != nil {
			return
		}
	}
	e.draw(b, s, e.y)
	e.y += b.Height
	e.subreports(b, s, size)
}

// subreports lays out the subreport elements of b, which was just placed, as
// further bands below it.
func (e *engine) subreports(b band, s scope, size [2]float64) {
	for _, el := range b.elements {
		if el.Type != "subreport" || e.err != nil || e.sub == nil {
			continue
		}
		if el.VisibleIf != "" && !e.visible(el.VisibleIf, s) {
			continue
		}
		e.placeBlocks(e.childBlocks(el, s), size)
	}
}

// placeBlocks puts the bands of a subreport on the page, breaking pages
// between them and repeating the title bands on each new page.
func (e *engine) placeBlocks(blocks []block, size [2]float64) {
	var titles []block
	draw := func(b block) {
		for _, it := range b.items {
			it.Y += e.y
			e.cur.Items = append(e.cur.Items, it)
		}
		e.y += b.h
	}
	for i, blk := range blocks {
		need := blk.h
		// Titles stay with the first band below them.
		if blk.repeat && len(titles) == 0 {
			for _, next := range blocks[i+1:] {
				need += next.h
				if !next.repeat {
					break
				}
			}
		}
		if need > e.room()+1e-9 && e.y > e.top+e.headers["pageHeader"].Height+1e-9 {
			e.breakPage(size)
			if e.err != nil {
				return
			}
			if !blk.repeat {
				for _, t := range titles {
					draw(t)
				}
			}
		}
		if blk.repeat {
			titles = append(titles, blk)
		}
		draw(blk)
	}
}

// childBlocks runs the subreport of el for the row in s and lays it out as
// bands. Results are cached by report and link value.
func (e *engine) childBlocks(el element, s scope) []block {
	var link any
	if el.LinkField != "" {
		link = s.row[el.LinkField]
	}
	key := el.ReportID + "\x00" + el.LinkParam + "\x00" + str(link)
	if blocks, ok := e.subCache[key]; ok {
		return blocks
	}
	if *e.subCalls >= MaxSubreports {
		e.err = ErrTooLarge
		return nil
	}
	*e.subCalls++
	sr, err := e.sub(el.ReportID, el.LinkParam, link)
	if err != nil {
		e.err = err
		return nil
	}
	c, _, err := build(sr.Def, sr.Rows, sr.Params, nil)
	if err != nil {
		e.err = err
		return nil
	}
	c.block, c.left, c.width, c.top, c.bot, c.region = true, e.left, e.width, 0, 0, e.region
	c.newPage([2]float64{})
	if b, ok := c.headers["reportHeader"]; ok {
		c.place(b, c.reportScope(0), [2]float64{}, 0)
	}
	c.all = c.sorted()
	c.emitGroup(c.all, 0, 0, [2]float64{})
	if b, ok := c.headers["reportFooter"]; ok && c.err == nil {
		c.place(b, c.reportScope(len(c.all)-1), [2]float64{}, 0)
	}
	if c.err != nil {
		e.err = c.err
		return nil
	}
	e.subCache[key] = c.blocks
	return c.blocks
}

func (e *engine) breakPage(size [2]float64) {
	if e.block {
		return
	}
	e.newPage(size)
	if e.err != nil {
		return
	}
	for _, h := range e.repeat {
		e.draw(h.b, h.s, e.y)
		e.y += h.b.Height
	}
}

// emitGroup lays out rows, which start at index off of the sorted report.
func (e *engine) emitGroup(rows []Row, level, off int, size [2]float64) {
	if e.err != nil {
		return
	}
	if level == len(e.def.Groups) {
		if e.detail == nil {
			return
		}
		for i, r := range rows {
			e.place(*e.detail, scope{row: r, rows: rows, gpos: i, pos: off + i}, size, 0)
		}
		return
	}
	g := e.def.Groups[level]
	for start := 0; start < len(rows) && e.err == nil; {
		end := start + 1
		for end < len(rows) && compare(rows[end][g.Field], rows[start][g.Field]) == 0 {
			end++
		}
		run := rows[start:end]
		s := scope{row: run[0], rows: run, pos: off + start}
		fs := scope{row: run[len(run)-1], rows: run, gpos: len(run) - 1, pos: off + end - 1}
		if g.PageBreakBefore && start > 0 {
			e.breakPage(size)
		}
		pushed := false
		if h, ok := e.groupHead[g.Name]; ok {
			keep := 0.0
			if level == len(e.def.Groups)-1 && e.detail != nil {
				keep = e.detail.Height
			} else if nh, ok := e.nextHeader(level + 1); ok {
				keep = nh.Height
			}
			e.place(h, s, size, keep)
			if g.RepeatHeader {
				e.repeat = append(e.repeat, activeHeader{h, s})
				pushed = true
			}
		}
		e.emitGroup(run, level+1, off+start, size)
		if pushed {
			e.repeat = e.repeat[:len(e.repeat)-1]
		}
		if f, ok := e.groupFoot[g.Name]; ok {
			e.place(f, fs, size, 0)
		}
		if g.PageBreakAfter && end < len(rows) {
			e.breakPage(size)
		}
		start = end
	}
}

func (e *engine) nextHeader(level int) (band, bool) {
	if level >= len(e.def.Groups) {
		return band{}, false
	}
	b, ok := e.groupHead[e.def.Groups[level].Name]
	return b, ok
}

// draw adds the elements of b at absolute y.
func (e *engine) draw(b band, s scope, y float64) {
	for _, el := range b.elements {
		if el.VisibleIf != "" && !e.visible(el.VisibleIf, s) {
			continue
		}
		it := Item{X: e.left + el.X, Y: y + el.Y, W: el.W, H: el.H, Align: el.Align, Bold: el.Bold, Size: el.Size, Italic: el.Italic}
		it.Font = fontOf(el.Font)
		it.Colour, it.Fill = hexColour(el.Colour), hexColour(el.Fill)
		it.Border, it.BorderColour, it.BorderWidth = borderOf(el)
		switch el.Type {
		case "text":
			it.Kind, it.Text = KindText, el.Text
			it.pageNumbers = strings.Contains(el.Text, "{page")
		case "field":
			it.Kind = KindText
			it.Text, it.Colour = e.number(s.row[el.Field], el, it.Colour)
		case "summary":
			it.Kind = KindText
			it.Text, it.Colour = e.summary(el, s, it.Colour)
		case "expression":
			it.Kind = KindText
			it.Text, it.Colour = e.expression(el, s, it.Colour)
			it.pageNumbers = strings.Contains(it.Text, "{page")
		case "line":
			it.Kind = KindLine
			it.BorderColour = hexColour(el.BorderColour)
		case "box":
			it.Kind = KindBox
			it.BorderColour = hexColour(el.BorderColour)
		case "wedge":
			it.Kind = KindWedge
			it.Start, it.End, it.Inner = el.Start, el.End, min(max(el.Inner, 0), 0.95)
			it.BorderColour = hexColour(el.BorderColour)
		case "subreport":
			continue
		default:
			continue
		}
		e.applyRules(el, s, &it)
		style := el.Style
		if st, ok := s.row[el.StyleField].(*CellStyle); ok {
			style = st
		}
		if style != nil {
			e.applyCellStyle(*style, &it)
		}
		e.cur.Items = append(e.cur.Items, it)
	}
}

// applyCellStyle recolours a text item. A data bar is drawn as items of its
// own below the text, over the cell's colour.
func (e *engine) applyCellStyle(st CellStyle, it *Item) {
	if c := hexColour(st.Colour); c != "" {
		it.Colour = c
	}
	if c := hexColour(st.Fill); c != "" {
		it.Fill = c
	}
	switch st.Icon {
	case "good", "warning", "serious", "critical":
		it.Icon = st.Icon
	}
	if st.Bar == nil || hexColour(st.Bar.Colour) == "" {
		return
	}
	from, to := min(max(st.Bar.From, 0), 1), min(max(st.Bar.To, 0), 1)
	if to <= from {
		return
	}
	under := it.Fill
	if under != "" {
		e.cur.Items = append(e.cur.Items, Item{Kind: KindText, X: it.X, Y: it.Y, W: it.W, H: it.H, Fill: under})
	} else {
		under = "#ffffff"
	}
	e.cur.Items = append(e.cur.Items, Item{
		Kind: KindText, X: it.X + from*it.W, Y: it.Y, W: (to - from) * it.W, H: it.H,
		Fill: blend(under, hexColour(st.Bar.Colour), barOpacity),
	})
	it.Fill = ""
}

// blend lays colour over under at the given opacity; both are "#rrggbb".
func blend(under, colour string, opacity float64) string {
	a, errA := strconv.ParseUint(under[1:], 16, 32)
	b, errB := strconv.ParseUint(colour[1:], 16, 32)
	if errA != nil || errB != nil {
		return colour
	}
	out := "#"
	for shift := 16; shift >= 0; shift -= 8 {
		x, y := float64((a>>shift)&255), float64((b>>shift)&255)
		out += fmt.Sprintf("%02x", int(x+(y-x)*opacity+0.5))
	}
	return out
}

func (e *engine) summary(el element, s scope, colour string) (string, string) {
	rows := s.rows
	if el.Scope == "report" {
		rows = e.all
	}
	v := aggregate(el.Fn, el.Field, rows)
	d := el.Decimals
	if d == nil && el.Fn == "avg" {
		two := 2
		d = &two
	}
	el.Decimals = d
	return e.number(v, el, colour)
}

// aggregate is sum, count, min, max or avg of field over rows; unknown
// functions give 0.
func aggregate(fn, field string, rows []Row) float64 {
	var sum, lo, hi float64
	n := 0
	for _, r := range rows {
		if fn == "count" {
			n++
			continue
		}
		f, ok := toFloat(r[field])
		if !ok {
			continue
		}
		if n == 0 || f < lo {
			lo = f
		}
		if n == 0 || f > hi {
			hi = f
		}
		sum += f
		n++
	}
	switch fn {
	case "count":
		return float64(n)
	case "sum":
		return sum
	case "min":
		return lo
	case "max":
		return hi
	case "avg":
		if n > 0 {
			return sum / float64(n)
		}
	}
	return 0
}

// rowEnv gives expressions the row, parameters and aggregates of a scope.
type rowEnv struct {
	e *engine
	s scope
}

func (v rowEnv) Field(name string) any { return v.s.row[name] }
func (v rowEnv) Param(name string) any { return v.e.params[name] }

func (v rowEnv) Aggregate(fn, field, scp string) (float64, error) {
	rows := v.s.rows
	if scp == "report" {
		rows = v.e.all
	}
	return aggregate(fn, field, rows), nil
}

func (v rowEnv) Running(field, scp string) (float64, error) {
	if scp == "report" {
		return aggregate("sum", field, v.e.all[:min(v.s.pos+1, len(v.e.all))]), nil
	}
	return aggregate("sum", field, v.s.rows[:min(v.s.gpos+1, len(v.s.rows))]), nil
}

// eval evaluates src for scope s. A broken expression prints as an error
// marker instead of failing the whole report.
func (e *engine) eval(src string, s scope) (any, error) {
	x, ok := e.exprs[src]
	if !ok {
		var err error
		if x, err = expr.Parse(src); err != nil {
			return nil, err
		}
		e.exprs[src] = x
	}
	return x.Eval(rowEnv{e, s})
}

func (e *engine) expression(el element, s scope, colour string) (string, string) {
	v, err := e.eval(el.Expr, s)
	if err != nil {
		return "#ERROR", colour
	}
	if f, ok := v.(float64); ok {
		return e.number(f, el, colour)
	}
	return expr.Text(v), colour
}

// number formats v with the element's pattern or decimals. A colour named by
// the pattern (for example [Red] on negatives) replaces colour.
func (e *engine) number(v any, el element, colour string) (string, string) {
	if el.Format != "" {
		if f, ok := toFloat(v); ok {
			if p, ok := numfmt.Compile(el.Format); ok {
				r := p.Format(f, e.region)
				if r.Colour != "" {
					colour = r.Colour
				}
				return r.Text, colour
			}
		}
	}
	return format(v, el.Decimals), colour
}

// applyRules applies the first conditional style rule that holds.
func (e *engine) applyRules(el element, s scope, it *Item) {
	for _, r := range el.Rules {
		if r.If == "" || !e.holds(r.If, s) {
			continue
		}
		if c := hexColour(r.Colour); c != "" {
			it.Colour = c
		}
		if c := hexColour(r.Fill); c != "" {
			it.Fill = c
		}
		if r.Bold != nil {
			it.Bold = *r.Bold
		}
		if r.Italic != nil {
			it.Italic = *r.Italic
		}
		if r.Border != "" {
			colour, width := it.BorderColour, it.BorderWidth
			if c := hexColour(r.BorderColour); c != "" {
				colour = c
			}
			it.Border, it.BorderColour, it.BorderWidth = borderOf(element{
				Border: it.Border + r.Border, BorderColour: colour, BorderWidth: width,
			})
		}
		return
	}
}

// holds is true only when src evaluates to a true value without error.
func (e *engine) holds(src string, s scope) bool {
	v, err := e.eval(src, s)
	return err == nil && expr.Truthy(v)
}

func fontOf(f string) string {
	switch f {
	case "serif", "mono":
		return f
	}
	return ""
}

// hexColour returns c when it is "#rrggbb", else "".
func hexColour(c string) string {
	if len(c) != 7 || c[0] != '#' {
		return ""
	}
	for _, r := range c[1:] {
		if (r < '0' || r > '9') && (r < 'a' || r > 'f') && (r < 'A' || r > 'F') {
			return ""
		}
	}
	return strings.ToLower(c)
}

// borderOf keeps only the sides l, t, r, b and bounds the width.
func borderOf(el element) (sides, colour string, width float64) {
	for _, r := range "ltrb" {
		if strings.ContainsRune(el.Border, r) {
			sides += string(r)
		}
	}
	if sides == "" {
		return "", "", 0
	}
	width = el.BorderWidth
	if !(width > 0) {
		width = 0.2
	}
	return sides, hexColour(el.BorderColour), math.Min(width, 2)
}

// visible is false only when src evaluates to a false value without error.
func (e *engine) visible(src string, s scope) bool {
	v, err := e.eval(src, s)
	return err != nil || expr.Truthy(v)
}

// finish draws the page footers and fills in page numbers.
func (e *engine) finish() []Page {
	out := make([]Page, len(e.pages))
	for i, p := range e.pages {
		e.cur = p
		if b, ok := e.headers["pageFooter"]; ok {
			e.draw(b, scope{rows: e.all}, e.bot-b.Height)
		}
		for j := range p.Items {
			if p.Items[j].pageNumbers {
				t := strings.ReplaceAll(p.Items[j].Text, "{pages}", strconv.Itoa(len(e.pages)))
				p.Items[j].Text = strings.ReplaceAll(t, "{page}", strconv.Itoa(p.Number))
			}
		}
		out[i] = *p
	}
	return out
}

func toFloat(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case float32:
		return float64(x), true
	case int:
		return float64(x), true
	case int32:
		return float64(x), true
	case int64:
		return float64(x), true
	case json.Number:
		f, err := x.Float64()
		return f, err == nil
	}
	return 0, false
}

func str(v any) string {
	if v == nil {
		return ""
	}
	return fmt.Sprint(v)
}

func format(v any, decimals *int) string {
	if f, ok := toFloat(v); ok {
		if decimals != nil {
			return strconv.FormatFloat(f, 'f', *decimals, 64)
		}
		if f == math.Trunc(f) && math.Abs(f) < 1e15 {
			return strconv.FormatFloat(f, 'f', 0, 64)
		}
		return strconv.FormatFloat(f, 'f', -1, 64)
	}
	return str(v)
}
