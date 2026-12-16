// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package api

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/AxelBroberg/kpivia/internal/api/gen"
	"github.com/AxelBroberg/kpivia/internal/platform/problem"
	"github.com/AxelBroberg/kpivia/internal/scim"
)

func (s *Server) scimSvc() (*scim.Service, error) {
	if s.deps.SCIM == nil {
		return nil, errUnavailable
	}
	return s.deps.SCIM, nil
}

// scimProblem maps errors of SCIM administration to problem details.
func scimProblem(err error) (problem.Details, bool) {
	mk := func(status int, code, detail string) (problem.Details, bool) {
		d := problem.New(status, detail)
		d.Code = code
		return d, true
	}
	switch {
	case errors.Is(err, scim.ErrInvalidProvider):
		return mk(http.StatusUnprocessableEntity, "invalid_scim_provider", "Choose an identity provider that exists.")
	case errors.Is(err, scim.ErrInvalidExpiry):
		return mk(http.StatusUnprocessableEntity, "invalid_expiry", "The token lifetime must be 1 to 730 days.")
	case errors.Is(err, scim.ErrNoToken):
		return mk(http.StatusNotFound, "not_found", "There is no SCIM token.")
	}
	return problem.Details{}, false
}

func toAPIScimSettings(st scim.Settings, baseURL string) gen.ScimSettings {
	out := gen.ScimSettings{Enabled: st.Enabled, AllowAdminGroups: st.AllowAdminGroups, ProviderId: st.ProviderID}
	if baseURL != "" {
		out.BaseUrl = &baseURL
	}
	if st.Token != nil {
		out.Token = &struct {
			CreatedAt  time.Time  `json:"createdAt"`
			ExpiresAt  time.Time  `json:"expiresAt"`
			LastUsedAt *time.Time `json:"lastUsedAt"`
			Prefix     string     `json:"prefix"`
		}{CreatedAt: st.Token.CreatedAt, ExpiresAt: st.Token.ExpiresAt, LastUsedAt: st.Token.LastUsedAt, Prefix: st.Token.Prefix}
	}
	return out
}

// GetScimSettings reads the SCIM settings.
func (s *Server) GetScimSettings(ctx context.Context, _ gen.GetScimSettingsRequestObject) (gen.GetScimSettingsResponseObject, error) {
	svc, err := s.scimSvc()
	if err != nil {
		return nil, err
	}
	st, err := svc.Settings(ctx)
	if err != nil {
		return nil, err
	}
	return gen.GetScimSettings200JSONResponse(toAPIScimSettings(st, svc.BaseURL())), nil
}

// UpdateScimSettings changes the SCIM settings.
func (s *Server) UpdateScimSettings(ctx context.Context, r gen.UpdateScimSettingsRequestObject) (gen.UpdateScimSettingsResponseObject, error) {
	svc, err := s.scimSvc()
	if err != nil {
		return nil, err
	}
	if r.Body == nil {
		return nil, errMissingBody
	}
	st, err := svc.UpdateSettings(ctx, scim.SettingsInput{
		Enabled: r.Body.Enabled, AllowAdminGroups: r.Body.AllowAdminGroups, ProviderID: r.Body.ProviderId,
	})
	if err != nil {
		return nil, err
	}
	return gen.UpdateScimSettings200JSONResponse(toAPIScimSettings(st, svc.BaseURL())), nil
}

// CreateScimToken creates or rotates the SCIM bearer token.
func (s *Server) CreateScimToken(ctx context.Context, r gen.CreateScimTokenRequestObject) (gen.CreateScimTokenResponseObject, error) {
	svc, err := s.scimSvc()
	if err != nil {
		return nil, err
	}
	days := 0
	if r.Body != nil && r.Body.ExpiresInDays != nil {
		days = *r.Body.ExpiresInDays
		if days == 0 {
			days = -1 // an explicit 0 is invalid, not the default
		}
	}
	t, err := svc.CreateToken(ctx, days)
	if err != nil {
		return nil, err
	}
	noStore := "no-store"
	return gen.CreateScimToken201JSONResponse{
		Body:    gen.ScimTokenCreated{Token: t.Secret, Prefix: t.Prefix, CreatedAt: t.CreatedAt, ExpiresAt: t.ExpiresAt},
		Headers: gen.CreateScimToken201ResponseHeaders{CacheControl: &noStore},
	}, nil
}

// RevokeScimToken revokes the SCIM bearer token.
func (s *Server) RevokeScimToken(ctx context.Context, _ gen.RevokeScimTokenRequestObject) (gen.RevokeScimTokenResponseObject, error) {
	svc, err := s.scimSvc()
	if err != nil {
		return nil, err
	}
	if err := svc.RevokeToken(ctx); err != nil {
		return nil, err
	}
	return gen.RevokeScimToken204Response{}, nil
}
