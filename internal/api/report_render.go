// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/AxelBroberg/kpivia/internal/api/gen"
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

// runReport runs the first dataset of a report definition as the caller in
// ctx, capped at maxRows (truncated says rows were left out), and lays it out.
func (s *Server) runReport(ctx context.Context, definition json.RawMessage, supplied []string, maxRows int) ([]layout.Page, bool, error) {
	var def struct {
		Datasets []struct {
			Query json.RawMessage `json:"query"`
		} `json:"datasets"`
	}
	if err := json.Unmarshal(definition, &def); err != nil || len(def.Datasets) == 0 {
		return nil, false, clientError(http.StatusUnprocessableEntity, "The report has no dataset.")
	}
	params, err := report.ResolveParams(definition, supplied)
	if err != nil {
		return nil, false, clientError(http.StatusBadRequest, err.Error())
	}
	bound, err := report.Bind(def.Datasets[0].Query, params)
	if err != nil {
		return nil, false, clientError(http.StatusUnprocessableEntity, err.Error())
	}
	var sq gen.SemanticQuery
	if err := json.Unmarshal(bound, &sq); err != nil {
		return nil, false, clientError(http.StatusUnprocessableEntity, "The dataset query is not a semantic query.")
	}
	req, err := s.semanticRequest(ctx, sq)
	if err != nil {
		return nil, false, err
	}
	req.MaxRows = int64(maxRows)
	x, err := s.deps.Queries.Run(ctx, s.principal(ctx), req)
	if err != nil {
		return nil, false, queryError(err)
	}
	tbl, err := schedule.CollectTable(ctx, x)
	if err != nil {
		return nil, false, queryError(err)
	}
	pages, err := layout.With(definition, tableRows(tbl), params)
	if err != nil {
		if errors.Is(err, layout.ErrTooLarge) || errors.Is(err, layout.ErrInvalid) {
			return nil, false, clientError(http.StatusUnprocessableEntity, err.Error())
		}
		return nil, false, err
	}
	return pages, tbl.Truncated, nil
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
