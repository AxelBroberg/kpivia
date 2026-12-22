// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package content

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/AxelBroberg/kpivia/internal/platform/numfmt"
	"github.com/AxelBroberg/kpivia/internal/report/layout"
)

// maxPrintCrossColumns is the most column keys a printed cross table has; a
// wider one does not fit a page and is printed as a list.
const maxPrintCrossColumns = 12

// maxPrintCrossRowFields is the most row dimensions a printed cross table has:
// more than that leaves no room for them on a page.
const maxPrintCrossRowFields = 32

// crossPrint is a cross table block laid out for print: the pivoted rows
// (keyed _k, _0.._n, _t and _total) and the bands that show them.
type crossPrint struct {
	rows  []map[string]any
	bands []map[string]any
}

// crossPrintOf pivots the rows of a cross table block, summing its one
// measure, and lays it out with the block's cross table rules. ok is false
// when the block cannot be printed as a cross table (the caller then prints
// a list): a field that is not a column of the query, no measure, or too many
// column keys.
func crossPrintOf(b printBlock, res PrintResult, rows []map[string]any, left, width, pd float64) (crossPrint, bool) {
	rowFields, skippedR := plainItems(b.slot("rows"))
	colFields, skippedC := plainItems(b.slot("columns"))
	values, skippedV := plainItems(b.slot("values"))
	if skippedR+skippedC+skippedV > 0 || len(values) == 0 || len(rowFields)+len(colFields) == 0 {
		return crossPrint{}, false
	}
	measure, ok := res.column(values[0])
	if !ok {
		return crossPrint{}, false
	}
	for _, f := range append(append([]string{}, rowFields...), colFields...) {
		if _, ok := res.column(f); !ok {
			return crossPrint{}, false
		}
	}
	key := func(r map[string]any, fields []string) string {
		parts := make([]string, len(fields))
		for i, f := range fields {
			parts[i] = printCellText(r[f])
		}
		return strings.Join(parts, "\x00")
	}
	type axis struct {
		values [][]any
		index  map[string]int
	}
	rowAxis, colAxis := axis{index: map[string]int{}}, axis{index: map[string]int{}}
	add := func(a *axis, k string, r map[string]any, fields []string) int {
		i, ok := a.index[k]
		if !ok {
			i = len(a.values)
			a.index[k] = i
			values := make([]any, len(fields))
			for j, f := range fields {
				values[j] = r[f]
			}
			a.values = append(a.values, values)
		}
		return i
	}
	cells := map[[2]int]float64{}
	for _, r := range rows {
		ri, ci := add(&rowAxis, key(r, rowFields), r, rowFields), add(&colAxis, key(r, colFields), r, colFields)
		if n, ok := cellFloat(r[measure.Name]); ok {
			cells[[2]int{ri, ci}] += n
		}
	}
	if len(colAxis.values) > maxPrintCrossColumns || len(rowFields) > maxPrintCrossRowFields || len(rowAxis.values) == 0 {
		return crossPrint{}, false
	}
	hasCols := len(colFields) > 0
	style := b.blockFormat().CrossStyle
	layout := crossPrintLayout(style, hasCols)

	nc := len(colAxis.values)
	styleAt := crossStyler(b, measure.Name, cells, len(rowAxis.values), nc)
	custom := b.blockFormat().Format[measure.Name].printPattern() != ""
	colOrder := crossColumnOrder(b, rowFields, colFields, colAxis.values)
	colTotal := make([]float64, nc)
	var grand float64
	// One label column per row dimension; without row dimensions, one empty column.
	nl := max(min(len(rowFields), maxPrintCrossRowFields), 1)
	labelField := func(i int) string { return fmt.Sprintf("_k%d", i) }
	out := make([]map[string]any, 0, len(rowAxis.values)+1)
	for _, ri := range crossRowOrder(b, rowFields, colFields, rowAxis.values) {
		row := map[string]any{"_total": 0.0, "_odd": float64((len(out) + 1) % 2)}
		for i := range nl {
			text := ""
			if i < len(rowFields) {
				text = printCellText(rowAxis.values[ri][i])
			}
			row[labelField(i)] = text
		}
		var sum float64
		for ci, c := range colOrder {
			v, ok := cells[[2]int{ri, c}]
			row[fmt.Sprintf("_%d", ci)] = shownNumber(v, ok, measure.Format == "" && !custom)
			if st := styleAt(ri, c); st != nil {
				row[fmt.Sprintf("%s_%d", styleKeyPrefix, ci)] = st
			}
			sum += v
			colTotal[ci] += v
		}
		row["_t"] = shownNumber(sum, true, measure.Format == "" && !custom)
		grand += sum
		out = append(out, row)
	}
	if layout.columnTotals {
		row := map[string]any{"_total": 1.0, "_odd": 0.0, "_t": shownNumber(grand, true, measure.Format == "" && !custom)}
		for i := range nl {
			row[labelField(i)] = ""
		}
		row[labelField(0)] = "Total"
		for ci := 0; ci < nc; ci++ {
			row[fmt.Sprintf("_%d", ci)] = shownNumber(colTotal[ci], true, measure.Format == "" && !custom)
		}
		out = append(out, row)
	}

	// Columns: the row labels, one per column key, and the row totals.
	n := nl + nc
	if layout.rowTotals {
		n++
	}
	size := 9.0
	if n > 8 {
		size = 7
	}
	pattern := measure.Format
	if pattern == "" {
		pattern = "#,##0.##"
		if measure.Type == "integer" {
			pattern = "#,##0"
		}
	}
	if p := b.blockFormat().Format[measure.Name].printPattern(); p != "" {
		pattern = p
	}
	borders := func(last bool) string {
		s := ""
		if layout.horizontal {
			s += "b"
		}
		if layout.vertical && !last {
			s += "r"
		}
		return s
	}
	rowLabelHead := make([]string, nl)
	for i, f := range rowFields {
		c, _ := res.column(f)
		rowLabelHead[i] = printColumnLabel(c)
	}
	// One header row per column dimension.
	levels := max(len(colFields), 1)
	// Columns are as wide as their content needs, sharing the block's width,
	// as the table on screen lays them out.
	keys := make([]string, n)
	titles := make([]string, n)
	for i := 0; i < n; i++ {
		switch {
		case i < nl:
			keys[i], titles[i] = labelField(i), rowLabelHead[i]
		case layout.rowTotals && i == n-1:
			keys[i], titles[i] = "_t", "Total"
		case hasCols:
			// The lowest header is the one as narrow as its column.
			keys[i], titles[i] = fmt.Sprintf("_%d", i-nl), printCellText(colAxis.values[colOrder[i-nl]][levels-1])
		default:
			keys[i], titles[i] = fmt.Sprintf("_%d", i-nl), printColumnLabel(measure)
		}
	}
	lefts, widths := contentWidths(out, keys, titles, pattern, left, width, size)
	bf := b.blockFormat()
	// Widths dragged on screen win. They are saved by the column's key there.
	sizeKeys := make([]string, n)
	for i := range n {
		switch {
		case i < nl && i < len(rowFields):
			sizeKeys[i] = "$row:" + rowFields[i]
		case i < nl:
			sizeKeys[i] = "$label"
		case layout.rowTotals && i == n-1:
			sizeKeys[i] = "$total"
		case hasCols:
			parts := make([]string, len(colFields))
			for level, v := range colAxis.values[colOrder[i-nl]] {
				parts[level] = printCellText(v)
			}
			sizeKeys[i] = "$col:" + strings.Join(parts, " / ")
		default:
			sizeKeys[i] = "$col:" + printColumnLabel(measure)
		}
	}
	if l, w, ok := savedWidths(sizeKeys, left, pd, bf); ok {
		lefts, widths = l, w
	}
	rowH, headRowH := printHeight(bf.RowHeight, printRowH), printHeight(bf.HeaderHeight, printHeadH)
	// The resized header row is the bottom one.
	headH := float64(levels-1)*printHeadH + headRowH

	var head, detail []any
	for i := 0; i < n; i++ {
		x, cw := lefts[i], widths[i]
		last := i == n-1
		isLabel := i < nl
		isTotalCol := layout.rowTotals && last
		var text, field, align string
		switch {
		case isLabel:
			text, field, align = rowLabelHead[i], labelField(i), "left"
		case isTotalCol:
			text, field, align = "Total", "_t", "right"
		default:
			field, align = fmt.Sprintf("_%d", i-nl), "right"
		}
		header := func(y, w, h float64, text string) {
			el := printText(x, y, w, h, text, size, align, true, "", "#f1f5f9")
			if layout.separators {
				el["border"], el["borderColour"] = "b", "#94a3b8"
			}
			applyCrossZone(el, style, "header", align, true)
			head = append(head, el)
		}
		switch {
		case isLabel || isTotalCol:
			header(0, cw, headH, text)
		case !hasCols:
			header(0, cw, headH, printColumnLabel(measure))
		default:
			// A header starts where its group starts and spans the group.
			at := i - nl
			for level := range levels {
				if at > 0 && sameColumnGroup(colAxis.values, colOrder[at-1], colOrder[at], level) {
					continue
				}
				span := 1
				for at+span < nc && sameColumnGroup(colAxis.values, colOrder[at], colOrder[at+span], level) {
					span++
				}
				spanW := lefts[i+span-1] + widths[i+span-1] - x
				h := printHeadH
				if level == levels-1 {
					h = headRowH
				}
				header(float64(level)*printHeadH, spanW, h,
					printCellText(colAxis.values[colOrder[at]][level]))
			}
		}

		zone := "body"
		switch {
		case isLabel:
			zone = "rowLabel"
		case isTotalCol:
			zone = "total"
		}
		el := map[string]any{"type": "field", "field": field, "x": x, "y": 0, "w": cw, "h": rowH, "size": size, "align": align}
		if !isLabel {
			el["format"] = pattern
		}
		if !isLabel && !isTotalCol {
			el["styleField"] = styleKeyPrefix + field
		}
		if bs := borders(last); bs != "" {
			el["border"], el["borderColour"] = bs, "#e2e8f0"
		}
		// Only headers and the totals row are bold, as on screen.
		applyCrossZone(el, style, zone, align, false)
		var rules []any
		if layout.columnTotals {
			// The totals row is the last row; it takes the totals zone.
			rule := map[string]any{"if": "[_total] = 1", "bold": true}
			if layout.separators {
				// A line above the totals row.
				rule["border"], rule["borderColour"] = "t", "#94a3b8"
			}
			if z := style.zone("total"); z != nil {
				if z.Italic {
					rule["italic"] = true
				}
				if z.Fill != "" {
					rule["fill"] = z.Fill
				}
				if z.Colour != "" {
					rule["colour"] = z.Colour
				}
			}
			rules = append(rules, rule)
		}
		// Every other row is shaded, unless the zone has its own fill.
		if el["fill"] == nil {
			rules = append(rules, map[string]any{"if": "[_odd] = 1", "fill": "#f8fafc"})
		}
		if rules != nil {
			el["rules"] = rules
		}
		detail = append(detail, el)
	}
	return crossPrint{rows: out, bands: []map[string]any{
		{"id": "titles", "type": "reportHeader", "height": headH, "elements": head, "repeatOnPage": true},
		{"id": "rows", "type": "detail", "height": rowH, "elements": detail},
	}}, true
}

