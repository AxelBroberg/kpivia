// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package api

import (
	"context"
	"errors"
	"slices"

	"github.com/google/uuid"

	"github.com/AxelBroberg/kpivia/internal/api/gen"
	"github.com/AxelBroberg/kpivia/internal/auth"
	"github.com/AxelBroberg/kpivia/internal/authz"
)

func toAPIToken(t auth.APIToken) gen.APIToken {
	out := gen.APIToken{
		Id: t.ID, Name: t.Name, Prefix: t.Prefix, ExpiresAt: t.ExpiresAt,
		CreatedAt: t.CreatedAt, LastUsedAt: t.LastUsedAt,
	}
	if t.Scopes != nil {
		out.Scopes = &t.Scopes
	}
	if t.LastUsedIP != "" {
		out.LastUsedIp = &t.LastUsedIP
	}
	return out
}

func toAPINewToken(t *auth.NewAPIToken) gen.NewAPIToken {
	a := toAPIToken(t.APIToken)
	return gen.NewAPIToken{
		Id: a.Id, Name: a.Name, Prefix: a.Prefix, Scopes: a.Scopes, ExpiresAt: a.ExpiresAt,
		CreatedAt: a.CreatedAt, LastUsedAt: a.LastUsedAt, LastUsedIp: a.LastUsedIp, Token: t.Secret,
	}
}

func toAPITokens(ts []auth.APIToken) []gen.APIToken {
	out := make([]gen.APIToken, len(ts))
	for i, t := range ts {
		out[i] = toAPIToken(t)
	}
	return out
}

func toAPIServiceAccount(u auth.User) gen.ServiceAccount {
	return gen.ServiceAccount{Id: u.ID, Name: u.DisplayName, Disabled: u.Status == auth.StatusDisabled, CreatedAt: u.CreatedAt}
}

// tokenRequest validates a token request. Scopes must be known permissions;
// they only ever narrow what the owner may do (internal/authz).
func tokenRequest(b *gen.CreateAPITokenRequest) (auth.TokenRequest, error) {
	req := auth.TokenRequest{Name: b.Name}
	if b.ExpiresAt != nil {
		req.ExpiresAt = *b.ExpiresAt
	}
	if b.Scopes != nil {
		req.Scopes = []string{}
		for _, sc := range *b.Scopes {
			if !authz.Valid(authz.Permission(sc)) {
				return auth.TokenRequest{}, auth.ErrInvalidScope
			}
			if !slices.Contains(req.Scopes, sc) {
				req.Scopes = append(req.Scopes, sc)
			}
		}
		slices.Sort(req.Scopes)
	}
	return req, nil
}

// ListMyAPITokens lists the caller's tokens.
func (s *Server) ListMyAPITokens(ctx context.Context, _ gen.ListMyAPITokensRequestObject) (gen.ListMyAPITokensResponseObject, error) {
	a, err := s.authSvc()
	if err != nil {
		return nil, err
	}
	me, ok := auth.CurrentUser(ctx)
	if !ok {
		return nil, auth.ErrUnauthenticated
	}
	ts, err := a.APITokens(ctx, me.ID)
	if err != nil {
		return nil, err
	}
	return gen.ListMyAPITokens200JSONResponse(toAPITokens(ts)), nil
}

// CreateMyAPIToken creates a token acting as the caller.
func (s *Server) CreateMyAPIToken(ctx context.Context, r gen.CreateMyAPITokenRequestObject) (gen.CreateMyAPITokenResponseObject, error) {
	a, err := s.authSvc()
	if err != nil {
		return nil, err
	}
	me, ok := auth.CurrentUser(ctx)
	if !ok {
		return nil, auth.ErrUnauthenticated
	}
	req, err := tokenRequest(r.Body)
	if err != nil {
		return nil, err
	}
	t, err := a.CreateAPIToken(ctx, me.ID, req)
	if err != nil {
		return nil, err
	}
	return gen.CreateMyAPIToken201JSONResponse(toAPINewToken(t)), nil
}

// ListTokenScopes lists every permission a token can be limited to.
func (s *Server) ListTokenScopes(context.Context, gen.ListTokenScopesRequestObject) (gen.ListTokenScopesResponseObject, error) {
	all := authz.All()
	out := make(gen.ListTokenScopes200JSONResponse, len(all))
	for i, p := range all {
		out[i] = gen.Scope{Name: string(p), Description: authz.Description(p)}
	}
	return out, nil
}

// RevokeAPIToken revokes one of the caller's tokens, or anyone's with
// tokens.manage. Tokens the caller may not see are reported as not found.
func (s *Server) RevokeAPIToken(ctx context.Context, r gen.RevokeAPITokenRequestObject) (gen.RevokeAPITokenResponseObject, error) {
	a, err := s.authSvc()
	if err != nil {
		return nil, err
	}
	me, ok := auth.CurrentUser(ctx)
	if !ok {
		return nil, auth.ErrUnauthenticated
	}
	owner, err := a.APITokenOwner(ctx, r.TokenId)
	if err != nil {
		return nil, err
	}
	if owner != me.ID {
		if err := s.require(ctx, authz.TokensManage); err != nil {
			if errors.Is(err, authz.ErrDenied) {
				return nil, auth.ErrNotFound
			}
			return nil, err
		}
	}
	if err := a.RevokeAPIToken(ctx, r.TokenId); err != nil {
		return nil, err
	}
	return gen.RevokeAPIToken204Response{}, nil
}

