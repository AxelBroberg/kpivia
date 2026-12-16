// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package api

import (
	"context"
	"encoding/json"

	"github.com/AxelBroberg/kpivia/internal/api/gen"
	"github.com/AxelBroberg/kpivia/internal/auth"
)

func toJSON(v any) ([]byte, error) {
	if v == nil {
		return nil, nil
	}
	return json.Marshal(v)
}

func optionsMap(raw json.RawMessage) (map[string]any, error) {
	var m map[string]any
	return m, json.Unmarshal(raw, &m)
}

func toAPIPasskey(p auth.PasskeyInfo) gen.Passkey {
	return gen.Passkey{Id: p.ID, Name: p.Name, CreatedAt: p.CreatedAt, LastUsedAt: p.LastUsedAt}
}

// VerifyMfa completes a sign-in with a second factor.
func (s *Server) VerifyMfa(ctx context.Context, r gen.VerifyMfaRequestObject) (gen.VerifyMfaResponseObject, error) {
	a, err := s.authSvc()
	if err != nil {
		return nil, err
	}
	att := auth.MFAAttempt{Method: string(r.Body.Method)}
	if r.Body.Code != nil {
		att.Code = *r.Body.Code
	}
	if r.Body.Assertion != nil {
		if att.Assertion, err = toJSON(*r.Body.Assertion); err != nil {
			return nil, err
		}
	}
	ns, err := a.CompleteMFA(ctx, r.Body.ChallengeToken, att)
	if err != nil {
		return nil, err
	}
	return gen.VerifyMfa200JSONResponse{SessionCreatedJSONResponse: s.sessionCreated(ctx, ns)}, nil
}

// GetMfaPasskeyOptions returns WebAuthn options for the second factor.
func (s *Server) GetMfaPasskeyOptions(ctx context.Context, r gen.GetMfaPasskeyOptionsRequestObject) (gen.GetMfaPasskeyOptionsResponseObject, error) {
	a, err := s.authSvc()
	if err != nil {
		return nil, err
	}
	raw, err := a.MFAPasskeyOptions(ctx, r.Body.ChallengeToken)
	if err != nil {
		return nil, err
	}
	m, err := optionsMap(raw)
	if err != nil {
		return nil, err
	}
	return gen.GetMfaPasskeyOptions200JSONResponse(m), nil
}

// GetPasskeyLoginOptions starts a passwordless sign-in.
func (s *Server) GetPasskeyLoginOptions(ctx context.Context, _ gen.GetPasskeyLoginOptionsRequestObject) (gen.GetPasskeyLoginOptionsResponseObject, error) {
	a, err := s.authSvc()
	if err != nil {
		return nil, err
	}
	raw, token, err := a.PasskeyLoginOptions(ctx)
	if err != nil {
		return nil, err
	}
	m, err := optionsMap(raw)
	if err != nil {
		return nil, err
	}
	return gen.GetPasskeyLoginOptions200JSONResponse{Token: token, Options: m}, nil
}

// LoginWithPasskey completes a passwordless sign-in.
func (s *Server) LoginWithPasskey(ctx context.Context, r gen.LoginWithPasskeyRequestObject) (gen.LoginWithPasskeyResponseObject, error) {
	a, err := s.authSvc()
	if err != nil {
		return nil, err
	}
	raw, err := toJSON(r.Body.Assertion)
	if err != nil {
		return nil, err
	}
	ns, err := a.PasskeyLogin(ctx, r.Body.Token, raw)
	if err != nil {
		return nil, err
	}
	return gen.LoginWithPasskey200JSONResponse{SessionCreatedJSONResponse: s.sessionCreated(ctx, ns)}, nil
}

// Reauthenticate confirms the current user's password.
func (s *Server) Reauthenticate(ctx context.Context, r gen.ReauthenticateRequestObject) (gen.ReauthenticateResponseObject, error) {
	a, err := s.authSvc()
	if err != nil {
		return nil, err
	}
	at, err := a.Reauthenticate(ctx, r.Body.Password)
	if err != nil {
		return nil, err
	}
	return gen.Reauthenticate200JSONResponse{AuthenticatedAt: at}, nil
}

