// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package authz_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/AxelBroberg/kpivia/internal/audit"
	"github.com/AxelBroberg/kpivia/internal/authz"
	"github.com/AxelBroberg/kpivia/internal/platform/database"
	"github.com/AxelBroberg/kpivia/internal/testutil/pgtest"
)

func TestMain(m *testing.M) { pgtest.Main(m) }

type subjectKey struct{}

func as(ctx context.Context, s authz.Subject) context.Context {
	return context.WithValue(ctx, subjectKey{}, s)
}

func subject(ctx context.Context) (authz.Subject, bool) {
	s, ok := ctx.Value(subjectKey{}).(authz.Subject)
	return s, ok
}

// memRecorder keeps events in memory.
type memRecorder struct {
	mu     sync.Mutex
	events []audit.Event
}

func (m *memRecorder) Record(_ context.Context, e audit.Event) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.events = append(m.events, e)
	return e.Validate()
}

func (m *memRecorder) RecordTx(ctx context.Context, _ pgx.Tx, e audit.Event) error {
	return m.Record(ctx, e)
}

func (m *memRecorder) actions() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []string
	for _, e := range m.events {
		out = append(out, e.Action)
	}
	return out
}

type env struct {
	db    *pgtest.DB
	authz *authz.Authorizer
	svc   *authz.Service
	rec   *memRecorder
}

func newEnv(t *testing.T) env {
	t.Helper()
	db := pgtest.New(t)
	rec := &memRecorder{}
	return env{db, authz.NewAuthorizer(db.Pool, subject, rec), authz.NewService(db.Pool, subject, rec), rec}
}

