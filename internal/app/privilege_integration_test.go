// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"context"
	"log/slog"
	"net/http"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/AxelBroberg/kpivia/internal/authz"
	"github.com/AxelBroberg/kpivia/internal/platform/config"
	"github.com/AxelBroberg/kpivia/internal/testutil/pgtest"
)

// TestIntegrationPrivilegeBoundaries covers the superset rule: delegated
// users.manage, tokens.manage, groups.manage and roles.manage holders cannot
// take over or grant what they do not hold themselves.
func TestIntegrationPrivilegeBoundaries(t *testing.T) {
	db := pgtest.New(t)
	cfg := config.Default()
	cfg.PublicURL = "http://localhost:8080"
	a, err := New(cfg, slog.New(slog.DiscardHandler), WithDatabase(db.Pool), WithSubjectFunc(testSubject))
	if err != nil {
		t.Fatal(err)
	}
	c := adminClient{t, testSubjects(a.Handler())}
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	admin, admin2, delegate, viewer := db.NewUser(t), db.NewUser(t), db.NewUser(t), db.NewUser(t)
	must(a.AuthzService.AssignRole(ctx, authz.RoleAdmin, authz.UserPrincipal(admin)))
	must(a.AuthzService.AssignRole(ctx, authz.RoleAdmin, authz.UserPrincipal(admin2)))
	must(a.AuthzService.AssignRole(ctx, authz.RoleViewer, authz.UserPrincipal(viewer)))
	// A delegated administrator: everything needed to manage people, tokens,
	// groups and roles, but not Admin itself.
	if code, body := c.do(admin, http.MethodPost, "/api/v1/roles",
		`{"key":"delegate","name":"Delegate","permissions":["users.manage","tokens.manage","groups.manage","roles.manage"]}`); code != http.StatusCreated {
		t.Fatalf("create role = %d %v", code, body)
	}
	must(a.AuthzService.AssignRole(ctx, "delegate", authz.UserPrincipal(delegate)))

	insufficient := func(what string, code int, body map[string]any) {
		t.Helper()
		if code != http.StatusForbidden || body["code"] != "insufficient_privilege" {
			t.Errorf("%s = %d %v, want 403 insufficient_privilege", what, code, body)
		}
	}
	u := "/api/v1/users/" + admin2.String()
	code, body := c.do(delegate, http.MethodPost, u+"/password-reset-link", "")
	insufficient("reset link for admin", code, body)
	code, body = c.do(delegate, http.MethodPatch, u, `{"disabled":true}`)
	insufficient("disable admin", code, body)
	code, body = c.do(delegate, http.MethodPatch, u, `{"displayName":"Pwned"}`)
	insufficient("rename admin", code, body)
	code, body = c.do(delegate, http.MethodDelete, u+"/sessions", "")
	insufficient("revoke admin sessions", code, body)
	code, body = c.do(delegate, http.MethodDelete, u+"/mfa", "")
	insufficient("reset admin MFA", code, body)

	// Service accounts holding Admin are covered the same way.
	code, body = c.do(admin, http.MethodPost, "/api/v1/service-accounts", `{"name":"ci"}`)
	if code != http.StatusCreated {
		t.Fatalf("create service account = %d %v", code, body)
	}
	sa := uuid.MustParse(body["id"].(string))
	must(a.AuthzService.AssignRole(ctx, authz.RoleAdmin, authz.UserPrincipal(sa)))
	tokenPath := "/api/v1/service-accounts/" + sa.String() + "/tokens"
	code, body = c.do(delegate, http.MethodPost, tokenPath, `{"name":"mine"}`)
	insufficient("token for admin service account", code, body)
	code, body = c.do(delegate, http.MethodPatch, "/api/v1/service-accounts/"+sa.String(), `{"disabled":true}`)
	insufficient("disable admin service account", code, body)
	adminCtx := context.WithValue(ctx, subjectKey{}, authz.Subject{UserID: admin, Kind: authz.KindUser})
	if err := a.Authz.RequireCovers(adminCtx, sa); err != nil {
		t.Errorf("admin covers admin service account: %v", err)
	}

	// Non-privileged targets stay manageable; Admin is unchanged.
	if code, body := c.do(delegate, http.MethodPost, "/api/v1/users/"+viewer.String()+"/password-reset-link", ""); code != http.StatusOK {
		t.Errorf("reset link for viewer = %d %v", code, body)
	}
	if code, body := c.do(admin, http.MethodPost, u+"/password-reset-link", ""); code != http.StatusOK {
		t.Errorf("admin reset link for admin = %d %v", code, body)
	}
	if code, body := c.do(admin, http.MethodPatch, u, `{"displayName":"Renamed"}`); code != http.StatusOK {
		t.Errorf("admin rename admin = %d %v", code, body)
	}

	// A peer who holds every permission of the target is covered.
	peer := db.NewUser(t)
	must(a.AuthzService.AssignRole(ctx, "delegate", authz.UserPrincipal(peer)))
	if code, body := c.do(delegate, http.MethodPost, "/api/v1/users/"+peer.String()+"/password-reset-link", ""); code != http.StatusOK {
		t.Errorf("reset link for equal peer = %d %v", code, body)
	}

	// groups.manage is privileged: it cannot be used to join a group that
	// carries roles the member lacks, nor to hand out Admin.
	code, body = c.do(admin, http.MethodPost, "/api/v1/groups", `{"name":"Admins"}`)
	if code != http.StatusCreated {
		t.Fatalf("create group = %d %v", code, body)
	}
	adminsGroup := body["id"].(string)
	must(a.AuthzService.AssignRole(ctx, authz.RoleAdmin, authz.GroupPrincipal(uuid.MustParse(adminsGroup))))
	code, body = c.do(delegate, http.MethodPut, "/api/v1/groups/"+adminsGroup+"/members/"+delegate.String(), "")
	insufficient("join admin group", code, body)
	code, body = c.do(delegate, http.MethodPut, "/api/v1/groups/"+adminsGroup+"/members/"+viewer.String(), "")
	insufficient("add viewer to admin group", code, body)
	code, body = c.do(delegate, http.MethodPost, "/api/v1/roles/admin/assignments", `{"type":"user","id":"`+delegate.String()+`"}`)
	insufficient("assign Admin to self", code, body)
	if h, _ := a.Authz.HoldsAny(ctx, delegate, authz.RolesManage); !h {
		t.Fatal("delegate lost its role")
	}
	if code, _ := c.do(admin, http.MethodPut, "/api/v1/groups/"+adminsGroup+"/members/"+viewer.String(), ""); code != http.StatusNoContent {
		t.Errorf("admin adds to admin group = %d", code)
	}
	// A group without privileged roles is open to the delegate, and a
	// non-privileged role can be assigned.
	code, body = c.do(delegate, http.MethodPost, "/api/v1/groups", `{"name":"Sales"}`)
	if code != http.StatusCreated {
		t.Fatalf("delegate create group = %d %v", code, body)
	}
	sales := body["id"].(string)
	if code, _ := c.do(delegate, http.MethodPut, "/api/v1/groups/"+sales+"/members/"+viewer.String(), ""); code != http.StatusNoContent {
		t.Errorf("delegate adds to plain group = %d", code)
	}
	if code, _ := c.do(delegate, http.MethodPost, "/api/v1/roles/analyst/assignments", `{"type":"group","id":"`+sales+`"}`); code != http.StatusNoContent {
		t.Errorf("delegate assigns analyst = %d", code)
	}
	// Extending a role the delegate holds with a permission it lacks is the
	// same escalation. (Role "delegate" itself may only grow within
	// what the delegate holds; settings.manage is not among it.)
	code, body = c.do(delegate, http.MethodPut, "/api/v1/roles/delegate",
		`{"name":"Delegate","permissions":["users.manage","tokens.manage","groups.manage","roles.manage","settings.manage"]}`)
	insufficient("grow own role", code, body)

	// Denials are audited.
	n := 0
	rows, err := db.Pool.Query(ctx, `SELECT 1 FROM audit_events WHERE action = 'authz.deny' AND outcome = 'denied' AND actor_id = $1`, delegate.String())
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		n++
	}
	rows.Close()
	if n < 10 {
		t.Errorf("audited denials = %d, want at least 10", n)
	}
}

