// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package api

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"github.com/AxelBroberg/kpivia/internal/api/gen"
	"github.com/AxelBroberg/kpivia/internal/authz"
)

// ListDataSourceAccess implements gen.StrictServerInterface.
func (s *Server) ListDataSourceAccess(ctx context.Context, req gen.ListDataSourceAccessRequestObject) (gen.ListDataSourceAccessResponseObject, error) {
	svc, err := s.access()
	if err != nil {
		return nil, err
	}
	if err := s.requireDataSource(ctx, authz.LevelManage, req.DataSourceId); err != nil {
		return nil, err
	}
	if err := s.dataSourceExists(ctx, req.DataSourceId); err != nil {
		return nil, err
	}
	grants, err := svc.ListGrants(ctx, authz.Resource{Type: dataSourceResource, ID: req.DataSourceId})
	if err != nil {
		return nil, err
	}
	return gen.ListDataSourceAccess200JSONResponse(s.namedGrants(ctx, grants)), nil
}

// SetDataSourceAccess implements gen.StrictServerInterface.
func (s *Server) SetDataSourceAccess(ctx context.Context, req gen.SetDataSourceAccessRequestObject) (gen.SetDataSourceAccessResponseObject, error) {
	svc, err := s.access()
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, errMissingBody
	}
	if err := s.requireDataSource(ctx, authz.LevelManage, req.DataSourceId); err != nil {
		return nil, err
	}
	if err := s.dataSourceExists(ctx, req.DataSourceId); err != nil {
		return nil, err
	}
	p, err := toPrincipal(req.Body.Principal.Type, req.Body.Principal.Id)
	if err != nil {
		return nil, err
	}
	level := authz.LevelNone
	if req.Body.Level != gen.ResourceGrantLevelNone {
		l, ok := authz.ParseLevel(string(req.Body.Level))
		if !ok {
			return nil, fmt.Errorf("%w: level", authz.ErrInvalid)
		}
		level = l
	}
	if err := svc.Grant(ctx, authz.Resource{Type: dataSourceResource, ID: req.DataSourceId}, p, level); err != nil {
		return nil, err
	}
	return gen.SetDataSourceAccess204Response{}, nil
}

// dataSourceExists returns 404 for unknown sources. Callers check access
// first, so only those who may manage any such source learn whether it
// exists.
func (s *Server) dataSourceExists(ctx context.Context, id uuid.UUID) error {
	svc, err := s.dataSources()
	if err != nil {
		return err
	}
	if _, err := svc.Get(ctx, id); err != nil {
		return dataSourceError(err)
	}
	return nil
}