// crossStyler colours the value cells of a cross table: the rules of its
// measure, compared over all cells and never spreading to the whole row.
func crossStyler(b printBlock, measure string, cells map[[2]int]float64, nr, nc int) func(row, col int) *layout.CellStyle {
	var rules []blockRule
	for _, r := range b.blockFormat().Conditional {
		if r.Column == measure {
			r.WholeRow = false
			rules = append(rules, r)
		}
	}
	if len(rules) == 0 {
		return func(int, int) *layout.CellStyle { return nil }
	}
	style := cellStyler(rules, func(string) []any {
		values := make([]any, 0, nr*nc)
		for ri := range nr {
			for ci := range nc {
				if v, ok := cells[[2]int{ri, ci}]; ok {
					values = append(values, v)
				} else {
					values = append(values, nil)
				}
			}
		}
		return values
	})
	return func(row, col int) *layout.CellStyle { return style(row*nc+col, measure) }
}

// crossRowOrder mirrors the on-screen order of a cross table's rows. With two
// or more row dimensions the rows are grouped by them: the block's sorts on row
// dimensions come first, then the other row dimensions ascending, left to
// right. A ranking or a sort on anything else already sets the order.
func crossRowOrder(b printBlock, rows, columns []string, values [][]any) []int {
	order := make([]int, len(values))
	for i := range order {
		order[i] = i
	}
	if len(rows) < 2 || b.Ranking != nil && b.Ranking.Measure != "" {
		return order
	}
	type sortKey struct {
		i    int
		desc bool
	}
	var keys []sortKey
	for _, s := range b.Sorts {
		if i := slices.Index(rows, s.Field); i >= 0 {
			keys = append(keys, sortKey{i, s.Dir == "desc"})
		} else if !slices.Contains(columns, s.Field) {
			return order
		}
	}
	for i := range rows {
		if !slices.ContainsFunc(keys, func(k sortKey) bool { return k.i == i }) {
			keys = append(keys, sortKey{i: i})
		}
	}
	slices.SortStableFunc(order, func(a, b int) int {
		for _, k := range keys {
			x, y := values[a][k.i], values[b][k.i]
			// Missing values stay last in both directions.
			if x == nil || y == nil {
				if x == nil && y == nil {
					continue
				}
				if x == nil {
					return 1
				}
				return -1
			}
			if c := compareCells(x, y); c != 0 {
				if k.desc {
					return -c
				}
				return c
			}
		}
		return 0
	})
	return order
}

