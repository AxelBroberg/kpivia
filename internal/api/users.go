// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package api

import (
	"context"

	"github.com/AxelBroberg/kpivia/internal/api/gen"
	"github.com/AxelBroberg/kpivia/internal/auth"
)

func toAPIInvitation(inv *auth.Invitation) gen.Invitation {
	out := gen.Invitation{User: toAPIUser(inv.User), Emailed: inv.Emailed}
	if inv.Link != "" {
		out.Url = &inv.Link
	}
	return out
}

// ListUsers lists all users.
func (s *Server) ListUsers(ctx context.Context, _ gen.ListUsersRequestObject) (gen.ListUsersResponseObject, error) {
	a, err := s.authSvc()
	if err != nil {
		return nil, err
	}
	users, err := a.ListUsers(ctx)
	if err != nil {
		return nil, err
	}
	out := make(gen.ListUsers200JSONResponse, len(users))
	for i, u := range users {
		out[i] = toAPIUser(u)
	}
	return out, nil
}

// InviteUser creates an invited user.
func (s *Server) InviteUser(ctx context.Context, r gen.InviteUserRequestObject) (gen.InviteUserResponseObject, error) {
	a, err := s.authSvc()
	if err != nil {
		return nil, err
	}
	inv, err := a.Invite(ctx, string(r.Body.Email), r.Body.DisplayName)
	if err != nil {
		return nil, err
	}
	return gen.InviteUser201JSONResponse(toAPIInvitation(inv)), nil
}

// GetUser returns one user.
func (s *Server) GetUser(ctx context.Context, r gen.GetUserRequestObject) (gen.GetUserResponseObject, error) {
	a, err := s.authSvc()
	if err != nil {
		return nil, err
	}
	u, err := a.GetUser(ctx, r.UserId)
	if err != nil {
		return nil, err
	}
	return gen.GetUser200JSONResponse(toAPIUser(u)), nil
}

// UpdateUser renames, disables or re-enables a user.
func (s *Server) UpdateUser(ctx context.Context, r gen.UpdateUserRequestObject) (gen.UpdateUserResponseObject, error) {
	a, err := s.authSvc()
	if err != nil {
		return nil, err
	}
	if err := s.requireCovers(ctx, r.UserId); err != nil {
		return nil, err
	}
	u, err := a.UpdateUser(ctx, r.UserId, auth.UserUpdate{DisplayName: r.Body.DisplayName, Disabled: r.Body.Disabled})
	if err != nil {
		return nil, err
	}
	return gen.UpdateUser200JSONResponse(toAPIUser(u)), nil
}

// ResendInvite renews a pending invite link.
func (s *Server) ResendInvite(ctx context.Context, r gen.ResendInviteRequestObject) (gen.ResendInviteResponseObject, error) {
	a, err := s.authSvc()
	if err != nil {
		return nil, err
	}
	inv, err := a.ResendInvite(ctx, r.UserId)
	if err != nil {
		return nil, err
	}
	return gen.ResendInvite200JSONResponse(toAPIInvitation(inv)), nil
}

// CreatePasswordResetLink creates a reset link for an administrator to share.
func (s *Server) CreatePasswordResetLink(ctx context.Context, r gen.CreatePasswordResetLinkRequestObject) (gen.CreatePasswordResetLinkResponseObject, error) {
	a, err := s.authSvc()
	if err != nil {
		return nil, err
	}
	if err := s.requireCovers(ctx, r.UserId); err != nil {
		return nil, err
	}
	link, err := a.CreateResetLink(ctx, r.UserId)
	if err != nil {
		return nil, err
	}
	return gen.CreatePasswordResetLink200JSONResponse{Url: link}, nil
}

// RevokeUserSessions signs a user out everywhere.
func (s *Server) RevokeUserSessions(ctx context.Context, r gen.RevokeUserSessionsRequestObject) (gen.RevokeUserSessionsResponseObject, error) {
	a, err := s.authSvc()
	if err != nil {
		return nil, err
	}
	if err := s.requireCovers(ctx, r.UserId); err != nil {
		return nil, err
	}
	if _, err := a.RevokeUserSessions(ctx, r.UserId); err != nil {
		return nil, err
	}
	return gen.RevokeUserSessions204Response{}, nil
}
