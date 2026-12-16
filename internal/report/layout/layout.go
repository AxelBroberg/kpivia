package layout

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
)

// Limits that bound the work of one layout run.
const (
	MaxPages = 5000
	MaxRows  = 1_000_000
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
)

// Item is a positioned primitive on a page.
type Item struct {
	Kind        Kind    `json:"kind"`
	X           float64 `json:"x"`
	Y           float64 `json:"y"`
	W           float64 `json:"w"`
	H           float64 `json:"h"`
	Text        string  `json:"text,omitempty"`
	Align       string  `json:"align,omitempty"`
	Bold        bool    `json:"bold,omitempty"`
	Size        float64 `json:"size,omitempty"`
	pageNumbers bool
}

// Page is one laid-out page. Width and Height include the margins.
type Page struct {
	Number int     `json:"number"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
	Items  []Item  `json:"items"`
}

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
	Align    string  `json:"align"`
	Bold     bool    `json:"bold"`
	Size     float64 `json:"size"`
}

type band struct {
	ID       string            `json:"id"`
	Type     string            `json:"type"`
	Group    string            `json:"group"`
	Height   float64           `json:"height"`
	Raw      []json.RawMessage `json:"elements"`
	elements []element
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
}

type engine struct {
	def       definition
	all       []Row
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
	firstPage bool
}

type activeHeader struct {
	b band
	s scope
}

// Layout lays out a definition (the JSON stored by the report content kind)
// over the rows of its main dataset. Rows must already be ordered by the
// caller only if there are no groups: with groups, Layout sorts them stably
// by the group fields.
func Layout(def json.RawMessage, rows []Row) ([]Page, error) {
	var d definition
	if err := json.Unmarshal(def, &d); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	size, ok := pageSizes[d.Page.Size]
	if !ok {
		return nil, fmt.Errorf("%w: unknown page size", ErrInvalid)
	}
	if d.Page.Orientation == "landscape" {
		size[0], size[1] = size[1], size[0]
	}
	if len(rows) > MaxRows {
		return nil, ErrTooLarge
	}
	e := &engine{def: d, all: rows, headers: map[string]band{}, groupHead: map[string]band{}, groupFoot: map[string]band{}}
	for i := range d.Bands {
		b := d.Bands[i]
		for _, raw := range b.Raw {
			var el element
			if err := json.Unmarshal(raw, &el); err != nil {
				return nil, fmt.Errorf("%w: band %s has an element with the wrong types", ErrInvalid, b.ID)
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
		return nil, fmt.Errorf("%w: the page is too small for its margins and page bands", ErrInvalid)
	}
	sorted := e.sorted()
	e.newPage(size)
	if b, ok := e.headers["reportHeader"]; ok {
		e.place(b, scope{rows: sorted}, size, 0)
	}
	e.emitGroup(sorted, 0, size)
	if b, ok := e.headers["reportFooter"]; ok && e.err == nil {
		e.place(b, scope{rows: sorted}, size, 0)
	}
	if e.err != nil {
		return nil, e.err
	}
	return e.finish(), nil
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
	if b, ok := e.headers["pageHeader"]; ok {
		e.draw(b, scope{}, e.y)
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
	if b.Height+need > e.room()+1e-9 && e.y > e.top+e.headers["pageHeader"].Height+1e-9 {
		e.breakPage(size)
		if e.err != nil {
			return
		}
	}
	e.draw(b, s, e.y)
	e.y += b.Height
}

func (e *engine) breakPage(size [2]float64) {
	e.newPage(size)
	if e.err != nil {
		return
	}
	for _, h := range e.repeat {
		e.draw(h.b, h.s, e.y)
		e.y += h.b.Height
	}
}

func (e *engine) emitGroup(rows []Row, level int, size [2]float64) {
	if e.err != nil {
		return
	}
	if level == len(e.def.Groups) {
		if e.detail == nil {
			return
		}
		for _, r := range rows {
			e.place(*e.detail, scope{row: r, rows: rows}, size, 0)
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
		s := scope{row: run[0], rows: run}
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
		e.emitGroup(run, level+1, size)
		if pushed {
			e.repeat = e.repeat[:len(e.repeat)-1]
		}
		if f, ok := e.groupFoot[g.Name]; ok {
			e.place(f, s, size, 0)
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
		it := Item{X: e.left + el.X, Y: y + el.Y, W: el.W, H: el.H, Align: el.Align, Bold: el.Bold, Size: el.Size}
		switch el.Type {
		case "text":
			it.Kind, it.Text = KindText, el.Text
			it.pageNumbers = strings.Contains(el.Text, "{page")
		case "field":
			it.Kind, it.Text = KindText, format(s.row[el.Field], el.Decimals)
		case "summary":
			it.Kind, it.Text = KindText, e.summary(el, s)
		case "line":
			it.Kind = KindLine
		case "box":
			it.Kind = KindBox
		default:
			continue
		}
		e.cur.Items = append(e.cur.Items, it)
	}
}

func (e *engine) summary(el element, s scope) string {
	rows := s.rows
	if el.Scope == "report" {
		rows = e.all
	}
	var sum, min, max float64
	n := 0
	for _, r := range rows {
		if el.Fn == "count" {
			n++
			continue
		}
		f, ok := toFloat(r[el.Field])
		if !ok {
			continue
		}
		if n == 0 || f < min {
			min = f
		}
		if n == 0 || f > max {
			max = f
		}
		sum += f
		n++
	}
	var v float64
	switch el.Fn {
	case "count":
		v = float64(n)
	case "sum":
		v = sum
	case "min":
		v = min
	case "max":
		v = max
	case "avg":
		if n > 0 {
			v = sum / float64(n)
		}
	default:
		return ""
	}
	d := el.Decimals
	if d == nil && el.Fn == "avg" {
		two := 2
		d = &two
	}
	return format(v, d)
}

// finish draws the page footers and fills in page numbers.
func (e *engine) finish() []Page {
	out := make([]Page, len(e.pages))
	for i, p := range e.pages {
		e.cur = p
		if b, ok := e.headers["pageFooter"]; ok {
			e.draw(b, scope{}, e.bot-b.Height)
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
