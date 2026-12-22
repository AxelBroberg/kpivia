// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package content

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
)

// Charts print as vector drawings made of the engine's own primitives (box,
// line and text elements), so the layout engine and the PDF output need no
// chart code: column, bar and line charts (area is drawn as a line) with a
// category and one or more measures. The drawing depends only on the rows,
// so it is deterministic. Every other chart, one with a series breakout, and
// one with more than MaxPrintChartPoints categories print as a table. A pie
// or donut chart prints as wedges with a legend (see pieBands).

var chartPalette = []string{"#2563eb", "#f97316", "#16a34a", "#9333ea", "#dc2626", "#0891b2"}

const (
	chartHeight = 70.0
	gridColour  = "#e2e8f0"
	axisColour  = "#64748b"
)

// chartBands draws the chart block b over rows, or reports false when it
// cannot (the caller then prints a table).
func chartBands(b printBlock, res PrintResult, rows []map[string]any, left, width float64) ([]map[string]any, bool) {
	switch b.Kind {
	case "column", "bar", "line", "area":
	case "pie", "donut":
		return pieBands(b, res, rows, left, width)
	default:
		return nil, false
	}
	if len(b.slot("series")) > 0 || len(rows) == 0 {
		return nil, false
	}
	cats, skipped := plainItems(b.slot("category"))
	vals, skipped2 := plainItems(b.slot("values"))
	if len(cats) != 1 || len(vals) == 0 || len(vals) > len(chartPalette) || skipped+skipped2 > 0 {
		return nil, false
	}
	if _, ok := res.column(cats[0]); !ok {
		return nil, false
	}
	if rows = sumByCategory(res, rows, cats[0], vals); len(rows) > MaxPrintChartPoints {
		return nil, false
	}
	series := make([][]float64, len(vals))
	for i, v := range vals {
		if _, ok := res.column(v); !ok {
			return nil, false
		}
		for _, r := range rows {
			f, ok := cellFloat(r[v])
			if !ok {
				if r[v] != nil {
					return nil, false
				}
				f = 0
			}
			series[i] = append(series[i], f)
		}
	}
	labels := make([]string, len(rows))
	for i, r := range rows {
		labels[i] = fmt.Sprint(r[cats[0]])
	}
	h := chartHeight
	if b.H > 0 {
		h = min(max(b.H*pxToMM, 40), 120)
	}
	var els []any
	horizontal := b.Kind == "bar"
	// Plot area inside the band: room for titles above, labels left or below.
	px, py, pw, ph := 18.0, 8.0, width-20, h-8-12
	if horizontal {
		px, pw, ph = 30, width-32, h-8-6
	}
	lo, hi := 0.0, 0.0
	for _, s := range series {
		for _, f := range s {
			lo, hi = math.Min(lo, f), math.Max(hi, f)
		}
	}
	lo, hi, step := niceScale(lo, hi)
	span := hi - lo
	pos := func(f float64) float64 { // along the value axis, from the plot origin
		if horizontal {
			return (f - lo) / span * pw
		}
		return ph - (f-lo)/span*ph
	}
	// Legend.
	for i, v := range vals {
		name := v
		if c, ok := res.column(v); ok && c.Label != "" {
			name = c.Label
		}
		x := left + px + float64(i)*38
		els = append(els, map[string]any{"type": "box", "x": x, "y": 2.2, "w": 2.6, "h": 2.6, "fill": chartPalette[i], "borderColour": chartPalette[i]})
		els = append(els, printText(x+3.6, 1, 34, 5, name, 7, "left", false, "", ""))
	}
	// Grid and value labels.
	for v := lo; v <= hi+step/1000; v += step {
		t := chartTick(v)
		if horizontal {
			x := left + px + pos(v)
			els = append(els, map[string]any{"type": "line", "x": x, "y": py, "w": 0, "h": ph, "borderColour": gridColour})
			els = append(els, printText(x-8, py+ph+0.5, 16, 4, t, 7, "centre", false, axisColour, ""))
		} else {
			y := py + pos(v)
			els = append(els, map[string]any{"type": "line", "x": left + px, "y": y, "w": pw, "h": 0, "borderColour": gridColour})
			els = append(els, printText(left, y-2, px-2, 4, t, 7, "right", false, axisColour, ""))
		}
	}
	n := len(rows)
	slotW := pw / float64(n)
	if horizontal {
		slotW = ph / float64(n)
	}
	for ci := 0; ci < n; ci++ {
		// Category label.
		if horizontal {
			els = append(els, printText(left, py+float64(ci)*slotW, px-2, slotW, labels[ci], 7, "right", false, "", ""))
		} else {
			els = append(els, printText(left+px+float64(ci)*slotW, py+ph+1, slotW, 5, labels[ci], 7, "centre", false, "", ""))
		}
	}
	switch b.Kind {
	case "line", "area":
		for si, s := range series {
			for ci := range s {
				cx := left + px + (float64(ci)+0.5)*slotW
				cy := py + pos(s[ci])
				els = append(els, map[string]any{"type": "box", "x": cx - 0.6, "y": cy - 0.6, "w": 1.2, "h": 1.2, "fill": chartPalette[si], "borderColour": chartPalette[si]})
				if ci > 0 {
					px0 := left + px + (float64(ci)-0.5)*slotW
					py0 := py + pos(s[ci-1])
					els = append(els, map[string]any{"type": "line", "x": px0, "y": py0, "w": cx - px0, "h": cy - py0, "borderColour": chartPalette[si]})
				}
			}
		}
	default:
		group := slotW * 0.7
		bw := group / float64(len(series))
		zero := pos(0)
		for si, s := range series {
			for ci, f := range s {
				off := (slotW-group)/2 + float64(si)*bw
				if horizontal {
					x0, x1 := math.Min(zero, pos(f)), math.Max(zero, pos(f))
					els = append(els, map[string]any{"type": "box", "x": left + px + x0, "y": py + float64(ci)*slotW + off, "w": x1 - x0, "h": bw, "fill": chartPalette[si], "borderColour": chartPalette[si]})
				} else {
					y0, y1 := math.Min(zero, pos(f)), math.Max(zero, pos(f))
					els = append(els, map[string]any{"type": "box", "x": left + px + float64(ci)*slotW + off, "y": py + y0, "w": bw, "h": y1 - y0, "fill": chartPalette[si], "borderColour": chartPalette[si]})
				}
			}
		}
	}
	// Axes last so they sit above the bars.
	els = append(els,
		map[string]any{"type": "line", "x": left + px, "y": py, "w": 0, "h": ph, "borderColour": axisColour},
		map[string]any{"type": "line", "x": left + px, "y": py + ph, "w": pw, "h": 0, "borderColour": axisColour},
	)
	return []map[string]any{{"id": "chart", "type": "reportHeader", "height": h, "elements": els}}, true
}

