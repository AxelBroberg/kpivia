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
	"strconv"
	"time"

	"github.com/google/uuid"

	"github.com/AxelBroberg/kpivia/internal/api/gen"
	"github.com/AxelBroberg/kpivia/internal/auth"
	"github.com/AxelBroberg/kpivia/internal/content"
	"github.com/AxelBroberg/kpivia/internal/report"
	"github.com/AxelBroberg/kpivia/internal/report/layout"
	"github.com/AxelBroberg/kpivia/internal/report/pdf"
	"github.com/AxelBroberg/kpivia/internal/schedule"
)

// maxReportRows caps the rows of one report run.
const maxReportRows = 100_000

// RenderReportPdf implements gen.StrictServerInterface. The first dataset
// runs through the semantic query path as the caller (ADR-0007 policies),
// so a printed report never shows more than the caller may see. Query
// execution is audited by the query service.
func (s *Server) RenderReportPdf(ctx context.Context, r gen.RenderReportPdfRequestObject) (gen.RenderReportPdfResponseObject, error) {
	svc, err := s.content()
	if err != nil {
		return nil, err
	}
	item, err := svc.GetItem(ctx, content.KindReport, r.ReportId)
	if err != nil {
		return nil, contentError(err)
	}
	var supplied []string
	if r.Params.Param != nil {
		supplied = *r.Params.Param
	}
	doc, err := s.renderReportItem(ctx, item, supplied)
	if err != nil {
		return nil, err
	}
	return gen.RenderReportPdf200ApplicationpdfResponse{Body: bytes.NewReader(doc), ContentLength: int64(len(doc))}, nil
}

// tableRows turns a column-major result into rows keyed by column name.
func tableRows(t *schedule.Table) []layout.Row {
	n := 0
	if len(t.Data) > 0 {
		n = len(t.Data[0])
	}
	rows := make([]layout.Row, n)
	for i := range rows {
		row := make(layout.Row, len(t.Columns))
		for c, col := range t.Columns {
			row[col.Name] = t.Data[c][i]
		}
		rows[i] = row
	}
	return rows
}

// previewRows caps the rows of an on-screen preview.
const previewRows = 500

// PreviewReport implements gen.StrictServerInterface. It lays out an
// unsaved design with the caller's own data for the on-screen preview.
func (s *Server) PreviewReport(ctx context.Context, r gen.PreviewReportRequestObject) (gen.PreviewReportResponseObject, error) {
	if r.Body == nil {
		return nil, errMissingBody
	}
	def, err := json.Marshal(r.Body.Definition)
	if err != nil {
		return nil, clientError(http.StatusBadRequest, "The design is not valid JSON.")
	}
	if err := content.ValidateReport(def); err != nil {
		return nil, clientError(http.StatusUnprocessableEntity, err.Error())
	}
	var supplied []string
	if r.Body.Params != nil {
		supplied = *r.Body.Params
	}
	pages, truncated, err := s.runReport(ctx, def, supplied, previewRows)
	if err != nil {
		return nil, err
	}
	raw, err := json.Marshal(map[string]any{"truncated": truncated, "pages": pages})
	if err != nil {
		return nil, err
	}
	var out gen.ReportPreview
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	return gen.PreviewReport200JSONResponse(out), nil
}

