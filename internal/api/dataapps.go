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

func toAPIDataApp(i content.Item) (gen.DataApp, error) {
	var def gen.DataAppDefinition
	if err := json.Unmarshal(i.Definition, &def); err != nil {
		return gen.DataApp{}, fmt.Errorf("stored data app definition: %w", err)
	}
	return gen.DataApp{
		Id: i.ID, Kind: gen.DataAppKind(i.Kind), CollectionId: i.CollectionID, Name: i.Name, Description: i.Description,
		Version: i.Version, CreatedBy: i.CreatedBy, UpdatedBy: i.UpdatedBy, CreatedAt: i.CreatedAt, UpdatedAt: i.UpdatedAt,
		Definition: def,
	}, nil
}

func dataAppInput(name string, description *string, def gen.DataAppDefinition, comment *string) (content.ItemInput, error) {
	raw, err := json.Marshal(def)
	if err != nil {
		return content.ItemInput{}, fmt.Errorf("%w: definition", content.ErrInvalid)
	}
	return content.ItemInput{Name: name, Description: deref(description), Definition: raw, Comment: deref(comment)}, nil
}

// CreateDataApp implements gen.StrictServerInterface.
func (s *Server) CreateDataApp(ctx context.Context, req gen.CreateDataAppRequestObject) (gen.CreateDataAppResponseObject, error) {
	svc, err := s.content()
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, errMissingBody
	}
	in, err := dataAppInput(req.Body.Name, req.Body.Description, req.Body.Definition, req.Body.Comment)
	if err != nil {
		return nil, contentError(err)
	}
	item, err := svc.CreateItem(ctx, content.KindApp, req.Body.CollectionId, in)
	if err != nil {
		return nil, contentError(err)
	}
	q, err := toAPIDataApp(item)
	if err != nil {
		return nil, err
	}
	return gen.CreateDataApp201JSONResponse(q), nil
}

// GetDataApp implements gen.StrictServerInterface.
func (s *Server) GetDataApp(ctx context.Context, req gen.GetDataAppRequestObject) (gen.GetDataAppResponseObject, error) {
	svc, err := s.content()
	if err != nil {
		return nil, err
	}
	item, err := svc.GetItem(ctx, content.KindApp, req.AppId)
	if err != nil {
		return nil, contentError(err)
	}
	q, err := toAPIDataApp(item)
	if err != nil {
		return nil, err
	}
	return gen.GetDataApp200JSONResponse(q), nil
}

// UpdateDataApp implements gen.StrictServerInterface.
func (s *Server) UpdateDataApp(ctx context.Context, req gen.UpdateDataAppRequestObject) (gen.UpdateDataAppResponseObject, error) {
	svc, err := s.content()
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, errMissingBody
	}
	in, err := dataAppInput(req.Body.Name, req.Body.Description, req.Body.Definition, req.Body.Comment)
	if err != nil {
		return nil, contentError(err)
	}
	item, err := svc.UpdateItem(ctx, content.KindApp, req.AppId, req.Body.Version, in)
	if err != nil {
		return nil, contentError(err)
	}
	q, err := toAPIDataApp(item)
	if err != nil {
		return nil, err
	}
	return gen.UpdateDataApp200JSONResponse(q), nil
}

// DeleteDataApp implements gen.StrictServerInterface.
func (s *Server) DeleteDataApp(ctx context.Context, req gen.DeleteDataAppRequestObject) (gen.DeleteDataAppResponseObject, error) {
	svc, err := s.content()
	if err != nil {
		return nil, err
	}
	if err := svc.DeleteItem(ctx, content.KindApp, req.AppId); err != nil {
		return nil, contentError(err)
	}
	return gen.DeleteDataApp204Response{}, nil
}

// MoveDataApp implements gen.StrictServerInterface.
func (s *Server) MoveDataApp(ctx context.Context, req gen.MoveDataAppRequestObject) (gen.MoveDataAppResponseObject, error) {
	svc, err := s.content()
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, errMissingBody
	}
	item, err := svc.MoveItem(ctx, content.KindApp, req.AppId, req.Body.CollectionId)
	if err != nil {
		return nil, contentError(err)
	}
	q, err := toAPIDataApp(item)
	if err != nil {
		return nil, err
	}
	return gen.MoveDataApp200JSONResponse(q), nil
}

