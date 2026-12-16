// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package api

import (
	"bytes"
	"context"
	"errors"
	"net/url"
	"strings"

	"github.com/AxelBroberg/kpivia/internal/api/gen"
	"github.com/AxelBroberg/kpivia/internal/auth"
	"github.com/AxelBroberg/kpivia/internal/sso"
)

func (s *Server) toAPISAMLCert(c sso.SAMLCertificate) gen.SamlCertificate {
	return gen.SamlCertificate{Pem: c.PEM, Subject: c.Subject, Fingerprint: c.Fingerprint, NotBefore: c.NotBefore, NotAfter: c.NotAfter}
}

func (s *Server) toAPISAMLProvider(p sso.SAMLProvider) gen.SamlProvider {
	out := gen.SamlProvider{
		Id: p.ID, Name: p.Name, IdpEntityId: p.IDPEntityID, SsoUrl: p.SSOURL, Certificates: make([]gen.SamlCertificate, len(p.Certificates)),
		NameIdFormat: gen.SamlProviderNameIdFormat(p.NameIDFormat), SubjectAttribute: p.SubjectAttribute, EmailAttribute: p.EmailAttribute,
		NameAttribute: p.NameAttribute, GroupsAttribute: p.GroupsAttribute, TrustEmail: p.TrustEmail, TrustIdpMfa: p.TrustIDPMFA, AllowPrivilegedLinking: p.AllowPrivilegedLinking,
		Enabled: p.Enabled, JitProvisioning: p.JITProvisioning, CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt,
		GroupRoleMappings: make([]gen.SsoGroupRole, len(p.GroupRoleMappings)),
	}
	for i, c := range p.Certificates {
		out.Certificates[i] = s.toAPISAMLCert(c)
	}
	for i, m := range p.GroupRoleMappings {
		out.GroupRoleMappings[i] = gen.SsoGroupRole{Group: m.Group, Role: m.Role}
	}
	if p.DefaultRole != "" {
		out.DefaultRole = &p.DefaultRole
	}
	if p.MetadataURL != "" {
		out.MetadataUrl = &p.MetadataURL
	}
	if s.deps.SSO != nil {
		if e := s.deps.SSO.SPEntityID(); e != "" {
			a := s.deps.SSO.ACSURL()
			out.SpEntityId, out.AcsUrl = &e, &a
		}
	}
	return out
}

func fromAPISAMLProvider(in gen.SamlProviderInput) sso.SAMLProviderInput {
	str := func(p *string) string {
		if p == nil {
			return ""
		}
		return *p
	}
	out := sso.SAMLProviderInput{
		Name: in.Name, IDPEntityID: in.IdpEntityId, SSOURL: in.SsoUrl, MetadataURL: str(in.MetadataUrl), Certificates: in.Certificates,
		SubjectAttribute: str(in.SubjectAttribute), EmailAttribute: str(in.EmailAttribute), NameAttribute: str(in.NameAttribute),
		GroupsAttribute: str(in.GroupsAttribute), Enabled: in.Enabled, JITProvisioning: in.JitProvisioning, DefaultRole: str(in.DefaultRole),
	}
	if in.NameIdFormat != nil {
		out.NameIDFormat = string(*in.NameIdFormat)
	}
	if in.TrustEmail != nil {
		out.TrustEmail = *in.TrustEmail
	}
	if in.TrustIdpMfa != nil {
		out.TrustIDPMFA = *in.TrustIdpMfa
	}
	if in.AllowPrivilegedLinking != nil {
		out.AllowPrivilegedLinking = *in.AllowPrivilegedLinking
	}
	if in.GroupRoleMappings != nil {
		for _, m := range *in.GroupRoleMappings {
			out.GroupRoleMappings = append(out.GroupRoleMappings, sso.GroupRole{Group: m.Group, Role: m.Role})
		}
	}
	return out
}

