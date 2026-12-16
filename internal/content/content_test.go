// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package content_test

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/AxelBroberg/kpivia/internal/audit"
	"github.com/AxelBroberg/kpivia/internal/authz"
	"github.com/AxelBroberg/kpivia/internal/content"
	"github.com/AxelBroberg/kpivia/internal/testutil/pgtest"
)

func TestMain(m *testing.M) { pgtest.Main(m) }

type subjectKey struct{}

func as(ctx context.Context, id uuid.UUID) context.Context {
	return context.WithValue(ctx, subjectKey{}, authz.Subject{UserID: id, Kind: authz.KindUser})
}

func subject(ctx context.Context) (authz.Subject, bool) {
	s, ok := ctx.Value(subjectKey{}).(authz.Subject)
	return s, ok
}

type memRecorder struct {
	mu      sync.Mutex
	actions []string
}

func (m *memRecorder) Record(_ context.Context, e audit.Event) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.actions = append(m.actions, e.Action)
	return e.Validate()
}

func (m *memRecorder) RecordTx(ctx context.Context, _ pgx.Tx, e audit.Event) error {
	return m.Record(ctx, e)
}

func (m *memRecorder) has(action string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, a := range m.actions {
		if a == action {
			return true
		}
	}
	return false
}

type env struct {
	db  *pgtest.DB
	svc *content.Service
	az  *authz.Service
	rec *memRecorder
}

func newEnv(t *testing.T) *env {
	t.Helper()
	db := pgtest.New(t)
	rec := &memRecorder{}
	az := authz.NewService(db.Pool, subject, rec)
	checker := authz.NewAuthorizer(db.Pool, subject, rec)
	svc := content.New(content.Deps{
		DB: db.Pool, Checker: checker, Scoper: checker, Grants: az, Audit: rec,
		Actor: func(ctx context.Context) audit.Actor {
			s, ok := subject(ctx)
			if !ok {
				return audit.Actor{Type: audit.ActorAnonymous}
			}
			return audit.Actor{Type: audit.ActorUser, ID: s.UserID.String()}
		},
	})
	return &env{db: db, svc: svc, az: az, rec: rec}
}

// user creates a user holding the built-in role and returns their context.
func (e *env) user(t *testing.T, role string) (uuid.UUID, context.Context) {
	t.Helper()
	id := e.db.NewUser(t)
	if err := e.az.AssignRole(t.Context(), role, authz.UserPrincipal(id)); err != nil {
		t.Fatal(err)
	}
	return id, as(t.Context(), id)
}

func question(sql string) json.RawMessage {
	b, _ := json.Marshal(map[string]any{
		"kind": "sql", "dataSourceId": uuid.NewString(), "sql": sql,
		"visualisation": map[string]any{"type": "bar", "settings": map[string]any{"stacked": false}},
	})
	return b
}