// GetMfaStatus returns the current user's second-factor state.
func (s *Server) GetMfaStatus(ctx context.Context, _ gen.GetMfaStatusRequestObject) (gen.GetMfaStatusResponseObject, error) {
	a, err := s.authSvc()
	if err != nil {
		return nil, err
	}
	st, err := a.MFAStatus(ctx)
	if err != nil {
		return nil, err
	}
	return gen.GetMfaStatus200JSONResponse{
		Policy: gen.MfaPolicy(st.Policy), Required: st.Required, EnrolmentRequired: st.EnrolmentRequired,
		TotpEnabled: st.TOTPEnabled, TotpAvailable: st.TOTPAvailable, PasskeysAvailable: st.PasskeysAvailable,
		PasskeyCount: len(st.Passkeys), RecoveryCodesRemaining: st.RecoveryCodesRemaining,
	}, nil
}

// StartTotpEnrolment starts enrolling an authenticator app.
func (s *Server) StartTotpEnrolment(ctx context.Context, _ gen.StartTotpEnrolmentRequestObject) (gen.StartTotpEnrolmentResponseObject, error) {
	a, err := s.authSvc()
	if err != nil {
		return nil, err
	}
	e, err := a.StartTOTPEnrolment(ctx)
	if err != nil {
		return nil, err
	}
	return gen.StartTotpEnrolment200JSONResponse{Secret: e.Secret, Uri: e.URI}, nil
}

// ConfirmTotpEnrolment activates the pending authenticator app.
func (s *Server) ConfirmTotpEnrolment(ctx context.Context, r gen.ConfirmTotpEnrolmentRequestObject) (gen.ConfirmTotpEnrolmentResponseObject, error) {
	a, err := s.authSvc()
	if err != nil {
		return nil, err
	}
	codes, err := a.ConfirmTOTPEnrolment(ctx, r.Body.Code)
	if err != nil {
		return nil, err
	}
	out := gen.ConfirmTotpEnrolment200JSONResponse{}
	if codes != nil {
		out.RecoveryCodes = &codes
	}
	return out, nil
}

// RemoveTotp removes the authenticator app.
func (s *Server) RemoveTotp(ctx context.Context, _ gen.RemoveTotpRequestObject) (gen.RemoveTotpResponseObject, error) {
	a, err := s.authSvc()
	if err != nil {
		return nil, err
	}
	if err := a.DisableTOTP(ctx); err != nil {
		return nil, err
	}
	return gen.RemoveTotp204Response{}, nil
}

// RegenerateRecoveryCodes replaces the recovery codes.
func (s *Server) RegenerateRecoveryCodes(ctx context.Context, _ gen.RegenerateRecoveryCodesRequestObject) (gen.RegenerateRecoveryCodesResponseObject, error) {
	a, err := s.authSvc()
	if err != nil {
		return nil, err
	}
	codes, err := a.RegenerateRecoveryCodes(ctx)
	if err != nil {
		return nil, err
	}
	return gen.RegenerateRecoveryCodes200JSONResponse{RecoveryCodes: codes}, nil
}

// ListPasskeys lists the current user's passkeys.
func (s *Server) ListPasskeys(ctx context.Context, _ gen.ListPasskeysRequestObject) (gen.ListPasskeysResponseObject, error) {
	a, err := s.authSvc()
	if err != nil {
		return nil, err
	}
	st, err := a.MFAStatus(ctx)
	if err != nil {
		return nil, err
	}
	out := make(gen.ListPasskeys200JSONResponse, len(st.Passkeys))
	for i, p := range st.Passkeys {
		out[i] = toAPIPasskey(p)
	}
	return out, nil
}

