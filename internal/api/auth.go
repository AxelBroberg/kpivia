// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package api

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	"github.com/AxelBroberg/kpivia/internal/api/gen"
	"github.com/AxelBroberg/kpivia/internal/auth"
	"github.com/AxelBroberg/kpivia/internal/auth/passwords"
	"github.com/AxelBroberg/kpivia/internal/platform/problem"
)

// errNoAuth is returned by auth operations when the server runs without a
// database (only in tests of unrelated modules).
var errNoAuth = errors.New("authentication is not configured")

func (s *Server) authSvc() (*auth.Service, error) {
	if s.deps.Auth == nil {
		return nil, errNoAuth
	}
	return s.deps.Auth, nil
}

// authProblem maps errors of internal/auth to problem details with a stable
// code. ok is false for errors that are not auth errors.
func authProblem(err error) (p problem.Details, ok bool) {
	mk := func(status int, code, detail string) (problem.Details, bool) {
		d := problem.New(status, detail)
		d.Code = code
		return d, true
	}
	var rl *auth.RateLimitError
	if errors.As(err, &rl) {
		d, _ := mk(http.StatusTooManyRequests, "rate_limited", "Too many attempts. Wait a moment and try again.")
		d.Extensions = map[string]any{"retryAfterSeconds": int(rl.RetryAfter.Seconds()) + 1}
		return d, true
	}
	if r, rejected := passwords.IsRejected(err); rejected {
		d, _ := mk(http.StatusUnprocessableEntity, "password_"+string(r.Reason), r.Error())
		if r.Reason == passwords.ReasonTooShort {
			d.Extensions = map[string]any{"minLength": r.MinLength}
		}
		return d, true
	}
	switch {
	case errors.Is(err, auth.ErrInvalidCredentials):
		return mk(http.StatusUnauthorized, "invalid_credentials", "The email or password is incorrect, or the account cannot sign in right now.")
	case errors.Is(err, auth.ErrUnauthenticated):
		return mk(http.StatusUnauthorized, "unauthenticated", "Sign in to continue.")
	case errors.Is(err, auth.ErrWrongPassword):
		return mk(http.StatusBadRequest, "wrong_password", "The current password is incorrect.")
	case errors.Is(err, auth.ErrInvalidToken):
		return mk(http.StatusBadRequest, "invalid_token", "This link is invalid or has expired. Ask for a new one.")
	case errors.Is(err, auth.ErrSetupDone):
		return mk(http.StatusConflict, "setup_done", "Kpivia has already been set up. Sign in instead.")
	case errors.Is(err, auth.ErrSeatLimit):
		return mk(http.StatusForbidden, "seat_limit_reached", "The seats of the license are used up and the courtesy period has ended, so no new person can be activated. Disable people who no longer need access or extend the license. Existing users are not affected.")
	case errors.Is(err, auth.ErrEmailTaken):
		return mk(http.StatusConflict, "email_taken", "A user with this email address already exists.")
	case errors.Is(err, auth.ErrInvalidEmail):
		return mk(http.StatusUnprocessableEntity, "invalid_email", "Enter a valid email address.")
	case errors.Is(err, auth.ErrInvalidName):
		return mk(http.StatusUnprocessableEntity, "invalid_name", "Enter a name of 1 to 200 characters.")
	case errors.Is(err, auth.ErrInvalidLanguage):
		return mk(http.StatusUnprocessableEntity, "invalid_language", "Choose one of the supported languages.")
	case errors.Is(err, auth.ErrInvalidRegion):
		return mk(http.StatusUnprocessableEntity, "invalid_region", "Choose one of the supported format regions.")
	case errors.Is(err, auth.ErrNotFound):
		return mk(http.StatusNotFound, "not_found", "")
	case errors.Is(err, auth.ErrNoPublicURL):
		return mk(http.StatusConflict, "no_public_url", "Set KPIVIA_PUBLIC_URL so that Kpivia can create links.")
	case errors.Is(err, auth.ErrSelf):
		return mk(http.StatusConflict, "self", "You cannot do this to your own account.")
	case errors.Is(err, auth.ErrInvalidExpiry):
		return mk(http.StatusUnprocessableEntity, "invalid_expiry", "Choose an expiry in the future and within the maximum token lifetime.")
	case errors.Is(err, auth.ErrSessionRequired):
		return mk(http.StatusForbidden, "session_required", "Sign in with a browser to do this; API tokens cannot.")
	case errors.Is(err, auth.ErrInvalidMFA):
		return mk(http.StatusUnauthorized, "invalid_mfa", "The code is incorrect or the sign-in has expired. Try again, or sign in again.")
	case errors.Is(err, auth.ErrInvalidCode):
		return mk(http.StatusUnprocessableEntity, "invalid_code", "The code or response is incorrect. Check it and try again.")
	case errors.Is(err, auth.ErrReauthRequired):
		return mk(http.StatusForbidden, "reauth_required", "Confirm your password to do this.")
	case errors.Is(err, auth.ErrMFAUnavailable):
		return mk(http.StatusServiceUnavailable, "mfa_unavailable", "This method is not available on this server. Ask an administrator (encryption keys and KPIVIA_PUBLIC_URL must be set).")
	case errors.Is(err, auth.ErrMFAAlreadyEnrolled):
		return mk(http.StatusConflict, "mfa_already_enrolled", "An authenticator app is already set up. Remove it first to set up another.")
	case errors.Is(err, auth.ErrMFANotEnrolled):
		return mk(http.StatusConflict, "mfa_not_enrolled", "Set up an authenticator app or a passkey first.")
	case errors.Is(err, auth.ErrInvalidMFAPolicy):
		return mk(http.StatusUnprocessableEntity, "invalid_mfa_policy", "The policy must be off, all or privileged.")
	case errors.Is(err, auth.ErrMFAEnrolmentRequired):
		return mk(http.StatusForbidden, "mfa_enrolment_required", "Set up multi-factor authentication in Account > Security before you continue.")
	case errors.Is(err, auth.ErrInvalidScope):
		return mk(http.StatusUnprocessableEntity, "invalid_scope", "One of the scopes is not a known permission.")
	}
	return problem.Details{}, false
}

