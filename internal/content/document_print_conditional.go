// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package content

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"

	"github.com/AxelBroberg/kpivia/internal/report/layout"
)

// Conditional colours of a printed block. This mirrors web/src/viz/conditional.ts
// with the light palette (web/src/viz/palette.ts), which is what paper looks like.

var (
	printStatusColours = map[string]string{"good": "#0aac23", "warning": "#fbb315", "serious": "#f18a59", "critical": "#dc3c3d"}
	printDiverging     = [3]string{"#dc3c3d", "#efefef", "#2370cd"}
)

const (
	printSurface      = "#ffffff"
	printSequentialLo = "#cce3fd"
	printSequentialHi = "#1757ac"
	printBarPositive  = "#257de0"
	printBarNegative  = "#dc3c3d"
	// styleKeyPrefix names the row keys that carry the style of a cell.
	styleKeyPrefix = "_style:"
)

// cellStyler returns how the cell of a column in a row looks, nil when no rule
// touches it. values gives all cells of a column: rules compare a cell with them.
// Later rules win over earlier ones for the same property.
func cellStyler(rules []blockRule, values func(column string) []any) func(row int, column string) *layout.CellStyle {
	cols := map[string][]any{}
	stats := map[string]*[2]float64{}
	colFor := func(name string) []any {
		c, ok := cols[name]
		if !ok {
			c = values(name)
			cols[name] = c
		}
		return c
	}
	statsFor := func(name string) *[2]float64 {
		if s, ok := stats[name]; ok {
			return s
		}
		var s *[2]float64
		for _, v := range colFor(name) {
			n, ok := cellFloat(v)
			if !ok {
				continue
			}
			if s == nil {
				s = &[2]float64{n, n}
			}
			s[0], s[1] = min(s[0], n), max(s[1], n)
		}
		stats[name] = s
		return s
	}
	return func(row int, column string) *layout.CellStyle {
		var style layout.CellStyle
		touched := false
		for _, r := range rules {
			own := r.Column == column
			if !own && (r.Kind != "threshold" || !r.WholeRow) {
				continue
			}
			c := colFor(r.Column)
			var cell any
			if row < len(c) {
				cell = c[row]
			}
			switch r.Kind {
			case "threshold":
				if !ruleMatches(r, cell) {
					continue
				}
				tint := r.Tint
				if tint == "" {
					tint = printStatusColours[r.Status]
				}
				if _, ok := linearRGB(tint); !ok {
					continue
				}
				style.Fill = mixColours(printSurface, tint, 0.22)
				style.Colour = readableOn(style.Fill, "#191919")
				if own && printStatusColours[r.Status] != "" {
					style.Icon = r.Status
				}
			case "scale":
				n, ok := cellFloat(cell)
				s := statsFor(r.Column)
				if !ok || s == nil {
					continue
				}
				style.Fill = scaleColour(r, n, s[0], s[1])
				style.Colour = readableOn(style.Fill, "#0b0b0b")
			default: // data bar
				n, ok := cellFloat(cell)
				s := statsFor(r.Column)
				if !ok || s == nil {
					continue
				}
				lo, hi := min(0, s[0]), max(0, s[1])
				span := hi - lo
				if span == 0 {
					span = 1
				}
				zero, at := (0-lo)/span, (n-lo)/span
				colour := printBarPositive
				if n < 0 {
					colour = printBarNegative
				}
				style.Bar = &layout.CellBar{From: min(zero, at), To: max(zero, at), Colour: colour}
			}
			touched = true
		}
		if !touched {
			return nil
		}
		return &style
	}
}

// ruleMatches says whether a threshold rule holds for a cell.
func ruleMatches(r blockRule, cell any) bool {
	if r.Operator == "isNull" {
		return cell == nil
	}
	if cell == nil {
		return false
	}
	var want any
	if len(r.Value) > 0 && json.Unmarshal(r.Value, &want) != nil {
		return false
	}
	n, isNumber := cellFloat(cell)
	v, wantNumber := want.(float64)
	if r.Operator == "between" {
		return isNumber && wantNumber && r.Value2 != nil && n >= v && n <= *r.Value2
	}
	if wantNumber {
		if !isNumber {
			return false
		}
		switch r.Operator {
		case ">":
			return n > v
		case ">=":
			return n >= v
		case "<":
			return n < v
		case "<=":
			return n <= v
		case "=":
			return n == v
		case "!=":
			return n != v
		}
	}
	text := ""
	if want != nil {
		text = fmt.Sprint(want)
	}
	switch r.Operator {
	case "=":
		return printCellText(cell) == text
	case "!=":
		return printCellText(cell) != text
	}
	return false
}