// reportData runs the first dataset of a report definition as the caller in
// ctx, capped at maxRows. The table's Truncated says rows were left out.
func (s *Server) reportData(ctx context.Context, definition json.RawMessage, supplied []string, maxRows int) (*schedule.Table, map[string]any, error) {
	var def struct {
		Datasets []struct {
			Query json.RawMessage `json:"query"`
		} `json:"datasets"`
	}
	if err := json.Unmarshal(definition, &def); err != nil || len(def.Datasets) == 0 {
		return nil, nil, clientError(http.StatusUnprocessableEntity, "The report has no dataset.")
	}
	params, err := report.ResolveParams(definition, supplied)
	if err != nil {
		return nil, nil, clientError(http.StatusBadRequest, err.Error())
	}
	bound, err := report.Bind(def.Datasets[0].Query, params)
	if err != nil {
		return nil, nil, clientError(http.StatusUnprocessableEntity, err.Error())
	}
	var sq gen.SemanticQuery
	if err := json.Unmarshal(bound, &sq); err != nil {
		return nil, nil, clientError(http.StatusUnprocessableEntity, "The dataset query is not a semantic query.")
	}
	req, err := s.semanticRequest(ctx, sq)
	if err != nil {
		return nil, nil, err
	}
	req.MaxRows = int64(maxRows)
	x, err := s.deps.Queries.Run(ctx, s.principal(ctx), req)
	if err != nil {
		return nil, nil, queryError(err)
	}
	tbl, err := schedule.CollectTable(ctx, x)
	if err != nil {
		return nil, nil, queryError(err)
	}
	s.annotateColumns(ctx, tbl)
	return tbl, params, nil
}

// runReport lays out a report's data as pages; truncated says rows were left out.
func (s *Server) runReport(ctx context.Context, definition json.RawMessage, supplied []string, maxRows int) ([]layout.Page, bool, error) {
	tbl, params, err := s.reportData(ctx, definition, supplied, maxRows)
	if err != nil {
		return nil, false, err
	}
	pages, err := layout.WithRegion(definition, tableRows(tbl), params, s.subreportFunc(ctx), formatRegion(ctx))
	if err != nil {
		if errors.Is(err, layout.ErrTooLarge) || errors.Is(err, layout.ErrInvalid) {
			return nil, false, clientError(http.StatusUnprocessableEntity, err.Error())
		}
		return nil, false, err
	}
	return pages, tbl.Truncated, nil
}

// maxSubreportRows caps the rows of one subreport run.
const maxSubreportRows = 10_000

// subreportFunc loads and runs subreports as the caller in ctx: the caller
// needs view access to the subreport, and its dataset runs with the caller's
// own data policies, like the report itself.
func (s *Server) subreportFunc(ctx context.Context) layout.SubreportFunc {
	return func(reportID, linkParam string, link any) (layout.SubReport, error) {
		id, err := uuid.Parse(reportID)
		if err != nil {
			return layout.SubReport{}, clientError(http.StatusUnprocessableEntity, "A subreport names an invalid report.")
		}
		svc, err := s.content()
		if err != nil {
			return layout.SubReport{}, err
		}
		item, err := svc.GetItem(ctx, content.KindReport, id)
		if err != nil {
			return layout.SubReport{}, contentError(err)
		}
		var supplied []string
		if linkParam != "" {
			supplied = []string{linkParam + "=" + linkString(link)}
		}
		tbl, params, err := s.reportData(ctx, item.Definition, supplied, maxSubreportRows)
		if err != nil {
			return layout.SubReport{}, err
		}
		if tbl.Truncated {
			return layout.SubReport{}, clientError(http.StatusUnprocessableEntity, "A subreport has more than 10,000 rows; narrow its dataset.")
		}
		return layout.SubReport{Def: item.Definition, Rows: tableRows(tbl), Params: params}, nil
	}
}

// linkString is the text of a linked field value, as a report parameter.
func linkString(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case time.Time:
		return x.Format("2006-01-02")
	default:
		return fmt.Sprint(x)
	}
}

// reportTable returns the whole dataset of a stored report, refusing a
// result over the row cap instead of exporting part of it.
func (s *Server) reportTable(ctx context.Context, item content.Item, supplied []string) (*schedule.Table, error) {
	tbl, _, err := s.reportData(ctx, item.Definition, supplied, maxReportRows)
	if err != nil {
		return nil, err
	}
	if tbl.Truncated {
		return nil, clientError(http.StatusUnprocessableEntity, "The report has more than 100,000 rows; narrow the dataset.")
	}
	return tbl, nil
}

