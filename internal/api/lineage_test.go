// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package api_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/AxelBroberg/kpivia/internal/authz"
)

func TestLineageRequestChecks(t *testing.T) {
	h := handlerWith(fakeChecker{signedIn: true, perms: map[authz.Permission]bool{authz.ContentRead: true}})
	for _, c := range []struct {
		name, url string
		want      int
	}{
		{"malformed focus", "/api/v1/lineage?focus=nonsense", http.StatusBadRequest},
		{"unknown kind", "/api/v1/lineage?focus=widget:1", http.StatusBadRequest},
		{"malformed impact node", "/api/v1/lineage/impact?node=nonsense", http.StatusBadRequest},
		{"no database", "/api/v1/lineage", http.StatusServiceUnavailable},
		{"no database for impact", "/api/v1/lineage/impact?node=question:1", http.StatusServiceUnavailable},
	} {
		t.Run(c.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, c.url, nil))
			if rec.Code != c.want {
				t.Fatalf("status = %d, want %d: %s", rec.Code, c.want, rec.Body)
			}
		})
	}
}

func TestLineageNeedsContentRead(t *testing.T) {
	h := handlerWith(fakeChecker{signedIn: true})
	for _, u := range []string{"/api/v1/lineage", "/api/v1/lineage/impact?node=question:1"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, u, nil))
		if rec.Code != http.StatusForbidden {
			t.Errorf("%s: status = %d, want 403", u, rec.Code)
		}
	}
}
