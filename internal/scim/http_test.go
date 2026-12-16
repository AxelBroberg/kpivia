// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package scim

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"
)

var pathVar = regexp.MustCompile(`\{[^}]+\}`)

// TestEveryOperationRequiresToken is the authorisation test of the protocol
// endpoints: without a bearer token (a browser session cookie is not one)
// each gets 401 and a SCIM error, before anything else happens. Tokens that
// do not match are covered by the integration tests, which have a database.
func TestEveryOperationRequiresToken(t *testing.T) {
	h := NewHandler(&Service{})
	patterns := h.Patterns()
	if len(patterns) < 17 {
		t.Fatalf("only %d operations registered", len(patterns))
	}
	patterns = append(patterns, "GET /scim/v2/Bulk", "POST /scim/v2/.search", "GET /scim/v2/Me")
	for _, p := range patterns {
		method, path, _ := strings.Cut(p, " ")
		path = pathVar.ReplaceAllString(path, "01940000-0000-7000-8000-0000000000ff")
		for _, hdr := range []map[string]string{
			nil,
			{"Cookie": "__Host-kpivia_session=abc; kpivia_session=abc"},
			{"Authorization": "Basic " + base64.StdEncoding.EncodeToString([]byte("user:"+"pass"))},
			{"Authorization": "Bearer"},
		} {
			req := httptest.NewRequest(method, path, strings.NewReader(`{}`))
			req.Header.Set("Content-Type", ContentType)
			for k, v := range hdr {
				req.Header.Set(k, v)
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != http.StatusUnauthorized {
				t.Errorf("%s with %v: status %d, want 401", p, hdr, rec.Code)
				continue
			}
			if ct := rec.Header().Get("Content-Type"); ct != ContentType {
				t.Errorf("%s: content type %q", p, ct)
			}
			if rec.Header().Get("WWW-Authenticate") == "" {
				t.Errorf("%s: no WWW-Authenticate", p)
			}
			var e scimError
			if err := json.Unmarshal(rec.Body.Bytes(), &e); err != nil || e.Status != "401" || len(e.Schemas) != 1 || e.Schemas[0] != schemaError {
				t.Errorf("%s: body %s", p, rec.Body.String())
			}
		}
	}
}

func TestPatternsCoverTheProtocol(t *testing.T) {
	want := []string{
		"GET /scim/v2/ServiceProviderConfig", "GET /scim/v2/ResourceTypes", "GET /scim/v2/Schemas",
		"GET /scim/v2/Users", "POST /scim/v2/Users", "GET /scim/v2/Users/{id}", "PUT /scim/v2/Users/{id}", "PATCH /scim/v2/Users/{id}", "DELETE /scim/v2/Users/{id}",
		"GET /scim/v2/Groups", "POST /scim/v2/Groups", "GET /scim/v2/Groups/{id}", "PUT /scim/v2/Groups/{id}", "PATCH /scim/v2/Groups/{id}", "DELETE /scim/v2/Groups/{id}",
	}
	have := map[string]bool{}
	for _, p := range NewHandler(&Service{}).Patterns() {
		have[p] = true
	}
	for _, w := range want {
		if !have[w] {
			t.Errorf("missing %s", w)
		}
	}
}

func TestEtagAndIfMatch(t *testing.T) {
	now := mustTime(t)
	req := httptest.NewRequest(http.MethodPatch, "/scim/v2/Users/x", nil)
	if err := checkIfMatch(req, now); err != nil {
		t.Errorf("no If-Match: %v", err)
	}
	req.Header.Set("If-Match", etagOf(now))
	if err := checkIfMatch(req, now); err != nil {
		t.Errorf("current etag: %v", err)
	}
	req.Header.Set("If-Match", `"nope", `+etagOf(now))
	if err := checkIfMatch(req, now); err != nil {
		t.Errorf("list with current etag: %v", err)
	}
	req.Header.Set("If-Match", `W/"1"`)
	if err := checkIfMatch(req, now); err == nil {
		t.Error("stale etag accepted")
	}
	req.Header.Set("If-Match", "*")
	if err := checkIfMatch(req, now); err != nil {
		t.Errorf("*: %v", err)
	}
}

func mustTime(t *testing.T) (tm time.Time) {
	t.Helper()
	tm, err := time.Parse(time.RFC3339, "2026-12-16T10:00:00.123456Z")
	if err != nil {
		t.Fatal(err)
	}
	return tm
}