func (e env) user(t *testing.T) (uuid.UUID, context.Context) {
	t.Helper()
	id := e.db.NewUser(t)
	return id, as(t.Context(), authz.Subject{UserID: id, Kind: authz.KindUser})
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestIntegrationDenyByDefault(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	_, ctx := e.user(t)

	if err := e.authz.Require(t.Context(), authz.ContentRead); !errors.Is(err, authz.ErrUnauthenticated) {
		t.Errorf("anonymous: %v", err)
	}
	if err := e.authz.Require(ctx, authz.Authenticated); err != nil {
		t.Errorf("authenticated: %v", err)
	}
	for _, p := range append(authz.All(), "made.up", authz.Public) {
		if err := e.authz.Require(ctx, p); !errors.Is(err, authz.ErrDenied) {
			t.Errorf("no roles, %s: %v", p, err)
		}
	}
	if got := e.rec.actions(); len(got) == 0 || got[0] != "authz.deny" {
		t.Errorf("denials not audited: %v", got)
	}
}

func TestIntegrationRolesDirectAndThroughGroups(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	ada, adaCtx := e.user(t)
	bob, bobCtx := e.user(t)

	must(t, e.svc.AssignRole(t.Context(), authz.RoleAnalyst, authz.UserPrincipal(ada)))
	g, err := e.svc.CreateGroup(t.Context(), "Finance", "")
	must(t, err)
	must(t, e.svc.AssignRole(t.Context(), authz.RoleEditor, authz.GroupPrincipal(g.ID)))
	must(t, e.svc.AddGroupMember(t.Context(), g.ID, bob))

	check := func(ctx context.Context, p authz.Permission, want bool) {
		t.Helper()
		err := e.authz.Require(ctx, p)
		if (err == nil) != want {
			t.Errorf("Require(%s) = %v, want allowed=%v", p, err, want)
		}
	}
	check(adaCtx, authz.QueryBuilder, true)
	check(adaCtx, authz.QuerySQL, false)
	check(bobCtx, authz.QuerySQL, true)
	check(bobCtx, authz.UsersManage, false)

	// Leaving the group removes its roles.
	must(t, e.svc.RemoveGroupMember(t.Context(), g.ID, bob))
	check(bobCtx, authz.QuerySQL, false)
}

func TestIntegrationCustomRoleAndScopes(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	id, ctx := e.user(t)

	_, err := e.svc.CreateRole(t.Context(), authz.RoleInput{
		Key: "data_steward", Name: "Data steward", Permissions: []authz.Permission{authz.DataSourcesManage, authz.ModelsManage},
	})
	must(t, err)
	must(t, e.svc.AssignRole(t.Context(), "data_steward", authz.UserPrincipal(id)))
	if err := e.authz.Require(ctx, authz.DataSourcesManage); err != nil {
		t.Errorf("custom role: %v", err)
	}
	must(t, e.svc.UpdateRole(t.Context(), authz.RoleInput{Key: "data_steward", Name: "Data steward", Permissions: []authz.Permission{authz.ModelsManage}}))
	if err := e.authz.Require(ctx, authz.DataSourcesManage); !errors.Is(err, authz.ErrDenied) {
		t.Errorf("after update: %v", err)
	}

	// A scoped token never gains permissions beyond its scopes.
	scoped := as(t.Context(), authz.Subject{UserID: id, Kind: authz.KindServiceAccount, Scopes: []authz.Permission{authz.ContentRead}})
	if err := e.authz.Require(scoped, authz.ModelsManage); !errors.Is(err, authz.ErrDenied) {
		t.Errorf("scoped: %v", err)
	}

	if _, err := e.svc.CreateRole(t.Context(), authz.RoleInput{Key: "data_steward", Name: "x"}); !errors.Is(err, authz.ErrConflict) {
		t.Errorf("duplicate key: %v", err)
	}
	if _, err := e.svc.CreateRole(t.Context(), authz.RoleInput{Key: "x1", Name: "x", Permissions: []authz.Permission{"root.all"}}); !errors.Is(err, authz.ErrInvalid) {
		t.Errorf("unknown permission: %v", err)
	}
	if err := e.svc.UpdateRole(t.Context(), authz.RoleInput{Key: authz.RoleViewer, Name: "x"}); !errors.Is(err, authz.ErrNotFound) {
		t.Errorf("built-in role changed: %v", err)
	}
	if err := e.svc.DeleteRole(t.Context(), authz.RoleAdmin); !errors.Is(err, authz.ErrNotFound) {
		t.Errorf("built-in role deleted: %v", err)
	}
	must(t, e.svc.DeleteRole(t.Context(), "data_steward"))
	if err := e.authz.Require(ctx, authz.ModelsManage); !errors.Is(err, authz.ErrDenied) {
		t.Errorf("deleted role still applies: %v", err)
	}
}

func TestIntegrationResourceGrants(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	ada, adaCtx := e.user(t)
	admin, adminCtx := e.user(t)
	must(t, e.svc.AssignRole(t.Context(), authz.RoleAdmin, authz.UserPrincipal(admin)))
	g, err := e.svc.CreateGroup(t.Context(), "Sales", "")
	must(t, err)
	must(t, e.svc.AddGroupMember(t.Context(), g.ID, ada))

	parent := uuid.Must(uuid.NewV7())
	child := authz.Resource{Type: "collection", ID: uuid.Must(uuid.NewV7()), Ancestors: []uuid.UUID{parent}}
	other := authz.Resource{Type: "collection", ID: uuid.Must(uuid.NewV7())}

	if err := e.authz.RequireResource(adaCtx, authz.LevelView, child); !errors.Is(err, authz.ErrDenied) {
		t.Errorf("no grant: %v", err)
	}
	// A group grant on the parent applies to the child.
	must(t, e.svc.Grant(t.Context(), authz.Resource{Type: "collection", ID: parent}, authz.GroupPrincipal(g.ID), authz.LevelView))
	must(t, e.authz.RequireResource(adaCtx, authz.LevelView, child))
	if err := e.authz.RequireResource(adaCtx, authz.LevelEdit, child); !errors.Is(err, authz.ErrDenied) {
		t.Errorf("view grant allowed edit: %v", err)
	}
	// The highest of user and group grants wins.
	must(t, e.svc.Grant(t.Context(), child, authz.UserPrincipal(ada), authz.LevelManage))
	must(t, e.authz.RequireResource(adaCtx, authz.LevelManage, child))
	// Grants are per resource type.
	if err := e.authz.RequireResource(adaCtx, authz.LevelView, authz.Resource{Type: "data_source", ID: child.ID}); !errors.Is(err, authz.ErrDenied) {
		t.Errorf("grant leaked across types: %v", err)
	}
	if err := e.authz.RequireResource(adaCtx, authz.LevelView, other); !errors.Is(err, authz.ErrDenied) {
		t.Errorf("unrelated resource: %v", err)
	}
	// Admins manage everything.
	must(t, e.authz.RequireResource(adminCtx, authz.LevelManage, other))
	// Revoking.
	must(t, e.svc.Grant(t.Context(), child, authz.UserPrincipal(ada), authz.LevelNone))
	if err := e.authz.RequireResource(adaCtx, authz.LevelEdit, child); !errors.Is(err, authz.ErrDenied) {
		t.Errorf("after revoke: %v", err)
	}
	if err := e.authz.RequireResource(adaCtx, authz.LevelNone, child); !errors.Is(err, authz.ErrDenied) {
		t.Errorf("level none check must be invalid: %v", err)
	}
	// Deleting the group drops its grants.
	must(t, e.svc.DeleteGroup(t.Context(), g.ID))
	if err := e.authz.RequireResource(adaCtx, authz.LevelView, child); !errors.Is(err, authz.ErrDenied) {
		t.Errorf("after group delete: %v", err)
	}
}

func TestIntegrationLastAdminProtected(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	a1, ctx := e.user(t)
	a2, _ := e.user(t)

	// A fresh instance has no admin; ordinary changes still work.
	g, err := e.svc.CreateGroup(t.Context(), "Admins", "")
	must(t, err)
	must(t, e.svc.AddGroupMember(t.Context(), g.ID, a2))
	must(t, e.svc.RemoveGroupMember(t.Context(), g.ID, a2))

	must(t, e.svc.AssignRole(t.Context(), authz.RoleAdmin, authz.UserPrincipal(a1)))
	if err := e.svc.UnassignRole(ctx, authz.RoleAdmin, authz.UserPrincipal(a1)); !errors.Is(err, authz.ErrLastAdmin) {
		t.Fatalf("removed last admin: %v", err)
	}
	// Admin through a group counts.
	must(t, e.svc.AssignRole(ctx, authz.RoleAdmin, authz.GroupPrincipal(g.ID)))
	must(t, e.svc.AddGroupMember(ctx, g.ID, a2))
	must(t, e.svc.UnassignRole(t.Context(), authz.RoleAdmin, authz.UserPrincipal(a1)))
	if err := e.svc.RemoveGroupMember(t.Context(), g.ID, a2); !errors.Is(err, authz.ErrLastAdmin) {
		t.Errorf("removed last admin via membership: %v", err)
	}
	if err := e.svc.DeleteGroup(t.Context(), g.ID); !errors.Is(err, authz.ErrLastAdmin) {
		t.Errorf("removed last admin via group delete: %v", err)
	}
	if err := e.svc.UnassignRole(t.Context(), authz.RoleAdmin, authz.UserPrincipal(a1)); !errors.Is(err, authz.ErrNotFound) {
		t.Errorf("unassign missing: %v", err)
	}
}

func TestIntegrationServiceAudits(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	id, ctx := e.user(t)
	g, err := e.svc.CreateGroup(ctx, "Ops", "")
	must(t, err)
	if _, err := e.svc.CreateGroup(ctx, "ops", ""); !errors.Is(err, authz.ErrConflict) {
		t.Errorf("case-insensitive duplicate: %v", err)
	}
	must(t, e.svc.AddGroupMember(ctx, g.ID, id))
	must(t, e.svc.AddGroupMember(ctx, g.ID, id)) // no-op, not audited
	must(t, e.svc.AssignRole(ctx, authz.RoleViewer, authz.GroupPrincipal(g.ID)))
	if err := e.svc.AddGroupMember(ctx, uuid.Must(uuid.NewV7()), id); !errors.Is(err, authz.ErrNotFound) {
		t.Errorf("missing group: %v", err)
	}
	want := []string{"group.create", "group.member.add", "role.assign"}
	got := e.rec.actions()
	if len(got) != len(want) {
		t.Fatalf("audited %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("event %d = %s, want %s", i, got[i], want[i])
		}
	}
	e.rec.mu.Lock()
	actor := e.rec.events[0].Actor
	e.rec.mu.Unlock()
	if actor.Type != audit.ActorUser || actor.ID != id.String() {
		t.Errorf("actor = %+v", actor)
	}
}

func TestIntegrationRequestCache(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	id, ctx := e.user(t)
	must(t, e.svc.AssignRole(t.Context(), authz.RoleViewer, authz.UserPrincipal(id)))

	var results []error
	h := authz.Middleware(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		rctx := as(r.Context(), authz.Subject{UserID: id, Kind: authz.KindUser})
		results = append(results, e.authz.Require(rctx, authz.ContentRead))
		// A role change mid-request is seen by the next request, not this one.
		must(t, e.svc.UnassignRole(t.Context(), authz.RoleViewer, authz.UserPrincipal(id)))
		results = append(results, e.authz.Require(rctx, authz.ContentRead))
	}))
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil).WithContext(ctx))
	if results[0] != nil || results[1] != nil {
		t.Errorf("cached checks: %v", results)
	}
	if err := e.authz.Require(ctx, authz.ContentRead); !errors.Is(err, authz.ErrDenied) {
		t.Errorf("new request: %v", err)
	}
}

