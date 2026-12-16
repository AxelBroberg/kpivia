// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package api

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"

	"github.com/AxelBroberg/kpivia/internal/api/gen"
	"github.com/AxelBroberg/kpivia/internal/auth"
	"github.com/AxelBroberg/kpivia/internal/platform/problem"
	"github.com/AxelBroberg/kpivia/internal/sso"
)

func (s *Server) ssoSvc() (*sso.Service, error) {
	if s.deps.SSO == nil {
		return nil, errUnavailable
	}
	return s.deps.SSO, nil
}

// ssoProblem maps errors of single sign-on to problem details.
func ssoProblem(err error) (problem.Details, bool) {
	mk := func(status int, code, detail string) (problem.Details, bool) {
		d := problem.New(status, detail)
		d.Code = code
		return d, true
	}
	var inv *sso.InvalidError
	switch {
	case errors.As(err, &inv):
		return mk(http.StatusUnprocessableEntity, "invalid_sso_provider", capitalise(strings.TrimPrefix(inv.Detail, "sso: "))+".")
	case errors.Is(err, sso.ErrNotFound):
		return mk(http.StatusNotFound, "not_found", "The identity provider does not exist.")
	case errors.Is(err, sso.ErrConflict):
		return mk(http.StatusConflict, "conflict", "An identity provider with this name already exists.")
	case errors.Is(err, sso.ErrUnavailable):
		return mk(http.StatusUnprocessableEntity, "sso_unavailable", "Single sign-on needs KPIVIA_PUBLIC_URL, encryption keys and an enabled provider.")
	case errors.Is(err, auth.ErrSSOEnforced):
		return mk(http.StatusForbidden, "sso_enforced", "Single sign-on is required. Use the single sign-on button, or ask an administrator.")
	case errors.Is(err, auth.ErrInvalidSSOSettings):
		return mk(http.StatusUnprocessableEntity, "invalid_sso_settings", "Break-glass accounts must be valid email addresses (at most 20).")
	}
	return problem.Details{}, false
}