// crossColumnOrder groups the columns by two or more column dimensions, so
// each header spans its group. Without row dimensions a ranking ranks the
// columns, and their order stands.
func crossColumnOrder(b printBlock, rows, columns []string, values [][]any) []int {
	own := printBlock{}
	if len(rows) == 0 {
		own.Ranking = b.Ranking
	}
	for _, s := range b.Sorts {
		if slices.Contains(columns, s.Field) {
			own.Sorts = append(own.Sorts, s)
		}
	}
	return crossRowOrder(own, columns, nil, values)
}

// sameColumnGroup says whether two column keys are equal down to the level.
func sameColumnGroup(values [][]any, a, b, level int) bool {
	for i := range level + 1 {
		if printCellText(values[a][i]) != printCellText(values[b][i]) {
			return false
		}
	}
	return true
}

type crossPrintLayoutT struct{ rowTotals, columnTotals, separators, horizontal, vertical bool }

// crossPrintLayout mirrors the on-screen layout of a cross table's rules.
func crossPrintLayout(c *blockCrossStyle, hasColumns bool) crossPrintLayoutT {
	totals, borders := "row", "none"
	sep := true
	if c != nil {
		if c.Totals != "" {
			totals = c.Totals
		}
		if c.Borders != "" {
			borders = c.Borders
		}
		sep = c.Separators == nil || *c.Separators
	}
	return crossPrintLayoutT{
		rowTotals:    hasColumns && (totals == "row" || totals == "both"),
		columnTotals: totals == "column" || totals == "both",
		separators:   sep,
		horizontal:   borders == "horizontal" || borders == "grid",
		vertical:     borders == "vertical" || borders == "grid",
	}
}