// TestIntegrationLastAdminCannotBeDisabled covers disabling the only active
// administrator, also when two administrators disable each other at once.
func TestIntegrationLastAdminCannotBeDisabled(t *testing.T) {
	db := pgtest.New(t)
	a, err := New(config.Default(), slog.New(slog.DiscardHandler), WithDatabase(db.Pool), WithSubjectFunc(testSubject))
	if err != nil {
		t.Fatal(err)
	}
	c := adminClient{t, testSubjects(a.Handler())}
	ctx := t.Context()
	admin1, admin2, mgr := db.NewUser(t), db.NewUser(t), db.NewUser(t)
	for _, u := range []uuid.UUID{admin1, admin2} {
		if err := a.AuthzService.AssignRole(ctx, authz.RoleAdmin, authz.UserPrincipal(u)); err != nil {
			t.Fatal(err)
		}
	}
	// A custom role may hold users.manage without being Admin.
	if code, body := c.do(admin1, http.MethodPost, "/api/v1/roles", `{"key":"hr","name":"HR","permissions":["users.manage"]}`); code != http.StatusCreated {
		t.Fatalf("create role = %d %v", code, body)
	}
	if err := a.AuthzService.AssignRole(ctx, "hr", authz.UserPrincipal(mgr)); err != nil {
		t.Fatal(err)
	}

	// Concurrently, each administrator disables the other: exactly one wins.
	var wg sync.WaitGroup
	codes := make([]int, 2)
	for i, pair := range [][2]uuid.UUID{{admin1, admin2}, {admin2, admin1}} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes[i], _ = c.do(pair[0], http.MethodPatch, "/api/v1/users/"+pair[1].String(), `{"disabled":true}`)
		}()
	}
	wg.Wait()
	ok, conflict := 0, 0
	for _, code := range codes {
		switch code {
		case http.StatusOK:
			ok++
		case http.StatusConflict:
			conflict++
		}
	}
	if ok != 1 || conflict != 1 {
		t.Fatalf("concurrent disables = %v, want one 200 and one 409", codes)
	}
	var active int
	if err := db.Pool.QueryRow(ctx, `SELECT count(*) FROM users WHERE id = ANY($1) AND status = 'active'`, []uuid.UUID{admin1, admin2}).Scan(&active); err != nil || active != 1 {
		t.Fatalf("active admins = %d (%v), want 1", active, err)
	}
	var survivor uuid.UUID
	if err := db.Pool.QueryRow(ctx, `SELECT id FROM users WHERE id = ANY($1) AND status = 'active'`, []uuid.UUID{admin1, admin2}).Scan(&survivor); err != nil {
		t.Fatal(err)
	}
	// A delegate cannot disable the survivor either (and the rule that no
	// last admin may go is enforced for administrators above).
	if code, body := c.do(mgr, http.MethodPatch, "/api/v1/users/"+survivor.String(), `{"disabled":true}`); code != http.StatusForbidden {
		t.Errorf("delegate disables admin = %d %v", code, body)
	}
	other := admin1
	if survivor == admin1 {
		other = admin2
	}
	if code, body := c.do(survivor, http.MethodPatch, "/api/v1/users/"+other.String(), `{"disabled":false}`); code != http.StatusOK {
		t.Errorf("re-enable = %d %v", code, body)
	}
}
