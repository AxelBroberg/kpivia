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
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/AxelBroberg/kpivia/internal/auth"
	"github.com/AxelBroberg/kpivia/internal/authz"
	"github.com/AxelBroberg/kpivia/internal/crypto"
	"github.com/AxelBroberg/kpivia/internal/platform/config"
	"github.com/AxelBroberg/kpivia/internal/testutil/pgtest"
)

// TestIntegrationDashboardCardRun checks that a viewer, who holds neither
// query.builder nor query.sql, runs the saved questions of a dashboard they
// can read, with the dashboard's filters and parameters, and nothing else
// (issue #368).
func TestIntegrationDashboardCardRun(t *testing.T) {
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
	if _, err := sqlExec(filepath.Join(dir, "shop.db"), "CREATE TABLE t (x INTEGER); INSERT INTO t VALUES (7)"); err != nil {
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
		// Semantic queries compile data policies for the signed-in user.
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
	admin, editor, analyst, viewer, stranger := db.NewUser(t), db.NewUser(t), db.NewUser(t), db.NewUser(t), db.NewUser(t)
	for u, role := range map[uuid.UUID]string{admin: authz.RoleAdmin, editor: authz.RoleEditor, analyst: authz.RoleAnalyst, viewer: authz.RoleViewer, stranger: authz.RoleViewer} {
		if err := a.AuthzService.AssignRole(ctx, role, authz.UserPrincipal(u)); err != nil {
			t.Fatal(err)
		}
	}
	code, m := do(admin, http.MethodPost, "/api/v1/datasources", `{"name":"Shop","kind":"sqlite","database":"shop.db"}`)
	if code != http.StatusCreated {
		t.Fatalf("create source: %d %v", code, m)
	}
	shop := m["id"].(string)
	src := authz.Resource{Type: "datasource", ID: uuid.MustParse(shop)}
	for _, u := range []uuid.UUID{editor, analyst} {
		if err := a.AuthzService.Grant(ctx, src, authz.UserPrincipal(u), authz.LevelView); err != nil {
			t.Fatal(err)
		}
	}
	model := `{"name":"t","data_source":"Shop","table":{"name":"t"},"primary_key":["x"],"dimensions":[{"name":"x","type":"integer"}],"measures":[{"name":"total","agg":"sum","column":"x"}]}`
	code, m = do(admin, http.MethodPost, "/api/v1/semantic/models", model)
	if code != http.StatusCreated {
		t.Fatalf("create model: %d %v", code, m)
	}
	modelID := m["id"].(string)

	mk := func(user uuid.UUID, path, body string, want int) string {
		t.Helper()
		code, m := do(user, http.MethodPost, path, body)
		if code != want {
			t.Fatalf("POST %s = %d %v, want %d", path, code, m, want)
		}
		id, _ := m["id"].(string)
		return id
	}
	sqlQ := fmt.Sprintf(`{"name":"Raw","definition":{"kind":"sql","dataSourceId":%q,"sql":"SELECT x FROM t"}}`, shop)
	semQ := fmt.Sprintf(`{"name":"Total","definition":{"kind":"semantic","modelId":%q,"query":{"measures":["t.total"]}}}`, modelID)
	// Saving SQL needs query.sql, because viewers run it later.
	mk(analyst, "/api/v1/questions", sqlQ, http.StatusForbidden)
	sqlID := mk(editor, "/api/v1/questions", sqlQ, http.StatusCreated)
	semID := mk(editor, "/api/v1/questions", semQ, http.StatusCreated)

	dash := fmt.Sprintf(`{"name":"Board","definition":{"schemaVersion":1,"tabs":[{"id":"t1","name":"Main"}],
"cards":[
 {"id":"cs","tab":"t1","type":"question","questionId":%q,"x":0,"y":0,"w":4,"h":3},
 {"id":"cq","tab":"t1","type":"question","questionId":%q,"x":4,"y":0,"w":4,"h":3},
 {"id":"tx","tab":"t1","type":"text","markdown":"hi","x":8,"y":0,"w":4,"h":3}],
"filters":[{"id":"f1","label":"X","type":"number","op":"gte","mappings":[{"modelId":%q,"field":"t.x"}]},
 {"id":"f2","label":"Between","type":"number","op":"between","mappings":[{"modelId":%q,"field":"t.x"}]}],
"parameters":[{"id":"p1","label":"Rate","key":"t.rate","default":1,"min":0,"max":2}]}}`, semID, sqlID, modelID, modelID)
	dashID := mk(editor, "/api/v1/dashboards", dash, http.StatusCreated)
	run := func(card string) string { return "/api/v1/dashboards/" + dashID + "/cards/" + card + "/run" }

	// The viewer cannot see the private dashboard.
	if code, _ := do(viewer, http.MethodPost, run("cs"), ""); code != http.StatusNotFound && code != http.StatusForbidden {
		t.Errorf("viewer without dashboard access = %d, want 403 or 404", code)
	}
	share := func(actor uuid.UUID, kind, id string) {
		t.Helper()
		if code, _ := do(actor, http.MethodPut, "/api/v1/"+kind+"/"+id+"/access", fmt.Sprintf(`{"principal":{"type":"user","id":%q},"level":"view"}`, viewer)); code != http.StatusNoContent {
			t.Fatalf("share %s = %d", kind, code)
		}
	}
	share(editor, "dashboards", dashID)
	// A dashboard grant does not open its questions (as in the UI today).
	if code, _ := do(viewer, http.MethodPost, run("cs"), ""); code != http.StatusNotFound && code != http.StatusForbidden {
		t.Errorf("viewer without question access = %d, want 403 or 404", code)
	}
	share(editor, "questions", semID)
	share(editor, "questions", sqlID)
	// Without a view grant on the data source the viewer still gets nothing.
	if code, _ := do(viewer, http.MethodPost, run("cs"), ""); code != http.StatusForbidden {
		t.Errorf("viewer without data source access (semantic) = %d, want 403", code)
	}
	if code, _ := do(viewer, http.MethodPost, run("cq"), ""); code != http.StatusForbidden {
		t.Errorf("viewer without data source access (SQL) = %d, want 403", code)
	}
	if err := a.AuthzService.Grant(ctx, src, authz.UserPrincipal(viewer), authz.LevelView); err != nil {
		t.Fatal(err)
	}
	for card, want := range map[string]string{"cs": "[[7]]", "cq": "[[7]]"} {
		code, m = do(viewer, http.MethodPost, run(card), "")
		if code != http.StatusOK || fmt.Sprint(m["data"]) != want {
			t.Errorf("viewer runs %s = %d %v, want %s", card, code, m, want)
		}
	}
	// The viewer still has no ad hoc query rights.
	if code, _ := do(viewer, http.MethodPost, "/api/v1/queries", fmt.Sprintf(`{"dataSourceId":%q,"sql":"SELECT 1"}`, shop)); code != http.StatusForbidden {
		t.Errorf("viewer ad hoc SQL = %d, want 403", code)
	}
	if code, _ := do(viewer, http.MethodPost, "/api/v1/semantic/query", `{"query":{"measures":["t.total"]}}`); code != http.StatusForbidden {
		t.Errorf("viewer ad hoc semantic query = %d, want 403", code)
	}

	// Filters apply by ID and value.
	code, m = do(viewer, http.MethodPost, run("cs"), `{"filters":[{"id":"f1","values":[8]}]}`)
	if code != http.StatusOK || fmt.Sprint(m["data"]) == "[[7]]" {
		t.Errorf("filter x>=8 = %d %v, want a different result", code, m)
	}
	code, m = do(viewer, http.MethodPost, run("cs"), `{"filters":[{"id":"f1","values":[1]}]}`)
	if code != http.StatusOK || fmt.Sprint(m["data"]) != "[[7]]" {
		t.Errorf("filter x>=1 = %d %v, want [[7]]", code, m)
	}
	// Parameters are checked against the declared range.
	if code, _ := do(viewer, http.MethodPost, run("cs"), `{"parameters":[{"id":"p1","value":5}]}`); code != http.StatusBadRequest {
		t.Errorf("parameter above max = %d, want 400", code)
	}
	if code, _ := do(viewer, http.MethodPost, run("cs"), `{"parameters":[{"id":"nope","value":1}]}`); code != http.StatusBadRequest {
		t.Errorf("unknown parameter = %d, want 400", code)
	}
	// Invalid filters.
	for name, body := range map[string]string{
		"unknown filter id": `{"filters":[{"id":"nope","values":[1]}]}`,
		"wrong value type":  `{"filters":[{"id":"f1","values":["abc"]}]}`,
		"too many values":   `{"filters":[{"id":"f1","values":[1,2]}]}`,
		"between with one":  `{"filters":[{"id":"f2","values":[1]}]}`,
		"duplicate filter":  `{"filters":[{"id":"f1","values":[1]},{"id":"f1","values":[2]}]}`,
		"bad cache":         `{"cache":"forever"}`,
	} {
		if code, _ := do(viewer, http.MethodPost, run("cs"), body); code != http.StatusBadRequest {
			t.Errorf("%s = %d, want 400", name, code)
		}
	}
	// A body cannot supply a query: unknown fields are ignored.
	code, m = do(viewer, http.MethodPost, run("cs"), fmt.Sprintf(`{"cache":"bypass","query":{"measures":["t.nope"]},"sql":"SELECT 99","dataSourceId":%q}`, shop))
	if code != http.StatusOK || fmt.Sprint(m["data"]) != "[[7]]" {
		t.Errorf("body with a query = %d %v, want the stored result", code, m)
	}
	// Unknown card, a text card, unknown dashboard.
	for _, card := range []string{"nope", "tx"} {
		if code, _ := do(viewer, http.MethodPost, run(card), ""); code != http.StatusNotFound {
			t.Errorf("card %s = %d, want 404", card, code)
		}
	}
	if code, _ := do(viewer, http.MethodPost, "/api/v1/dashboards/"+uuid.NewString()+"/cards/cs/run", ""); code != http.StatusNotFound && code != http.StatusForbidden {
		t.Errorf("unknown dashboard = %d, want 404", code)
	}
	if code, _ := do(stranger, http.MethodPost, run("cs"), ""); code != http.StatusNotFound && code != http.StatusForbidden {
		t.Errorf("stranger = %d, want 403 or 404", code)
	}
	if code, _ := do(uuid.Nil, http.MethodPost, run("cs"), ""); code != http.StatusUnauthorized {
		t.Errorf("anonymous = %d, want 401", code)
	}
}