// coverageChecker is implemented by authz.Authorizer: the superset rule for
// acting on accounts that hold privileged permissions.
type coverageChecker interface {
	RequireCovers(ctx context.Context, target uuid.UUID) error
}

// requireCovers refuses (403 insufficient_privilege) to act on a user or
// service account that holds permissions the caller does not, unless the
// caller is an Admin. Without a checker that can decide it denies.
func (s *Server) requireCovers(ctx context.Context, target uuid.UUID) error {
	c, ok := s.deps.Authz.(coverageChecker)
	if !ok {
		return authz.ErrDenied
	}
	return c.RequireCovers(ctx, target)
}

// require checks an extra permission inside a handler.
func (s *Server) require(ctx context.Context, p authz.Permission) error {
	if s.deps.Authz == nil {
		return authz.ErrDenied
	}
	return s.deps.Authz.Require(ctx, p)
}

// ListServiceAccounts lists service accounts.
func (s *Server) ListServiceAccounts(ctx context.Context, _ gen.ListServiceAccountsRequestObject) (gen.ListServiceAccountsResponseObject, error) {
	a, err := s.authSvc()
	if err != nil {
		return nil, err
	}
	sas, err := a.ServiceAccounts(ctx)
	if err != nil {
		return nil, err
	}
	out := make(gen.ListServiceAccounts200JSONResponse, len(sas))
	for i, u := range sas {
		out[i] = toAPIServiceAccount(u)
	}
	return out, nil
}

// CreateServiceAccount creates a service account.
func (s *Server) CreateServiceAccount(ctx context.Context, r gen.CreateServiceAccountRequestObject) (gen.CreateServiceAccountResponseObject, error) {
	a, err := s.authSvc()
	if err != nil {
		return nil, err
	}
	u, err := a.CreateServiceAccount(ctx, r.Body.Name)
	if err != nil {
		return nil, err
	}
	return gen.CreateServiceAccount201JSONResponse(toAPIServiceAccount(u)), nil
}

// GetServiceAccount returns one service account.
func (s *Server) GetServiceAccount(ctx context.Context, r gen.GetServiceAccountRequestObject) (gen.GetServiceAccountResponseObject, error) {
	a, err := s.authSvc()
	if err != nil {
		return nil, err
	}
	u, err := a.ServiceAccount(ctx, r.ServiceAccountId)
	if err != nil {
		return nil, err
	}
	return gen.GetServiceAccount200JSONResponse(toAPIServiceAccount(u)), nil
}

// UpdateServiceAccount renames, disables or enables a service account.
func (s *Server) UpdateServiceAccount(ctx context.Context, r gen.UpdateServiceAccountRequestObject) (gen.UpdateServiceAccountResponseObject, error) {
	a, err := s.authSvc()
	if err != nil {
		return nil, err
	}
	if _, err := a.ServiceAccount(ctx, r.ServiceAccountId); err != nil {
		return nil, err
	}
	if err := s.requireCovers(ctx, r.ServiceAccountId); err != nil {
		return nil, err
	}
	u, err := a.UpdateUser(ctx, r.ServiceAccountId, auth.UserUpdate{DisplayName: r.Body.Name, Disabled: r.Body.Disabled})
	if err != nil {
		return nil, err
	}
	return gen.UpdateServiceAccount200JSONResponse(toAPIServiceAccount(u)), nil
}

// DeleteServiceAccount deletes a service account and its tokens.
func (s *Server) DeleteServiceAccount(ctx context.Context, r gen.DeleteServiceAccountRequestObject) (gen.DeleteServiceAccountResponseObject, error) {
	a, err := s.authSvc()
	if err != nil {
		return nil, err
	}
	if err := s.requireCovers(ctx, r.ServiceAccountId); err != nil {
		return nil, err
	}
	if err := a.DeleteServiceAccount(ctx, r.ServiceAccountId); err != nil {
		return nil, err
	}
	return gen.DeleteServiceAccount204Response{}, nil
}

// ListServiceAccountTokens lists a service account's tokens.
func (s *Server) ListServiceAccountTokens(ctx context.Context, r gen.ListServiceAccountTokensRequestObject) (gen.ListServiceAccountTokensResponseObject, error) {
	a, err := s.authSvc()
	if err != nil {
		return nil, err
	}
	if _, err := a.ServiceAccount(ctx, r.ServiceAccountId); err != nil {
		return nil, err
	}
	ts, err := a.APITokens(ctx, r.ServiceAccountId)
	if err != nil {
		return nil, err
	}
	return gen.ListServiceAccountTokens200JSONResponse(toAPITokens(ts)), nil
}

// CreateServiceAccountToken creates a token for a service account.
func (s *Server) CreateServiceAccountToken(ctx context.Context, r gen.CreateServiceAccountTokenRequestObject) (gen.CreateServiceAccountTokenResponseObject, error) {
	a, err := s.authSvc()
	if err != nil {
		return nil, err
	}
	if _, err := a.ServiceAccount(ctx, r.ServiceAccountId); err != nil {
		return nil, err
	}
	if err := s.requireCovers(ctx, r.ServiceAccountId); err != nil {
		return nil, err
	}
	req, err := tokenRequest(r.Body)
	if err != nil {
		return nil, err
	}
	t, err := a.CreateAPIToken(ctx, r.ServiceAccountId, req)
	if err != nil {
		return nil, err
	}
	return gen.CreateServiceAccountToken201JSONResponse(toAPINewToken(t)), nil
}
