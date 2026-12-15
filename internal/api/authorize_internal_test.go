package api

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/AxelBroberg/kpivia/internal/api/gen"
	"github.com/AxelBroberg/kpivia/internal/authz"
)

type checkerFunc func(authz.Permission) error

func (f checkerFunc) Require(_ context.Context, p authz.Permission) error { return f(p) }
func (checkerFunc) RequireResource(context.Context, authz.Level, authz.Resource) error {
	return nil
}

func TestAuthorizeMiddleware(t *testing.T) {
	ops := map[string]gen.Operation{
		"Public":  {Permission: "public"},
		"Signed":  {Permission: "authenticated"},
		"Manage":  {Permission: "users.manage"},
		"Unknown": {Permission: "nope.nope"},
	}
	var asked []authz.Permission
	allowManage := checkerFunc(func(p authz.Permission) error {
		asked = append(asked, p)
		if p == authz.UsersManage || p == authz.Authenticated {
			return nil
		}
		return authz.ErrDenied
	})
	next := func(context.Context, http.ResponseWriter, *http.Request, any) (any, error) { return "ok", nil }
	run := func(c authz.Checker, op string) error {
		h := authorizeOps(c, ops)(next, op)
		_, err := h(t.Context(), httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil), nil)
		return err
	}

	tests := []struct {
		checker authz.Checker
		op      string
		want    error
	}{
		{allowManage, "Public", nil},
		{allowManage, "Signed", nil},
		{allowManage, "Manage", nil},
		{allowManage, "Unknown", authz.ErrDenied},
		{allowManage, "NotInSpec", authz.ErrDenied},
		{nil, "Public", nil},
		{nil, "Signed", authz.ErrUnauthenticated},
		{nil, "Manage", authz.ErrUnauthenticated},
	}
	for _, tt := range tests {
		if err := run(tt.checker, tt.op); !errors.Is(err, tt.want) {
			t.Errorf("%s: err = %v, want %v", tt.op, err, tt.want)
		}
	}
	for _, p := range asked {
		if p == authz.Public {
			t.Error("public operation consulted the checker")
		}
	}
}

func TestResponseErrorStatus(t *testing.T) {
	for err, want := range map[error]int{
		authz.ErrUnauthenticated:    http.StatusUnauthorized,
		authz.ErrDenied:             http.StatusForbidden,
		errors.New("database down"): http.StatusInternalServerError,
	} {
		rec := httptest.NewRecorder()
		responseError(rec, httptest.NewRequest(http.MethodGet, "/api/v1/x", nil), err)
		if rec.Code != want {
			t.Errorf("%v: status %d, want %d", err, rec.Code, want)
		}
	}
}