// GetPasskeyRegistrationOptions starts registering a passkey.
func (s *Server) GetPasskeyRegistrationOptions(ctx context.Context, _ gen.GetPasskeyRegistrationOptionsRequestObject) (gen.GetPasskeyRegistrationOptionsResponseObject, error) {
	a, err := s.authSvc()
	if err != nil {
		return nil, err
	}
	raw, token, err := a.BeginPasskeyRegistration(ctx)
	if err != nil {
		return nil, err
	}
	m, err := optionsMap(raw)
	if err != nil {
		return nil, err
	}
	return gen.GetPasskeyRegistrationOptions200JSONResponse{Token: token, Options: m}, nil
}

// RegisterPasskey finishes registering a passkey.
func (s *Server) RegisterPasskey(ctx context.Context, r gen.RegisterPasskeyRequestObject) (gen.RegisterPasskeyResponseObject, error) {
	a, err := s.authSvc()
	if err != nil {
		return nil, err
	}
	raw, err := toJSON(r.Body.Credential)
	if err != nil {
		return nil, err
	}
	info, codes, err := a.FinishPasskeyRegistration(ctx, r.Body.Token, r.Body.Name, raw)
	if err != nil {
		return nil, err
	}
	out := gen.RegisterPasskey201JSONResponse{Passkey: toAPIPasskey(*info)}
	if codes != nil {
		out.RecoveryCodes = &codes
	}
	return out, nil
}

// RenamePasskey renames a passkey.
func (s *Server) RenamePasskey(ctx context.Context, r gen.RenamePasskeyRequestObject) (gen.RenamePasskeyResponseObject, error) {
	a, err := s.authSvc()
	if err != nil {
		return nil, err
	}
	if err := a.RenamePasskey(ctx, r.PasskeyId, r.Body.Name); err != nil {
		return nil, err
	}
	return gen.RenamePasskey204Response{}, nil
}

// DeletePasskey removes a passkey.
func (s *Server) DeletePasskey(ctx context.Context, r gen.DeletePasskeyRequestObject) (gen.DeletePasskeyResponseObject, error) {
	a, err := s.authSvc()
	if err != nil {
		return nil, err
	}
	if err := a.DeletePasskey(ctx, r.PasskeyId); err != nil {
		return nil, err
	}
	return gen.DeletePasskey204Response{}, nil
}

// ResetUserMfa removes a user's second factors.
func (s *Server) ResetUserMfa(ctx context.Context, r gen.ResetUserMfaRequestObject) (gen.ResetUserMfaResponseObject, error) {
	a, err := s.authSvc()
	if err != nil {
		return nil, err
	}
	if err := s.requireCovers(ctx, r.UserId); err != nil {
		return nil, err
	}
	if err := a.ResetMFA(ctx, r.UserId); err != nil {
		return nil, err
	}
	return gen.ResetUserMfa204Response{}, nil
}

// GetMfaSettings returns the MFA policy.
func (s *Server) GetMfaSettings(ctx context.Context, _ gen.GetMfaSettingsRequestObject) (gen.GetMfaSettingsResponseObject, error) {
	a, err := s.authSvc()
	if err != nil {
		return nil, err
	}
	p, err := a.MFAPolicy(ctx)
	if err != nil {
		return nil, err
	}
	return gen.GetMfaSettings200JSONResponse{Required: gen.MfaPolicy(p)}, nil
}

// UpdateMfaSettings changes the MFA policy.
func (s *Server) UpdateMfaSettings(ctx context.Context, r gen.UpdateMfaSettingsRequestObject) (gen.UpdateMfaSettingsResponseObject, error) {
	a, err := s.authSvc()
	if err != nil {
		return nil, err
	}
	if err := a.SetMFAPolicy(ctx, auth.MFAPolicy(r.Body.Required)); err != nil {
		return nil, err
	}
	return gen.UpdateMfaSettings200JSONResponse{Required: r.Body.Required}, nil
}
