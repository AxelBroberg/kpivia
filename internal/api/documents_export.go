// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/AxelBroberg/kpivia/internal/api/gen"
	"github.com/AxelBroberg/kpivia/internal/authz"
	"github.com/AxelBroberg/kpivia/internal/content"
	"github.com/AxelBroberg/kpivia/internal/query"
	"github.com/AxelBroberg/kpivia/internal/report/layout"
	"github.com/AxelBroberg/kpivia/internal/report/pdf"
	"github.com/AxelBroberg/kpivia/internal/schedule"
)

var errEmptyPrint = clientError(http.StatusUnprocessableEntity,
	"There is nothing to print: the saved document has no blocks here. Add a block and save.")

// ExportDocument implements gen.StrictServerInterface. It loads the stored
// document and its stored queries, runs them as the caller (so the caller's
// row and column policies apply, ADR-0007) and prints the chosen report tab
// through the paginated report engine (ADR-0028). The request names a report
// and prompt answers only; it cannot carry a query or a layout.
func (s *Server) ExportDocument(ctx context.Context, req gen.ExportDocumentRequestObject) (gen.ExportDocumentResponseObject, error) {
	if req.Body == nil {
		return nil, errMissingBody
	}
	format := req.Body.Format
	if !format.Valid() {
		return nil, clientError(http.StatusBadRequest, "format must be pdf, xlsx or csv.")
	}
	svc, err := s.content()
	if err != nil {
		return nil, err
	}
	// GetItem needs view access to the document.
	item, err := svc.GetItem(ctx, content.KindDocument, req.DocumentId)
	if err != nil {
		return nil, contentError(err)
	}
	// Printing is an export, so the download permission of the report PDF applies too.
	if err := s.checker().Require(ctx, authz.ExportDownload); err != nil {
		return nil, err
	}
	given, pageGiven := exportAnswers(req.Body)
	item, reportIDs, err := exportTarget(item, req.Body)
	if err != nil {
		return nil, err
	}
	if format != gen.ExportDocumentRequestFormatPdf {
		return s.exportDocumentData(ctx, svc, item, reportIDs, deref(req.Body.BlockIds), format, given, pageGiven)
	}
	pages, err := s.printTabs(ctx, item, reportIDs, given, pageGiven)
	if err != nil {
		return nil, err
	}
	doc, err := pdf.Render(pages, pdf.Meta{Title: item.Name})
	if err != nil {
		return nil, err
	}
	if err := svc.RecordExport(ctx, content.KindDocument, item.ID, map[string]any{
		"format": "pdf", "report": strings.Join(reportIDs, ","), "pages": len(pages),
	}); err != nil {
		return nil, err
	}
	return gen.ExportDocument200ApplicationpdfResponse{Body: bytes.NewReader(doc), ContentLength: int64(len(doc))}, nil
}

// maxPreviewPages is how many pages a preview returns.
const maxPreviewPages = 20

// PreviewDocumentExport implements gen.StrictServerInterface: the pages
// ExportDocument would draw for the same request. Nothing is produced to
// keep, so it is not audited; the queries it runs are, as always.
func (s *Server) PreviewDocumentExport(ctx context.Context, req gen.PreviewDocumentExportRequestObject) (gen.PreviewDocumentExportResponseObject, error) {
	if req.Body == nil {
		return nil, errMissingBody
	}
	if req.Body.Format != gen.ExportDocumentRequestFormatPdf {
		return nil, clientError(http.StatusBadRequest, "Only a PDF has a preview.")
	}
	svc, err := s.content()
	if err != nil {
		return nil, err
	}
	item, err := svc.GetItem(ctx, content.KindDocument, req.DocumentId)
	if err != nil {
		return nil, contentError(err)
	}
	if err := s.checker().Require(ctx, authz.ExportDownload); err != nil {
		return nil, err
	}
	given, pageGiven := exportAnswers(req.Body)
	item, reportIDs, err := exportTarget(item, req.Body)
	if err != nil {
		return nil, err
	}
	pages, err := s.printTabs(ctx, item, reportIDs, given, pageGiven)
	if err != nil {
		return nil, err
	}
	raw, err := json.Marshal(map[string]any{"truncated": len(pages) > maxPreviewPages, "pages": pages[:min(len(pages), maxPreviewPages)]})
	if err != nil {
		return nil, err
	}
	var out gen.ReportPreview
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	return gen.PreviewDocumentExport200JSONResponse(out), nil
}

