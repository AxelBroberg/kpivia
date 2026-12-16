// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package api

import (
	"context"
	"errors"
	"net/http"

	"github.com/AxelBroberg/kpivia/internal/api/gen"
	"github.com/AxelBroberg/kpivia/internal/insight"
	"github.com/AxelBroberg/kpivia/internal/schedule"
	"github.com/AxelBroberg/kpivia/internal/semantic"
)

// insightExecutor runs the semantic queries of an insight computation as the
// subject in ctx: it goes through semanticRequestFor like the semantic query
// endpoint, so the subject needs a view grant on the data source and the
// compiled SQL carries their row and column policies.
type insightExecutor struct{ s *Server }

// Run implements insight.Executor.
func (e insightExecutor) Run(ctx context.Context, q *semantic.Query) (*insight.Table, error) {
	req, err := e.s.semanticRequestFor(ctx, q)
	if err != nil {
		return nil, err
	}
	x, err := e.s.deps.Queries.Run(ctx, e.s.principal(ctx), req)
	if err != nil {
		return nil, queryError(err)
	}
	t, err := schedule.CollectTable(ctx, x)
	if err != nil {
		return nil, queryError(err)
	}
	return &insight.Table{Data: t.Data, Truncated: t.Truncated}, nil
}

// insightError maps insight errors onto problem responses.
func insightError(err error) error {
	switch {
	case errors.Is(err, insight.ErrInvalidRequest), errors.Is(err, insight.ErrNotAnalysable):
		return clientError(http.StatusUnprocessableEntity, err.Error())
	}
	return err
}

// AnalyseMetricDrivers implements gen.StrictServerInterface.
func (s *Server) AnalyseMetricDrivers(ctx context.Context, r gen.AnalyseMetricDriversRequestObject) (gen.AnalyseMetricDriversResponseObject, error) {
	b := r.Body
	st, err := s.semanticStore()
	if err != nil {
		return nil, err
	}
	p, err := st.Project(ctx)
	if err != nil {
		return nil, err
	}
	req := insight.DriverRequest{
		Measure:       b.Measure,
		TimeDimension: b.TimeDimension,
		Current:       insight.Period{From: b.Current.From, To: b.Current.To},
		Previous:      insight.Period{From: b.Previous.From, To: b.Previous.To},
		Dimensions:    list(b.Dimensions),
		Segments:      list(b.Segments),
		TimeZone:      val(b.TimeZone),
		TopValues:     val(b.TopValues),
		MaxDimensions: val(b.MaxDimensions),
		MaxValues:     val(b.MaxValues),
	}
	for _, f := range list(b.Filters) {
		vs, err := values(f.Values)
		if err != nil {
			return nil, err
		}
		req.Filters = append(req.Filters, &semantic.QueryFilter{Field: f.Field, Op: semantic.FilterOp(f.Op), Values: vs})
	}
	res, err := insight.Drivers(ctx, p, insightExecutor{s}, req)
	if err != nil {
		return nil, insightError(err)
	}
	return gen.AnalyseMetricDrivers200JSONResponse(driverAnalysisToAPI(res)), nil
}

func driverAnalysisToAPI(r *insight.DriverResult) gen.DriverAnalysis {
	out := gen.DriverAnalysis{
		Measure: r.Measure, Label: r.Label, Kind: gen.DriverAnalysisKind(r.Kind),
		Previous: r.Previous, Current: r.Current, Change: r.Change, ChangePercent: r.ChangePercent,
		Summary:    r.Summary,
		Dimensions: []gen.DimensionDrivers{},
		Skipped: []struct {
			Dimension string `json:"dimension"`
			Reason    string `json:"reason"`
		}{},
	}
	for _, d := range r.Dimensions {
		dd := gen.DimensionDrivers{Dimension: d.Dimension, Label: d.Label, Values: d.Values, Concentration: d.Concentration, Drivers: []gen.Driver{}}
		for _, x := range d.Drivers {
			dd.Drivers = append(dd.Drivers, driverToAPI(x))
		}
		if d.Other != nil {
			o := driverToAPI(*d.Other)
			dd.Other = &o
		}
		out.Dimensions = append(out.Dimensions, dd)
	}
	for _, sk := range r.Skipped {
		out.Skipped = append(out.Skipped, struct {
			Dimension string `json:"dimension"`
			Reason    string `json:"reason"`
		}{sk.Dimension, sk.Reason})
	}
	return out
}

func driverToAPI(d insight.Driver) gen.Driver {
	return gen.Driver{Value: d.Value, Previous: d.Previous, Current: d.Current, Change: d.Change, Rate: d.Rate, Mix: d.Mix, Share: d.Share}
}
