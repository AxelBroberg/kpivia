// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package content

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// This file turns the tables and charts of one report tab into plain tables
// for a data export (Excel or CSV), from the same query results printing uses.

// MaxExportRows caps the rows of one stored query in a data export. A query
// with more rows is refused, so a file never holds part of the data.
const MaxExportRows = 100_000

// maxExportColumns is Excel's column limit.
const maxExportColumns = 16_384

// ExportTable is the data of one table or chart block.
type ExportTable struct {
	BlockID string
	Name    string
	Columns []PrintColumn
	Rows    []map[string]any
}

// ExportTables returns the data of the tables and charts of a report tab, in
// reading order, and notes on anything that is left out. A table holds the
// rows its block shows (ranked and sorted, with every row), a cross table is
// pivoted as on screen, and the blocks of a section get the section's
// dimension as their first column.
func ExportTables(definition json.RawMessage, reportID string, results map[string]PrintResult) ([]ExportTable, []string, error) {
	p, err := readPrintPlan(definition, reportID)
	if err != nil {
		return nil, nil, err
	}
	var queries struct {
		Queries []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"queries"`
	}
	if err := json.Unmarshal(definition, &queries); err != nil {
		return nil, nil, fmt.Errorf("%w: document definition: fields have the wrong types", ErrInvalid)
	}
	queryName := map[string]string{}
	for _, q := range queries.Queries {
		queryName[q.ID] = q.Name
	}
	var out []ExportTable
	var notes []string
	blocks := append([]printBlock(nil), p.head...)
	for _, s := range p.sections {
		blocks = append(blocks, s.body...)
	}
	for _, b := range blocks {
		if (b.Type != "table" && b.Type != "chart") || b.QueryID == "" || len(b.Assignment) == 0 {
			continue
		}
		name := queryName[b.QueryID]
		if name == "" {
			name = "Table"
		}
		res, ok := printResult(results, b.QueryID, b.SectionID)
		if !ok {
			return nil, nil, fmt.Errorf("%w: a query a block needs was not run", ErrInvalid)
		}
		section := ""
		sec := p.section(b.SectionID)
		if sec != nil {
			if _, has := res.column(sec.dimension); has {
				section = sec.dimension
			}
		}
		t, skipped := exportTable(b, res, section, sec)
		if skipped > 0 {
			notes = append(notes, fmt.Sprintf("%s: %d column(s) are left out. Merged dimensions, other queries and variables are only shown on screen.", name, skipped))
		}
		if len(t.Columns) == 0 {
			continue
		}
		if len(t.Columns) > maxExportColumns {
			return nil, nil, fmt.Errorf("%w: a cross table has too many columns to export", ErrInvalid)
		}
		t.Name, t.BlockID = name, b.ID
		out = append(out, t)
	}
	return out, notes, nil
}

func exportTable(b printBlock, res PrintResult, section string, ps *printSection) (ExportTable, int) {
	var items []string
	cross := b.Type == "table" && b.Kind == "cross"
	switch {
	case cross:
		items = append(append(b.slot("rows"), b.slot("columns")...), b.slot("values")...)
	case b.Type == "chart":
		items = append(append(b.slot("category"), b.slot("series")...), b.slot("values")...)
	default:
		items = b.slot("fields")
	}
	plain, skipped := plainItems(items)
	hidden := b.blockFormat().ColumnStyle
	var cols []PrintColumn
	seen := map[string]bool{}
	for _, name := range plain {
		c, ok := res.column(name)
		switch {
		case !ok:
			skipped++
		case !seen[name] && !hidden[name].Hidden:
			seen[name] = true
			cols = append(cols, c)
		}
	}

	// Ranking and sorts apply within each value of the section, as on screen.
	groups := [][]map[string]any{res.Rows}
	if section != "" {
		index := map[string]int{}
		groups = nil
		for _, r := range res.Rows {
			k := fmt.Sprint(r[section])
			i, ok := index[k]
			if !ok {
				i = len(groups)
				index[k] = i
				groups = append(groups, nil)
			}
			groups[i] = append(groups[i], r)
		}
		slices.SortStableFunc(groups, func(x, y []map[string]any) int {
			c := compareCells(x[0][section], y[0][section])
			if strings.EqualFold(ps.sort, "desc") {
				return -c
			}
			return c
		})
	}
	var rows []map[string]any
	for _, g := range groups {
		rows = append(rows, shapeRows(res, g, b)...)
	}

	lead := []PrintColumn(nil)
	if c, ok := res.column(section); ok && !seen[section] {
		lead = append(lead, c)
	}
	if cross {
		if t, ok := pivotTable(b, res, rows, lead, seen); ok {
			return t, skipped
		}
	}
	return ExportTable{Columns: append(lead, cols...), Rows: rows}, skipped
}

// pivotTable lays a cross table out as on screen: one column per row field,
// then one per column value, summing the measure. ok is false when the block
// has no measure or no dimension to pivot, and the rows are exported as they
// are.
func pivotTable(b printBlock, res PrintResult, rows []map[string]any, lead []PrintColumn, shown map[string]bool) (ExportTable, bool) {
	keep := func(slot string) []PrintColumn {
		items, _ := plainItems(b.slot(slot))
		var out []PrintColumn
		for _, name := range items {
			if c, ok := res.column(name); ok && shown[name] {
				out = append(out, c)
			}
		}
		return out
	}
	rowCols, colCols, values := keep("rows"), keep("columns"), keep("values")
	if len(values) == 0 || len(rowCols)+len(colCols) == 0 {
		return ExportTable{}, false
	}
	measure := values[0]
	rowCols = append(lead, rowCols...)
	key := func(r map[string]any, cols []PrintColumn) (string, string) {
		parts := make([]string, len(cols))
		for i, c := range cols {
			parts[i] = printCellText(r[c.Name])
		}
		return strings.Join(parts, "\x00"), strings.Join(parts, " / ")
	}
	rowIndex, colIndex := map[string]int{}, map[string]int{}
	var out []map[string]any
	var labels []string
	sums := map[[2]int]float64{}
	for _, r := range rows {
		rk, _ := key(r, rowCols)
		ck, label := key(r, colCols)
		ri, ok := rowIndex[rk]
		if !ok {
			ri = len(out)
			rowIndex[rk] = ri
			row := map[string]any{}
			for i, c := range rowCols {
				row["r"+fmt.Sprint(i)] = r[c.Name]
			}
			out = append(out, row)
		}
		ci, ok := colIndex[ck]
		if !ok {
			ci = len(labels)
			colIndex[ck] = ci
			labels = append(labels, label)
		}
		if n, ok := cellFloat(r[measure.Name]); ok {
			sums[[2]int{ri, ci}] += n
			out[ri]["c"+fmt.Sprint(ci)] = sums[[2]int{ri, ci}]
		}
	}
	t := ExportTable{Rows: out}
	for i, c := range rowCols {
		c.Label = printColumnLabel(c)
		c.Name = "r" + fmt.Sprint(i)
		t.Columns = append(t.Columns, c)
	}
	for i, label := range labels {
		if len(colCols) == 0 {
			label = printColumnLabel(measure)
		}
		c := measure
		c.Name, c.Label = "c"+fmt.Sprint(i), label
		t.Columns = append(t.Columns, c)
	}
	return t, true
}