func exportAnswers(body *gen.ExportDocumentRequest) (given []promptAnswer, page []pageFilterAnswer) {
	for _, a := range deref(body.Prompts) {
		given = append(given, promptAnswer{ID: a.Id, Values: a.Values})
	}
	for _, a := range deref(body.PageFilters) {
		page = append(page, pageFilterAnswer{ID: a.Id, Values: a.Values})
	}
	return given, page
}

// exportTarget is the tabs a request exports, and the document with the
// request's page setup on them.
func exportTarget(item content.Item, body *gen.ExportDocumentRequest) (content.Item, []string, error) {
	ids := deref(body.ReportIds)
	if len(ids) == 0 {
		ids = []string{body.ReportId}
	}
	if len(ids) > 20 {
		return item, nil, clientError(http.StatusBadRequest, "At most 20 tabs can be exported at once.")
	}
	if body.Setup == nil {
		return item, ids, nil
	}
	setup, err := json.Marshal(body.Setup)
	if err != nil {
		return item, nil, err
	}
	def, err := content.WithPrintSetup(item.Definition, ids, setup)
	if err != nil {
		return item, nil, contentError(err)
	}
	item.Definition = def
	return item, ids, nil
}

// printTabs lays out the tabs one after another, leaving out empty ones.
func (s *Server) printTabs(ctx context.Context, item content.Item, reportIDs []string,
	given []promptAnswer, pageGiven []pageFilterAnswer,
) ([]layout.Page, error) {
	var pages []layout.Page
	for _, id := range reportIDs {
		empty, err := content.PrintEmpty(item.Definition, id)
		if err != nil {
			return nil, contentError(err)
		}
		if empty {
			continue
		}
		// The answers to page filters belong to the tab they were given on.
		answers := pageGiven
		if len(reportIDs) > 1 {
			answers = pageAnswersFor(item.Definition, id, pageGiven)
		}
		p, err := s.documentPages(ctx, item, id, given, answers)
		if err != nil {
			return nil, err
		}
		pages = append(pages, p...)
	}
	if len(pages) == 0 {
		return nil, errEmptyPrint
	}
	return pages, nil
}

// documentResults runs the queries of one report tab as the caller. A query
// with more than maxRows rows is refused with tooMany rather than cut off.
func (s *Server) documentResults(ctx context.Context, item content.Item, reportID string,
	given []promptAnswer, pageGiven []pageFilterAnswer, maxRows int64, tooMany string,
	convert func(*schedule.Table) content.PrintResult,
) (map[string]content.PrintResult, error) {
	// Check the answers once even when every query is a statement that ignores them.
	if _, err := checkPromptAnswers(content.DocumentPrompts(item.Definition), given); err != nil {
		return nil, err
	}
	refs, err := content.PrintQueryRefs(item.Definition, reportID)
	if err != nil {
		return nil, contentError(err)
	}
	if len(refs) > 0 && s.deps.Queries == nil {
		return nil, errNoQueries
	}
	results := map[string]content.PrintResult{}
	// The printed tab's page filters, with the viewer's answers, as the blocks
	// showed them: those of the whole tab, and for blocks of the section also
	// the filters scoped to it. Resolved once per section.
	// The answers are checked even when no query runs.
	whole, err := resolvePageFilters(item.Definition, reportID, "", pageGiven)
	if err != nil {
		return nil, err
	}
	pageBySection := map[string][]pageCondition{"": whole}
	for _, ref := range refs {
		id := ref.QueryID
		page, ok := pageBySection[ref.SectionID]
		if !ok {
			if page, err = resolvePageFilters(item.Definition, reportID, ref.SectionID, pageGiven); err != nil {
				return nil, err
			}
			pageBySection[ref.SectionID] = page
		}
		stored := findStoredQuery(item.Definition, id)
		if stored == nil {
			return nil, clientError(http.StatusUnprocessableEntity, "A block refers to a query the document does not have.")
		}
		tbl, err := s.runStoredQuery(ctx, item, *stored, given, page, maxRows)
		if err != nil {
			return nil, printError(err)
		}
		if tbl.Truncated {
			return nil, clientError(http.StatusUnprocessableEntity, tooMany)
		}
		s.annotateColumns(ctx, tbl)
		results[ref.Key()] = convert(tbl)
	}
	return results, nil
}