// GetSamlMetadata publishes Kpivia's service provider metadata.
func (s *Server) GetSamlMetadata(_ context.Context, _ gen.GetSamlMetadataRequestObject) (gen.GetSamlMetadataResponseObject, error) {
	svc, err := s.ssoSvc()
	if err != nil {
		return nil, sso.ErrUnavailable
	}
	doc, err := svc.SPMetadata()
	if err != nil {
		return nil, err
	}
	return gen.GetSamlMetadata200ApplicationsamlmetadataXmlResponse{Body: bytes.NewReader(doc), ContentLength: int64(len(doc))}, nil
}

// StartSamlLogin redirects the browser to the identity provider.
func (s *Server) StartSamlLogin(ctx context.Context, r gen.StartSamlLoginRequestObject) (gen.StartSamlLoginResponseObject, error) {
	to := func(loc *string) gen.StartSamlLoginResponseObject {
		return gen.StartSamlLogin302Response{Headers: gen.StartSamlLogin302ResponseHeaders{Location: loc}}
	}
	svc, err := s.ssoSvc()
	if err != nil {
		return to(ssoLoginError(sso.CodeUnavailable)), nil
	}
	var redirect string
	if r.Params.Redirect != nil {
		redirect = *r.Params.Redirect
	}
	res, err := svc.StartSAML(ctx, r.ProviderId, redirect)
	switch {
	case errors.Is(err, sso.ErrUnavailable):
		return to(ssoLoginError(sso.CodeUnavailable)), nil
	case errors.Is(err, auth.ErrRateLimited):
		return to(ssoLoginError(sso.CodeRateLimited)), nil
	case err != nil:
		return nil, err
	}
	auth.SetSAMLCookie(ctx, s.deps.Cookies, res.State, sso.LoginTTL)
	return to(&res.URL), nil
}

// CompleteSamlLogin is the assertion consumer service.
func (s *Server) CompleteSamlLogin(ctx context.Context, r gen.CompleteSamlLoginRequestObject) (gen.CompleteSamlLoginResponseObject, error) {
	redirect := func(loc *string) gen.CompleteSamlLoginResponseObject {
		return gen.CompleteSamlLogin302Response{Headers: gen.CompleteSamlLogin302ResponseHeaders{Location: loc}}
	}
	svc, err := s.ssoSvc()
	if err != nil {
		return redirect(ssoLoginError(sso.CodeUnavailable)), nil
	}
	in := sso.ACSInput{}
	if req, ok := auth.RequestFromContext(ctx); ok {
		if ck, err := req.Cookie(s.deps.Cookies.SAMLCookieName()); err == nil {
			in.CookieState = ck.Value
		}
	}
	if r.Body != nil {
		if r.Body.RelayState != nil {
			in.RelayState = *r.Body.RelayState
		}
		if r.Body.SAMLResponse != nil {
			in.SAMLResponse = *r.Body.SAMLResponse
		}
	}
	// The pending login is single use whatever the outcome.
	auth.SetSAMLCookie(ctx, s.deps.Cookies, "", 0)
	res, err := svc.ACS(ctx, in)
	var f *sso.Failure
	switch {
	case errors.As(err, &f):
		return redirect(ssoLoginError(f.Code)), nil
	case err != nil:
		return nil, err
	}
	if res.MFA != nil {
		loc := "/login#mfa=" + url.QueryEscape(res.MFA.Token) + "&methods=" + url.QueryEscape(strings.Join(res.MFA.Methods, ",")) +
			"&redirect=" + url.QueryEscape(res.Redirect)
		return redirect(&loc), nil
	}
	auth.SetSessionCookie(ctx, s.deps.Cookies, res.Session)
	return redirect(&res.Redirect), nil
}