func (c *blockCrossStyle) zone(name string) *blockCrossZone {
	if c == nil {
		return nil
	}
	z, ok := c.Zones[name]
	if !ok {
		return nil
	}
	return &z
}

// applyCrossZone sets the formatting of a zone on an element. boldDefault is
// the zone's own weight; an element already carrying a fill keeps it unless
// the zone sets one.
func applyCrossZone(el map[string]any, c *blockCrossStyle, zone, align string, boldDefault bool) {
	if boldDefault {
		el["bold"] = true
	}
	z := c.zone(zone)
	if z == nil {
		el["align"] = align
		return
	}
	if z.Bold {
		el["bold"] = true
	}
	if z.Italic {
		el["italic"] = true
	}
	if z.Align != "" {
		align = z.Align
	}
	el["align"] = align
	if z.Fill != "" {
		el["fill"] = z.Fill
	}
	if z.Colour != "" {
		el["colour"] = z.Colour
	}
}

func printColumnLabel(c PrintColumn) string {
	if c.Label != "" {
		return c.Label
	}
	return c.Name
}

// printCellText is the text of a key cell: whole numbers without decimals.
func printCellText(v any) string {
	if f, ok := v.(float64); ok {
		return strconv.FormatFloat(f, 'f', -1, 64)
	}
	if v == nil {
		return ""
	}
	return fmt.Sprint(v)
}