// sumByCategory makes one row per category with the values added up, as the
// chart on screen does: categories in the order they appear, dates and times
// from the earliest. A value that is not a number is kept, so that the caller
// still sees it and prints a table.
func sumByCategory(res PrintResult, rows []map[string]any, category string, values []string) []map[string]any {
	var out []map[string]any
	index := map[string]int{}
	for _, r := range rows {
		k := fmt.Sprint(r[category])
		i, ok := index[k]
		if !ok {
			i = len(out)
			index[k] = i
			out = append(out, map[string]any{category: r[category]})
		}
		for _, v := range values {
			if v == category {
				continue
			}
			have, add := out[i][v], r[v]
			a, aok := cellFloat(have)
			b, bok := cellFloat(add)
			switch {
			case add == nil:
			case have == nil:
				out[i][v] = add
			case aok && bok:
				out[i][v] = a + b
			case !bok:
				out[i][v] = add
			}
		}
	}
	if c, ok := res.column(category); ok && (c.Type == "date" || c.Type == "timestamp" || c.Type == "time") {
		sort.SliceStable(out, func(i, j int) bool { return compareCells(out[i][category], out[j][category]) < 0 })
	}
	return out
}

// niceScale rounds the value range out to a step of 1, 2 or 5 times a power
// of ten, with about four steps.
func niceScale(lo, hi float64) (float64, float64, float64) {
	if hi == lo {
		hi = lo + 1
	}
	raw := (hi - lo) / 4
	mag := math.Pow(10, math.Floor(math.Log10(raw)))
	step := mag
	for _, m := range []float64{1, 2, 5, 10} {
		step = m * mag
		if raw <= step {
			break
		}
	}
	return math.Floor(lo/step) * step, math.Ceil(hi/step) * step, step
}

// chartTick formats an axis value compactly: 1.5k, 2M.
func chartTick(v float64) string {
	a := math.Abs(v)
	var s string
	switch {
	case a >= 1e9:
		s = trimNumber(v/1e9) + "G"
	case a >= 1e6:
		s = trimNumber(v/1e6) + "M"
	case a >= 1e4:
		s = trimNumber(v/1e3) + "k"
	default:
		s = trimNumber(v)
	}
	return s
}

