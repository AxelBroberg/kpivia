// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"
	_ "modernc.org/sqlite"

	"github.com/AxelBroberg/kpivia/internal/authz"
	"github.com/AxelBroberg/kpivia/internal/crypto"
	"github.com/AxelBroberg/kpivia/internal/platform/config"
	"github.com/AxelBroberg/kpivia/internal/testutil/pgtest"
)

func TestIntegrationDataSourcesAPI(t *testing.T) {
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
	sdb, err := sql.Open("sqlite", filepath.Join(dir, "shop.db"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sdb.ExecContext(t.Context(), "CREATE TABLE t (x INTEGER)"); err != nil {
		t.Fatal(err)
	}
	_ = sdb.Close()
	cfg := config.Default()
	cfg.DataSource.DataDir = dir
	admin, editor := db.NewUser(t), db.NewUser(t)
	current := admin
	bootstrapping := true // role assignments of set-up run without a subject
	subject := func(context.Context) (authz.Subject, bool) {
		return authz.Subject{UserID: current, Kind: authz.KindUser}, !bootstrapping
	}
	a, err := New(cfg, slog.New(slog.DiscardHandler), WithDatabase(db.Pool), WithCrypto(crypto.NewService(ring)),
		WithSubjectFunc(subject))
	if err != nil {
		t.Fatal(err)
	}
	if err := a.AuthzService.AssignRole(t.Context(), authz.RoleAdmin, authz.UserPrincipal(admin)); err != nil {
		t.Fatal(err)
	}
	if err := a.AuthzService.AssignRole(t.Context(), authz.RoleEditor, authz.UserPrincipal(editor)); err != nil {
		t.Fatal(err)
	}
	bootstrapping = false
	h := a.Handler()
	do := func(method, path, body string) (int, map[string]any, string) {
		t.Helper()
		var r io.Reader
		if body != "" {
			r = strings.NewReader(body)
		}
		req := httptest.NewRequest(method, path, r)
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		raw := rec.Body.String()
		var m map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &m)
		return rec.Code, m, raw
	}

	code, m, _ := do(http.MethodGet, "/api/v1/datasource-kinds", "")
	if code != http.StatusOK || len(m["items"].([]any)) != 14 {
		t.Fatalf("kinds: %d %v", code, m)
	}

	code, m, raw := do(http.MethodPost, "/api/v1/datasources",
		`{"name":"Warehouse","kind":"postgres","host":"db.internal","username":"bi","password":"pa55-word-x"}`)
	if code != http.StatusCreated {
		t.Fatalf("create: %d %s", code, raw)
	}
	if strings.Contains(raw, "pa55-word-x") || m["hasPassword"] != true || m["tlsMode"] != "verify-full" {
		t.Fatalf("create response: %s", raw)
	}
	id := m["id"].(string)

	code, _, raw = do(http.MethodPost, "/api/v1/datasources", `{"name":"warehouse","kind":"postgres","host":"x"}`)
	if code != http.StatusConflict {
		t.Fatalf("duplicate: %d %s", code, raw)
	}
	code, _, raw = do(http.MethodPost, "/api/v1/datasources", `{"name":"Bad","kind":"postgres"}`)
	if code != http.StatusUnprocessableEntity || !strings.Contains(raw, "host is required") {
		t.Fatalf("invalid: %d %s", code, raw)
	}
	code, _, _ = do(http.MethodPost, "/api/v1/datasources", `{"name":"No kind"}`)
	if code != http.StatusUnprocessableEntity {
		t.Fatalf("no kind: %d", code)
	}

	code, m, raw = do(http.MethodPut, "/api/v1/datasources/"+id,
		`{"version":1,"name":"Warehouse","host":"db2.internal","username":"bi"}`)
	if code != http.StatusOK || m["host"] != "db2.internal" || m["hasPassword"] != true || m["version"] != float64(2) {
		t.Fatalf("update: %d %s", code, raw)
	}
	code, _, _ = do(http.MethodPut, "/api/v1/datasources/"+id, `{"version":1,"name":"Warehouse","host":"x"}`)
	if code != http.StatusConflict {
		t.Fatalf("stale update: %d", code)
	}

	code, m, raw = do(http.MethodPost, "/api/v1/datasources/test", `{"kind":"sqlite","database":"shop.db"}`)
	if code != http.StatusOK || m["ok"] != true {
		t.Fatalf("test sqlite: %d %s", code, raw)
	}
	code, m, raw = do(http.MethodPost, "/api/v1/datasources/test", `{"kind":"sqlite","database":"../etc/passwd"}`)
	if code != http.StatusUnprocessableEntity && (code != http.StatusOK || m["ok"] != false) {
		t.Fatalf("test path escape: %d %s", code, raw)
	}

	// Queries against a stored SQLite source.
	code, m, raw = do(http.MethodPost, "/api/v1/datasources", `{"name":"Shop","kind":"sqlite","database":"shop.db"}`)
	if code != http.StatusCreated {
		t.Fatalf("create sqlite: %d %s", code, raw)
	}
	shop := m["id"].(string)
	if _, err := sqlExec(filepath.Join(dir, "shop.db"), "INSERT INTO t VALUES (1), (2), (3)"); err != nil {
		t.Fatal(err)
	}
	code, m, raw = do(http.MethodPost, "/api/v1/queries", `{"dataSourceId":"`+shop+`","sql":"SELECT x FROM t ORDER BY x","maxRows":2}`)
	if code != http.StatusOK || m["rowCount"] != float64(2) || m["truncated"] != true {
		t.Fatalf("query: %d %s", code, raw)
	}
	if got := m["data"].([]any)[0].([]any); len(got) != 2 || got[0] != float64(1) || got[1] != float64(2) {
		t.Fatalf("query data: %s", raw)
	}
	code, _, raw = do(http.MethodPost, "/api/v1/queries?stream=true", `{"dataSourceId":"`+shop+`","sql":"SELECT x FROM t ORDER BY x"}`)
	if code != http.StatusOK || !strings.Contains(raw, "event: columns") || !strings.Contains(raw, "event: rows") ||
		!strings.Contains(raw, `"rowCount":3`) {
		t.Fatalf("stream: %d %s", code, raw)
	}
	code, _, raw = do(http.MethodPost, "/api/v1/queries", `{"dataSourceId":"`+shop+`","sql":"SELECT nope FROM t"}`)
	if code != http.StatusUnprocessableEntity {
		t.Fatalf("bad sql: %d %s", code, raw)
	}
	code, m, raw = do(http.MethodGet, "/api/v1/query-history?dataSourceId="+shop, "")
	if code != http.StatusOK || len(m["items"].([]any)) != 3 {
		t.Fatalf("history: %d %s", code, raw)
	}
	code, _, _ = do(http.MethodPost, "/api/v1/queries/"+uuid.NewString()+"/cancel", "")
	if code != http.StatusNotFound {
		t.Fatalf("cancel unknown: %d", code)
	}
	// An editor holds query.sql but needs a grant on the source.
	// Catalogue: creating the source queued a sync; run it here (no
	// workers in this test), then browse and override.
	code, m, raw = do(http.MethodPost, "/api/v1/datasources/"+shop+"/sync", "")
	if code != http.StatusAccepted || m["status"] != "queued" {
		t.Fatalf("sync request: %d %s", code, raw)
	}
	if err := a.Catalog.Sync(t.Context(), uuid.MustParse(shop)); err != nil {
		t.Fatal(err)
	}
	code, m, raw = do(http.MethodGet, "/api/v1/datasources/"+shop+"/catalog", "")
	if code != http.StatusOK || m["sync"].(map[string]any)["status"] != "succeeded" || len(m["tables"].([]any)) != 1 {
		t.Fatalf("catalog: %d %s", code, raw)
	}
	colID := m["tables"].([]any)[0].(map[string]any)["columns"].([]any)[0].(map[string]any)["id"].(string)
	code, m, raw = do(http.MethodPut, "/api/v1/catalog/columns/"+colID, `{"semanticType":"amount","pii":null}`)
	if code != http.StatusOK || m["semanticType"] != "amount" || m["overridden"] != true {
		t.Fatalf("override: %d %s", code, raw)
	}
	code, _, raw = do(http.MethodPut, "/api/v1/catalog/columns/"+colID, `{"semanticType":"Bad Type","pii":null}`)
	if code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid override: %d %s", code, raw)
	}
	code, _, _ = do(http.MethodGet, "/api/v1/datasources/"+uuid.NewString()+"/catalog", "")
	if code != http.StatusNotFound {
		t.Fatalf("catalog of unknown source: %d", code)
	}

	current = editor
	code, _, raw = do(http.MethodGet, "/api/v1/datasources/"+shop+"/catalog", "")
	if code != http.StatusForbidden {
		t.Fatalf("editor browses catalogue without grant: %d %s", code, raw)
	}
	code, _, raw = do(http.MethodPost, "/api/v1/queries", `{"dataSourceId":"`+shop+`","sql":"SELECT 1"}`)
	if code != http.StatusForbidden {
		t.Fatalf("editor without grant: %d %s", code, raw)
	}
	err = a.AuthzService.Grant(t.Context(), authz.Resource{Type: "datasource", ID: uuid.MustParse(shop)},
		authz.UserPrincipal(editor), authz.LevelView)
	if err != nil {
		t.Fatal(err)
	}
	code, _, raw = do(http.MethodPost, "/api/v1/queries", `{"dataSourceId":"`+shop+`","sql":"SELECT 1"}`)
	if code != http.StatusOK {
		t.Fatalf("editor with grant: %d %s", code, raw)
	}
	code, m, _ = do(http.MethodGet, "/api/v1/query-history", "")
	if code != http.StatusOK || len(m["items"].([]any)) != 1 {
		t.Fatalf("editor sees only own history: %d %v", code, m)
	}
	// The repeat is served from the result cache, but only to the same caller.
	code, m, raw = do(http.MethodPost, "/api/v1/queries", `{"dataSourceId":"`+shop+`","sql":"SELECT 1"}`)
	if code != http.StatusOK || m["cached"] != true || m["cachedAt"] == nil {
		t.Fatalf("editor repeat: %d %s", code, raw)
	}
	code, _, _ = do(http.MethodGet, "/api/v1/admin/query-cache", "")
	if code != http.StatusForbidden {
		t.Fatalf("editor reads cache stats: %d", code)
	}
	current = admin
	code, m, raw = do(http.MethodPost, "/api/v1/queries", `{"dataSourceId":"`+shop+`","sql":"SELECT 1"}`)
	if code != http.StatusOK || m["cached"] != false {
		t.Fatalf("admin got the editor's cached result: %d %s", code, raw)
	}
	code, m, raw = do(http.MethodGet, "/api/v1/admin/query-cache", "")
	if code != http.StatusOK || m["enabled"] != true || m["memoryEntries"].(float64) < 2 || m["hits"].(float64) < 1 {
		t.Fatalf("cache stats: %d %s", code, raw)
	}
	code, _, _ = do(http.MethodDelete, "/api/v1/admin/query-cache?dataSourceId="+shop, "")
	if code != http.StatusNoContent {
		t.Fatalf("purge source: %d", code)
	}
	code, m, raw = do(http.MethodPost, "/api/v1/queries", `{"dataSourceId":"`+shop+`","sql":"SELECT 1"}`)
	if code != http.StatusOK || m["cached"] != false {
		t.Fatalf("served after purge: %d %s", code, raw)
	}
	code, _, _ = do(http.MethodDelete, "/api/v1/admin/query-cache", "")
	if code != http.StatusNoContent {
		t.Fatalf("purge all: %d", code)
	}

	code, m, raw = do(http.MethodGet, "/api/v1/datasources", "")
	if code != http.StatusOK || len(m["items"].([]any)) != 2 || strings.Contains(raw, "pa55") {
		t.Fatalf("list: %d %s", code, raw)
	}
	code, _, _ = do(http.MethodDelete, "/api/v1/datasources/"+id, "")
	if code != http.StatusNoContent {
		t.Fatalf("delete: %d", code)
	}
	code, m, _ = do(http.MethodGet, "/api/v1/datasources/"+id, "")
	if code != http.StatusNotFound || m["status"] != float64(404) {
		t.Fatalf("get deleted: %d %v", code, m)
	}
	code, _, _ = do(http.MethodGet, "/api/v1/datasources/not-a-uuid", "")
	if code != http.StatusBadRequest {
		t.Fatalf("bad id: %d", code)
	}
}

func sqlExec(path, stmt string) (sql.Result, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = db.Close() }()
	return db.ExecContext(context.Background(), stmt)
}