func mustNoErr(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestIntegrationCollectionsAndInheritance(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	_, alice := e.user(t, authz.RoleAnalyst)
	bobID, bob := e.user(t, authz.RoleAnalyst)

	root, err := e.svc.CreateCollection(alice, content.CollectionInput{Name: "Sales"})
	mustNoErr(t, err)
	child, err := e.svc.CreateCollection(alice, content.CollectionInput{Name: "EMEA", ParentID: &root.ID})
	mustNoErr(t, err)
	if _, err := e.svc.CreateCollection(alice, content.CollectionInput{Name: "sales"}); !errors.Is(err, content.ErrConflict) {
		t.Fatalf("duplicate sibling name: got %v, want ErrConflict", err)
	}
	q, err := e.svc.CreateItem(alice, content.KindQuestion, &child.ID, content.ItemInput{Name: "Revenue", Definition: question("select 1")})
	mustNoErr(t, err)

	// Bob sees nothing until granted.
	if cols, err := e.svc.ListCollections(bob); err != nil || len(cols) != 0 {
		t.Fatalf("bob sees %d collections (err %v), want 0", len(cols), err)
	}
	if _, err := e.svc.GetItem(bob, content.KindQuestion, q.ID); !errors.Is(err, content.ErrNotFound) {
		t.Fatalf("bob GetItem: got %v, want ErrNotFound", err)
	}
	if _, err := e.svc.CreateCollection(bob, content.CollectionInput{Name: "x", ParentID: &root.ID}); !errors.Is(err, content.ErrNotFound) {
		t.Fatalf("bob create below hidden collection: got %v, want ErrNotFound", err)
	}

	// A view grant on the parent reaches the child and the question.
	mustNoErr(t, e.svc.SetCollectionAccess(alice, root.ID, authz.UserPrincipal(bobID), authz.LevelView))
	cols, err := e.svc.ListCollections(bob)
	mustNoErr(t, err)
	if len(cols) != 2 {
		t.Fatalf("bob sees %d collections, want 2", len(cols))
	}
	got, err := e.svc.GetItem(bob, content.KindQuestion, q.ID)
	mustNoErr(t, err)
	if got.Name != "Revenue" {
		t.Fatalf("got %q", got.Name)
	}
	items, err := e.svc.ListItems(bob, "", &child.ID)
	mustNoErr(t, err)
	if len(items) != 1 {
		t.Fatalf("bob lists %d items, want 1", len(items))
	}
	// View is not edit: denied (not hidden).
	_, err = e.svc.UpdateItem(bob, content.KindQuestion, q.ID, 1, content.ItemInput{Name: "Hacked", Definition: question("select 2")})
	if !errors.Is(err, authz.ErrDenied) {
		t.Fatalf("bob update: got %v, want ErrDenied", err)
	}
	if err := e.svc.DeleteCollection(bob, child.ID); !errors.Is(err, authz.ErrDenied) {
		t.Fatalf("bob delete collection: got %v, want ErrDenied", err)
	}
	// Edit on the parent allows saving, and the detail hides nothing visible.
	mustNoErr(t, e.svc.SetCollectionAccess(alice, root.ID, authz.UserPrincipal(bobID), authz.LevelEdit))
	_, err = e.svc.UpdateItem(bob, content.KindQuestion, q.ID, 1, content.ItemInput{Name: "Revenue 2", Definition: question("select 2")})
	mustNoErr(t, err)

	// Revoking removes access again.
	mustNoErr(t, e.svc.SetCollectionAccess(alice, root.ID, authz.UserPrincipal(bobID), authz.LevelNone))
	if _, err := e.svc.GetItem(bob, content.KindQuestion, q.ID); !errors.Is(err, content.ErrNotFound) {
		t.Fatalf("after revoke: got %v, want ErrNotFound", err)
	}

	// Collections cannot move into themselves; non-empty ones cannot be deleted.
	if _, err := e.svc.UpdateCollection(alice, root.ID, content.CollectionInput{Name: "Sales", ParentID: &child.ID}); !errors.Is(err, content.ErrInvalid) {
		t.Fatalf("cycle: got %v, want ErrInvalid", err)
	}
	if err := e.svc.DeleteCollection(alice, root.ID); !errors.Is(err, content.ErrConflict) {
		t.Fatalf("delete non-empty: got %v, want ErrConflict", err)
	}
	for _, a := range []string{"collection.create", "content.create", "content.update"} {
		if !e.rec.has(a) {
			t.Errorf("audit event %q not recorded", a)
		}
	}
}

func TestIntegrationRootItemsArePrivate(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	_, alice := e.user(t, authz.RoleAnalyst)
	_, bob := e.user(t, authz.RoleAnalyst)
	_, admin := e.user(t, authz.RoleAdmin)

	q, err := e.svc.CreateItem(alice, content.KindQuestion, nil, content.ItemInput{Name: "Mine", Definition: question("select 1")})
	mustNoErr(t, err)
	if _, err := e.svc.GetItem(bob, content.KindQuestion, q.ID); !errors.Is(err, content.ErrNotFound) {
		t.Fatalf("bob: got %v, want ErrNotFound", err)
	}
	if items, err := e.svc.ListItems(bob, "", nil); err != nil || len(items) != 0 {
		t.Fatalf("bob root list: %d items, err %v", len(items), err)
	}
	if items, err := e.svc.ListItems(alice, "", nil); err != nil || len(items) != 1 {
		t.Fatalf("alice root list: %d items, err %v", len(items), err)
	}
	if _, err := e.svc.GetItem(admin, content.KindQuestion, q.ID); err != nil {
		t.Fatalf("admin: %v", err)
	}
}

func TestIntegrationVersions(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	_, alice := e.user(t, authz.RoleAnalyst)
	col, err := e.svc.CreateCollection(alice, content.CollectionInput{Name: "C"})
	mustNoErr(t, err)
	q, err := e.svc.CreateItem(alice, content.KindQuestion, &col.ID, content.ItemInput{Name: "v1", Definition: question("select 1"), Comment: "first"})
	mustNoErr(t, err)

	// Saving the same content creates no version.
	same, err := e.svc.UpdateItem(alice, content.KindQuestion, q.ID, 1, content.ItemInput{Name: "v1", Definition: q.Definition})
	mustNoErr(t, err)
	if same.Version != 1 {
		t.Fatalf("no-op save made version %d", same.Version)
	}
	v2, err := e.svc.UpdateItem(alice, content.KindQuestion, q.ID, 1, content.ItemInput{Name: "v2", Description: "d", Definition: question("select 2"), Comment: "second"})
	mustNoErr(t, err)
	if v2.Version != 2 {
		t.Fatalf("version %d, want 2", v2.Version)
	}
	// Stale base version conflicts.
	if _, err := e.svc.UpdateItem(alice, content.KindQuestion, q.ID, 1, content.ItemInput{Name: "late", Definition: question("select 3")}); !errors.Is(err, content.ErrConflict) {
		t.Fatalf("stale update: got %v, want ErrConflict", err)
	}

	list, err := e.svc.ListVersions(alice, content.KindQuestion, q.ID)
	mustNoErr(t, err)
	if len(list) != 2 || list[0].Version != 2 || list[1].Comment != "first" {
		t.Fatalf("history: %+v", list)
	}
	changes, err := e.svc.DiffVersions(alice, content.KindQuestion, q.ID, 1, 2)
	mustNoErr(t, err)
	paths := map[string]bool{}
	for _, c := range changes {
		paths[c.Path] = true
	}
	for _, want := range []string{"name", "description", "definition.sql"} {
		if !paths[want] {
			t.Errorf("diff misses %q: %v", want, paths)
		}
	}

	restored, err := e.svc.RestoreVersion(alice, content.KindQuestion, q.ID, 1, 2)
	mustNoErr(t, err)
	if restored.Version != 3 || restored.Name != "v1" {
		t.Fatalf("restored: version %d name %q", restored.Version, restored.Name)
	}
	v3, err := e.svc.GetVersion(alice, content.KindQuestion, q.ID, 3)
	mustNoErr(t, err)
	if v3.RestoredFrom == nil || *v3.RestoredFrom != 1 {
		t.Fatalf("restoredFrom: %v", v3.RestoredFrom)
	}
	if _, err := e.svc.GetVersion(alice, content.KindQuestion, q.ID, 9); !errors.Is(err, content.ErrNotFound) {
		t.Fatalf("missing version: got %v", err)
	}

	// Move, then delete with history.
	other, err := e.svc.CreateCollection(alice, content.CollectionInput{Name: "Other"})
	mustNoErr(t, err)
	moved, err := e.svc.MoveItem(alice, content.KindQuestion, q.ID, &other.ID)
	mustNoErr(t, err)
	if moved.CollectionID == nil || *moved.CollectionID != other.ID || moved.Version != 3 {
		t.Fatalf("move changed version or target: %+v", moved)
	}
	mustNoErr(t, e.svc.DeleteItem(alice, content.KindQuestion, q.ID))
	if _, err := e.svc.GetItem(alice, content.KindQuestion, q.ID); !errors.Is(err, content.ErrNotFound) {
		t.Fatalf("after delete: got %v", err)
	}
	for _, a := range []string{"content.restore", "content.move", "content.delete"} {
		if !e.rec.has(a) {
			t.Errorf("audit event %q not recorded", a)
		}
	}
}

func TestIntegrationValidation(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	_, alice := e.user(t, authz.RoleAnalyst)
	for name, in := range map[string]content.ItemInput{
		"empty name":      {Name: " ", Definition: question("select 1")},
		"not an object":   {Name: "x", Definition: json.RawMessage(`[1]`)},
		"unknown kind":    {Name: "x", Definition: json.RawMessage(`{"kind":"pivot"}`)},
		"sql without sql": {Name: "x", Definition: json.RawMessage(`{"kind":"sql","dataSourceId":"a"}`)},
	} {
		if _, err := e.svc.CreateItem(alice, content.KindQuestion, nil, in); !errors.Is(err, content.ErrInvalid) {
			t.Errorf("%s: got %v, want ErrInvalid", name, err)
		}
	}
	if _, err := e.svc.CreateItem(alice, "widget", nil, content.ItemInput{Name: "x", Definition: question("s")}); !errors.Is(err, content.ErrInvalid) {
		t.Errorf("unknown content kind: got %v", err)
	}
}
