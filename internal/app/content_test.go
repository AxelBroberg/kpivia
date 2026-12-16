// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"fmt"
	"log/slog"
	"net/http"
	"testing"

	"github.com/google/uuid"

	"github.com/AxelBroberg/kpivia/internal/authz"
	"github.com/AxelBroberg/kpivia/internal/platform/config"
	"github.com/AxelBroberg/kpivia/internal/testutil/pgtest"
)

func TestIntegrationContentAPI(t *testing.T) {
	db := pgtest.New(t)
	a, err := New(config.Default(), slog.New(slog.DiscardHandler), WithDatabase(db.Pool), WithSubjectFunc(testSubject))
	if err != nil {
		t.Fatal(err)
	}
	c := adminClient{t, testSubjects(a.Handler())}
	ctx := t.Context()
	alice, bob, carol, viewer := db.NewUser(t), db.NewUser(t), db.NewUser(t), db.NewUser(t)
	// Sharing needs content.share (editor and above); bob is an analyst without it.
	for u, role := range map[uuid.UUID]string{alice: authz.RoleEditor, bob: authz.RoleAnalyst, carol: authz.RoleEditor, viewer: authz.RoleViewer} {
		if err := a.AuthzService.AssignRole(ctx, role, authz.UserPrincipal(u)); err != nil {
			t.Fatal(err)
		}
	}
	def := func(sql string) string {
		return fmt.Sprintf(`{"kind":"sql","dataSourceId":%q,"sql":%q,"visualisation":{"type":"table"}}`, uuid.NewString(), sql)
	}

	// Deny by default: anonymous 401; a viewer cannot create.
	if code, _ := c.do(uuid.Nil, http.MethodGet, "/api/v1/collections", ""); code != http.StatusUnauthorized {
		t.Errorf("anonymous list = %d", code)
	}
	if code, _ := c.do(viewer, http.MethodPost, "/api/v1/collections", `{"name":"x"}`); code != http.StatusForbidden {
		t.Errorf("viewer create collection = %d", code)
	}

	code, body := c.do(alice, http.MethodPost, "/api/v1/collections", `{"name":"Finance"}`)
	if code != http.StatusCreated {
		t.Fatalf("create collection = %d %v", code, body)
	}
	col := body["id"].(string)
	if code, _ := c.do(alice, http.MethodPost, "/api/v1/collections", `{"name":"finance"}`); code != http.StatusConflict {
		t.Errorf("duplicate collection = %d", code)
	}
	code, body = c.do(alice, http.MethodPost, "/api/v1/questions",
		fmt.Sprintf(`{"name":"Revenue","collectionId":%q,"definition":%s}`, col, def("select 1")))
	if code != http.StatusCreated || body["version"] != float64(1) {
		t.Fatalf("create question = %d %v", code, body)
	}
	q := body["id"].(string)
	if code, _ := c.do(alice, http.MethodPost, "/api/v1/questions", `{"name":"Bad","definition":{"kind":"sql"}}`); code != http.StatusUnprocessableEntity {
		t.Errorf("invalid definition = %d", code)
	}

	// Bob sees nothing (404, not 403) until he is granted the collection.
	if code, _ := c.do(bob, http.MethodGet, "/api/v1/questions/"+q, ""); code != http.StatusNotFound {
		t.Errorf("bob get hidden question = %d", code)
	}
	if code, body := c.do(bob, http.MethodGet, "/api/v1/collections", ""); code != http.StatusOK || len(body["items"].([]any)) != 0 {
		t.Errorf("bob list collections = %d %v", code, body)
	}
	// Without content.share the request is refused outright; with it, a
	// collection the caller cannot see is still a 404.
	if code, _ := c.do(bob, http.MethodPut, "/api/v1/collections/"+col+"/access", fmt.Sprintf(`{"principal":{"type":"user","id":%q},"level":"view"}`, bob)); code != http.StatusForbidden {
		t.Errorf("analyst without content.share grants himself access = %d", code)
	}
	if code, _ := c.do(carol, http.MethodPut, "/api/v1/collections/"+col+"/access", fmt.Sprintf(`{"principal":{"type":"user","id":%q},"level":"view"}`, carol)); code != http.StatusNotFound {
		t.Errorf("carol grant herself access = %d", code)
	}
	if code, _ := c.do(alice, http.MethodPut, "/api/v1/collections/"+col+"/access", fmt.Sprintf(`{"principal":{"type":"user","id":%q},"level":"view"}`, bob)); code != http.StatusNoContent {
		t.Fatalf("alice grants bob view = %d", code)
	}
	if code, _ := c.do(bob, http.MethodGet, "/api/v1/questions/"+q, ""); code != http.StatusOK {
		t.Errorf("bob get granted question = %d", code)
	}
	if code, _ := c.do(bob, http.MethodPut, "/api/v1/questions/"+q, fmt.Sprintf(`{"version":1,"name":"x","definition":%s}`, def("select 2"))); code != http.StatusForbidden {
		t.Errorf("bob update with view only = %d", code)
	}
	code, body = c.do(bob, http.MethodGet, "/api/v1/content?collectionId="+col, "")
	if code != http.StatusOK || len(body["items"].([]any)) != 1 {
		t.Errorf("bob list content = %d %v", code, body)
	}

	// Versions: save, conflict, diff, restore.
	code, body = c.do(alice, http.MethodPut, "/api/v1/questions/"+q, fmt.Sprintf(`{"version":1,"name":"Revenue v2","comment":"rename","definition":%s}`, def("select 2")))
	if code != http.StatusOK || body["version"] != float64(2) {
		t.Fatalf("update = %d %v", code, body)
	}
	if code, _ := c.do(alice, http.MethodPut, "/api/v1/questions/"+q, fmt.Sprintf(`{"version":1,"name":"stale","definition":%s}`, def("select 3"))); code != http.StatusConflict {
		t.Errorf("stale update = %d", code)
	}
	code, body = c.do(alice, http.MethodGet, "/api/v1/questions/"+q+"/versions", "")
	if code != http.StatusOK || len(body["items"].([]any)) != 2 {
		t.Errorf("versions = %d %v", code, body)
	}
	code, body = c.do(alice, http.MethodGet, "/api/v1/questions/"+q+"/diff?from=1&to=2", "")
	if code != http.StatusOK || len(body["items"].([]any)) < 2 {
		t.Errorf("diff = %d %v", code, body)
	}
	code, body = c.do(alice, http.MethodPost, "/api/v1/questions/"+q+"/versions/1/restore", `{"currentVersion":2}`)
	if code != http.StatusOK || body["version"] != float64(3) || body["name"] != "Revenue" {
		t.Errorf("restore = %d %v", code, body)
	}
	if code, _ := c.do(alice, http.MethodGet, "/api/v1/questions/"+q+"/versions/9", ""); code != http.StatusNotFound {
		t.Errorf("missing version = %d", code)
	}

	// Deleting needs manage and an empty collection.
	if code, _ := c.do(alice, http.MethodDelete, "/api/v1/collections/"+col, ""); code != http.StatusConflict {
		t.Errorf("delete non-empty collection = %d", code)
	}
	if code, _ := c.do(alice, http.MethodDelete, "/api/v1/questions/"+q, ""); code != http.StatusNoContent {
		t.Errorf("delete question = %d", code)
	}
	if code, _ := c.do(alice, http.MethodDelete, "/api/v1/collections/"+col, ""); code != http.StatusNoContent {
		t.Errorf("delete collection = %d", code)
	}
}
