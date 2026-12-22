// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package content

import (
	"fmt"
	"strconv"
	"unicode"
)

// Limits of a printed horizontal table or form, as on screen.
const (
	maxPrintHorizontalRecords = 50
	maxPrintFormRecords       = 1
)

// cellPadMM is the room a cell needs beside its text.
const cellPadMM = 3.0

// textMM estimates the width of text in Helvetica at size points, a little
// generously (bold included), so that a column is not too narrow for it.
func textMM(s string, size float64) float64 {
	em := 0.0
	for _, r := range s {
		switch {
		case unicode.IsUpper(r):
			em += 0.72
		case unicode.IsDigit(r):
			em += 0.58
		case unicode.IsSpace(r) || unicode.IsPunct(r):
			em += 0.33
		default:
			em += 0.56
		}
	}
	return em * size * 0.3528
}

// transposedBands lays a horizontal table or a form out as on screen: one line
// per field, its name first and then one column per record. Records that do not
// fit the page width continue in further groups below, each with the names
// again. It returns the bands and the rows they print.
func transposedBands(res PrintResult, rows []map[string]any, items []string, records int,
	left, width, pageWidth float64, bf blockFormat,
) ([]map[string]any, []map[string]any, []string) {
	cols, notes := printColumns(res, items, bf)
	if len(cols) == 0 || len(rows) == 0 {
		return nil, nil, notes
	}
	if len(rows) > records {
		if records > maxPrintFormRecords {
			notes = append(notes, fmt.Sprintf("Only the first %d records are printed.", records))
		}
		rows = rows[:records]
	}
	size := 9.0
	natural := func(texts ...string) float64 {
		longest := 0.0
		for _, t := range texts {
			longest = max(longest, textMM(t, size))
		}
		return longest + cellPadMM
	}
	labels := make([]string, len(cols))
	for i, c := range cols {
		labels[i] = printColumnLabel(c)
	}
	nameW := min(natural(labels...), pageWidth/2)
	widths := make([]float64, len(rows))
	total := nameW
	for j, r := range rows {
		texts := make([]string, len(cols))
		for i, c := range cols {
			texts[i] = printCellText(r[c.Name])
		}
		widths[j] = min(natural(texts...), pageWidth-nameW)
		total += widths[j]
	}
	// Spread over the block's width when everything fits in it, as the screen does.
	scale := 1.0
	if total < width {
		scale = width / total
	} else if total > pageWidth-left {
		left = 0
	}

	var out []map[string]any
	var elements []any
	group, x := 0, nameW*scale
	start := func() {
		for i := range cols {
			id := group*len(cols) + i
			out = append(out, map[string]any{"_id": float64(id), "_name": labels[i]})
			el := map[string]any{"type": "field", "field": "_name", "x": left, "y": 0, "w": nameW * scale, "h": printRowH,
				"size": size, "bold": true, "align": "left", "border": "b", "borderColour": "#e2e8f0",
				"visibleIf": "[_id] = " + strconv.Itoa(id)}
			if i%2 == 0 {
				el["fill"] = "#f8fafc"
			}
			elements = append(elements, el)
		}
		x = nameW * scale
	}
	start()
	for j, r := range rows {
		w := widths[j] * scale
		if x+w > pageWidth-left+1e-9 && x > nameW*scale+1e-9 {
			out = append(out, map[string]any{"_id": -1.0})
			group++
			start()
		}
		for i, c := range cols {
			id := group*len(cols) + i
			key := "_" + strconv.Itoa(j)
			// The group's rows are the last len(cols) rows.
			row := out[len(out)-len(cols)+i]
			row[key] = r[c.Name]
			if r[c.Name] == nil {
				row[key] = "–"
			}
			if st, ok := r[styleKeyPrefix+c.Name]; ok {
				row[styleKeyPrefix+key+":"+c.Name] = st
			}
			el := map[string]any{"styleField": styleKeyPrefix + key + ":" + c.Name, "type": "field", "field": key, "x": left + x, "y": 0, "w": w, "h": printRowH,
				"size": size, "align": "left", "border": "b", "borderColour": "#e2e8f0",
				"visibleIf": "[_id] = " + strconv.Itoa(id)}
			if numericType(c.Type) {
				el["format"] = columnPattern(c, bf)
				if isMeasureColumn(c) {
					el["align"] = "right"
				}
			}
			if a := bf.ColumnStyle[c.Name].Align; a != "" {
				el["align"] = a
			}
			if bf.ColumnStyle[c.Name].Bold {
				el["bold"] = true
			}
			if i%2 == 0 {
				el["fill"] = "#f8fafc"
			}
			elements = append(elements, el)
		}
		x += w
	}
	return []map[string]any{{"id": "rows", "type": "detail", "height": printRowH, "elements": elements}}, out, notes
}