func TestIntegrationRealAuditStore(t *testing.T) {
	t.Parallel()
	db := pgtest.New(t)
	store := audit.NewStore(db.Pool)
	svc := authz.NewService(db.Pool, subject, store)
	_, ctx := env{db: db}.user(t)
	_, err := svc.CreateGroup(ctx, "Audited", "")
	must(t, err)
	rep, err := audit.Verify(t.Context(), db.Pool)
	must(t, err)
	if !rep.OK() || rep.Events != 1 {
		t.Errorf("audit report %+v", rep)
	}
}

func TestIntegrationPrincipalsMustExist(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	ctx := t.Context()
	ghost := uuid.Must(uuid.NewV7())
	if err := e.svc.AssignRole(ctx, authz.RoleViewer, authz.UserPrincipal(ghost)); !errors.Is(err, authz.ErrNotFound) {
		t.Errorf("assign to missing user: %v", err)
	}
	if err := e.svc.AssignRole(ctx, authz.RoleViewer, authz.GroupPrincipal(ghost)); !errors.Is(err, authz.ErrNotFound) {
		t.Errorf("assign to missing group: %v", err)
	}
	res := authz.Resource{Type: "collection", ID: uuid.Must(uuid.NewV7())}
	if err := e.svc.Grant(ctx, res, authz.UserPrincipal(ghost), authz.LevelView); !errors.Is(err, authz.ErrNotFound) {
		t.Errorf("grant to missing user: %v", err)
	}

	// Deleting a user or group removes what was assigned to it.
	id, uctx := e.user(t)
	g, err := e.svc.CreateGroup(ctx, "Temp", "")
	must(t, err)
	must(t, e.svc.AssignRole(ctx, authz.RoleViewer, authz.UserPrincipal(id)))
	must(t, e.svc.AssignRole(ctx, authz.RoleEditor, authz.GroupPrincipal(g.ID)))
	must(t, e.svc.Grant(ctx, res, authz.UserPrincipal(id), authz.LevelEdit))
	must(t, e.authz.Require(uctx, authz.ContentRead))
	must(t, e.svc.DeleteGroup(ctx, g.ID))
	if _, err := e.db.Pool.Exec(ctx, "DELETE FROM users WHERE id = $1", id); err != nil {
		t.Fatal(err)
	}
	var n int
	must(t, e.db.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM role_assignments WHERE principal_id = ANY($1))
		+ (SELECT count(*) FROM resource_grants WHERE principal_id = ANY($1))`, []uuid.UUID{id, g.ID}).Scan(&n))
	if n != 0 {
		t.Errorf("%d rows left for deleted principals", n)
	}
}

func TestIntegrationUserAttributesAndPolicyContext(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	ctx := t.Context()
	ada, adaCtx := e.user(t)

	if err := e.svc.SetUserAttributes(ctx, uuid.Must(uuid.NewV7()), nil); !errors.Is(err, authz.ErrNotFound) {
		t.Errorf("missing user: %v", err)
	}
	for _, bad := range []map[string][]string{
		{"Region": {"EU"}},
		{"region": {}},
		{"region": {""}},
		{"region": {"a\x00b"}},
	} {
		if err := e.svc.SetUserAttributes(ctx, ada, bad); !errors.Is(err, authz.ErrInvalid) {
			t.Errorf("%v: %v", bad, err)
		}
	}
	must(t, e.svc.SetUserAttributes(ctx, ada, map[string][]string{"region": {"EU", "US"}, "department": {"42"}}))
	must(t, e.svc.SetUserAttributes(ctx, ada, map[string][]string{"region": {"EU"}}))
	got, err := e.svc.UserAttributes(ctx, ada)
	must(t, err)
	if len(got) != 1 || len(got["region"]) != 1 || got["region"][0] != "EU" {
		t.Errorf("attributes = %v", got)
	}

	g, err := e.svc.CreateGroup(ctx, "Support", "")
	must(t, err)
	must(t, e.svc.AddGroupMember(ctx, g.ID, ada))
	pc, err := e.svc.PolicyContext(adaCtx, ada)
	must(t, err)
	if pc.Unrestricted || len(pc.Groups) != 1 || pc.Groups[0] != "Support" || pc.Attributes["region"][0] != "EU" {
		t.Errorf("policy context = %+v", pc)
	}

	// Admins are unrestricted, unless they act through a scoped token.
	must(t, e.svc.AssignRole(ctx, authz.RoleAdmin, authz.GroupPrincipal(g.ID)))
	if pc, err := e.svc.PolicyContext(adaCtx, ada); err != nil || !pc.Unrestricted {
		t.Errorf("admin: %+v %v", pc, err)
	}
	scoped := as(ctx, authz.Subject{UserID: ada, Kind: authz.KindUser, Scopes: []authz.Permission{authz.ContentRead}})
	if pc, err := e.svc.PolicyContext(scoped, ada); err != nil || pc.Unrestricted {
		t.Errorf("scoped admin: %+v %v", pc, err)
	}

	// Values are not audited, only keys.
	for _, ev := range e.rec.events {
		if ev.Action == "user.attributes.set" && fmt.Sprint(ev.Details) != "map[keys:[region]]" && fmt.Sprint(ev.Details) != "map[keys:[department region]]" {
			t.Errorf("audit details = %v", ev.Details)
		}
	}
}

func TestIntegrationFilter(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	ada, adaCtx := e.user(t)
	a, b, c := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	g, err := e.svc.CreateGroup(t.Context(), "Readers", "")
	must(t, err)
	must(t, e.svc.AddGroupMember(t.Context(), g.ID, ada))
	must(t, e.svc.Grant(t.Context(), authz.Resource{Type: "datasource", ID: a}, authz.UserPrincipal(ada), authz.LevelManage))
	must(t, e.svc.Grant(t.Context(), authz.Resource{Type: "datasource", ID: b}, authz.GroupPrincipal(g.ID), authz.LevelView))
	must(t, e.svc.Grant(t.Context(), authz.Resource{Type: "collection", ID: c}, authz.UserPrincipal(ada), authz.LevelView))

	got, err := e.authz.Filter(adaCtx, authz.LevelView, "datasource", []uuid.UUID{c, b, a})
	must(t, err)
	if len(got) != 2 || got[0] != b || got[1] != a {
		t.Errorf("view = %v", got)
	}
	got, err = e.authz.Filter(adaCtx, authz.LevelManage, "datasource", []uuid.UUID{a, b, c})
	must(t, err)
	if len(got) != 1 || got[0] != a {
		t.Errorf("manage = %v", got)
	}
	if _, err := e.authz.Filter(t.Context(), authz.LevelView, "datasource", []uuid.UUID{a}); !errors.Is(err, authz.ErrUnauthenticated) {
		t.Errorf("anonymous: %v", err)
	}
	must(t, e.svc.AssignRole(t.Context(), authz.RoleAdmin, authz.UserPrincipal(ada)))
	got, err = e.authz.Filter(adaCtx, authz.LevelManage, "datasource", []uuid.UUID{a, b, c})
	must(t, err)
	if len(got) != 3 {
		t.Errorf("admin = %v", got)
	}
}

// Instance-wide settings are not for callers confined to a workspace, even
// when they hold an Admin role; unconfined platform admins keep them.
func TestIntegrationConfinedCallerLacksSettingsManage(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	id, ctx := e.user(t)
	must(t, e.svc.AssignRole(t.Context(), authz.RoleAdmin, authz.UserPrincipal(id)))

	if err := e.authz.Require(ctx, authz.SettingsManage); err != nil {
		t.Fatalf("unconfined admin: %v", err)
	}
	confined := database.WithWorkspace(ctx, uuid.Must(uuid.NewV7()))
	if err := e.authz.Require(confined, authz.SettingsManage); !errors.Is(err, authz.ErrDenied) {
		t.Errorf("confined admin: %v, want denied", err)
	}
	if ok, err := e.authz.Has(confined, authz.SettingsManage); err != nil || ok {
		t.Errorf("confined Has = %v, %v; want false", ok, err)
	}
	if err := e.authz.Require(confined, authz.UsersManage); err != nil {
		t.Errorf("confined admin keeps other permissions: %v", err)
	}
}
