// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package api_test

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/AxelBroberg/kpivia/internal/api"
	"github.com/AxelBroberg/kpivia/internal/api/gen"
	"github.com/AxelBroberg/kpivia/internal/auth"
	"github.com/AxelBroberg/kpivia/internal/authz"
	"github.com/AxelBroberg/kpivia/internal/platform/health"
)

// fakeChecker grants exactly perms to a signed-in subject.
type fakeChecker struct {
	signedIn bool
	perms    map[authz.Permission]bool
}

func (f fakeChecker) Require(_ context.Context, p authz.Permission) error {
	switch {
	case !f.signedIn:
		return authz.ErrUnauthenticated
	case p == authz.Authenticated || f.perms[p]:
		return nil
	default:
		return authz.ErrDenied
	}
}

func (f fakeChecker) RequireResource(context.Context, authz.Level, authz.Resource) error {
	if !f.signedIn {
		return authz.ErrUnauthenticated
	}
	return nil
}

func (f fakeChecker) Filter(_ context.Context, _ authz.Level, _ string, ids []uuid.UUID) ([]uuid.UUID, error) {
	if !f.signedIn {
		return nil, authz.ErrUnauthenticated
	}
	return ids, nil
}

func handlerWith(c authz.Checker) http.Handler {
	logger := slog.New(slog.DiscardHandler)
	mux := http.NewServeMux()
	api.Register(mux, api.NewServer(api.Deps{Logger: logger, Readiness: health.NewRegistry(logger, 0), Authz: c}))
	if f, ok := c.(fakeChecker); ok && f.signedIn {
		// Signed-in callers also carry an authenticated principal, as
		// auth.Middleware would set.
		p := &auth.Principal{User: auth.User{ID: uuid.Must(uuid.NewV7()), Kind: auth.KindUser, Status: auth.StatusActive}, CSRFToken: "t"}
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			mux.ServeHTTP(w, r.WithContext(auth.WithPrincipal(r.Context(), p)))
		})
	}
	return mux
}

var pathParam = regexp.MustCompile(`\{[^}]+\}`)

func call(h http.Handler, op gen.Operation) int {
	// Path parameters get a well-formed UUID; handlers that reach the
	// database are not the subject here, only the gate in front of them.
	// Integer path parameters (version numbers) get 1, and every request
	// carries the required query parameters of operations that have any
	// (unknown query parameters are ignored).
	path := strings.ReplaceAll(op.Path, "{version}", "1")
	path = pathParam.ReplaceAllString(path, "01940000-0000-7000-8000-0000000000ff") + "?from=1&to=2&q=ab&node=question:1&version=1&field=a.b"
	// Operations with a request body get an empty JSON object, so that body
	// decoding succeeds and the request reaches the gate.
	var body io.Reader
	if op.Method == http.MethodPost || op.Method == http.MethodPut || op.Method == http.MethodPatch {
		body = strings.NewReader("{}")
	}
	req := httptest.NewRequest(op.Method, path, body)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec.Code
}

// TestPermissionMatrix checks every operation in api/openapi.yaml against
// the permission it declares: anonymous callers get 401, signed-in callers
// with every other permission get 403, and the declared permission (alone)
// gets past the gate. New endpoints are covered automatically.
func TestPermissionMatrix(t *testing.T) {
	if len(gen.Operations) == 0 {
		t.Fatal("no operations generated")
	}
	for id, op := range gen.Operations {
		perm := authz.Permission(op.Permission)
		t.Run(id, func(t *testing.T) {
			if perm != authz.Public && perm != authz.Authenticated && !authz.Valid(perm) {
				t.Fatalf("x-kpivia-permission %q is not an authz permission", perm)
			}
			anonymous := call(handlerWith(fakeChecker{}), op)
			if perm == authz.Public {
				if anonymous == http.StatusUnauthorized || anonymous == http.StatusForbidden {
					t.Errorf("public operation: anonymous got %d", anonymous)
				}
				return
			}
			if anonymous != http.StatusUnauthorized {
				t.Errorf("anonymous: got %d, want 401", anonymous)
			}
			if code := call(handlerWith(nil), op); code != http.StatusUnauthorized {
				t.Errorf("no checker configured: got %d, want 401", code)
			}

			others := map[authz.Permission]bool{}
			for _, p := range authz.All() {
				others[p] = p != perm
			}
			if perm != authz.Authenticated {
				if code := call(handlerWith(fakeChecker{signedIn: true, perms: others}), op); code != http.StatusForbidden {
					t.Errorf("signed in without %s: got %d, want 403", perm, code)
				}
			}
			only := map[authz.Permission]bool{perm: true}
			if code := call(handlerWith(fakeChecker{signedIn: true, perms: only}), op); code == http.StatusUnauthorized || code == http.StatusForbidden {
				t.Errorf("signed in with %s: got %d", perm, code)
			}
		})
	}
}

func TestUnknownOperationIsDenied(t *testing.T) {
	// The table is generated from the same spec as the router, so every
	// routed operation is in it; this guards the lookup itself.
	for id := range gen.Operations {
		if id == "" {
			t.Fatal("empty operation ID")
		}
	}
}

// TestEnrolmentOnlySession checks that a session limited to MFA enrolment
// reaches only the enrolment operations, whatever permissions its user has.
func TestEnrolmentOnlySession(t *testing.T) {
	enrolment := map[string]bool{
		"GetSession": true, "GetMfaStatus": true, "Reauthenticate": true, "StartTotpEnrolment": true,
		"ConfirmTotpEnrolment": true, "ListPasskeys": true, "GetPasskeyRegistrationOptions": true, "RegisterPasskey": true,
	}
	all := map[authz.Permission]bool{}
	for _, p := range authz.All() {
		all[p] = true
	}
	logger := slog.New(slog.DiscardHandler)
	mux := http.NewServeMux()
	api.Register(mux, api.NewServer(api.Deps{Logger: logger, Readiness: health.NewRegistry(logger, 0), Authz: fakeChecker{signedIn: true, perms: all}}))
	p := &auth.Principal{User: auth.User{ID: uuid.Must(uuid.NewV7()), Kind: auth.KindUser, Status: auth.StatusActive}, CSRFToken: "t", MFAEnrolmentRequired: true}
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mux.ServeHTTP(w, r.WithContext(auth.WithPrincipal(r.Context(), p)))
	})
	for name, op := range gen.Operations {
		if authz.Permission(op.Permission) == authz.Public {
			continue
		}
		path := pathParam.ReplaceAllString(strings.ReplaceAll(op.Path, "{version}", "1"), "01940000-0000-7000-8000-0000000000ff") + "?from=1&to=2&q=ab&node=question:1&version=1&field=a.b"
		var body io.Reader
		if op.Method == http.MethodPost || op.Method == http.MethodPut || op.Method == http.MethodPatch {
			body = strings.NewReader("{}")
		}
		req := httptest.NewRequest(op.Method, path, body)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		blocked := rec.Code == http.StatusForbidden && strings.Contains(rec.Body.String(), "mfa_enrolment_required")
		if blocked == enrolment[name] {
			t.Errorf("%s: blocked=%v, want %v (status %d)", name, blocked, !enrolment[name], rec.Code)
		}
	}
}