// documentPages runs the queries of one report tab as the caller and lays the
// tab out as printed pages.
func (s *Server) documentPages(ctx context.Context, item content.Item, reportID string,
	given []promptAnswer, pageGiven []pageFilterAnswer,
) ([]layout.Page, error) {
	results, err := s.documentResults(ctx, item, reportID, given, pageGiven, content.MaxPrintRows,
		fmt.Sprintf("A query of the document has more than %d rows; narrow it before printing.", content.MaxPrintRows), printResult)
	if err != nil {
		return nil, err
	}
	pd, err := content.BuildPrint(item.Definition, reportID, results)
	if err != nil {
		return nil, contentError(err)
	}
	pages, err := layout.WithRegion(pd.Definition, printRows(pd.Rows), nil, printSubreports(pd), formatRegion(ctx))
	if err != nil {
		switch {
		case errors.Is(err, layout.ErrTooLarge), errors.Is(err, layout.ErrInvalid):
			return nil, clientError(http.StatusUnprocessableEntity, err.Error())
		}
		return nil, contentError(err)
	}
	return pages, nil
}

// renderDocument prints every report tab of a document with its default
// prompt answers, as the subject in ctx. It is what a schedule sends.
func (s *Server) renderDocument(ctx context.Context, item content.Item) ([]byte, error) {
	var d struct {
		Reports []struct {
			ID string `json:"id"`
		} `json:"reports"`
	}
	if err := json.Unmarshal(item.Definition, &d); err != nil {
		return nil, fmt.Errorf("stored document: %w", err)
	}
	ids := make([]string, len(d.Reports))
	for i, r := range d.Reports {
		ids[i] = r.ID
	}
	pages, err := s.printTabs(ctx, item, ids, nil, nil)
	if err != nil {
		return nil, err
	}
	return pdf.Render(pages, pdf.Meta{Title: item.Name})
}

// queryRunError marks an error of executing a query, which the API reports
// differently from an error of building the request.
type queryRunError struct{ err error }

func (e queryRunError) Error() string { return e.err.Error() }
func (e queryRunError) Unwrap() error { return e.err }

func printError(err error) error {
	var run queryRunError
	if errors.As(err, &run) {
		return queryError(run.err)
	}
	return err
}

// runStoredQuery runs one stored query of a document as the caller.
func (s *Server) runStoredQuery(ctx context.Context, item content.Item, stored storedDocQuery,
	given []promptAnswer, page []pageCondition, maxRows int64,
) (*schedule.Table, error) {
	if _, combined := content.ParseCombination(stored.Query); combined {
		// The same code as running it: each operand as the caller, then the set operation.
		run := s.storedOperandRunner(ctx, item, given, page, nil, query.CacheUse, maxRows, uuid.Nil)
		part, err := combineStored(item.Definition, stored, run, int(maxRows), 1)
		if err != nil {
			return nil, err
		}
		return part.table(), nil
	}
	r, err := s.storedQueryRequest(ctx, item, stored, given, page, nil)
	if err != nil {
		return nil, err
	}
	r.MaxRows = maxRows
	x, err := s.deps.Queries.Run(ctx, s.principal(ctx), r)
	if err != nil {
		return nil, queryRunError{err}
	}
	tbl, err := schedule.CollectTable(ctx, x)
	if err != nil {
		return nil, queryRunError{err}
	}
	return tbl, nil
}