func trimNumber(v float64) string {
	s := strconv.FormatFloat(v, 'f', 2, 64)
	s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	if s == "-0" || s == "" {
		return "0"
	}
	return s
}

// MaxPrintPieSlices is the most slices a printed pie chart has.
const MaxPrintPieSlices = 12

// piePalette has one colour per slice of a printed pie.
var piePalette = []string{
	"#2563eb", "#f97316", "#16a34a", "#9333ea", "#dc2626", "#0891b2",
	"#ca8a04", "#db2777", "#4f46e5", "#65a30d", "#0d9488", "#78716c",
}

const (
	pieTop         = 3.0
	pieRowH        = 5.0
	pieMinDiameter = 40.0
	pieDonutInner  = 0.55
)

// pieBands draws a pie or donut chart with one category and one measure as a
// circle of wedges (the engine's wedge primitive, with the middle left empty
// for a donut) and a legend (swatch, category and percentage). It reports false, so the caller prints a table,
// when the chart has a series breakout, more than one measure, no or more than
// MaxPrintPieSlices rows, a value that is not a number or is negative, or a
// total that is not above zero. A missing value counts as zero.
func pieBands(b printBlock, res PrintResult, rows []map[string]any, left, width float64) ([]map[string]any, bool) {
	if len(b.slot("series")) > 0 || len(rows) == 0 {
		return nil, false
	}
	cats, skipped := plainItems(b.slot("category"))
	vals, skipped2 := plainItems(b.slot("values"))
	if len(cats) != 1 || len(vals) != 1 || skipped+skipped2 > 0 {
		return nil, false
	}
	if _, ok := res.column(cats[0]); !ok {
		return nil, false
	}
	if _, ok := res.column(vals[0]); !ok {
		return nil, false
	}
	if rows = sumByCategory(res, rows, cats[0], vals); len(rows) > MaxPrintPieSlices {
		return nil, false
	}
	values := make([]float64, len(rows))
	total := 0.0
	for i, r := range rows {
		f, ok := cellFloat(r[vals[0]])
		if !ok {
			if r[vals[0]] != nil {
				return nil, false
			}
			f = 0
		}
		if f < 0 || math.IsNaN(f) || math.IsInf(f, 0) {
			return nil, false
		}
		values[i] = f
		total += f
	}
	if !(total > 0) || math.IsInf(total, 0) {
		return nil, false
	}
	var els []any
	// The pie: one wedge per non-zero slice, clockwise from 12 o'clock, each
	// starting where the previous one ended so rounding leaves no gaps. A
	// donut leaves the middle empty.
	legendH := float64(len(rows)) * pieRowH
	d := math.Max(legendH, pieMinDiameter)
	inner := 0.0
	if b.Kind == "donut" {
		inner = pieDonutInner
	}
	x0 := left + 2
	acc := 0.0
	for i, v := range values {
		if v == 0 {
			continue
		}
		start := acc / total * 360
		acc += v
		end := acc / total * 360
		els = append(els, map[string]any{"type": "wedge", "x": x0, "y": pieTop, "w": d, "h": d,
			"start": start, "end": end, "inner": inner, "fill": piePalette[i], "borderColour": "#ffffff"})
	}
	// Legend to the right of the pie: swatch, category and percentage.
	lx := x0 + d + 8
	lw := math.Max(width-(lx-left)-2, 40)
	ly := pieTop + (d-legendH)/2
	for i, r := range rows {
		y := ly + float64(i)*pieRowH
		els = append(els, map[string]any{"type": "box", "x": lx, "y": y + 1.2, "w": 2.6, "h": 2.6, "fill": piePalette[i], "borderColour": piePalette[i]})
		els = append(els, printText(lx+3.8, y, lw-3.8-14, pieRowH, fmt.Sprint(r[cats[0]]), 7, "left", false, "", ""))
		els = append(els, printText(lx+lw-14, y, 12, pieRowH, piePercent(values[i], total), 7, "right", false, axisColour, ""))
	}
	h := pieTop + d + 3
	return []map[string]any{{"id": "chart", "type": "reportHeader", "height": h, "elements": els}}, true
}

// piePercent formats a share with one decimal, such as "12.5%".
func piePercent(v, total float64) string {
	return strconv.FormatFloat(v/total*100, 'f', 1, 64) + "%"
}