// shownNumber is a cross table value as the screen shows it: a dash where
// there is no data and, without a number format, no decimals from 100 up.
func shownNumber(v float64, ok, plain bool) any {
	if !ok {
		return "–"
	}
	if plain && math.Abs(v) >= 100 {
		return math.Round(v)
	}
	return v
}

// contentWidths places columns in the width of the block in proportion to the
// longest text of each, title included.
func contentWidths(rows []map[string]any, keys, titles []string, pattern string, left, width, size float64) (lefts, widths []float64) {
	compiled, hasPattern := numfmt.Compile(pattern)
	widths = make([]float64, len(keys))
	var total float64
	for i, k := range keys {
		longest := textMM(titles[i], size)
		for _, r := range rows {
			var text string
			switch v := r[k].(type) {
			case string:
				text = v
			case float64:
				if hasPattern {
					text = compiled.Format(v, "").Text
				} else {
					text = strconv.FormatFloat(v, 'f', -1, 64)
				}
			}
			longest = max(longest, textMM(text, size))
		}
		widths[i] = longest + cellPadMM
		total += widths[i]
	}
	lefts = make([]float64, len(keys))
	x := left
	for i := range widths {
		widths[i] *= width / total
		lefts[i] = x
		x += widths[i]
	}
	return lefts, widths
}

// savedWidths places columns that have been resized: each keeps its width, the
// others get the browser's default, and all shrink together when they are
// wider than the page. ok is false when none has been resized.
func savedWidths(keys []string, left, pageWidth float64, bf blockFormat) (lefts, widths []float64, ok bool) {
	widths = make([]float64, len(keys))
	total := 0.0
	for i, k := range keys {
		px := float64(defaultColumnPx)
		if w := bf.ColumnStyle[k].Width; w != nil && *w > 0 {
			px, ok = float64(*w), true
		}
		widths[i] = px * pxToMM
		total += widths[i]
	}
	if !ok {
		return nil, nil, false
	}
	if total > pageWidth {
		left = 0
	} else {
		left = min(left, pageWidth-total)
	}
	lefts = make([]float64, len(keys))
	x := left
	for i := range widths {
		if total > pageWidth {
			widths[i] *= pageWidth / total
		}
		lefts[i] = x
		x += widths[i]
	}
	return lefts, widths, true
}
