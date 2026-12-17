// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package content

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Charts print as vector drawings made of the engine's own primitives (box,
// line and text elements), so the layout engine and the PDF output need no
// chart code: column, bar and line charts (area is drawn as a line) with a
// category and one or more measures, and pie charts with one measure. The drawing depends only on the rows,
// so it is deterministic. Every other chart, one with a series breakout, and
// one with more than MaxPrintChartPoints categories print as a table.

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
	case "pie":
		return pieBands(b, res, rows, left, width)
	default:
		return nil, false
	}
	if len(b.slot("series")) > 0 || len(rows) == 0 || len(rows) > MaxPrintChartPoints {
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

// pieBands draws a pie chart: one category and one measure, each row a slice
// sized by its share of the total, with a legend of labels and percentages.
// Negative or missing values, a zero total, a series breakout or too many
// slices make the caller print a table.
func pieBands(b printBlock, res PrintResult, rows []map[string]any, left, width float64) ([]map[string]any, bool) {
	cats, skipped := plainItems(b.slot("category"))
	vals, skipped2 := plainItems(b.slot("values"))
	if len(b.slot("series")) > 0 || len(rows) == 0 || len(rows) > len(chartPalette)*2 ||
		len(cats) != 1 || len(vals) != 1 || skipped+skipped2 > 0 {
		return nil, false
	}
	if _, ok := res.column(cats[0]); !ok {
		return nil, false
	}
	if _, ok := res.column(vals[0]); !ok {
		return nil, false
	}
	nums := make([]float64, len(rows))
	total := 0.0
	for i, r := range rows {
		f, ok := cellFloat(r[vals[0]])
		if !ok || f < 0 {
			if ok || r[vals[0]] != nil {
				return nil, false
			}
			f = 0
		}
		nums[i] = f
		total += f
	}
	if total <= 0 {
		return nil, false
	}
	h := chartHeight
	if b.H > 0 {
		h = min(max(b.H*pxToMM, 40), 120)
	}
	d := h - 10
	var els []any
	angle := 0.0
	for i, f := range nums {
		sweep := f / total * 360
		colour := chartPalette[i%len(chartPalette)]
		if sweep > 0 {
			els = append(els, map[string]any{"type": "wedge", "x": left + 5, "y": 5, "w": d, "h": d,
				"start": angle, "end": angle + sweep, "fill": colour, "borderColour": "#ffffff"})
		}
		angle += sweep
		y := 6 + float64(i)*5.5
		lx := left + 5 + d + 8
		els = append(els, map[string]any{"type": "box", "x": lx, "y": y + 1.2, "w": 2.6, "h": 2.6, "fill": colour, "borderColour": colour})
		label := fmt.Sprint(rows[i][cats[0]]) + " (" + trimNumber(f/total*100) + "%)"
		els = append(els, printText(lx+4, y, max(width-(lx-left)-6, 20), 5, label, 7, "left", false, "", ""))
	}
	return []map[string]any{{"id": "chart", "type": "reportHeader", "height": h, "elements": els}}, true
}