// RenderReportCsv implements gen.StrictServerInterface.
func (s *Server) RenderReportCsv(ctx context.Context, r gen.RenderReportCsvRequestObject) (gen.RenderReportCsvResponseObject, error) {
	data, err := s.exportReport(ctx, r.ReportId, r.Params.Param, (*schedule.Table).CSV)
	if err != nil {
		return nil, err
	}
	return gen.RenderReportCsv200TextcsvResponse{Body: bytes.NewReader(data), ContentLength: int64(len(data))}, nil
}

// RenderReportXlsx implements gen.StrictServerInterface.
func (s *Server) RenderReportXlsx(ctx context.Context, r gen.RenderReportXlsxRequestObject) (gen.RenderReportXlsxResponseObject, error) {
	data, err := s.exportReport(ctx, r.ReportId, r.Params.Param, (*schedule.Table).XLSX)
	if err != nil {
		return nil, err
	}
	return gen.RenderReportXlsx200ApplicationvndOpenxmlformatsOfficedocumentSpreadsheetmlSheetResponse{Body: bytes.NewReader(data), ContentLength: int64(len(data))}, nil
}

func (s *Server) exportReport(ctx context.Context, id uuid.UUID, param *[]string, enc func(*schedule.Table) ([]byte, error)) ([]byte, error) {
	svc, err := s.content()
	if err != nil {
		return nil, err
	}
	item, err := svc.GetItem(ctx, content.KindReport, id)
	if err != nil {
		return nil, contentError(err)
	}
	var supplied []string
	if param != nil {
		supplied = *param
	}
	tbl, err := s.reportTable(ctx, item, supplied)
	if err != nil {
		return nil, err
	}
	return enc(tbl)
}

// renderReportItem runs a stored report as the caller in ctx and returns the
// PDF. A result over the row cap is refused instead of printing part of it.
func (s *Server) renderReportItem(ctx context.Context, item content.Item, supplied []string) ([]byte, error) {
	pages, truncated, err := s.runReport(ctx, item.Definition, supplied, maxReportRows)
	if err != nil {
		return nil, err
	}
	if truncated {
		return nil, clientError(http.StatusUnprocessableEntity, "The report has more than 100,000 rows; narrow the dataset.")
	}
	return pdf.Render(pages, pdf.Meta{Title: item.Name})
}

// ReportRenderer renders reports for the scheduler. It takes the path of the
// PDF endpoint, so the subject in ctx needs view access on the data source
// and carries its own row and column policies.
type ReportRenderer struct{ s *Server }

// NewReportRenderer builds a ReportRenderer from the same dependencies as the
// API server.
func NewReportRenderer(d Deps) ReportRenderer { return ReportRenderer{s: NewServer(d)} }

// RenderPDF implements schedule.ReportRenderer. Parameters take their
// declared defaults.
func (r ReportRenderer) RenderPDF(ctx context.Context, item content.Item) ([]byte, error) {
	return r.s.renderReportItem(ctx, item, nil)
}

// RenderTable implements schedule.ReportRenderer: the report's dataset, for
// CSV and Excel attachments.
func (r ReportRenderer) RenderTable(ctx context.Context, item content.Item) (*schedule.Table, error) {
	return r.s.reportTable(ctx, item, nil)
}

// RenderDocument implements schedule.ReportRenderer.
func (r ReportRenderer) RenderDocument(ctx context.Context, item content.Item) ([]byte, error) {
	return r.s.renderDocument(ctx, item)
}

// DocumentTable implements schedule.ReportRenderer.
func (r ReportRenderer) DocumentTable(ctx context.Context, item content.Item, blockID string) (*schedule.Table, error) {
	return r.s.blockTable(ctx, item, blockID)
}

// formatRegion is the number and date format region of the person in ctx;
// empty when there is none.
func formatRegion(ctx context.Context) string {
	if p, ok := auth.PrincipalFrom(ctx); ok {
		return p.User.FormatRegion
	}
	return ""
}
