// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package api

import (
	"context"
	"errors"
	"net/http"

	"github.com/AxelBroberg/kpivia/internal/api/gen"
	"github.com/AxelBroberg/kpivia/internal/sso"
)

// GetEmbedConfig tells embedded pages how embedding is set up.
func (s *Server) GetEmbedConfig(_ context.Context, _ gen.GetEmbedConfigRequestObject) (gen.GetEmbedConfigResponseObject, error) {
	origins := s.deps.EmbedHostOrigins
	if origins == nil {
		origins = []string{}
	}
	return gen.GetEmbedConfig200JSONResponse(gen.EmbedConfig{
		Microsoft:   s.deps.SSO != nil && s.deps.SSO.EmbedConfigured() && len(origins) > 0,
		HostOrigins: origins,
	}), nil
}

// CreateMicrosoftEmbedSession exchanges an Entra ID token for an embed
// session (ADR-0022). Whatever is wrong with the token is answered with the
// same 401, so the answer does not help someone probing tokens.
func (s *Server) CreateMicrosoftEmbedSession(ctx context.Context, req gen.CreateMicrosoftEmbedSessionRequestObject) (gen.CreateMicrosoftEmbedSessionResponseObject, error) {
	if s.deps.SSO == nil || !s.deps.SSO.EmbedConfigured() || len(s.deps.EmbedHostOrigins) == 0 {
		return nil, clientError(http.StatusUnprocessableEntity, "Microsoft 365 embedding is not set up on this server.")
	}
	if req.Body == nil {
		return nil, errMissingBody
	}
	tok, err := s.deps.SSO.ExchangeEntraToken(ctx, req.Body.AccessToken)
	if err != nil {
		var f *sso.Failure
		if errors.As(err, &f) {
			switch f.Code {
			case sso.CodeRateLimited:
				return nil, clientError(http.StatusTooManyRequests, "Too many attempts. Wait a moment and try again.")
			case sso.CodeUnavailable:
				return nil, clientError(http.StatusServiceUnavailable, "Microsoft 365 embedding is not available right now.")
			}
			return nil, clientError(http.StatusUnauthorized, "The Microsoft token was not accepted.")
		}
		return nil, err
	}
	name := ""
	if u, err := s.deps.Auth.UserByID(ctx, tok.UserID); err == nil {
		name = u.DisplayName
	}
	return gen.CreateMicrosoftEmbedSession200JSONResponse(gen.EmbedSession{
		Token: tok.Secret, ExpiresAt: tok.ExpiresAt, DisplayName: name, Scopes: tok.Scopes,
	}), nil
}
