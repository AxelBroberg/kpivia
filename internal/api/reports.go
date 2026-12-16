// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package api

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/AxelBroberg/kpivia/internal/api/gen"
	"github.com/AxelBroberg/kpivia/internal/content"
)

func toAPIReport(i content.Item) (gen.Report, error) {
	var def gen.ReportDefinition
	if err := json.Unmarshal(i.Definition, &def); err != nil {
		return gen.Report{}, fmt.Errorf("stored report definition: %w", err)
	}
	return gen.Report{
		Id: i.ID, Kind: gen.ReportKind(i.Kind), CollectionId: i.CollectionID, Name: i.Name, Description: i.Description,
		Version: i.Version, CreatedBy: i.CreatedBy, UpdatedBy: i.UpdatedBy, CreatedAt: i.CreatedAt, UpdatedAt: i.UpdatedAt,
		Definition: def,
	}, nil
}

func reportInput(name string, description *string, def gen.ReportDefinition, comment *string) (content.ItemInput, error) {
	raw, err := json.Marshal(def)
	if err != nil {
		return content.ItemInput{}, fmt.Errorf("%w: definition", content.ErrInvalid)
	}
	return content.ItemInput{Name: name, Description: deref(description), Definition: raw, Comment: deref(comment)}, nil
}

// CreateReport implements gen.StrictServerInterface.
func (s *Server) CreateReport(ctx context.Context, req gen.CreateReportRequestObject) (gen.CreateReportResponseObject, error) {
	svc, err := s.content()
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, errMissingBody
	}
	in, err := reportInput(req.Body.Name, req.Body.Description, req.Body.Definition, req.Body.Comment)
	if err != nil {
		return nil, contentError(err)
	}
	item, err := svc.CreateItem(ctx, content.KindReport, req.Body.CollectionId, in)
	if err != nil {
		return nil, contentError(err)
	}
	q, err := toAPIReport(item)
	if err != nil {
		return nil, err
	}
	return gen.CreateReport201JSONResponse(q), nil
}

// GetReport implements gen.StrictServerInterface.
func (s *Server) GetReport(ctx context.Context, req gen.GetReportRequestObject) (gen.GetReportResponseObject, error) {
	svc, err := s.content()
	if err != nil {
		return nil, err
	}
	item, err := svc.GetItem(ctx, content.KindReport, req.ReportId)
	if err != nil {
		return nil, contentError(err)
	}
	q, err := toAPIReport(item)
	if err != nil {
		return nil, err
	}
	return gen.GetReport200JSONResponse(q), nil
}

// UpdateReport implements gen.StrictServerInterface.
func (s *Server) UpdateReport(ctx context.Context, req gen.UpdateReportRequestObject) (gen.UpdateReportResponseObject, error) {
	svc, err := s.content()
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, errMissingBody
	}
	in, err := reportInput(req.Body.Name, req.Body.Description, req.Body.Definition, req.Body.Comment)
	if err != nil {
		return nil, contentError(err)
	}
	item, err := svc.UpdateItem(ctx, content.KindReport, req.ReportId, req.Body.Version, in)
	if err != nil {
		return nil, contentError(err)
	}
	q, err := toAPIReport(item)
	if err != nil {
		return nil, err
	}
	return gen.UpdateReport200JSONResponse(q), nil
}

// DeleteReport implements gen.StrictServerInterface.
func (s *Server) DeleteReport(ctx context.Context, req gen.DeleteReportRequestObject) (gen.DeleteReportResponseObject, error) {
	svc, err := s.content()
	if err != nil {
		return nil, err
	}
	if err := svc.DeleteItem(ctx, content.KindReport, req.ReportId); err != nil {
		return nil, contentError(err)
	}
	return gen.DeleteReport204Response{}, nil
}

// MoveReport implements gen.StrictServerInterface.
func (s *Server) MoveReport(ctx context.Context, req gen.MoveReportRequestObject) (gen.MoveReportResponseObject, error) {
	svc, err := s.content()
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, errMissingBody
	}
	item, err := svc.MoveItem(ctx, content.KindReport, req.ReportId, req.Body.CollectionId)
	if err != nil {
		return nil, contentError(err)
	}
	q, err := toAPIReport(item)
	if err != nil {
		return nil, err
	}
	return gen.MoveReport200JSONResponse(q), nil
}

