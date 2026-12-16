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

func toAPIAnalysis(i content.Item) (gen.Analysis, error) {
	var def gen.AnalysisDefinition
	if err := json.Unmarshal(i.Definition, &def); err != nil {
		return gen.Analysis{}, fmt.Errorf("stored analysis definition: %w", err)
	}
	return gen.Analysis{
		Id: i.ID, Kind: gen.AnalysisKind(i.Kind), CollectionId: i.CollectionID, Name: i.Name, Description: i.Description,
		Version: i.Version, CreatedBy: i.CreatedBy, UpdatedBy: i.UpdatedBy, CreatedAt: i.CreatedAt, UpdatedAt: i.UpdatedAt,
		Definition: def,
	}, nil
}

func analysisInput(name string, description *string, def gen.AnalysisDefinition, comment *string) (content.ItemInput, error) {
	raw, err := json.Marshal(def)
	if err != nil {
		return content.ItemInput{}, fmt.Errorf("%w: definition", content.ErrInvalid)
	}
	return content.ItemInput{Name: name, Description: deref(description), Definition: raw, Comment: deref(comment)}, nil
}

// CreateAnalysis implements gen.StrictServerInterface.
func (s *Server) CreateAnalysis(ctx context.Context, req gen.CreateAnalysisRequestObject) (gen.CreateAnalysisResponseObject, error) {
	svc, err := s.content()
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, errMissingBody
	}
	in, err := analysisInput(req.Body.Name, req.Body.Description, req.Body.Definition, req.Body.Comment)
	if err != nil {
		return nil, contentError(err)
	}
	item, err := svc.CreateItem(ctx, content.KindAnalysis, req.Body.CollectionId, in)
	if err != nil {
		return nil, contentError(err)
	}
	q, err := toAPIAnalysis(item)
	if err != nil {
		return nil, err
	}
	return gen.CreateAnalysis201JSONResponse(q), nil
}

// GetAnalysis implements gen.StrictServerInterface.
func (s *Server) GetAnalysis(ctx context.Context, req gen.GetAnalysisRequestObject) (gen.GetAnalysisResponseObject, error) {
	svc, err := s.content()
	if err != nil {
		return nil, err
	}
	item, err := svc.GetItem(ctx, content.KindAnalysis, req.AnalysisId)
	if err != nil {
		return nil, contentError(err)
	}
	q, err := toAPIAnalysis(item)
	if err != nil {
		return nil, err
	}
	return gen.GetAnalysis200JSONResponse(q), nil
}

// UpdateAnalysis implements gen.StrictServerInterface.
func (s *Server) UpdateAnalysis(ctx context.Context, req gen.UpdateAnalysisRequestObject) (gen.UpdateAnalysisResponseObject, error) {
	svc, err := s.content()
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, errMissingBody
	}
	in, err := analysisInput(req.Body.Name, req.Body.Description, req.Body.Definition, req.Body.Comment)
	if err != nil {
		return nil, contentError(err)
	}
	item, err := svc.UpdateItem(ctx, content.KindAnalysis, req.AnalysisId, req.Body.Version, in)
	if err != nil {
		return nil, contentError(err)
	}
	q, err := toAPIAnalysis(item)
	if err != nil {
		return nil, err
	}
	return gen.UpdateAnalysis200JSONResponse(q), nil
}

// DeleteAnalysis implements gen.StrictServerInterface.
func (s *Server) DeleteAnalysis(ctx context.Context, req gen.DeleteAnalysisRequestObject) (gen.DeleteAnalysisResponseObject, error) {
	svc, err := s.content()
	if err != nil {
		return nil, err
	}
	if err := svc.DeleteItem(ctx, content.KindAnalysis, req.AnalysisId); err != nil {
		return nil, contentError(err)
	}
	return gen.DeleteAnalysis204Response{}, nil
}

// MoveAnalysis implements gen.StrictServerInterface.
func (s *Server) MoveAnalysis(ctx context.Context, req gen.MoveAnalysisRequestObject) (gen.MoveAnalysisResponseObject, error) {
	svc, err := s.content()
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, errMissingBody
	}
	item, err := svc.MoveItem(ctx, content.KindAnalysis, req.AnalysisId, req.Body.CollectionId)
	if err != nil {
		return nil, contentError(err)
	}
	q, err := toAPIAnalysis(item)
	if err != nil {
		return nil, err
	}
	return gen.MoveAnalysis200JSONResponse(q), nil
}