func writeAuthProblem(w http.ResponseWriter, r *http.Request, p problem.Details) {
	if p.Status == http.StatusTooManyRequests {
		if s, ok := p.Extensions["retryAfterSeconds"].(int); ok {
			w.Header().Set("Retry-After", strconv.Itoa(s))
		}
	}
	problem.Write(w, r, p)
}

func toAPIUser(u auth.User) gen.User {
	return gen.User{
		Id:           u.ID,
		Kind:         gen.UserKind(u.Kind),
		Email:        u.Email,
		DisplayName:  u.DisplayName,
		Status:       gen.UserStatus(u.Status),
		HasPassword:  u.HasPassword,
		FormatRegion: &u.FormatRegion,
		Language:     &u.Language,
		MfaEnabled:   &u.MFAEnabled,
		LastLoginAt:  u.LastLoginAt,
		CreatedAt:    u.CreatedAt,
	}
}

func toAPISession(p *auth.Principal) gen.Session {
	return gen.Session{
		User:                 toAPIUser(p.User),
		CsrfToken:            p.CSRFToken,
		AuthMethod:           gen.SessionAuthMethod(p.Method),
		AuthenticatedAt:      p.AuthenticatedAt,
		MfaEnrolmentRequired: boolPtr(p.MFAEnrolmentRequired),
	}
}

func boolPtr(b bool) *bool { return &b }

// stringPtrOrNil returns nil for the empty string.
func stringPtrOrNil(v string) *string {
	if v == "" {
		return nil
	}
	return &v
}

func (s *Server) sessionCreated(ctx context.Context, ns *auth.NewSession) gen.SessionCreatedJSONResponse {
	auth.SetSessionCookie(ctx, s.deps.Cookies, ns)
	return gen.SessionCreatedJSONResponse{Body: toAPISession(ns.Principal)}
}

