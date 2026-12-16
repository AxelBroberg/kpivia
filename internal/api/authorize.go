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
// of the operation runs, request body decoding included. It identifies the
// operation by the ServeMux pattern ("GET /api/v1/roles/{roleKey}"), which
// the generated router builds from the same spec. Unknown operations are
// denied. Resource-level checks (a particular collection or data source)
// stay in the service layer.
func authorize(checker authz.Checker) gen.MiddlewareFunc {
	return authorizeOps(checker, gen.Operations)
}

func authorizeOps(checker authz.Checker, ops map[string]gen.Operation) gen.MiddlewareFunc {
	if checker == nil {
		checker = denyAll{}
	}
	byPattern := make(map[string]authz.Permission, len(ops))
	nameOf := make(map[string]string, len(ops))
	for name, op := range ops {
		byPattern[op.Method+" "+op.Path] = authz.Permission(op.Permission)
		nameOf[op.Method+" "+op.Path] = name
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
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
			if err != nil {
				responseError(w, r, err)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