// ListAnalysisVersions implements gen.StrictServerInterface.
func (s *Server) ListAnalysisVersions(ctx context.Context, req gen.ListAnalysisVersionsRequestObject) (gen.ListAnalysisVersionsResponseObject, error) {
	svc, err := s.content()
	if err != nil {
		return nil, err
	}
	list, err := svc.ListVersions(ctx, content.KindAnalysis, req.AnalysisId)
	if err != nil {
		return nil, contentError(err)
	}
	out := gen.ListAnalysisVersions200JSONResponse{Items: make([]gen.VersionSummary, 0, len(list))}
	for _, v := range list {
		out.Items = append(out.Items, toAPIVersionSummary(v))
	}
	return out, nil
}

// GetAnalysisVersion implements gen.StrictServerInterface.
func (s *Server) GetAnalysisVersion(ctx context.Context, req gen.GetAnalysisVersionRequestObject) (gen.GetAnalysisVersionResponseObject, error) {
	svc, err := s.content()
	if err != nil {
		return nil, err
	}
	v, err := svc.GetVersion(ctx, content.KindAnalysis, req.AnalysisId, req.Version)
	if err != nil {
		return nil, contentError(err)
	}
	var def gen.AnalysisDefinition
	if err := json.Unmarshal(v.Definition, &def); err != nil {
		return nil, fmt.Errorf("stored analysis definition: %w", err)
	}
	sum := toAPIVersionSummary(v.VersionSummary)
	return gen.GetAnalysisVersion200JSONResponse{
		Version: sum.Version, Name: sum.Name, Description: sum.Description, Comment: sum.Comment,
		RestoredFrom: sum.RestoredFrom, CreatedBy: sum.CreatedBy, CreatedAt: sum.CreatedAt, Definition: def,
	}, nil
}

// RestoreAnalysisVersion implements gen.StrictServerInterface.
func (s *Server) RestoreAnalysisVersion(ctx context.Context, req gen.RestoreAnalysisVersionRequestObject) (gen.RestoreAnalysisVersionResponseObject, error) {
	svc, err := s.content()
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, errMissingBody
	}
	item, err := svc.RestoreVersion(ctx, content.KindAnalysis, req.AnalysisId, req.Version, req.Body.CurrentVersion)
	if err != nil {
		return nil, contentError(err)
	}
	q, err := toAPIAnalysis(item)
	if err != nil {
		return nil, err
	}
	return gen.RestoreAnalysisVersion200JSONResponse(q), nil
}

// DiffAnalysisVersions implements gen.StrictServerInterface.
func (s *Server) DiffAnalysisVersions(ctx context.Context, req gen.DiffAnalysisVersionsRequestObject) (gen.DiffAnalysisVersionsResponseObject, error) {
	svc, err := s.content()
	if err != nil {
		return nil, err
	}
	changes, err := svc.DiffVersions(ctx, content.KindAnalysis, req.AnalysisId, req.Params.From, req.Params.To)
	if err != nil {
		return nil, contentError(err)
	}
	out := gen.DiffAnalysisVersions200JSONResponse{Items: make([]gen.VersionChange, 0, len(changes))}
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

// ListAnalysisAccess implements gen.StrictServerInterface.
func (s *Server) ListAnalysisAccess(ctx context.Context, req gen.ListAnalysisAccessRequestObject) (gen.ListAnalysisAccessResponseObject, error) {
	svc, err := s.content()
	if err != nil {
		return nil, err
	}
	grants, err := svc.ItemAccess(ctx, content.KindAnalysis, req.AnalysisId)
	if err != nil {
		return nil, contentError(err)
	}
	return gen.ListAnalysisAccess200JSONResponse(toAPIGrants(grants)), nil
}

// SetAnalysisAccess implements gen.StrictServerInterface.
func (s *Server) SetAnalysisAccess(ctx context.Context, req gen.SetAnalysisAccessRequestObject) (gen.SetAnalysisAccessResponseObject, error) {
	svc, err := s.content()
	if err != nil {
		return nil, err
	}
	p, level, err := fromAPIGrant(req.Body)
	if err != nil {
		return nil, err
	}
	if err := svc.SetItemAccess(ctx, content.KindAnalysis, req.AnalysisId, p, level); err != nil {
		return nil, contentError(err)
	}
	return gen.SetAnalysisAccess204Response{}, nil
}
