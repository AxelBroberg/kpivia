// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"context"
	"encoding/json"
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

// TestIntegrationDataPermissionMatrix checks every data source operation
// for callers without a grant, with view and with manage, for roles with
// and without the operation's permission (issue #26).
func TestIntegrationDataPermissionMatrix(t *testing.T) {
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
	if _, err := sqlExec(filepath.Join(dir, "shop.db"), "CREATE TABLE t (x INTEGER)"); err != nil {
		t.Fatal(err)
	}
	cfg := config.Default()
	cfg.DataSource.DataDir = dir
	var current uuid.UUID
	subject := func(context.Context) (authz.Subject, bool) {
		return authz.Subject{UserID: current, Kind: authz.KindUser}, current != uuid.Nil
	}
	a, err := New(cfg, slog.New(slog.DiscardHandler), WithDatabase(db.Pool), WithCrypto(crypto.NewService(ring)),
		WithSubjectFunc(subject))
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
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
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}

	admin, steward, editor, analyst := db.NewUser(t), db.NewUser(t), db.NewUser(t), db.NewUser(t)
	must(a.AuthzService.AssignRole(ctx, authz.RoleAdmin, authz.UserPrincipal(admin)))
	must(a.AuthzService.AssignRole(ctx, authz.RoleEditor, authz.UserPrincipal(editor)))
	must(a.AuthzService.AssignRole(ctx, authz.RoleAnalyst, authz.UserPrincipal(analyst)))
	_, err = a.AuthzService.CreateRole(ctx, authz.RoleInput{Key: "steward", Name: "Steward",
		Permissions: []authz.Permission{authz.DataSourcesRead, authz.DataSourcesManage}})
	must(err)
	must(a.AuthzService.AssignRole(ctx, "steward", authz.UserPrincipal(steward)))

	// The steward creates a source and so manages it; nobody else but the
	// admin can see it yet.
	code, m := do(steward, http.MethodPost, "/api/v1/datasources", `{"name":"Shop","kind":"sqlite","database":"shop.db"}`)
	if code != http.StatusCreated {
		t.Fatalf("create: %d %v", code, m)
	}
	shop := m["id"].(string)
	src := authz.Resource{Type: "datasource", ID: uuid.MustParse(shop)}

	visible := func(user uuid.UUID) bool {
		t.Helper()
		code, m := do(user, http.MethodGet, "/api/v1/datasources", "")
		if code != http.StatusOK {
			t.Fatalf("list: %d %v", code, m)
		}
		return len(m["items"].([]any)) == 1
	}
	type op struct {
		name, method, path, body string
	}
	ops := []op{
		{"get", http.MethodGet, "/api/v1/datasources/" + shop, ""},
		{"catalog", http.MethodGet, "/api/v1/datasources/" + shop + "/catalog", ""},
		{"query", http.MethodPost, "/api/v1/queries", `{"dataSourceId":"` + shop + `","sql":"SELECT 1"}`},
		{"history", http.MethodGet, "/api/v1/query-history?dataSourceId=" + shop, ""},
		{"test", http.MethodPost, "/api/v1/datasources/" + shop + "/test", ""},
		{"access", http.MethodGet, "/api/v1/datasources/" + shop + "/access", ""},
		{"update", http.MethodPut, "/api/v1/datasources/" + shop, `{"version":1,"name":"Shop","database":"shop.db"}`},
	}
	// want[user][grant][op] = status
	type grantCase struct {
		level authz.Level
		want  map[string]int
	}
	ok, no := http.StatusOK, http.StatusForbidden
	cases := map[string]struct {
		user   uuid.UUID
		grants []grantCase
	}{
		"analyst (no SQL, no manage)": {analyst, []grantCase{
			{authz.LevelNone, map[string]int{"catalog": no, "get": no, "query": no, "history": no, "test": no, "access": no, "update": no}},
			{authz.LevelView, map[string]int{"catalog": ok, "get": ok, "query": no, "history": no, "test": no, "access": no, "update": no}},
			{authz.LevelManage, map[string]int{"catalog": ok, "get": ok, "query": no, "history": no, "test": no, "access": no, "update": no}},
		}},
		"editor (SQL)": {editor, []grantCase{
			{authz.LevelNone, map[string]int{"catalog": no, "get": no, "query": no, "history": no, "test": no, "access": no, "update": no}},
			{authz.LevelView, map[string]int{"catalog": ok, "get": ok, "query": ok, "history": ok, "test": no, "access": no, "update": no}},
			{authz.LevelManage, map[string]int{"catalog": ok, "get": ok, "query": ok, "history": ok, "test": no, "access": no, "update": no}},
		}},
	}
	for name, c := range cases {
		for _, g := range c.grants {
			must(a.AuthzService.Grant(ctx, src, authz.UserPrincipal(c.user), g.level))
			if got := visible(c.user); got != (g.level >= authz.LevelView) {
				t.Errorf("%s, %s: listed = %v", name, g.level, got)
			}
			for _, o := range ops {
				if o.name == "update" {
					continue // changes the version; checked below
				}
				if code, m := do(c.user, o.method, o.path, o.body); code != g.want[o.name] {
					t.Errorf("%s, %s grant, %s = %d %v", name, g.level, o.name, code, m)
				}
			}
		}
	}

	// The steward manages the source but has no SQL permission.
	for _, o := range ops {
		want := map[string]int{"catalog": ok, "get": ok, "query": no, "history": no, "test": ok, "access": ok, "update": ok}[o.name]
		if code, m := do(steward, o.method, o.path, o.body); code != want {
			t.Errorf("steward %s = %d %v", o.name, code, m)
		}
	}
	// Managers share the source; level none revokes it.
	if code, m := do(steward, http.MethodPut, "/api/v1/datasources/"+shop+"/access",
		`{"principal":{"type":"user","id":"`+analyst.String()+`"},"level":"none"}`); code != http.StatusNoContent {
		t.Fatalf("revoke: %d %v", code, m)
	}
	if visible(analyst) {
		t.Error("analyst still sees the source after revoke")
	}
	code, m = do(steward, http.MethodGet, "/api/v1/datasources/"+shop+"/access", "")
	if code != http.StatusOK || len(m["grants"].([]any)) != 2 { // steward manage, editor manage
		t.Errorf("grants = %d %v", code, m)
	}
	// Grants come with names, so the share dialog can show who has access.
	for _, g := range m["grants"].([]any) {
		if name, _ := g.(map[string]any)["name"].(string); name == "" {
			t.Errorf("grant without a name: %v", g)
		}
	}
	// Unknown sources: 403 for non-admins (no existence leak), 404 for admins.
	missing := "/api/v1/datasources/" + uuid.NewString()
	if code, _ := do(steward, http.MethodGet, missing, ""); code != http.StatusForbidden {
		t.Errorf("steward missing source = %d", code)
	}
	if code, _ := do(admin, http.MethodGet, missing+"/access", ""); code != http.StatusNotFound {
		t.Errorf("admin missing source = %d", code)
	}
	if !visible(admin) {
		t.Error("admin does not see the source")
	}
	// Stale grants disappear with the source.
	if code, _ := do(steward, http.MethodDelete, "/api/v1/datasources/"+shop, ""); code != http.StatusNoContent {
		t.Errorf("steward delete = %d", code)
	}
	var left int
	must(db.Pool.QueryRow(ctx, "SELECT count(*) FROM resource_grants WHERE resource_id = $1", src.ID).Scan(&left))
	if left != 0 {
		t.Errorf("%d grants left on the deleted source", left)
	}
}