// scaleColour is the colour of n on the rule's colour scale over a column that
// runs from lo to hi.
func scaleColour(r blockRule, n, lo, hi float64) string {
	if r.Min != nil {
		lo = *r.Min
	}
	if r.Max != nil {
		hi = *r.Max
	}
	clamp := func(t float64) float64 { return max(0, min(1, t)) }
	if r.Scale == "diverging" {
		mid := 0.0
		if r.Mid != nil {
			mid = *r.Mid
		}
		if n >= mid {
			t := 0.0
			if hi > mid {
				t = clamp((n - mid) / (hi - mid))
			}
			return mixColours(printDiverging[1], printDiverging[2], t)
		}
		t := 0.0
		if lo < mid {
			t = clamp((mid - n) / (mid - lo))
		}
		return mixColours(printDiverging[1], printDiverging[0], t)
	}
	t := 0.0
	if hi > lo {
		t = clamp((n - lo) / (hi - lo))
	}
	return mixColours(printSequentialLo, printSequentialHi, t)
}

// linearRGB parses "#rrggbb" into linear sRGB.
func linearRGB(hex string) ([3]float64, bool) {
	var out [3]float64
	if len(hex) != 7 || hex[0] != '#' {
		return out, false
	}
	n, err := strconv.ParseUint(hex[1:], 16, 32)
	if err != nil {
		return out, false
	}
	for i := range out {
		c := float64((n>>(16-8*i))&255) / 255
		if c <= 0.04045 {
			out[i] = c / 12.92
		} else {
			out[i] = math.Pow((c+0.055)/1.055, 2.4)
		}
	}
	return out, true
}

// mixColours mixes two colours in linear sRGB; t = 0 gives a, t = 1 gives b.
func mixColours(a, b string, t float64) string {
	ca, _ := linearRGB(a)
	cb, _ := linearRGB(b)
	var out [3]int
	for i := range out {
		c := ca[i] + (cb[i]-ca[i])*t
		if c <= 0.0031308 {
			c *= 12.92
		} else {
			c = 1.055*math.Pow(c, 1/2.4) - 0.055
		}
		out[i] = int(math.Round(max(0, min(1, c)) * 255))
	}
	return fmt.Sprintf("#%02x%02x%02x", out[0], out[1], out[2])
}

// readableOn picks dark or white text for a label on fill, by WCAG contrast.
func readableOn(fill, dark string) string {
	luminance := func(hex string) float64 {
		c, _ := linearRGB(hex)
		return 0.2126*c[0] + 0.7152*c[1] + 0.0722*c[2]
	}
	contrast := func(a, b string) float64 {
		x, y := luminance(a), luminance(b)
		return (max(x, y) + 0.05) / (min(x, y) + 0.05)
	}
	if contrast(fill, dark) >= contrast(fill, "#ffffff") {
		return dark
	}
	return "#ffffff"
}

// resultValues gives the cells of a column of the rows, for a cellStyler.
func resultValues(rows []map[string]any) func(string) []any {
	return func(column string) []any {
		out := make([]any, len(rows))
		for i, r := range rows {
			out[i] = r[column]
		}
		return out
	}
}

// styledRows copies rows and adds the style of each named column to them, under
// styleKeyPrefix+column. The query's rows are shared and stay untouched.
func styledRows(rows []map[string]any, columns []PrintColumn, rules []blockRule) []map[string]any {
	if len(rules) == 0 {
		return rows
	}
	style := cellStyler(rules, resultValues(rows))
	out := make([]map[string]any, len(rows))
	for i, r := range rows {
		c := make(map[string]any, len(r)+len(columns))
		for k, v := range r {
			c[k] = v
		}
		for _, col := range columns {
			if s := style(i, col.Name); s != nil {
				c[styleKeyPrefix+col.Name] = s
			}
		}
		out[i] = c
	}
	return out
}
