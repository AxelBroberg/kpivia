// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package schedule

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"strings"

	"github.com/xuri/excelize/v2"

	"github.com/AxelBroberg/kpivia/internal/platform/numfmt"
	"github.com/AxelBroberg/kpivia/internal/query"
)

// Table is a query result held in memory, column-major like the QueryResult
// contract.
type Table struct {
	Columns   []query.Column
	Data      [][]any
	Rows      int64
	Truncated bool
}

func (t *Table) rowCount() int {
	if len(t.Data) == 0 {
		return 0
	}
	return len(t.Data[0])
}

// header is the column's display label, falling back to its name.
func header(c query.Column) string {
	if c.Label != "" {
		return c.Label
	}
	return c.Name
}

// csvSafe neutralises spreadsheet formulas in text cells (CSV injection).
func csvSafe(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}

func cellString(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return csvSafe(x)
	default:
		return fmt.Sprint(x)
	}
}

// CSV encodes t as UTF-8 CSV with a header row.
func (t *Table) CSV() ([]byte, error) {
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	head := make([]string, len(t.Columns))
	for i, c := range t.Columns {
		head[i] = csvSafe(header(c))
	}
	if err := w.Write(head); err != nil {
		return nil, err
	}
	rec := make([]string, len(t.Columns))
	for r := 0; r < t.rowCount(); r++ {
		for c := range t.Columns {
			rec[c] = cellString(t.Data[c][r])
		}
		if err := w.Write(rec); err != nil {
			return nil, err
		}
	}
	w.Flush()
	return buf.Bytes(), w.Error()
}

// XLSX encodes t as a workbook with one sheet. Text is always stored as a
// string, never as a formula.
func (t *Table) XLSX() ([]byte, error) {
	f := excelize.NewFile()
	defer func() { _ = f.Close() }()
	sw, err := f.NewStreamWriter("Sheet1")
	if err != nil {
		return nil, err
	}
	row := make([]any, len(t.Columns))
	for i, c := range t.Columns {
		row[i] = header(c)
	}
	if err := sw.SetRow("A1", row); err != nil {
		return nil, err
	}
	// Number patterns are Excel's own syntax, so a column's pattern becomes
	// the cell's number format and the file shows what the screen shows.
	styles := make([]int, len(t.Columns))
	for i, c := range t.Columns {
		if _, ok := numfmt.Compile(c.Format); ok && c.Format != "" {
			code := c.Format
			id, err := f.NewStyle(&excelize.Style{CustomNumFmt: &code})
			if err != nil {
				return nil, err
			}
			styles[i] = id
		}
	}
	for r := 0; r < t.rowCount(); r++ {
		for c := range t.Columns {
			if styles[c] != 0 && isNumber(t.Data[c][r]) {
				row[c] = excelize.Cell{StyleID: styles[c], Value: t.Data[c][r]}
			} else {
				row[c] = t.Data[c][r]
			}
		}
		cell, _ := excelize.CoordinatesToCellName(1, r+2)
		if err := sw.SetRow(cell, row); err != nil {
			return nil, err
		}
	}
	if err := sw.Flush(); err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// rawCSV encodes t as CSV without formula neutralisation, for loading into a
// table where cells must keep their values.
func (t *Table) rawCSV() ([]byte, error) {
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	head := make([]string, len(t.Columns))
	for i, c := range t.Columns {
		head[i] = c.Name
	}
	if err := w.Write(head); err != nil {
		return nil, err
	}
	rec := make([]string, len(t.Columns))
	for r := 0; r < t.rowCount(); r++ {
		for c := range t.Columns {
			if v := t.Data[c][r]; v != nil {
				rec[c] = fmt.Sprint(v)
			} else {
				rec[c] = ""
			}
		}
		if err := w.Write(rec); err != nil {
			return nil, err
		}
	}
	w.Flush()
	return buf.Bytes(), w.Error()
}

func isNumber(v any) bool {
	switch v.(type) {
	case int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64, float32, float64:
		return true
	}
	return false
}