// GetSetupStatus reports whether first-run setup is needed.
func (s *Server) GetSetupStatus(ctx context.Context, _ gen.GetSetupStatusRequestObject) (gen.GetSetupStatusResponseObject, error) {
	a, err := s.authSvc()
	if err != nil {
		return nil, err
	}
	req, err := a.SetupRequired(ctx)
	if err != nil {
		return nil, err
	}
	return gen.GetSetupStatus200JSONResponse{Required: req, PasswordMinLength: a.PasswordMinLength(), PasskeyLogin: boolPtr(a.PasskeysAvailable()), DefaultLanguage: stringPtrOrNil(s.deps.DefaultLanguage), DocsUrl: stringPtrOrNil(s.deps.DocsURL)}, nil
}

// CompleteSetup creates the first administrator.
func (s *Server) CompleteSetup(ctx context.Context, r gen.CompleteSetupRequestObject) (gen.CompleteSetupResponseObject, error) {
	a, err := s.authSvc()
	if err != nil {
		return nil, err
	}
	ns, err := a.Setup(ctx, string(r.Body.Email), r.Body.DisplayName, r.Body.Password)
	if err != nil {
		return nil, err
	}
	return gen.CompleteSetup201JSONResponse{SessionCreatedJSONResponse: s.sessionCreated(ctx, ns)}, nil
}

// Login signs in with email and password.
func (s *Server) Login(ctx context.Context, r gen.LoginRequestObject) (gen.LoginResponseObject, error) {
	a, err := s.authSvc()
	if err != nil {
		return nil, err
	}
	res, err := a.Login(ctx, r.Body.Email, r.Body.Password)
	if err != nil {
		return nil, err
	}
	var body gen.Login200JSONResponseBody
	if res.MFA != nil {
		methods := make([]gen.MfaRequiredMethods, len(res.MFA.Methods))
		for i, m := range res.MFA.Methods {
			methods[i] = gen.MfaRequiredMethods(m)
		}
		err = body.FromMfaRequired(gen.MfaRequired{
			MfaRequired: true, Methods: methods, ChallengeToken: res.MFA.Token, ExpiresAt: res.MFA.ExpiresAt,
		})
	} else {
		auth.SetSessionCookie(ctx, s.deps.Cookies, res.Session)
		err = body.FromSession(toAPISession(res.Session.Principal))
	}
	if err != nil {
		return nil, err
	}
	return gen.Login200JSONResponse{Body: body}, nil
}

// Logout ends the current session.
func (s *Server) Logout(ctx context.Context, _ gen.LogoutRequestObject) (gen.LogoutResponseObject, error) {
	a, err := s.authSvc()
	if err != nil {
		return nil, err
	}
	if err := a.Logout(ctx); err != nil {
		return nil, err
	}
	auth.ClearSessionCookie(ctx, s.deps.Cookies)
	return gen.Logout204Response{}, nil
}

// LogoutEverywhere ends every session of the current user.
func (s *Server) LogoutEverywhere(ctx context.Context, _ gen.LogoutEverywhereRequestObject) (gen.LogoutEverywhereResponseObject, error) {
	a, err := s.authSvc()
	if err != nil {
		return nil, err
	}
	if err := a.LogoutEverywhere(ctx); err != nil {
		return nil, err
	}
	auth.ClearSessionCookie(ctx, s.deps.Cookies)
	return gen.LogoutEverywhere204Response{}, nil
}

// GetSession returns the current session.
func (s *Server) GetSession(ctx context.Context, _ gen.GetSessionRequestObject) (gen.GetSessionResponseObject, error) {
	p, ok := auth.PrincipalFrom(ctx)
	if !ok {
		return nil, auth.ErrUnauthenticated
	}
	return gen.GetSession200JSONResponse(toAPISession(p)), nil
}

// ListSessions lists the current user's sessions.
func (s *Server) ListSessions(ctx context.Context, _ gen.ListSessionsRequestObject) (gen.ListSessionsResponseObject, error) {
	a, err := s.authSvc()
	if err != nil {
		return nil, err
	}
	list, err := a.Sessions(ctx)
	if err != nil {
		return nil, err
	}
	out := make(gen.ListSessions200JSONResponse, len(list))
	for i, si := range list {
		out[i] = gen.SessionInfo{
			Id: si.ID, AuthMethod: string(si.Method), CreatedAt: si.CreatedAt, LastSeenAt: si.LastSeenAt,
			ExpiresAt: si.ExpiresAt, Current: si.Current,
		}
		if si.IP != "" {
			out[i].Ip = &si.IP
		}
		if si.UserAgent != "" {
			out[i].UserAgent = &si.UserAgent
		}
	}
	return out, nil
}

