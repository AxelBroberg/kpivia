// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package api

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"github.com/AxelBroberg/kpivia/internal/api/gen"
	"github.com/AxelBroberg/kpivia/internal/authz"
)

// errUnavailable is returned when a handler's module is not configured
// (no database); responseError turns it into a 503.
var errUnavailable = errors.New("service not configured")

// errMissingBody is returned when a required request body is empty.
var errMissingBody = errors.New("request body is required")

func (s *Server) access() (*authz.Service, error) {
	if s.deps.AuthzService == nil {
		return nil, errUnavailable
	}
	return s.deps.AuthzService, nil
}

// ListPermissions implements gen.StrictServerInterface.
func (s *Server) ListPermissions(context.Context, gen.ListPermissionsRequestObject) (gen.ListPermissionsResponseObject, error) {
	out := gen.ListPermissions200JSONResponse{Permissions: []gen.Permission{}}
	for _, p := range authz.All() {
		out.Permissions = append(out.Permissions, gen.Permission{Key: string(p), Description: authz.Description(p)})
	}
	return out, nil
}

// ListMyPermissions implements gen.StrictServerInterface.
func (s *Server) ListMyPermissions(ctx context.Context, _ gen.ListMyPermissionsRequestObject) (gen.ListMyPermissionsResponseObject, error) {
	out := gen.ListMyPermissions200JSONResponse{Permissions: []gen.Permission{}}
	for _, p := range authz.All() {
		ok, err := s.has(ctx, p)
		if err != nil {
			return nil, err
		}
		if ok {
			out.Permissions = append(out.Permissions, gen.Permission{Key: string(p), Description: authz.Description(p)})
		}
	}
	return out, nil
}

// ListRoles implements gen.StrictServerInterface.
func (s *Server) ListRoles(ctx context.Context, _ gen.ListRolesRequestObject) (gen.ListRolesResponseObject, error) {
	svc, err := s.access()
	if err != nil {
		return nil, err
	}
	roles, err := svc.ListRoles(ctx)
	if err != nil {
		return nil, err
	}
	out := gen.ListRoles200JSONResponse{Roles: make([]gen.Role, 0, len(roles))}
	for _, r := range roles {
		out.Roles = append(out.Roles, toAPIRole(r))
	}
	return out, nil
}

func toAPIRole(r authz.Role) gen.Role {
	perms := make([]string, 0, len(r.Permissions))
	for _, p := range r.Permissions {
		perms = append(perms, string(p))
	}
	return gen.Role{Id: r.ID, Key: r.Key, Name: r.Name, Description: r.Description, BuiltIn: r.BuiltIn, Permissions: perms}
}

func toPermissions(ps []string) []authz.Permission {
	out := make([]authz.Permission, 0, len(ps))
	for _, p := range ps {
		out = append(out, authz.Permission(p))
	}
	return out
}

// CreateRole implements gen.StrictServerInterface.
func (s *Server) CreateRole(ctx context.Context, req gen.CreateRoleRequestObject) (gen.CreateRoleResponseObject, error) {
	svc, err := s.access()
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, errMissingBody
	}
	r, err := svc.CreateRole(ctx, authz.RoleInput{
		Key: req.Body.Key, Name: req.Body.Name, Description: deref(req.Body.Description), Permissions: toPermissions(req.Body.Permissions),
	})
	if err != nil {
		return nil, err
	}
	return gen.CreateRole201JSONResponse(toAPIRole(r)), nil
}

// UpdateRole implements gen.StrictServerInterface.
func (s *Server) UpdateRole(ctx context.Context, req gen.UpdateRoleRequestObject) (gen.UpdateRoleResponseObject, error) {
	svc, err := s.access()
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, errMissingBody
	}
	err = svc.UpdateRole(ctx, authz.RoleInput{
		Key: req.RoleKey, Name: req.Body.Name, Description: deref(req.Body.Description), Permissions: toPermissions(req.Body.Permissions),
	})
	if err != nil {
		return nil, err
	}
	return gen.UpdateRole204Response{}, nil
}

// DeleteRole implements gen.StrictServerInterface.
func (s *Server) DeleteRole(ctx context.Context, req gen.DeleteRoleRequestObject) (gen.DeleteRoleResponseObject, error) {
	svc, err := s.access()
	if err != nil {
		return nil, err
	}
	if err := svc.DeleteRole(ctx, req.RoleKey); err != nil {
		return nil, err
	}
	return gen.DeleteRole204Response{}, nil
}

// ListRoleAssignments implements gen.StrictServerInterface.
func (s *Server) ListRoleAssignments(ctx context.Context, req gen.ListRoleAssignmentsRequestObject) (gen.ListRoleAssignmentsResponseObject, error) {
	svc, err := s.access()
	if err != nil {
		return nil, err
	}
	ps, err := svc.ListRoleAssignments(ctx, req.RoleKey)
	if err != nil {
		return nil, err
	}
	out := gen.ListRoleAssignments200JSONResponse{Principals: make([]gen.Principal, 0, len(ps))}
	for _, p := range ps {
		out.Principals = append(out.Principals, gen.Principal{Type: gen.PrincipalType(p.Type), Id: p.ID})
	}
	return out, nil
}

func toPrincipal(t gen.PrincipalType, id uuid.UUID) (authz.Principal, error) {
	switch t {
	case gen.PrincipalTypeUser, gen.PrincipalTypeGroup:
		return authz.Principal{Type: authz.PrincipalType(t), ID: id}, nil
	default:
		return authz.Principal{}, fmt.Errorf("%w: principal type must be user or group", authz.ErrInvalid)
	}
}