// blockTable is the result behind one table or chart of a document, with the
// default prompt answers and page filters, as the caller. An alert watches it.
func (s *Server) blockTable(ctx context.Context, item content.Item, blockID string) (*schedule.Table, error) {
	reportID, sectionID, queryID, err := content.BlockQuery(item.Definition, blockID)
	if err != nil {
		return nil, schedule.ErrUnsupported
	}
	stored := findStoredQuery(item.Definition, queryID)
	if stored == nil || s.deps.Queries == nil {
		return nil, schedule.ErrUnsupported
	}
	page, err := resolvePageFilters(item.Definition, reportID, sectionID, nil)
	if err != nil {
		return nil, err
	}
	tbl, err := s.runStoredQuery(ctx, item, *stored, nil, page, content.MaxPrintRows)
	if err != nil {
		return nil, err
	}
	// A total over a cut-off result would be wrong.
	if tbl.Truncated {
		return nil, schedule.ErrUnsupported
	}
	return tbl, nil
}

func printRows(rows []map[string]any) []layout.Row {
	out := make([]layout.Row, len(rows))
	for i, r := range rows {
		out[i] = layout.Row(r)
	}
	return out
}

// printSubreports resolves the engine's subreports, which are the blocks of
// the report tab, from results that were already run as the caller.
func printSubreports(pd *content.PrintDocument) layout.SubreportFunc {
	return func(reportID, _ string, link any) (layout.SubReport, error) {
		def, rows, err := pd.Subreport(reportID, link)
		if err != nil {
			return layout.SubReport{}, err
		}
		return layout.SubReport{Def: def, Rows: printRows(rows)}, nil
	}
}

// printResult turns a query table into the printable result: numbers as
// float64 and dates and times as text.
func printResult(t *schedule.Table) content.PrintResult {
	res := content.PrintResult{}
	for _, c := range t.Columns {
		res.Columns = append(res.Columns, content.PrintColumn{Name: c.Name, Label: c.Label, Type: c.Type, Format: c.Format, Combine: c.Combine})
	}
	n := 0
	if len(t.Data) > 0 {
		n = len(t.Data[0])
	}
	res.Rows = make([]map[string]any, n)
	for i := range res.Rows {
		row := make(map[string]any, len(t.Columns))
		for c, col := range t.Columns {
			row[col.Name] = printValue(col.Type, t.Data[c][i])
		}
		res.Rows[i] = row
	}
	return res
}

func printValue(typ string, v any) any {
	switch x := v.(type) {
	case nil:
		return nil
	case time.Time:
		if typ == "date" {
			return x.Format("2006-01-02")
		}
		return x.UTC().Format("2006-01-02 15:04")
	case string:
		if typ == "integer" || typ == "decimal" || typ == "float" {
			if f, err := strconv.ParseFloat(x, 64); err == nil {
				return f
			}
		}
		return x
	case int:
		return float64(x)
	case int32:
		return float64(x)
	case int64:
		return float64(x)
	case float32:
		return float64(x)
	}
	return v
}

// pageAnswersFor is the answers that belong to the page filters of one tab.
// The request answers the filters of the tab the viewer is on; other tabs
// print with their own stored values.
func pageAnswersFor(definition json.RawMessage, reportID string, given []pageFilterAnswer) []pageFilterAnswer {
	filters, ok := content.DocumentPageFilters(definition, reportID)
	if !ok {
		return nil
	}
	var out []pageFilterAnswer
	for _, a := range given {
		if slices.ContainsFunc(filters, func(f content.DocumentPageFilter) bool { return f.ID == a.ID }) {
			out = append(out, a)
		}
	}
	return out
}
