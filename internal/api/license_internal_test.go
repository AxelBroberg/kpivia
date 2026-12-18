// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/AxelBroberg/kpivia/internal/api/gen"
	"github.com/AxelBroberg/kpivia/internal/authz"
	"github.com/AxelBroberg/kpivia/internal/platform/license"
)

func licensed(t *testing.T, plan license.Plan) *license.Manager {
	t.Helper()
	pub, priv, err := license.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	tok, err := license.Sign(priv, "k", license.Claims{
		ID: "l1", Company: "Acme", Plan: plan, Seats: 5,
		NotBefore: now.Add(-time.Hour).Unix(), Expires: now.Add(24 * time.Hour * 30).Unix(),
	})
	if err != nil {
		t.Fatal(err)
	}
	return license.NewManager(tok, license.Keyring{"k": pub}, "", nil)
}

// TestFeatureGate checks that an operation declaring x-kpivia-feature is
// refused with problem+json (feature_locked) when the edition lacks it, that
// the permission is checked first, and that the handler sees the manager.
func TestFeatureGate(t *testing.T) {
	ops := map[string]gen.Operation{
		"Paid": {Method: "GET", Path: "/paid", Permission: "users.manage", Feature: string(license.FeatureEnterprise)},
		"Free": {Method: "GET", Path: "/free", Permission: "users.manage"},
	}
	allow := checkerFunc(func(authz.Permission) error { return nil })
	deny := checkerFunc(func(authz.Permission) error { return authz.ErrDenied })
	var seen error
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = license.Require(r.Context(), license.FeatureBusiness)
		w.WriteHeader(http.StatusTeapot)
	})
	do := func(c authz.Checker, m *license.Manager, pattern string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Pattern = pattern
		rec := httptest.NewRecorder()
		authorizeOps(c, m, ops)(next).ServeHTTP(rec, req.WithContext(context.Background()))
		return rec
	}

	// Community and Business lack the Enterprise feature.
	for name, m := range map[string]*license.Manager{"community": nil, "business": licensed(t, license.PlanBusiness)} {
		rec := do(allow, m, "GET /paid")
		if rec.Code != http.StatusForbidden || rec.Header().Get("Content-Type") != "application/problem+json" {
			t.Fatalf("%s: %d %s", name, rec.Code, rec.Header().Get("Content-Type"))
		}
		var body map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if body["code"] != "feature_locked" || body["feature"] != "enterprise_features" || body["requiredPlan"] != "enterprise" {
			t.Fatalf("%s: body = %v", name, body)
		}
	}
	// Enterprise passes; free operations never need a license.
	if rec := do(allow, licensed(t, license.PlanEnterprise), "GET /paid"); rec.Code != http.StatusTeapot {
		t.Fatalf("enterprise: %d", rec.Code)
	}
	if rec := do(allow, nil, "GET /free"); rec.Code != http.StatusTeapot {
		t.Fatalf("free: %d", rec.Code)
	}
	// The permission comes first: a caller without it gets 403 without the
	// feature_locked code, which would reveal the edition.
	rec := do(deny, nil, "GET /paid")
	if rec.Code != http.StatusForbidden || strings.Contains(rec.Body.String(), "feature_locked") {
		t.Fatalf("denied: %d %s", rec.Code, rec.Body.String())
	}
	// Handlers can use license.Require themselves.
	do(allow, licensed(t, license.PlanBusiness), "GET /free")
	if seen != nil {
		t.Fatalf("handler Require: %v", seen)
	}
	do(allow, nil, "GET /free")
	if seen == nil {
		t.Fatal("handler Require passed without a license")
	}
}

// No released operation may be gated: Community keeps everything that is
// already shipped (open-core rule).
func TestNoReleasedOperationIsGated(t *testing.T) {
	for name, op := range gen.Operations {
		if op.Feature != "" {
			t.Errorf("%s declares x-kpivia-feature %q; only unreleased features may be gated", name, op.Feature)
		}
	}
}

func TestOperationFeaturesAreKnown(t *testing.T) {
	for name, op := range gen.Operations {
		if op.Feature == "" {
			continue
		}
		if _, ok := license.ParseFeature(op.Feature); !ok {
			t.Errorf("%s: unknown x-kpivia-feature %q", name, op.Feature)
		}
	}
}