// ListDataAppVersions implements gen.StrictServerInterface.
func (s *Server) ListDataAppVersions(ctx context.Context, req gen.ListDataAppVersionsRequestObject) (gen.ListDataAppVersionsResponseObject, error) {
	svc, err := s.content()
	if err != nil {
		return nil, err
	}
	list, err := svc.ListVersions(ctx, content.KindApp, req.AppId)
	if err != nil {
		return nil, contentError(err)
	}
	out := gen.ListDataAppVersions200JSONResponse{Items: make([]gen.VersionSummary, 0, len(list))}
	for _, v := range list {
		out.Items = append(out.Items, toAPIVersionSummary(v))
	}
	return out, nil
}

// GetDataAppVersion implements gen.StrictServerInterface.
func (s *Server) GetDataAppVersion(ctx context.Context, req gen.GetDataAppVersionRequestObject) (gen.GetDataAppVersionResponseObject, error) {
	svc, err := s.content()
	if err != nil {
		return nil, err
	}
	v, err := svc.GetVersion(ctx, content.KindApp, req.AppId, req.Version)
	if err != nil {
		return nil, contentError(err)
	}
	var def gen.DataAppDefinition
	if err := json.Unmarshal(v.Definition, &def); err != nil {
		return nil, fmt.Errorf("stored data app definition: %w", err)
	}
	sum := toAPIVersionSummary(v.VersionSummary)
	return gen.GetDataAppVersion200JSONResponse{
		Version: sum.Version, Name: sum.Name, Description: sum.Description, Comment: sum.Comment,
		RestoredFrom: sum.RestoredFrom, CreatedBy: sum.CreatedBy, CreatedAt: sum.CreatedAt, Definition: def,
	}, nil
}

// RestoreDataAppVersion implements gen.StrictServerInterface.
func (s *Server) RestoreDataAppVersion(ctx context.Context, req gen.RestoreDataAppVersionRequestObject) (gen.RestoreDataAppVersionResponseObject, error) {
	svc, err := s.content()
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, errMissingBody
	}
	item, err := svc.RestoreVersion(ctx, content.KindApp, req.AppId, req.Version, req.Body.CurrentVersion)
	if err != nil {
		return nil, contentError(err)
	}
	q, err := toAPIDataApp(item)
	if err != nil {
		return nil, err
	}
	return gen.RestoreDataAppVersion200JSONResponse(q), nil
}

// DiffDataAppVersions implements gen.StrictServerInterface.
func (s *Server) DiffDataAppVersions(ctx context.Context, req gen.DiffDataAppVersionsRequestObject) (gen.DiffDataAppVersionsResponseObject, error) {
	svc, err := s.content()
	if err != nil {
		return nil, err
	}
	changes, err := svc.DiffVersions(ctx, content.KindApp, req.AppId, req.Params.From, req.Params.To)
	if err != nil {
		return nil, contentError(err)
	}
	out := gen.DiffDataAppVersions200JSONResponse{Items: make([]gen.VersionChange, 0, len(changes))}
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

// ListDataAppAccess implements gen.StrictServerInterface.
func (s *Server) ListDataAppAccess(ctx context.Context, req gen.ListDataAppAccessRequestObject) (gen.ListDataAppAccessResponseObject, error) {
	svc, err := s.content()
	if err != nil {
		return nil, err
	}
	grants, err := svc.ItemAccess(ctx, content.KindApp, req.AppId)
	if err != nil {
		return nil, contentError(err)
	}
	return gen.ListDataAppAccess200JSONResponse(toAPIGrants(grants)), nil
}

// SetDataAppAccess implements gen.StrictServerInterface.
func (s *Server) SetDataAppAccess(ctx context.Context, req gen.SetDataAppAccessRequestObject) (gen.SetDataAppAccessResponseObject, error) {
	svc, err := s.content()
	if err != nil {
		return nil, err
	}
	p, level, err := fromAPIGrant(req.Body)
	if err != nil {
		return nil, err
	}
	if err := svc.SetItemAccess(ctx, content.KindApp, req.AppId, p, level); err != nil {
		return nil, contentError(err)
	}
	return gen.SetDataAppAccess204Response{}, nil
}