func capitalise(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func (s *Server) toAPIProvider(p sso.Provider) gen.SsoProvider {
	out := gen.SsoProvider{
		Id: p.ID, Name: p.Name, IssuerUrl: p.IssuerURL, ClientId: p.ClientID, SecretSet: p.SecretSet, Scopes: p.Scopes,
		Enabled: p.Enabled, JitProvisioning: p.JITProvisioning, EmailClaim: p.EmailClaim, NameClaim: p.NameClaim,
		GroupsClaim: p.GroupsClaim, RequireEmailVerified: p.RequireEmailVerified,
		TrustEmail: p.TrustEmail, AllowPrivilegedLinking: p.AllowPrivilegedLinking, CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt,
		GroupRoleMappings: make([]gen.SsoGroupRole, len(p.GroupRoleMappings)),
	}
	for i, m := range p.GroupRoleMappings {
		out.GroupRoleMappings[i] = gen.SsoGroupRole{Group: m.Group, Role: m.Role}
	}
	if p.DefaultRole != "" {
		out.DefaultRole = &p.DefaultRole
	}
	if s.deps.SSO != nil {
		if u := s.deps.SSO.CallbackURL(); u != "" {
			out.CallbackUrl = &u
		}
	}
	return out
}

func fromAPIProvider(in gen.SsoProviderInput) sso.ProviderInput {
	out := sso.ProviderInput{
		Name: in.Name, IssuerURL: in.IssuerUrl, ClientID: in.ClientId, ClientSecret: in.ClientSecret,
		Enabled: in.Enabled, JITProvisioning: in.JitProvisioning, RequireEmailVerified: true,
	}
	str := func(p *string) string {
		if p == nil {
			return ""
		}
		return *p
	}
	out.DefaultRole, out.EmailClaim, out.NameClaim, out.GroupsClaim = str(in.DefaultRole), str(in.EmailClaim), str(in.NameClaim), str(in.GroupsClaim)
	if in.Scopes != nil {
		out.Scopes = *in.Scopes
	}
	if in.RequireEmailVerified != nil {
		out.RequireEmailVerified = *in.RequireEmailVerified
	}
	if in.TrustEmail != nil {
		out.TrustEmail = *in.TrustEmail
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

func toAPITest(r sso.TestResult) gen.SsoTestResult {
	out := gen.SsoTestResult{Ok: r.OK, Code: gen.SsoTestResultCode(r.Code), Message: r.Message}
	if r.OK {
		out.Pkce = &r.PKCE
	}
	return out
}

// ListSsoLoginProviders lists the providers for the sign-in page.
func (s *Server) ListSsoLoginProviders(ctx context.Context, _ gen.ListSsoLoginProvidersRequestObject) (gen.ListSsoLoginProvidersResponseObject, error) {
	out := gen.SsoLoginProviders{Items: []gen.SsoLoginProvider{}}
	if s.deps.SSO == nil || s.deps.Auth == nil {
		return gen.ListSsoLoginProviders200JSONResponse(out), nil
	}
	list, err := s.deps.SSO.ListPublic(ctx)
	if err != nil {
		return nil, err
	}
	for _, p := range list {
		out.Items = append(out.Items, gen.SsoLoginProvider{Id: p.ID, Name: p.Name, Kind: gen.SsoLoginProviderKind(p.Kind)})
	}
	if len(out.Items) > 0 {
		set, err := s.deps.Auth.SSOSettings(ctx)
		if err != nil {
			return nil, err
		}
		out.Enforced = set.Enforce
	}
	return gen.ListSsoLoginProviders200JSONResponse(out), nil
}

// ssoLoginError is where the browser goes after a failed sign-in: the
// sign-in page with a generic code.
func ssoLoginError(code string) *string {
	l := "/login?ssoError=" + url.QueryEscape(code)
	return &l
}

// StartSsoLogin redirects the browser to the identity provider.
func (s *Server) StartSsoLogin(ctx context.Context, r gen.StartSsoLoginRequestObject) (gen.StartSsoLoginResponseObject, error) {
	svc, err := s.ssoSvc()
	if err != nil {
		return gen.StartSsoLogin302Response{Headers: gen.StartSsoLogin302ResponseHeaders{Location: ssoLoginError(sso.CodeUnavailable)}}, nil
	}
	var redirect string
	if r.Params.Redirect != nil {
		redirect = *r.Params.Redirect
	}
	res, err := svc.Start(ctx, r.ProviderId, redirect)
	switch {
	case errors.Is(err, sso.ErrUnavailable):
		return gen.StartSsoLogin302Response{Headers: gen.StartSsoLogin302ResponseHeaders{Location: ssoLoginError(sso.CodeUnavailable)}}, nil
	case errors.Is(err, auth.ErrRateLimited):
		return gen.StartSsoLogin302Response{Headers: gen.StartSsoLogin302ResponseHeaders{Location: ssoLoginError(sso.CodeRateLimited)}}, nil
	case err != nil:
		return nil, err
	}
	auth.SetSSOCookie(ctx, s.deps.Cookies, res.State, sso.LoginTTL)
	return gen.StartSsoLogin302Response{Headers: gen.StartSsoLogin302ResponseHeaders{Location: &res.URL}}, nil
}

// CompleteSsoLogin handles the identity provider's redirect back.
func (s *Server) CompleteSsoLogin(ctx context.Context, r gen.CompleteSsoLoginRequestObject) (gen.CompleteSsoLoginResponseObject, error) {
	redirect := func(loc *string) gen.CompleteSsoLoginResponseObject {
		return gen.CompleteSsoLogin302Response{Headers: gen.CompleteSsoLogin302ResponseHeaders{Location: loc}}
	}
	svc, err := s.ssoSvc()
	if err != nil {
		return redirect(ssoLoginError(sso.CodeUnavailable)), nil
	}
	in := sso.CallbackInput{}
	if req, ok := auth.RequestFromContext(ctx); ok {
		if ck, err := req.Cookie(s.deps.Cookies.SSOCookieName()); err == nil {
			in.CookieState = ck.Value
		}
	}
	deref := func(p *string) string {
		if p == nil {
			return ""
		}
		return *p
	}
	in.State, in.Code, in.Error = deref(r.Params.State), deref(r.Params.Code), deref(r.Params.Error)
	// The pending login is single use whatever the outcome.
	auth.SetSSOCookie(ctx, s.deps.Cookies, "", 0)
	res, err := svc.Callback(ctx, in)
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

func (s *Server) ssoSettings(ctx context.Context) (gen.SsoSettings, error) {
	a, err := s.authSvc()
	if err != nil {
		return gen.SsoSettings{}, err
	}
	set, err := a.SSOSettings(ctx)
	if err != nil {
		return gen.SsoSettings{}, err
	}
	out := gen.SsoSettings{Enforce: set.Enforce, BreakGlassEmails: set.BreakGlassEmails}
	if s.deps.SSO != nil {
		if u := s.deps.SSO.CallbackURL(); u != "" {
			out.CallbackUrl = &u
		}
		if e, a, m := s.deps.SSO.SPEntityID(), s.deps.SSO.ACSURL(), s.deps.SSO.SPMetadataURL(); e != "" {
			out.SamlEntityId, out.SamlAcsUrl, out.SamlMetadataUrl = &e, &a, &m
		}
		if out.Available, err = s.deps.SSO.Available(ctx); err != nil {
			return gen.SsoSettings{}, err
		}
	}
	return out, nil
}

// GetSsoSettings returns the single sign-on policy.
func (s *Server) GetSsoSettings(ctx context.Context, _ gen.GetSsoSettingsRequestObject) (gen.GetSsoSettingsResponseObject, error) {
	out, err := s.ssoSettings(ctx)
	if err != nil {
		return nil, err
	}
	return gen.GetSsoSettings200JSONResponse(out), nil
}

// UpdateSsoSettings changes the single sign-on policy.
func (s *Server) UpdateSsoSettings(ctx context.Context, r gen.UpdateSsoSettingsRequestObject) (gen.UpdateSsoSettingsResponseObject, error) {
	a, err := s.authSvc()
	if err != nil {
		return nil, err
	}
	if r.Body.Enforce {
		// Enforcing without a working provider would lock everybody out
		// except the break-glass accounts.
		if ok, err := s.availableSSO(ctx); err != nil {
			return nil, err
		} else if !ok {
			return nil, sso.ErrUnavailable
		}
	}
	if _, err := a.SetSSOSettings(ctx, auth.SSOSettings{Enforce: r.Body.Enforce, BreakGlassEmails: r.Body.BreakGlassEmails}); err != nil {
		return nil, err
	}
	out, err := s.ssoSettings(ctx)
	if err != nil {
		return nil, err
	}
	return gen.UpdateSsoSettings200JSONResponse(out), nil
}

func (s *Server) availableSSO(ctx context.Context) (bool, error) {
	if s.deps.SSO == nil {
		return false, nil
	}
	return s.deps.SSO.Available(ctx)
}

// ListSsoProviders lists every identity provider.
func (s *Server) ListSsoProviders(ctx context.Context, _ gen.ListSsoProvidersRequestObject) (gen.ListSsoProvidersResponseObject, error) {
	svc, err := s.ssoSvc()
	if err != nil {
		return nil, err
	}
	list, err := svc.List(ctx)
	if err != nil {
		return nil, err
	}
	out := gen.ListSsoProviders200JSONResponse{Items: make([]gen.SsoProvider, len(list))}
	for i, p := range list {
		out.Items[i] = s.toAPIProvider(p)
	}
	return out, nil
}

// CreateSsoProvider adds an identity provider.
func (s *Server) CreateSsoProvider(ctx context.Context, r gen.CreateSsoProviderRequestObject) (gen.CreateSsoProviderResponseObject, error) {
	svc, err := s.ssoSvc()
	if err != nil {
		return nil, err
	}
	p, err := svc.Create(ctx, fromAPIProvider(*r.Body))
	if err != nil {
		return nil, err
	}
	return gen.CreateSsoProvider201JSONResponse(s.toAPIProvider(p)), nil
}

// GetSsoProvider returns an identity provider.
func (s *Server) GetSsoProvider(ctx context.Context, r gen.GetSsoProviderRequestObject) (gen.GetSsoProviderResponseObject, error) {
	svc, err := s.ssoSvc()
	if err != nil {
		return nil, err
	}
	p, err := svc.Get(ctx, r.ProviderId)
	if err != nil {
		return nil, err
	}
	return gen.GetSsoProvider200JSONResponse(s.toAPIProvider(p)), nil
}

// UpdateSsoProvider changes an identity provider.
func (s *Server) UpdateSsoProvider(ctx context.Context, r gen.UpdateSsoProviderRequestObject) (gen.UpdateSsoProviderResponseObject, error) {
	svc, err := s.ssoSvc()
	if err != nil {
		return nil, err
	}
	p, err := svc.Update(ctx, r.ProviderId, fromAPIProvider(*r.Body))
	if err != nil {
		return nil, err
	}
	return gen.UpdateSsoProvider200JSONResponse(s.toAPIProvider(p)), nil
}

// DeleteSsoProvider removes an identity provider.
func (s *Server) DeleteSsoProvider(ctx context.Context, r gen.DeleteSsoProviderRequestObject) (gen.DeleteSsoProviderResponseObject, error) {
	svc, err := s.ssoSvc()
	if err != nil {
		return nil, err
	}
	if err := svc.Delete(ctx, r.ProviderId); err != nil {
		return nil, err
	}
	return gen.DeleteSsoProvider204Response{}, nil
}

// TestSsoIssuer tests discovery for an issuer URL.
func (s *Server) TestSsoIssuer(ctx context.Context, r gen.TestSsoIssuerRequestObject) (gen.TestSsoIssuerResponseObject, error) {
	svc, err := s.ssoSvc()
	if err != nil {
		return nil, err
	}
	return gen.TestSsoIssuer200JSONResponse(toAPITest(svc.TestIssuer(ctx, r.Body.IssuerUrl))), nil
}

// TestSsoProvider tests discovery for a saved provider.
func (s *Server) TestSsoProvider(ctx context.Context, r gen.TestSsoProviderRequestObject) (gen.TestSsoProviderResponseObject, error) {
	svc, err := s.ssoSvc()
	if err != nil {
		return nil, err
	}
	res, err := svc.TestProvider(ctx, r.ProviderId)
	if err != nil {
		return nil, err
	}
	return gen.TestSsoProvider200JSONResponse(toAPITest(res)), nil
}
