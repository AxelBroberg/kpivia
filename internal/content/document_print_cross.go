// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package content

import (
	"fmt"
	"strconv"
	"strings"
)

// maxPrintCrossColumns is the most column keys a printed cross table has; a
// wider one does not fit a page and is printed as a list.
const maxPrintCrossColumns = 12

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
func crossPrintOf(b printBlock, res PrintResult, rows []map[string]any, left, width float64) (crossPrint, bool) {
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
	key := func(r map[string]any, fields []string) (string, string) {
		parts := make([]string, len(fields))
		for i, f := range fields {
			parts[i] = printCellText(r[f])
		}
		return strings.Join(parts, "\x00"), strings.Join(parts, " / ")
	}
	type axis struct {
		labels []string
		index  map[string]int
	}
	rowAxis, colAxis := axis{index: map[string]int{}}, axis{index: map[string]int{}}
	add := func(a *axis, k, label string) int {
		i, ok := a.index[k]
		if !ok {
			i = len(a.labels)
			a.index[k] = i
			a.labels = append(a.labels, label)
		}
		return i
	}
	cells := map[[2]int]float64{}
	for _, r := range rows {
		rk, rl := key(r, rowFields)
		ck, cl := key(r, colFields)
		ri, ci := add(&rowAxis, rk, rl), add(&colAxis, ck, cl)
		if n, ok := cellFloat(r[measure.Name]); ok {
			cells[[2]int{ri, ci}] += n
		}
	}
	if len(colAxis.labels) > maxPrintCrossColumns || len(rowAxis.labels) == 0 {
		return crossPrint{}, false
	}
	hasCols := len(colFields) > 0
	style := b.blockFormat().CrossStyle
	layout := crossPrintLayout(style, hasCols)

	nc := len(colAxis.labels)
	colTotal := make([]float64, nc)
	var grand float64
	out := make([]map[string]any, 0, len(rowAxis.labels)+1)
	for ri, label := range rowAxis.labels {
		row := map[string]any{"_k": label, "_total": 0.0}
		var sum float64
		for ci := 0; ci < nc; ci++ {
			v := cells[[2]int{ri, ci}]
			row[fmt.Sprintf("_%d", ci)] = v
			sum += v
			colTotal[ci] += v
		}
		row["_t"] = sum
		grand += sum
		out = append(out, row)
	}
	if layout.columnTotals {
		row := map[string]any{"_k": "Total", "_total": 1.0, "_t": grand}
		for ci := 0; ci < nc; ci++ {
			row[fmt.Sprintf("_%d", ci)] = colTotal[ci]
		}
		out = append(out, row)
	}

	// Columns: the row label, one per column key, and the row totals.
	n := nc + 1
	if layout.rowTotals {
		n++
	}
	size := 9.0
	if n > 8 {
		size = 7
	}
	cw := width / float64(n)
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
	rowLabelHead := make([]string, len(rowFields))
	for i, f := range rowFields {
		c, _ := res.column(f)
		rowLabelHead[i] = printColumnLabel(c)
	}
	var head, detail []any
	for i := 0; i < n; i++ {
		x := left + float64(i)*cw
		last := i == n-1
		isLabel := i == 0
		isTotalCol := layout.rowTotals && last
		var text, field, align string
		switch {
		case isLabel:
			text, field, align = strings.Join(rowLabelHead, " / "), "_k", "left"
		case isTotalCol:
			text, field, align = "Total", "_t", "right"
		default:
			text, field, align = colAxis.labels[i-1], fmt.Sprintf("_%d", i-1), "right"
			if !hasCols {
				text = printColumnLabel(measure)
			}
		}
		h := printText(x, 0, cw, printHeadH, text, size, align, true, "", "#f1f5f9")
		if layout.separators {
			h["border"], h["borderColour"] = "b", "#94a3b8"
		}
		applyCrossZone(h, style, "header", align, true)
		head = append(head, h)

		zone := "body"
		switch {
		case isLabel:
			zone = "rowLabel"
		case isTotalCol:
			zone = "total"
		}
		el := map[string]any{"type": "field", "field": field, "x": x, "y": 0, "w": cw, "h": printRowH, "size": size, "align": align}
		if !isLabel {
			el["format"] = pattern
		}
		if bs := borders(last); bs != "" {
			el["border"], el["borderColour"] = bs, "#e2e8f0"
		}
		applyCrossZone(el, style, zone, align, isLabel || isTotalCol)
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
			el["rules"] = []any{rule}
		}
		detail = append(detail, el)
	}
	return crossPrint{rows: out, bands: []map[string]any{
		{"id": "titles", "type": "reportHeader", "height": printHeadH, "elements": head},
		{"id": "rows", "type": "detail", "height": printRowH, "elements": detail},
	}}, true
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
