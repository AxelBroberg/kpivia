// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package api

import (
	"bytes"
	"context"
	"fmt"
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/AxelBroberg/kpivia/internal/api/gen"
	"github.com/AxelBroberg/kpivia/internal/content"
	"github.com/AxelBroberg/kpivia/internal/query"
	"github.com/AxelBroberg/kpivia/internal/schedule"
)

// exportDocumentData writes the tables and charts of a report tab as a
// workbook (one sheet each) or, when there is only one, as CSV. The caller has
// already been checked for view access and the download permission.
func (s *Server) exportDocumentData(ctx context.Context, svc *content.Service, item content.Item, reportIDs, blockIDs []string,
	format gen.ExportDocumentRequestFormat, given []promptAnswer, pageGiven []pageFilterAnswer,
) (gen.ExportDocumentResponseObject, error) {
	var tables []content.ExportTable
	var notes []string
	for _, reportID := range reportIDs {
		answers := pageGiven
		if len(reportIDs) > 1 {
			answers = pageAnswersFor(item.Definition, reportID, pageGiven)
		}
		results, err := s.documentResults(ctx, item, reportID, given, answers, content.MaxExportRows,
			fmt.Sprintf("A query of the document returns too many rows to export in full (the limit is %d or the data source's own). Narrow it with a filter.", content.MaxExportRows),
			exportResult)
		if err != nil {
			return nil, err
		}
		t, n, err := content.ExportTables(item.Definition, reportID, results)
		if err != nil {
			return nil, contentError(err)
		}
		tables, notes = append(tables, t...), append(notes, n...)
	}
	if len(blockIDs) > 0 {
		tables = slices.DeleteFunc(tables, func(t content.ExportTable) bool { return !slices.Contains(blockIDs, t.BlockID) })
	}
	if len(tables) == 0 {
		return nil, clientError(http.StatusUnprocessableEntity, strings.TrimSpace(
			"The saved document has no table or chart data to export here. "+strings.Join(notes, " ")))
	}
	sheets := make([]schedule.Sheet, len(tables))
	for i, t := range tables {
		sheets[i] = schedule.Sheet{Name: t.Name, Table: exportColumns(t)}
	}
	var data []byte
	if format == gen.ExportDocumentRequestFormatCsv {
		switch {
		case len(sheets) > 1:
			return nil, clientError(http.StatusUnprocessableEntity, "A CSV file holds one table and this report has several. Export to Excel instead.")
		case len(notes) > 0:
			return nil, clientError(http.StatusUnprocessableEntity, strings.Join(notes, " ")+" Export to Excel to get the rest, with a note on what is missing.")
		}
		text, err := sheets[0].Table.CSV()
		if err != nil {
			return nil, err
		}
		// The byte order mark makes Excel read the file as UTF-8.
		data = append([]byte("\uFEFF"), text...)
	} else {
		if len(notes) > 0 {
			rows := make([]any, len(notes))
			for i, n := range notes {
				rows[i] = n
			}
			sheets = append(sheets, schedule.Sheet{Name: "Notes", Table: &schedule.Table{
				Columns: []query.Column{{Name: "Note"}}, Data: [][]any{rows},
			}})
		}
		var err error
		if data, err = schedule.Workbook(sheets); err != nil {
			return nil, err
		}
	}
	if err := svc.RecordExport(ctx, content.KindDocument, item.ID, map[string]any{
		"format": string(format), "report": strings.Join(reportIDs, ","), "tables": len(tables),
	}); err != nil {
		return nil, err
	}
	body, size := bytes.NewReader(data), int64(len(data))
	if format == gen.ExportDocumentRequestFormatCsv {
		return gen.ExportDocument200TextcsvResponse{Body: body, ContentLength: size}, nil
	}
	return gen.ExportDocument200ApplicationvndOpenxmlformatsOfficedocumentSpreadsheetmlSheetResponse{Body: body, ContentLength: size}, nil
}

// exportColumns turns an export table into the column-major query table the
// encoders take.
func exportColumns(t content.ExportTable) *schedule.Table {
	out := &schedule.Table{Data: make([][]any, len(t.Columns))}
	for c, col := range t.Columns {
		out.Columns = append(out.Columns, query.Column{Name: col.Name, Label: col.Label, Type: col.Type, Format: col.Format})
		out.Data[c] = make([]any, len(t.Rows))
		for r, row := range t.Rows {
			out.Data[c][r] = row[col.Name]
		}
	}
	return out
}

// exportResult is printResult for a data file: values keep their precision.
// Dates become text, and a decimal that arrived as text becomes a number only
// when a number holds it exactly enough.
func exportResult(t *schedule.Table) content.PrintResult {
	res := content.PrintResult{}
	for _, c := range t.Columns {
		res.Columns = append(res.Columns, content.PrintColumn{Name: c.Name, Label: c.Label, Type: c.Type, Format: c.Format})
	}
	n := 0
	if len(t.Data) > 0 {
		n = len(t.Data[0])
	}
	res.Rows = make([]map[string]any, n)
	for i := range res.Rows {
		row := make(map[string]any, len(t.Columns))
		for c, col := range t.Columns {
			row[col.Name] = exportValue(col.Type, t.Data[c][i])
		}
		res.Rows[i] = row
	}
	return res
}

// maxExactDigits is how many significant digits a float64 (and Excel) keeps.
const maxExactDigits = 15

func exportValue(typ string, v any) any {
	switch x := v.(type) {
	case time.Time:
		return printValue(typ, x)
	case string:
		if typ != "integer" && typ != "decimal" && typ != "float" {
			return x
		}
		digits := strings.TrimLeft(strings.Replace(strings.TrimPrefix(x, "-"), ".", "", 1), "0")
		f, err := strconv.ParseFloat(x, 64)
		if err != nil || math.IsInf(f, 0) || math.IsNaN(f) || len(digits) > maxExactDigits {
			return x
		}
		return f
	}
	return v
}
