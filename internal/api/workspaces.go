// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package api

import (
	"context"
	"errors"
	"net/http"

	"github.com/AxelBroberg/kpivia/internal/api/gen"
	"github.com/AxelBroberg/kpivia/internal/workspace"
)

func (s *Server) workspaces() (*workspace.Service, error) {
	if s.deps.Workspaces == nil {
		return nil, errUnavailable
	}
	return s.deps.Workspaces, nil
}

// workspaceError maps workspace errors onto problem responses.
func workspaceError(err error) error {
	switch {
	case errors.Is(err, workspace.ErrNotFound), errors.Is(err, workspace.ErrUserAbsent):
		return errNotFound
	case errors.Is(err, workspace.ErrInvalid):
		return clientError(http.StatusBadRequest, err.Error())
	case errors.Is(err, workspace.ErrSlugTaken), errors.Is(err, workspace.ErrNotEmpty),
		errors.Is(err, workspace.ErrDefault), errors.Is(err, workspace.ErrDisabled):
		return clientError(http.StatusConflict, err.Error())
	}
	return err
}

func toWorkspace(w workspace.Workspace) gen.Workspace {
	return gen.Workspace{Id: w.ID, Name: w.Name, Slug: w.Slug, Users: w.Users, CreatedAt: w.CreatedAt}
}

// ListWorkspaces implements gen.StrictServerInterface.
func (s *Server) ListWorkspaces(ctx context.Context, _ gen.ListWorkspacesRequestObject) (gen.ListWorkspacesResponseObject, error) {
	svc, err := s.workspaces()
	if err != nil {
		return nil, err
	}
	list, err := svc.List(ctx)
	if err != nil {
		return nil, err
	}
	out := gen.WorkspaceList{Enabled: svc.Enabled(), Workspaces: make([]gen.Workspace, 0, len(list))}
	for _, w := range list {
		out.Workspaces = append(out.Workspaces, toWorkspace(w))
	}
	return gen.ListWorkspaces200JSONResponse(out), nil
}

// CreateWorkspace implements gen.StrictServerInterface.
func (s *Server) CreateWorkspace(ctx context.Context, req gen.CreateWorkspaceRequestObject) (gen.CreateWorkspaceResponseObject, error) {
	svc, err := s.workspaces()
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, errMissingBody
	}
	w, err := svc.Create(ctx, req.Body.Name, req.Body.Slug)
	if err != nil {
		return nil, workspaceError(err)
	}
	return gen.CreateWorkspace201JSONResponse(toWorkspace(w)), nil
}

// RenameWorkspace implements gen.StrictServerInterface.
func (s *Server) RenameWorkspace(ctx context.Context, req gen.RenameWorkspaceRequestObject) (gen.RenameWorkspaceResponseObject, error) {
	svc, err := s.workspaces()
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, errMissingBody
	}
	if err := svc.Rename(ctx, req.WorkspaceId, req.Body.Name); err != nil {
		return nil, workspaceError(err)
	}
	return gen.RenameWorkspace204Response{}, nil
}

// DeleteWorkspace implements gen.StrictServerInterface.
func (s *Server) DeleteWorkspace(ctx context.Context, req gen.DeleteWorkspaceRequestObject) (gen.DeleteWorkspaceResponseObject, error) {
	svc, err := s.workspaces()
	if err != nil {
		return nil, err
	}
	if err := svc.Delete(ctx, req.WorkspaceId); err != nil {
		return nil, workspaceError(err)
	}
	return gen.DeleteWorkspace204Response{}, nil
}

// SetUserWorkspace implements gen.StrictServerInterface.
func (s *Server) SetUserWorkspace(ctx context.Context, req gen.SetUserWorkspaceRequestObject) (gen.SetUserWorkspaceResponseObject, error) {
	svc, err := s.workspaces()
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, errMissingBody
	}
	if err := svc.AssignUser(ctx, req.UserId, req.Body.WorkspaceId); err != nil {
		return nil, workspaceError(err)
	}
	return gen.SetUserWorkspace204Response{}, nil
}
