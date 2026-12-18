// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package api

import (
	"context"
	"net/http"

	"github.com/google/uuid"

	"github.com/AxelBroberg/kpivia/internal/api/gen"
	"github.com/AxelBroberg/kpivia/internal/auth"
	"github.com/AxelBroberg/kpivia/internal/authz"
	"github.com/AxelBroberg/kpivia/internal/platform/license"
)

// denyAll is the Checker used when none is configured: only public
// operations work.
type denyAll struct{}

func (denyAll) Require(context.Context, authz.Permission) error { return authz.ErrUnauthenticated }

func (denyAll) RequireResource(context.Context, authz.Level, authz.Resource) error {
	return authz.ErrUnauthenticated
}

func (denyAll) Filter(context.Context, authz.Level, string, []uuid.UUID) ([]uuid.UUID, error) {
	return nil, authz.ErrUnauthenticated
}

// enrolmentOps are the operations a session may use while the MFA policy
// obliges its user to enrol a second factor that does not exist yet.
var enrolmentOps = map[string]bool{
	"GetSession": true, "GetMfaStatus": true, "Reauthenticate": true,
	"StartTotpEnrolment": true, "ConfirmTotpEnrolment": true,
	"ListPasskeys": true, "GetPasskeyRegistrationOptions": true, "RegisterPasskey": true,
}

// enrolmentOnly reports whether the request's session is limited to
// enrolment and the operation is not one of enrolmentOps.
func enrolmentOnly(ctx context.Context, op string) bool {
	p, ok := auth.PrincipalFrom(ctx)
	return ok && p.MFAEnrolmentRequired && !enrolmentOps[op]
}

// authorize enforces the permission each operation declares in the spec
// (x-kpivia-permission, compiled into gen.Operations) before anything else
// of the operation runs, request body decoding included. Afterwards it
// enforces the edition an operation declares (x-kpivia-feature) and puts the
// license manager in the request context for license.Require. It identifies the
// operation by the ServeMux pattern ("GET /api/v1/roles/{roleKey}"), which
// the generated router builds from the same spec. Unknown operations are
// denied. Resource-level checks (a particular collection or data source)
// stay in the service layer.
func authorize(checker authz.Checker, lic *license.Manager) gen.MiddlewareFunc {
	return authorizeOps(checker, lic, gen.Operations)
}

func authorizeOps(checker authz.Checker, lic *license.Manager, ops map[string]gen.Operation) gen.MiddlewareFunc {
	if checker == nil {
		checker = denyAll{}
	}
	byPattern := make(map[string]authz.Permission, len(ops))
	nameOf := make(map[string]string, len(ops))
	featureOf := make(map[string]license.Feature, len(ops))
	for name, op := range ops {
		if op.Feature != "" {
			featureOf[op.Method+" "+op.Path] = license.Feature(op.Feature)
		}
		byPattern[op.Method+" "+op.Path] = authz.Permission(op.Permission)
		nameOf[op.Method+" "+op.Path] = name
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			r = r.WithContext(license.WithManager(r.Context(), lic))
			perm, known := byPattern[r.Pattern]
			var err error
			switch {
			case !known:
				err = authz.ErrDenied
			case perm != authz.Public && enrolmentOnly(r.Context(), nameOf[r.Pattern]):
				err = auth.ErrMFAEnrolmentRequired
			case perm != authz.Public:
				err = checker.Require(r.Context(), perm)
			}
			// The edition is checked after the permission, so that callers
			// without access learn nothing about editions.
			if f, gated := featureOf[r.Pattern]; err == nil && gated {
				err = license.Require(r.Context(), f)
			}
			if err != nil {
				responseError(w, r, err)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