// AssignRole implements gen.StrictServerInterface.
func (s *Server) AssignRole(ctx context.Context, req gen.AssignRoleRequestObject) (gen.AssignRoleResponseObject, error) {
	svc, err := s.access()
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, errMissingBody
	}
	p, err := toPrincipal(req.Body.Type, req.Body.Id)
	if err != nil {
		return nil, err
	}
	if err := svc.AssignRole(ctx, req.RoleKey, p); err != nil {
		return nil, err
	}
	return gen.AssignRole204Response{}, nil
}

// UnassignRole implements gen.StrictServerInterface.
func (s *Server) UnassignRole(ctx context.Context, req gen.UnassignRoleRequestObject) (gen.UnassignRoleResponseObject, error) {
	svc, err := s.access()
	if err != nil {
		return nil, err
	}
	p, err := toPrincipal(req.PrincipalType, req.PrincipalId)
	if err != nil {
		return nil, err
	}
	if err := svc.UnassignRole(ctx, req.RoleKey, p); err != nil {
		return nil, err
	}
	return gen.UnassignRole204Response{}, nil
}

// ListGroups implements gen.StrictServerInterface.
func (s *Server) ListGroups(ctx context.Context, _ gen.ListGroupsRequestObject) (gen.ListGroupsResponseObject, error) {
	svc, err := s.access()
	if err != nil {
		return nil, err
	}
	groups, err := svc.ListGroups(ctx)
	if err != nil {
		return nil, err
	}
	out := gen.ListGroups200JSONResponse{Groups: make([]gen.Group, 0, len(groups))}
	for _, g := range groups {
		out.Groups = append(out.Groups, gen.Group{Id: g.ID, Name: g.Name, Description: g.Description, MemberCount: g.MemberCount})
	}
	return out, nil
}

// CreateGroup implements gen.StrictServerInterface.
func (s *Server) CreateGroup(ctx context.Context, req gen.CreateGroupRequestObject) (gen.CreateGroupResponseObject, error) {
	svc, err := s.access()
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, errMissingBody
	}
	g, err := svc.CreateGroup(ctx, req.Body.Name, deref(req.Body.Description))
	if err != nil {
		return nil, err
	}
	return gen.CreateGroup201JSONResponse{Id: g.ID, Name: g.Name, Description: g.Description}, nil
}

// DeleteGroup implements gen.StrictServerInterface.
func (s *Server) DeleteGroup(ctx context.Context, req gen.DeleteGroupRequestObject) (gen.DeleteGroupResponseObject, error) {
	svc, err := s.access()
	if err != nil {
		return nil, err
	}
	if err := svc.DeleteGroup(ctx, req.GroupId); err != nil {
		return nil, err
	}
	return gen.DeleteGroup204Response{}, nil
}

// ListGroupMembers implements gen.StrictServerInterface.
func (s *Server) ListGroupMembers(ctx context.Context, req gen.ListGroupMembersRequestObject) (gen.ListGroupMembersResponseObject, error) {
	svc, err := s.access()
	if err != nil {
		return nil, err
	}
	ids, err := svc.ListGroupMembers(ctx, req.GroupId)
	if err != nil {
		return nil, err
	}
	return gen.ListGroupMembers200JSONResponse{UserIds: append([]uuid.UUID{}, ids...)}, nil
}

// AddGroupMember implements gen.StrictServerInterface.
func (s *Server) AddGroupMember(ctx context.Context, req gen.AddGroupMemberRequestObject) (gen.AddGroupMemberResponseObject, error) {
	svc, err := s.access()
	if err != nil {
		return nil, err
	}
	if err := svc.AddGroupMember(ctx, req.GroupId, req.UserId); err != nil {
		return nil, err
	}
	return gen.AddGroupMember204Response{}, nil
}

// RemoveGroupMember implements gen.StrictServerInterface.
func (s *Server) RemoveGroupMember(ctx context.Context, req gen.RemoveGroupMemberRequestObject) (gen.RemoveGroupMemberResponseObject, error) {
	svc, err := s.access()
	if err != nil {
		return nil, err
	}
	if err := svc.RemoveGroupMember(ctx, req.GroupId, req.UserId); err != nil {
		return nil, err
	}
	return gen.RemoveGroupMember204Response{}, nil
}

// GetUserAttributes implements gen.StrictServerInterface.
func (s *Server) GetUserAttributes(ctx context.Context, req gen.GetUserAttributesRequestObject) (gen.GetUserAttributesResponseObject, error) {
	svc, err := s.access()
	if err != nil {
		return nil, err
	}
	attrs, err := svc.UserAttributes(ctx, req.UserId)
	if err != nil {
		return nil, err
	}
	return gen.GetUserAttributes200JSONResponse{Attributes: attrs}, nil
}

// SetUserAttributes implements gen.StrictServerInterface.
func (s *Server) SetUserAttributes(ctx context.Context, req gen.SetUserAttributesRequestObject) (gen.SetUserAttributesResponseObject, error) {
	svc, err := s.access()
	if err != nil {
		return nil, err
	}
	if req.Body == nil || req.Body.Attributes == nil {
		return nil, errMissingBody
	}
	if err := svc.SetUserAttributes(ctx, req.UserId, req.Body.Attributes); err != nil {
		return nil, err
	}
	attrs, err := svc.UserAttributes(ctx, req.UserId)
	if err != nil {
		return nil, err
	}
	return gen.SetUserAttributes200JSONResponse{Attributes: attrs}, nil
}
