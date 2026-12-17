// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package api

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"

	"github.com/AxelBroberg/kpivia/internal/api/gen"
	"github.com/AxelBroberg/kpivia/internal/branding"
)

func brandingResponse(p branding.Public) gen.Branding {
	out := gen.Branding{
		ProductName: p.ProductName, PrimaryColor: p.PrimaryColor, PrimaryColorDark: p.PrimaryColorDark,
		Font: gen.BrandingFont(p.Font), EmailHeader: p.EmailHeader, EmailFooter: p.EmailFooter, LogoVersion: p.LogoVersion,
	}
	if !p.UpdatedAt.IsZero() {
		t := p.UpdatedAt
		out.UpdatedAt = &t
	}
	return out
}

// brandingError turns validation failures into 400 responses.
func brandingError(err error) error {
	if errors.Is(err, branding.ErrInvalid) {
		return clientError(http.StatusBadRequest, err.Error())
	}
	return err
}

func (s *Server) branding() (*branding.Service, error) {
	if s.deps.Branding == nil {
		return nil, errUnavailable
	}
	return s.deps.Branding, nil
}

// GetBranding implements gen.StrictServerInterface. Without a database the
// defaults are returned, so the web app does not depend on it.
func (s *Server) GetBranding(ctx context.Context, _ gen.GetBrandingRequestObject) (gen.GetBrandingResponseObject, error) {
	if s.deps.Branding == nil {
		return gen.GetBranding200JSONResponse(brandingResponse(branding.Public{})), nil
	}
	p, err := s.deps.Branding.Get(ctx)
	if err != nil {
		return nil, err
	}
	return gen.GetBranding200JSONResponse(brandingResponse(p)), nil
}

// UpdateBranding implements gen.StrictServerInterface.
func (s *Server) UpdateBranding(ctx context.Context, req gen.UpdateBrandingRequestObject) (gen.UpdateBrandingResponseObject, error) {
	svc, err := s.branding()
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, errMissingBody
	}
	b := req.Body
	p, err := svc.Update(ctx, branding.Settings{
		ProductName: b.ProductName, PrimaryColor: b.PrimaryColor, PrimaryColorDark: b.PrimaryColorDark,
		Font: string(b.Font), EmailHeader: b.EmailHeader, EmailFooter: b.EmailFooter,
	})
	if err != nil {
		return nil, brandingError(err)
	}
	return gen.UpdateBranding200JSONResponse(brandingResponse(p)), nil
}

// GetBrandingLogo implements gen.StrictServerInterface.
func (s *Server) GetBrandingLogo(ctx context.Context, req gen.GetBrandingLogoRequestObject) (gen.GetBrandingLogoResponseObject, error) {
	if s.deps.Branding == nil {
		return nil, errNotFound
	}
	logo, ok, err := s.deps.Branding.Logo(ctx)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, errNotFound
	}
	h := http.Header{}
	branding.LogoHeaders(h, logo)
	csp, nosniff, cache := h.Get("Content-Security-Policy"), h.Get("X-Content-Type-Options"), h.Get("Cache-Control")
	if req.Params.V == nil || *req.Params.V != logo.Version {
		// Unversioned or outdated URL: do not let caches keep it long.
		cache = "no-cache"
	} else {
		cache = "public, max-age=31536000, immutable"
	}
	headers := gen.GetBrandingLogo200ResponseHeaders{ContentSecurityPolicy: &csp, XContentTypeOptions: &nosniff, CacheControl: &cache}
	body, n := bytes.NewReader(logo.Data), int64(len(logo.Data))
	switch logo.ContentType {
	case "image/png":
		return gen.GetBrandingLogo200ImagepngResponse{Body: body, ContentLength: n, Headers: headers}, nil
	case "image/jpeg":
		return gen.GetBrandingLogo200ImagejpegResponse{Body: body, ContentLength: n, Headers: headers}, nil
	case "image/webp":
		return gen.GetBrandingLogo200ImagewebpResponse{Body: body, ContentLength: n, Headers: headers}, nil
	default:
		return gen.GetBrandingLogo200ImagesvgXmlResponse{Body: body, ContentLength: n, Headers: headers}, nil
	}
}

// SetBrandingLogo implements gen.StrictServerInterface.
func (s *Server) SetBrandingLogo(ctx context.Context, req gen.SetBrandingLogoRequestObject) (gen.SetBrandingLogoResponseObject, error) {
	svc, err := s.branding()
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, errMissingBody
	}
	data, err := io.ReadAll(io.LimitReader(req.Body, branding.MaxLogoBytes+1))
	if err != nil {
		return nil, clientError(http.StatusBadRequest, "The logo could not be read.")
	}
	p, err := svc.SetLogo(ctx, data)
	if err != nil {
		return nil, brandingError(err)
	}
	return gen.SetBrandingLogo200JSONResponse(brandingResponse(p)), nil
}

// DeleteBrandingLogo implements gen.StrictServerInterface.
func (s *Server) DeleteBrandingLogo(ctx context.Context, _ gen.DeleteBrandingLogoRequestObject) (gen.DeleteBrandingLogoResponseObject, error) {
	svc, err := s.branding()
	if err != nil {
		return nil, err
	}
	p, err := svc.DeleteLogo(ctx)
	if err != nil {
		return nil, err
	}
	return gen.DeleteBrandingLogo200JSONResponse(brandingResponse(p)), nil
}
