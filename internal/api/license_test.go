// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package api_test

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/AxelBroberg/kpivia/internal/api"
	"github.com/AxelBroberg/kpivia/internal/authz"
	"github.com/AxelBroberg/kpivia/internal/platform/health"
	"github.com/AxelBroberg/kpivia/internal/platform/license"
)

func getLicense(t *testing.T, chk authz.Checker, m *license.Manager) *httptest.ResponseRecorder {
	t.Helper()
	logger := slog.New(slog.DiscardHandler)
	mux := http.NewServeMux()
	api.Register(mux, api.NewServer(api.Deps{Logger: logger, Readiness: health.NewRegistry(logger, 0), Authz: chk, License: m}))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/license", nil))
	return rec
}

// Authorisation of GET /api/v1/license: any signed-in user may read it (the
// web app needs it everywhere); anonymous callers may not.
func TestGetLicenseAuthorisation(t *testing.T) {
	if got := getLicense(t, fakeChecker{}, nil).Code; got != http.StatusUnauthorized {
		t.Fatalf("anonymous: %d", got)
	}
	if got := getLicense(t, nil, nil).Code; got != http.StatusUnauthorized {
		t.Fatalf("no checker: %d", got)
	}
	if got := getLicense(t, fakeChecker{signedIn: true}, nil).Code; got != http.StatusOK {
		t.Fatalf("signed in without permissions: %d", got)
	}
}

func TestGetLicenseCommunity(t *testing.T) {
	rec := getLicense(t, fakeChecker{signedIn: true}, nil)
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body["status"] != "community" || body["plan"] != "community" || len(body["features"].([]any)) != 0 {
		t.Fatalf("body = %v", body)
	}
	if _, ok := body["expires"]; ok {
		t.Fatalf("community has no expiry: %v", body)
	}
}

func TestGetLicenseLicensedAndNeverReturnsTheKey(t *testing.T) {
	pub, priv, err := license.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	token, err := license.Sign(priv, "k", license.Claims{
		ID: "lic-9", Company: "Acme AB", Plan: license.PlanBusiness, Seats: 12, ViewerSeats: 3,
		NotBefore: now.Add(-time.Hour).Unix(), Expires: now.Add(60 * 24 * time.Hour).Unix(),
	})
	if err != nil {
		t.Fatal(err)
	}
	m := license.NewManager(token, license.Keyring{"k": pub}, "", nil)
	rec := getLicense(t, fakeChecker{signedIn: true}, m)
	if strings.Contains(rec.Body.String(), token) || strings.Contains(rec.Body.String(), strings.Split(token, ".")[2]) {
		t.Fatal("response contains the key")
	}
	var body struct {
		Status, Plan, Company, LicenseID string
		Seats, ViewerSeats               int
		Features                         []string
		Expires, GraceEnds               time.Time
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Status != "active" || body.Plan != "business" || body.Company != "Acme AB" || body.LicenseID != "lic-9" ||
		body.Seats != 12 || body.ViewerSeats != 3 || len(body.Features) != 1 || body.Features[0] != "business_features" {
		t.Fatalf("body = %+v", body)
	}
	if got := body.GraceEnds.Sub(body.Expires); got != license.GracePeriod {
		t.Fatalf("grace = %s", got)
	}
}

// Authorisation of the seat endpoints: settings.manage only.
func TestLicenseSeatEndpointsAuthorisation(t *testing.T) {
	logger := slog.New(slog.DiscardHandler)
	for _, path := range []string{"/api/v1/admin/license/seats", "/api/v1/admin/license/usage-report"} {
		for name, tc := range map[string]struct {
			chk  authz.Checker
			want int
		}{
			"anonymous":     {fakeChecker{}, http.StatusUnauthorized},
			"signed in":     {fakeChecker{signedIn: true}, http.StatusForbidden},
			"administrator": {fakeChecker{signedIn: true, perms: map[authz.Permission]bool{authz.SettingsManage: true}}, http.StatusServiceUnavailable},
		} {
			mux := http.NewServeMux()
			api.Register(mux, api.NewServer(api.Deps{Logger: logger, Readiness: health.NewRegistry(logger, 0), Authz: tc.chk}))
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
			if rec.Code != tc.want {
				t.Errorf("%s %s: %d, want %d", name, path, rec.Code, tc.want)
			}
		}
	}
}