// RevokeSession ends one of the current user's sessions.
func (s *Server) RevokeSession(ctx context.Context, r gen.RevokeSessionRequestObject) (gen.RevokeSessionResponseObject, error) {
	a, err := s.authSvc()
	if err != nil {
		return nil, err
	}
	if err := a.RevokeSession(ctx, r.SessionId); err != nil {
		return nil, err
	}
	return gen.RevokeSession204Response{}, nil
}

// UpdatePreferences saves the current user's preferences.
func (s *Server) UpdatePreferences(ctx context.Context, r gen.UpdatePreferencesRequestObject) (gen.UpdatePreferencesResponseObject, error) {
	a, err := s.authSvc()
	if err != nil {
		return nil, err
	}
	var u auth.User
	if r.Body.FormatRegion == nil && r.Body.Language == nil {
		return nil, clientError(http.StatusUnprocessableEntity, "Send formatRegion, language or both.")
	}
	if r.Body.FormatRegion != nil {
		if u, err = a.SetFormatRegion(ctx, *r.Body.FormatRegion); err != nil {
			return nil, err
		}
	}
	if r.Body.Language != nil {
		if u, err = a.SetLanguage(ctx, *r.Body.Language); err != nil {
			return nil, err
		}
	}
	return gen.UpdatePreferences200JSONResponse(toAPIUser(u)), nil
}

// ChangePassword changes the current user's password.
func (s *Server) ChangePassword(ctx context.Context, r gen.ChangePasswordRequestObject) (gen.ChangePasswordResponseObject, error) {
	a, err := s.authSvc()
	if err != nil {
		return nil, err
	}
	if err := a.ChangePassword(ctx, r.Body.CurrentPassword, r.Body.NewPassword); err != nil {
		return nil, err
	}
	return gen.ChangePassword204Response{}, nil
}

// RequestPasswordReset emails a reset link if possible.
func (s *Server) RequestPasswordReset(ctx context.Context, r gen.RequestPasswordResetRequestObject) (gen.RequestPasswordResetResponseObject, error) {
	a, err := s.authSvc()
	if err != nil {
		return nil, err
	}
	if err := a.RequestPasswordReset(ctx, r.Body.Email); err != nil {
		return nil, err
	}
	return gen.RequestPasswordReset202Response{}, nil
}

// ConfirmPasswordReset sets a new password with a reset token.
func (s *Server) ConfirmPasswordReset(ctx context.Context, r gen.ConfirmPasswordResetRequestObject) (gen.ConfirmPasswordResetResponseObject, error) {
	a, err := s.authSvc()
	if err != nil {
		return nil, err
	}
	if err := a.ResetPassword(ctx, r.Body.Token, r.Body.Password); err != nil {
		return nil, err
	}
	return gen.ConfirmPasswordReset204Response{}, nil
}

// LookupInvite returns who an invite is for.
func (s *Server) LookupInvite(ctx context.Context, r gen.LookupInviteRequestObject) (gen.LookupInviteResponseObject, error) {
	a, err := s.authSvc()
	if err != nil {
		return nil, err
	}
	u, err := a.InviteDetails(ctx, r.Body.Token)
	if err != nil {
		return nil, err
	}
	return gen.LookupInvite200JSONResponse{Email: u.Email, DisplayName: u.DisplayName}, nil
}

// AcceptInvite activates an invited account and signs it in.
func (s *Server) AcceptInvite(ctx context.Context, r gen.AcceptInviteRequestObject) (gen.AcceptInviteResponseObject, error) {
	a, err := s.authSvc()
	if err != nil {
		return nil, err
	}
	ns, err := a.AcceptInvite(ctx, r.Body.Token, r.Body.DisplayName, r.Body.Password)
	if err != nil {
		return nil, err
	}
	return gen.AcceptInvite201JSONResponse{SessionCreatedJSONResponse: s.sessionCreated(ctx, ns)}, nil
}