// ListReportVersions implements gen.StrictServerInterface.
func (s *Server) ListReportVersions(ctx context.Context, req gen.ListReportVersionsRequestObject) (gen.ListReportVersionsResponseObject, error) {
	svc, err := s.content()
	if err != nil {
		return nil, err
	}
	list, err := svc.ListVersions(ctx, content.KindReport, req.ReportId)
	if err != nil {
		return nil, contentError(err)
	}
	out := gen.ListReportVersions200JSONResponse{Items: make([]gen.VersionSummary, 0, len(list))}
	for _, v := range list {
		out.Items = append(out.Items, toAPIVersionSummary(v))
	}
	return out, nil
}

// GetReportVersion implements gen.StrictServerInterface.
func (s *Server) GetReportVersion(ctx context.Context, req gen.GetReportVersionRequestObject) (gen.GetReportVersionResponseObject, error) {
	svc, err := s.content()
	if err != nil {
		return nil, err
	}
	v, err := svc.GetVersion(ctx, content.KindReport, req.ReportId, req.Version)
	if err != nil {
		return nil, contentError(err)
	}
	var def gen.ReportDefinition
	if err := json.Unmarshal(v.Definition, &def); err != nil {
		return nil, fmt.Errorf("stored report definition: %w", err)
	}
	sum := toAPIVersionSummary(v.VersionSummary)
	return gen.GetReportVersion200JSONResponse{
		Version: sum.Version, Name: sum.Name, Description: sum.Description, Comment: sum.Comment,
		RestoredFrom: sum.RestoredFrom, CreatedBy: sum.CreatedBy, CreatedAt: sum.CreatedAt, Definition: def,
	}, nil
}

// RestoreReportVersion implements gen.StrictServerInterface.
func (s *Server) RestoreReportVersion(ctx context.Context, req gen.RestoreReportVersionRequestObject) (gen.RestoreReportVersionResponseObject, error) {
	svc, err := s.content()
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, errMissingBody
	}
	item, err := svc.RestoreVersion(ctx, content.KindReport, req.ReportId, req.Version, req.Body.CurrentVersion)
	if err != nil {
		return nil, contentError(err)
	}
	q, err := toAPIReport(item)
	if err != nil {
		return nil, err
	}
	return gen.RestoreReportVersion200JSONResponse(q), nil
}

// DiffReportVersions implements gen.StrictServerInterface.
func (s *Server) DiffReportVersions(ctx context.Context, req gen.DiffReportVersionsRequestObject) (gen.DiffReportVersionsResponseObject, error) {
	svc, err := s.content()
	if err != nil {
		return nil, err
	}
	changes, err := svc.DiffVersions(ctx, content.KindReport, req.ReportId, req.Params.From, req.Params.To)
	if err != nil {
		return nil, contentError(err)
	}
	out := gen.DiffReportVersions200JSONResponse{Items: make([]gen.VersionChange, 0, len(changes))}
	for _, c := range changes {
		vc := gen.VersionChange{Path: c.Path}
		if c.Before != nil {
			vc.Before = c.Before
		}
		if c.After != nil {
			vc.After = c.After
		}
		out.Items = append(out.Items, vc)
	}
	return out, nil
}

// ListReportAccess implements gen.StrictServerInterface.
func (s *Server) ListReportAccess(ctx context.Context, req gen.ListReportAccessRequestObject) (gen.ListReportAccessResponseObject, error) {
	svc, err := s.content()
	if err != nil {
		return nil, err
	}
	grants, err := svc.ItemAccess(ctx, content.KindReport, req.ReportId)
	if err != nil {
		return nil, contentError(err)
	}
	return gen.ListReportAccess200JSONResponse(toAPIGrants(grants)), nil
}

// SetReportAccess implements gen.StrictServerInterface.
func (s *Server) SetReportAccess(ctx context.Context, req gen.SetReportAccessRequestObject) (gen.SetReportAccessResponseObject, error) {
	svc, err := s.content()
	if err != nil {
		return nil, err
	}
	p, level, err := fromAPIGrant(req.Body)
	if err != nil {
		return nil, err
	}
	if err := svc.SetItemAccess(ctx, content.KindReport, req.ReportId, p, level); err != nil {
		return nil, contentError(err)
	}
	return gen.SetReportAccess204Response{}, nil
}
