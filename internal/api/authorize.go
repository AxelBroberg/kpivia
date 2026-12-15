package api

import (
	"context"
	"net/http"

	"github.com/google/uuid"

	"github.com/AxelBroberg/kpivia/internal/api/gen"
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
	for _, op := range ops {
		byPattern[op.Method+" "+op.Path] = authz.Permission(op.Permission)
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			perm, known := byPattern[r.Pattern]
			var err error
			switch {
			case !known:
				err = authz.ErrDenied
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
