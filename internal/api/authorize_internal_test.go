// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package api

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"

	"github.com/AxelBroberg/kpivia/internal/api/gen"
	"github.com/AxelBroberg/kpivia/internal/authz"
)

type checkerFunc func(authz.Permission) error

func (f checkerFunc) Require(_ context.Context, p authz.Permission) error { return f(p) }
func (checkerFunc) RequireResource(context.Context, authz.Level, authz.Resource) error {
	return nil
}

func (checkerFunc) Filter(_ context.Context, _ authz.Level, _ string, ids []uuid.UUID) ([]uuid.UUID, error) {
	return ids, nil
}

func TestAuthorizeMiddleware(t *testing.T) {
	ops := map[string]gen.Operation{
		"Public":  {Method: "GET", Path: "/public", Permission: "public"},
		"Signed":  {Method: "GET", Path: "/signed", Permission: "authenticated"},
		"Manage":  {Method: "POST", Path: "/users/{id}", Permission: "users.manage"},
		"Unknown": {Method: "GET", Path: "/unknown", Permission: "nope.nope"},
	}
	patterns := map[string]string{
		"Public": "GET /public", "Signed": "GET /signed", "Manage": "POST /users/{id}",
		"Unknown": "GET /unknown", "NotInSpec": "GET /elsewhere",
	}
	var asked []authz.Permission
	allowManage := checkerFunc(func(p authz.Permission) error {
		asked = append(asked, p)
		if p == authz.UsersManage || p == authz.Authenticated {
			return nil
		}
		return authz.ErrDenied
	})
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) })
	run := func(c authz.Checker, op string) int {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Pattern = patterns[op]
		rec := httptest.NewRecorder()
		authorizeOps(c, nil, ops)(next).ServeHTTP(rec, req)
		return rec.Code
	}

	tests := []struct {
		checker authz.Checker
		op      string
		want    int
	}{
		{allowManage, "Public", http.StatusTeapot},
		{allowManage, "Signed", http.StatusTeapot},
		{allowManage, "Manage", http.StatusTeapot},
		{allowManage, "Unknown", http.StatusForbidden},
		{allowManage, "NotInSpec", http.StatusForbidden},
		{nil, "Public", http.StatusTeapot},
		{nil, "Signed", http.StatusUnauthorized},
		{nil, "Manage", http.StatusUnauthorized},
	}
	for _, tt := range tests {
		if got := run(tt.checker, tt.op); got != tt.want {
			t.Errorf("%s: status %d, want %d", tt.op, got, tt.want)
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
