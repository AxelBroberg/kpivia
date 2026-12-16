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

	"github.com/AxelBroberg/kpivia/internal/authz"
	"github.com/AxelBroberg/kpivia/internal/crypto"
	"github.com/AxelBroberg/kpivia/internal/platform/config"
	"github.com/AxelBroberg/kpivia/internal/testutil/pgtest"
)

// TestIntegrationDocumentQueryRun checks that a viewer, who holds neither
// query.builder nor query.sql, runs the queries stored in a document they can
// read, and nothing else (issue #368).
func TestIntegrationDocumentQueryRun(t *testing.T) {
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

	docBody := func(sql string) string {
		return fmt.Sprintf(`{"name":"Review","definition":{"schemaVersion":1,"queries":[{"id":"q1","name":"Sales","query":{"kind":"sql","dataSourceId":%q,"sql":%q}}],"reports":[]}}`, shop, sql)
	}
	// An analyst may not store SQL, an editor may.
	if code, _ := do(analyst, http.MethodPost, "/api/v1/documents", docBody("SELECT x FROM t")); code != http.StatusForbidden {
		t.Errorf("analyst saves SQL in a document = %d, want 403", code)
	}
	code, m = do(editor, http.MethodPost, "/api/v1/documents", docBody("SELECT x FROM t"))
	if code != http.StatusCreated {
		t.Fatalf("editor create document: %d %v", code, m)
	}
	doc := m["id"].(string)
	run := "/api/v1/documents/" + doc + "/queries/q1/run"

	// The viewer cannot see the private document, so cannot run it.
	if code, _ := do(viewer, http.MethodPost, run, ""); code != http.StatusNotFound && code != http.StatusForbidden {
		t.Errorf("viewer without access = %d, want 403 or 404", code)
	}
	// Shared with the viewer (view), the stored query runs, without a data source grant for query.sql.
	if code, _ := do(editor, http.MethodPut, "/api/v1/documents/"+doc+"/access", fmt.Sprintf(`{"principal":{"type":"user","id":%q},"level":"view"}`, viewer)); code != http.StatusNoContent {
		t.Fatalf("share = %d", code)
	}
	// Without a view grant on the data source the viewer still gets nothing.
	if code, _ := do(viewer, http.MethodPost, run, ""); code != http.StatusForbidden {
		t.Errorf("viewer without data source access = %d, want 403", code)
	}
	if err := a.AuthzService.Grant(ctx, src, authz.UserPrincipal(viewer), authz.LevelView); err != nil {
		t.Fatal(err)
	}
	code, m = do(viewer, http.MethodPost, run, "")
	if code != http.StatusOK {
		t.Fatalf("viewer runs stored query = %d %v", code, m)
	}
	if got := fmt.Sprint(m["data"]); got != "[[7]]" {
		t.Errorf("viewer result data = %s, want [[7]]", got)
	}
	// The viewer still has no ad hoc query rights.
	if code, _ := do(viewer, http.MethodPost, "/api/v1/queries", fmt.Sprintf(`{"dataSourceId":%q,"sql":"SELECT 1"}`, shop)); code != http.StatusForbidden {
		t.Errorf("viewer ad hoc SQL = %d, want 403", code)
	}
	// A body cannot supply a query: unknown fields are ignored, the stored SQL runs.
	code, m = do(viewer, http.MethodPost, run, fmt.Sprintf(`{"cache":"bypass","query":{"kind":"sql","sql":"SELECT 99","dataSourceId":%q},"sql":"SELECT 98"}`, shop))
	if code != http.StatusOK || fmt.Sprint(m["data"]) != "[[7]]" {
		t.Errorf("body with a query = %d %v, want the stored result", code, m)
	}
	// Unknown query ID.
	if code, _ := do(viewer, http.MethodPost, "/api/v1/documents/"+doc+"/queries/nope/run", ""); code != http.StatusNotFound {
		t.Errorf("unknown query = %d, want 404", code)
	}
	// Someone with no access at all.
	if code, _ := do(stranger, http.MethodPost, run, ""); code != http.StatusNotFound && code != http.StatusForbidden {
		t.Errorf("stranger = %d, want 403 or 404", code)
	}
	if code, _ := do(uuid.Nil, http.MethodPost, run, ""); code != http.StatusUnauthorized {
		t.Errorf("anonymous = %d, want 401", code)
	}
}
