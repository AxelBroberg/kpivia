package api

import (
	"context"
	"net/http"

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

// authorize enforces the permission each operation declares in the spec
// (x-kpivia-permission, compiled into gen.Operations) before its handler
// runs. Operations missing from the table are denied. Resource-level checks
// (a particular collection or data source) stay in the service layer.
func authorize(checker authz.Checker) gen.StrictMiddlewareFunc {
	return authorizeOps(checker, gen.Operations)
}

func authorizeOps(checker authz.Checker, ops map[string]gen.Operation) gen.StrictMiddlewareFunc {
	if checker == nil {
		checker = denyAll{}
	}
	return func(next gen.StrictHandlerFunc, operationID string) gen.StrictHandlerFunc {
		op, known := ops[operationID]
		perm := authz.Permission(op.Permission)
		return func(ctx context.Context, w http.ResponseWriter, r *http.Request, req any) (any, error) {
			switch {
			case !known:
				return nil, authz.ErrDenied
			case perm == authz.Public:
				return next(ctx, w, r, req)
			}
			if err := checker.Require(ctx, perm); err != nil {
				return nil, err
			}
			return next(ctx, w, r, req)
		}
	}
}
