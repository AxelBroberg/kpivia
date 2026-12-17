// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/AxelBroberg/kpivia/internal/auth"
	"github.com/AxelBroberg/kpivia/internal/authz"
	"github.com/AxelBroberg/kpivia/internal/crypto"
	"github.com/AxelBroberg/kpivia/internal/platform/config"
	"github.com/AxelBroberg/kpivia/internal/testutil/pgtest"
)

// TestIntegrationDocumentFieldValuesCascade checks that a viewer without the
// query builder gets a cascading prompt's list narrowed by the parent's answer
// (issue #368): the server builds the filter from the saved document, the
// caller's policies still apply, and a field the document does not offer is
// still refused.
func TestIntegrationDocumentFieldValuesCascade(t *testing.T) {
	db := pgtest.New(t)
	entry, err := crypto.GenerateKeyEntry("k1")
	if err != nil {
		t.Fatal(err)
	}
	ring, err := crypto.ParseKeyring(entry)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if _, err := sqlExec(filepath.Join(dir, "shop.db"), "CREATE TABLE r (id INTEGER, region TEXT, city TEXT, secret TEXT); INSERT INTO r VALUES (1, 'EU', 'Berlin', 'a'), (2, 'EU', 'Paris', 'b'), (3, 'US', 'Boston', 'c'), (4, 'O''Brien 100%', 'Cork', 'd'), (5, 'EU', 'Berlin', 'e')"); err != nil {
		t.Fatal(err)
	}
	cfg := config.Default()
	cfg.DataSource.DataDir = dir
	var current uuid.UUID
	subject := func(context.Context) (authz.Subject, bool) {
		return authz.Subject{UserID: current, Kind: authz.KindUser}, current != uuid.Nil
	}
	a, err := New(cfg, slog.New(slog.DiscardHandler), WithDatabase(db.Pool), WithCrypto(crypto.NewService(ring)), WithSubjectFunc(subject))
	if err != nil {
		t.Fatal(err)
	}
	h := a.Handler()
	do := func(user uuid.UUID, method, path, body string) (int, map[string]any) {
		t.Helper()
		current = user
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req = req.WithContext(auth.WithPrincipal(req.Context(), &auth.Principal{User: auth.User{ID: user, Kind: auth.KindUser}}))
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		var m map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &m)
		return rec.Code, m
	}
	ctx := t.Context()
	admin, editor, viewer := db.NewUser(t), db.NewUser(t), db.NewUser(t)
	for u, role := range map[uuid.UUID]string{admin: authz.RoleAdmin, editor: authz.RoleEditor, viewer: authz.RoleViewer} {
		if err := a.AuthzService.AssignRole(ctx, role, authz.UserPrincipal(u)); err != nil {
			t.Fatal(err)
		}
	}
	// The viewer cannot use the query builder, which is the point of the test.
	if code, _ := do(viewer, http.MethodPost, "/api/v1/semantic/query", `{"dimensions":[{"field":"r.city"}]}`); code != http.StatusForbidden {
		t.Fatalf("setup: the viewer's semantic query = %d, want 403 (no query.builder)", code)
	}
	code, m := do(admin, http.MethodPost, "/api/v1/datasources", `{"name":"Shop","kind":"sqlite","database":"shop.db"}`)
	if code != http.StatusCreated {
		t.Fatalf("create source: %d %v", code, m)
	}
	src := authz.Resource{Type: "datasource", ID: uuid.MustParse(m["id"].(string))}
	for _, u := range []uuid.UUID{editor, viewer} {
		if err := a.AuthzService.Grant(ctx, src, authz.UserPrincipal(u), authz.LevelView); err != nil {
			t.Fatal(err)
		}
	}
	model := `{"name":"r","data_source":"Shop","table":{"name":"r"},"primary_key":["id"],"dimensions":[{"name":"id","type":"integer"},{"name":"region","type":"string"},{"name":"city","type":"string"},{"name":"secret","type":"string"}],"measures":[{"name":"n","agg":"count","column":"id"}]}`
	if code, m := do(admin, http.MethodPost, "/api/v1/semantic/models", model); code != http.StatusCreated {
		t.Fatalf("create model: %d %v", code, m)
	}
	def := `{"schemaVersion":1,"queries":[],"reports":[{"id":"r1","name":"One","layout":"canvas","blocks":[]}],"prompts":[
 {"id":"region","label":"Region","type":"text","multi":true,"optional":true,"values":{"kind":"field","model":"r","field":"region"}},
 {"id":"city","label":"City","type":"text","optional":true,"dependsOn":"region","values":{"kind":"field","model":"r","field":"city"}},
 {"id":"plain","label":"Plain","type":"text","optional":true,"values":{"kind":"field","model":"r","field":"city"}}]}`
	code, m = do(editor, http.MethodPost, "/api/v1/documents", `{"name":"Cascade","definition":`+def+`}`)
	if code != http.StatusCreated {
		t.Fatalf("create document: %d %v", code, m)
	}
	doc := m["id"].(string)
	if code, _ := do(editor, http.MethodPut, "/api/v1/documents/"+doc+"/access", fmt.Sprintf(`{"principal":{"type":"user","id":%q},"level":"view"}`, viewer)); code != http.StatusNoContent {
		t.Fatalf("share = %d", code)
	}
	get := func(user uuid.UUID, q url.Values) (int, []string) {
		t.Helper()
		code, m := do(user, http.MethodGet, "/api/v1/documents/"+doc+"/field-values?"+q.Encode(), "")
		var out []string
		if data, ok := m["data"].([]any); ok && len(data) > 0 {
			for _, v := range data[0].([]any) {
				out = append(out, fmt.Sprint(v))
			}
		}
		sort.Strings(out)
		return code, out
	}
	cities := func(user uuid.UUID, id string, parent ...string) (int, string) {
		q := url.Values{"field": {"r.city"}}
		if id != "" {
			q.Set("promptId", id)
		}
		for _, p := range parent {
			q.Add("parent", p)
		}
		code, got := get(user, q)
		return code, strings.Join(got, ",")
	}

	// Unchanged without promptId: every city.
	if code, got := cities(viewer, ""); code != http.StatusOK || got != "Berlin,Boston,Cork,Paris" {
		t.Fatalf("unnarrowed = %d %q", code, got)
	}
	// No parent answer yet: not narrowed.
	if code, got := cities(viewer, "city"); code != http.StatusOK || got != "Berlin,Boston,Cork,Paris" {
		t.Errorf("no parent answer = %d %q", code, got)
	}
	// One value, several values, and values that are only data.
	if code, got := cities(viewer, "city", "EU"); code != http.StatusOK || got != "Berlin,Paris" {
		t.Errorf("EU = %d %q", code, got)
	}
	if code, got := cities(viewer, "city", "EU", "US"); code != http.StatusOK || got != "Berlin,Boston,Paris" {
		t.Errorf("EU and US = %d %q", code, got)
	}
	if code, got := cities(viewer, "city", "O'Brien 100%"); code != http.StatusOK || got != "Cork" {
		t.Errorf("quote and percent = %d %q", code, got)
	}
	for _, v := range []string{"EU' OR '1'='1", `"; DROP TABLE r; --`, "%", "E_", "EU%"} {
		if code, got := cities(viewer, "city", v); code != http.StatusOK || got != "" {
			t.Errorf("injection-style %q = %d %q, want nothing", v, code, got)
		}
	}
	if code, got := cities(viewer, ""); code != http.StatusOK || got != "Berlin,Boston,Cork,Paris" {
		t.Errorf("table after the injection attempts = %d %q", code, got)
	}

	// A field or filter the request supplies is not honoured: only the
	// document's own fields are readable, with or without promptId.
	if code, _ := get(viewer, url.Values{"field": {"r.secret"}}); code != http.StatusNotFound {
		t.Errorf("unoffered field = %d, want 404", code)
	}
	if code, _ := get(viewer, url.Values{"field": {"r.secret"}, "promptId": {"city"}, "parent": {"EU"}}); code != http.StatusNotFound {
		t.Errorf("unoffered field with promptId = %d, want 404", code)
	}
	// Extra parameters naming a field, operator or SQL are ignored.
	if code, got := get(viewer, url.Values{"field": {"r.city"}, "promptId": {"city"}, "parent": {"EU"}, "parentField": {"r.secret"}, "op": {"neq"}, "filter": {"1=1"}}); code != http.StatusOK || strings.Join(got, ",") != "Berlin,Paris" {
		t.Errorf("extra parameters = %d %v", code, got)
	}
	// Other refusals.
	for name, q := range map[string]url.Values{
		"prompt without dependsOn": {"field": {"r.city"}, "promptId": {"plain"}, "parent": {"EU"}},
		"unknown prompt":           {"field": {"r.city"}, "promptId": {"nope"}, "parent": {"EU"}},
		"mismatched field":         {"field": {"r.region"}, "promptId": {"city"}, "parent": {"EU"}},
	} {
		if code, _ := get(viewer, q); code != http.StatusNotFound {
			t.Errorf("%s = %d, want 404", name, code)
		}
	}
	if code, _ := get(viewer, url.Values{"field": {"r.city"}, "parent": {"EU"}}); code != http.StatusBadRequest {
		t.Errorf("parent without promptId = %d, want 400", code)
	}
	many := make([]string, 51)
	if code, _ := get(viewer, url.Values{"field": {"r.city"}, "promptId": {"city"}, "parent": many}); code != http.StatusBadRequest {
		t.Errorf("51 parent values = %d, want 400", code)
	}

	// The viewer's row policy still applies to the narrowed list.
	pols := `{"version":0,"policies":{"row_policies":[{"name":"no_paris","model":"r","filters":[{"dimension":"city","op":"neq","values":["Paris"]}]}]}}`
	if code, m := do(admin, http.MethodPut, "/api/v1/semantic/policies", pols); code != http.StatusOK {
		t.Fatalf("save policies: %d %v", code, m)
	}
	if code, got := cities(viewer, "city", "EU"); code != http.StatusOK || got != "Berlin" {
		t.Errorf("row policy on the narrowed list = %d %q, want only Berlin", code, got)
	}
	if code, got := cities(viewer, ""); code != http.StatusOK || strings.Contains(got, "Paris") {
		t.Errorf("row policy on the plain list = %d %q", code, got)
	}

	// Without a view grant on the data source the list is refused.
	if err := a.AuthzService.Grant(ctx, src, authz.UserPrincipal(viewer), authz.LevelNone); err != nil {
		t.Fatal(err)
	}
	if code, _ := cities(viewer, "city", "EU"); code != http.StatusForbidden {
		t.Errorf("without data source access = %d, want 403", code)
	}
}
