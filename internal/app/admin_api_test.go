// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/AxelBroberg/kpivia/internal/authz"
	"github.com/AxelBroberg/kpivia/internal/platform/config"
	"github.com/AxelBroberg/kpivia/internal/testutil/pgtest"
)

// testUserHeader names the subject in these tests; production uses the
// identity module's session instead.
const testUserHeader = "X-Test-User"

type subjectKey struct{}

func testSubjects(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if id, err := uuid.Parse(r.Header.Get(testUserHeader)); err == nil {
			r = r.WithContext(context.WithValue(r.Context(), subjectKey{}, authz.Subject{UserID: id, Kind: authz.KindUser}))
		}
		next.ServeHTTP(w, r)
	})
}

func testSubject(ctx context.Context) (authz.Subject, bool) {
	s, ok := ctx.Value(subjectKey{}).(authz.Subject)
	return s, ok
}

type adminClient struct {
	t *testing.T
	h http.Handler
}

func (c adminClient) do(user uuid.UUID, method, path, body string) (int, map[string]any) {
	c.t.Helper()
	var rd io.Reader
	if body != "" {
		rd = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, path, rd)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if user != uuid.Nil {
		req.Header.Set(testUserHeader, user.String())
	}
	rec := httptest.NewRecorder()
	c.h.ServeHTTP(rec, req)
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

func TestIntegrationAdminAPI(t *testing.T) {
	db := pgtest.New(t)
	a, err := New(config.Default(), slog.New(slog.DiscardHandler), WithDatabase(db.Pool), WithSubjectFunc(testSubject))
	if err != nil {
		t.Fatal(err)
	}
	c := adminClient{t, testSubjects(a.Handler())}
	ctx := t.Context()
	admin, alice, auditor := db.NewUser(t), db.NewUser(t), db.NewUser(t)
	if err := a.AuthzService.AssignRole(ctx, authz.RoleAdmin, authz.UserPrincipal(admin)); err != nil {
		t.Fatal(err)
	}
	if err := a.AuthzService.AssignRole(ctx, authz.RoleAuditor, authz.UserPrincipal(auditor)); err != nil {
		t.Fatal(err)
	}

	// Deny by default: anonymous 401, users without the permission 403.
	if code, _ := c.do(uuid.Nil, http.MethodGet, "/api/v1/roles", ""); code != http.StatusUnauthorized {
		t.Errorf("anonymous list roles = %d", code)
	}
	if code, _ := c.do(alice, http.MethodPost, "/api/v1/groups", `{"name":"x"}`); code != http.StatusForbidden {
		t.Errorf("alice create group = %d", code)
	}
	if code, _ := c.do(auditor, http.MethodPost, "/api/v1/groups", `{"name":"x"}`); code != http.StatusForbidden {
		t.Errorf("auditor create group = %d (separation of duties)", code)
	}

	code, body := c.do(alice, http.MethodGet, "/api/v1/permissions", "")
	if code != http.StatusOK || len(body["permissions"].([]any)) != len(authz.All()) {
		t.Errorf("permissions = %d %v", code, body)
	}

	code, body = c.do(admin, http.MethodPost, "/api/v1/groups", `{"name":"Finance","description":"Money"}`)
	if code != http.StatusCreated {
		t.Fatalf("create group = %d %v", code, body)
	}
	groupID := body["id"].(string)
	if code, _ := c.do(admin, http.MethodPost, "/api/v1/groups", `{"name":"finance"}`); code != http.StatusConflict {
		t.Errorf("duplicate group = %d", code)
	}
	if code, _ := c.do(admin, http.MethodPut, "/api/v1/groups/"+groupID+"/members/"+alice.String(), ""); code != http.StatusNoContent {
		t.Errorf("add member = %d", code)
	}
	code, body = c.do(auditor, http.MethodGet, "/api/v1/groups/"+groupID+"/members", "")
	if code != http.StatusOK || len(body["userIds"].([]any)) != 1 {
		t.Errorf("members = %d %v", code, body)
	}
	if code, _ := c.do(admin, http.MethodGet, "/api/v1/groups/"+uuid.NewString()+"/members", ""); code != http.StatusNotFound {
		t.Errorf("members of missing group = %d", code)
	}

	code, body = c.do(admin, http.MethodPost, "/api/v1/roles", `{"key":"steward","name":"Data steward","permissions":["datasources.manage"]}`)
	if code != http.StatusCreated || body["builtIn"] != false {
		t.Fatalf("create role = %d %v", code, body)
	}
	if code, body := c.do(admin, http.MethodPost, "/api/v1/roles", `{"key":"bad","name":"x","permissions":["root.all"]}`); code != http.StatusBadRequest {
		t.Errorf("unknown permission = %d %v", code, body)
	}
	if code, _ := c.do(admin, http.MethodPost, "/api/v1/roles/steward/assignments", `{"type":"group","id":"`+groupID+`"}`); code != http.StatusNoContent {
		t.Errorf("assign = %d", code)
	}
	// Alice now holds datasources.manage through the group.
	if err := a.Authz.Require(context.WithValue(ctx, subjectKey{}, authz.Subject{UserID: alice}), authz.DataSourcesManage); err != nil {
		t.Errorf("alice after assignment: %v", err)
	}
	code, body = c.do(admin, http.MethodGet, "/api/v1/roles/steward/assignments", "")
	if code != http.StatusOK || len(body["principals"].([]any)) != 1 {
		t.Errorf("assignments = %d %v", code, body)
	}
	if code, _ := c.do(admin, http.MethodPut, "/api/v1/roles/admin", `{"name":"x","permissions":[]}`); code != http.StatusNotFound {
		t.Errorf("update built-in = %d", code)
	}
	if code, _ := c.do(admin, http.MethodDelete, "/api/v1/roles/admin/assignments/user/"+admin.String(), ""); code != http.StatusConflict {
		t.Errorf("remove last admin = %d", code)
	}
	code, body = c.do(admin, http.MethodGet, "/api/v1/roles", "")
	if code != http.StatusOK || len(body["roles"].([]any)) != 6 {
		t.Errorf("roles = %d %v", code, body)
	}

	// Every change above is in the audit log, readable by the auditor.
	code, body = c.do(auditor, http.MethodGet, "/api/v1/audit/events?action=group.&limit=10", "")
	if code != http.StatusOK {
		t.Fatalf("audit events = %d %v", code, body)
	}
	events := body["events"].([]any)
	if len(events) != 2 { // group.create, group.member.add
		t.Errorf("group events = %d: %v", len(events), events)
	}
	first := events[0].(map[string]any)
	if first["action"] != "group.create" || first["actor"].(map[string]any)["id"] != admin.String() {
		t.Errorf("first event %v", first)
	}
	code, body = c.do(auditor, http.MethodGet, "/api/v1/audit/events?outcome=denied", "")
	if code != http.StatusOK || len(body["events"].([]any)) < 2 {
		t.Errorf("denied events = %d %v", code, body)
	}
	code, body = c.do(auditor, http.MethodGet, "/api/v1/audit/events?limit=1", "")
	if code != http.StatusOK || body["nextAfter"] == nil {
		t.Errorf("paging = %d %v", code, body)
	}
	if code, _ := c.do(alice, http.MethodGet, "/api/v1/audit/events", ""); code != http.StatusForbidden {
		t.Errorf("alice reads audit = %d", code)
	}
	code, body = c.do(auditor, http.MethodGet, "/api/v1/audit/verification", "")
	if code != http.StatusOK || body["ok"] != true {
		t.Errorf("verification = %d %v", code, body)
	}

	if code, _ := c.do(admin, http.MethodDelete, "/api/v1/groups/"+groupID, ""); code != http.StatusNoContent {
		t.Errorf("delete group = %d", code)
	}
	if code, _ := c.do(admin, http.MethodDelete, "/api/v1/roles/steward", ""); code != http.StatusNoContent {
		t.Errorf("delete role = %d", code)
	}
}

func TestIntegrationUserAttributesAPI(t *testing.T) {
	db := pgtest.New(t)
	a, err := New(config.Default(), slog.New(slog.DiscardHandler), WithDatabase(db.Pool), WithSubjectFunc(testSubject))
	if err != nil {
		t.Fatal(err)
	}
	c := adminClient{t, testSubjects(a.Handler())}
	admin, alice := db.NewUser(t), db.NewUser(t)
	if err := a.AuthzService.AssignRole(t.Context(), authz.RoleAdmin, authz.UserPrincipal(admin)); err != nil {
		t.Fatal(err)
	}
	path := "/api/v1/users/" + alice.String() + "/attributes"
	if code, _ := c.do(alice, http.MethodPut, path, `{"attributes":{"region":["EU"]}}`); code != http.StatusForbidden {
		t.Errorf("self-service attributes = %d", code)
	}
	code, body := c.do(admin, http.MethodPut, path, `{"attributes":{"region":["EU","US"]}}`)
	if code != http.StatusOK || len(body["attributes"].(map[string]any)["region"].([]any)) != 2 {
		t.Errorf("set = %d %v", code, body)
	}
	if code, _ := c.do(admin, http.MethodPut, path, `{"attributes":{"Bad Key":["x"]}}`); code != http.StatusBadRequest {
		t.Errorf("bad key = %d", code)
	}
	if code, _ := c.do(admin, http.MethodGet, "/api/v1/users/"+uuid.NewString()+"/attributes", ""); code != http.StatusNotFound {
		t.Errorf("missing user = %d", code)
	}
	code, body = c.do(admin, http.MethodGet, path, "")
	if code != http.StatusOK || body["attributes"].(map[string]any)["region"] == nil {
		t.Errorf("get = %d %v", code, body)
	}
}