// ListSamlProviders lists every SAML identity provider.
func (s *Server) ListSamlProviders(ctx context.Context, _ gen.ListSamlProvidersRequestObject) (gen.ListSamlProvidersResponseObject, error) {
	svc, err := s.ssoSvc()
	if err != nil {
		return nil, err
	}
	list, err := svc.ListSAML(ctx)
	if err != nil {
		return nil, err
	}
	out := gen.ListSamlProviders200JSONResponse{Items: make([]gen.SamlProvider, len(list))}
	for i, p := range list {
		out.Items[i] = s.toAPISAMLProvider(p)
	}
	return out, nil
}

// CreateSamlProvider adds a SAML identity provider.
func (s *Server) CreateSamlProvider(ctx context.Context, r gen.CreateSamlProviderRequestObject) (gen.CreateSamlProviderResponseObject, error) {
	svc, err := s.ssoSvc()
	if err != nil {
		return nil, err
	}
	p, err := svc.CreateSAML(ctx, fromAPISAMLProvider(*r.Body))
	if err != nil {
		return nil, err
	}
	return gen.CreateSamlProvider201JSONResponse(s.toAPISAMLProvider(p)), nil
}

// GetSamlProvider returns a SAML identity provider.
func (s *Server) GetSamlProvider(ctx context.Context, r gen.GetSamlProviderRequestObject) (gen.GetSamlProviderResponseObject, error) {
	svc, err := s.ssoSvc()
	if err != nil {
		return nil, err
	}
	p, err := svc.GetSAML(ctx, r.ProviderId)
	if err != nil {
		return nil, err
	}
	return gen.GetSamlProvider200JSONResponse(s.toAPISAMLProvider(p)), nil
}

// UpdateSamlProvider changes a SAML identity provider.
func (s *Server) UpdateSamlProvider(ctx context.Context, r gen.UpdateSamlProviderRequestObject) (gen.UpdateSamlProviderResponseObject, error) {
	svc, err := s.ssoSvc()
	if err != nil {
		return nil, err
	}
	p, err := svc.UpdateSAML(ctx, r.ProviderId, fromAPISAMLProvider(*r.Body))
	if err != nil {
		return nil, err
	}
	return gen.UpdateSamlProvider200JSONResponse(s.toAPISAMLProvider(p)), nil
}

// DeleteSamlProvider removes a SAML identity provider.
func (s *Server) DeleteSamlProvider(ctx context.Context, r gen.DeleteSamlProviderRequestObject) (gen.DeleteSamlProviderResponseObject, error) {
	svc, err := s.ssoSvc()
	if err != nil {
		return nil, err
	}
	if err := svc.DeleteSAML(ctx, r.ProviderId); err != nil {
		return nil, err
	}
	return gen.DeleteSamlProvider204Response{}, nil
}

// ImportSamlMetadata reads identity provider metadata for review.
func (s *Server) ImportSamlMetadata(ctx context.Context, r gen.ImportSamlMetadataRequestObject) (gen.ImportSamlMetadataResponseObject, error) {
	svc, err := s.ssoSvc()
	if err != nil {
		return nil, err
	}
	var u, x string
	if r.Body.MetadataUrl != nil {
		u = *r.Body.MetadataUrl
	}
	if r.Body.MetadataXml != nil {
		x = *r.Body.MetadataXml
	}
	md, err := svc.ImportMetadata(ctx, u, x)
	var me *sso.MetadataError
	if errors.As(err, &me) {
		return gen.ImportSamlMetadata200JSONResponse{Ok: false, Code: gen.SamlMetadataImportResultCode(me.Code), Message: me.Message}, nil
	}
	if err != nil {
		return nil, err
	}
	certs := make([]gen.SamlCertificate, len(md.Certificates))
	for i, c := range md.Certificates {
		certs[i] = s.toAPISAMLCert(c)
	}
	nf := gen.SamlMetadataImportResultNameIdFormat(md.NameIDFormat)
	return gen.ImportSamlMetadata200JSONResponse{
		Ok: true, Code: "ok", Message: "The metadata was read. Review the values and save.",
		IdpEntityId: &md.EntityID, SsoUrl: &md.SSOURL, Certificates: &certs, NameIdFormat: &nf,
	}, nil
}
