// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package privacy_test

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/AxelBroberg/kpivia/internal/audit"
	"github.com/AxelBroberg/kpivia/internal/privacy"
	"github.com/AxelBroberg/kpivia/internal/testutil/pgtest"
)

func TestMain(m *testing.M) { pgtest.Main(m) }

type fixture struct {
	db    *pgtest.DB
	svc   *privacy.Service
	store *audit.Store
	admin uuid.UUID
}

func setup(t *testing.T) *fixture {
	t.Helper()
	pgtest.Skip(t)
	db := pgtest.New(t)
	admin := db.NewUser(t)
	store := audit.NewStore(db.Pool)
	actor := func(context.Context) audit.Actor {
		return audit.Actor{Type: audit.ActorUser, ID: admin.String(), Name: "Admin"}
	}
	exec(t, db, `INSERT INTO role_assignments (role_id, principal_type, principal_id) SELECT id, 'user', $1 FROM roles WHERE key = 'admin'`, admin)
	return &fixture{db: db, svc: privacy.New(db.Pool, store, actor, privacy.WithInstanceName("Acme BI")), store: store, admin: admin}
}

func exec(t *testing.T, db *pgtest.DB, sql string, args ...any) {
	t.Helper()
	if _, err := db.Pool.Exec(t.Context(), sql, args...); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}

func count(t *testing.T, db *pgtest.DB, sql string, args ...any) int64 {
	t.Helper()
	var n int64
	if err := db.Pool.QueryRow(t.Context(), sql, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	return n
}

// person creates a user with data in most places Kpivia keeps some.
func (f *fixture) person(t *testing.T) (uuid.UUID, string) {
	t.Helper()
	id := f.db.NewUser(t)
	var email string
	if err := f.db.Pool.QueryRow(t.Context(), `SELECT email FROM users WHERE id = $1`, id).Scan(&email); err != nil {
		t.Fatal(err)
	}
	exec(t, f.db, `INSERT INTO sessions (id, token_hash, user_id, auth_method, authenticated_at, last_seen_at, expires_at, ip, user_agent)
VALUES ($1, $2, $3, 'password', now(), now(), now() + interval '1 day', '203.0.113.9', 'TestBrowser/1')`,
		uuid.Must(uuid.NewV7()), []byte(id.String()), id)
	exec(t, f.db, `INSERT INTO user_attributes (user_id, key, "values") VALUES ($1, 'region', '{emea}')`, id)
	grp := uuid.Must(uuid.NewV7())
	exec(t, f.db, `INSERT INTO groups (id, name) VALUES ($1, $2)`, grp, "Finance "+grp.String())
	exec(t, f.db, `INSERT INTO group_members (group_id, user_id) VALUES ($1, $2)`, grp, id)
	exec(t, f.db, `INSERT INTO role_assignments (role_id, principal_type, principal_id) SELECT id, 'user', $1 FROM roles WHERE key = 'viewer'`, id)
	exec(t, f.db, `INSERT INTO query_history (id, principal, sql_text, sql_hash, status, started_at)
VALUES ($1, $2, $3, 'h', 'success', now())`, uuid.Must(uuid.NewV7()), id.String(), "select * from t where name = 'Jane Doe'")
	exec(t, f.db, `INSERT INTO content_items (id, kind, name, definition, created_by, updated_by) VALUES ($1, 'dashboard', 'Sales', '{}', $2, $2)`,
		uuid.Must(uuid.NewV7()), id.String())
	// The person's audit events carry personal data.
	for _, action := range []string{"auth.login", "query.execute"} {
		if err := f.store.Record(t.Context(), audit.Event{
			Actor: audit.Actor{Type: audit.ActorUser, ID: id.String(), Name: email}, Action: action,
			Outcome: audit.Success, Client: audit.Client{IP: "203.0.113.9", UserAgent: "TestBrowser/1"},
		}); err != nil {
			t.Fatal(err)
		}
	}
	return id, email
}

func TestExportIncludesWhatIsHeldAndLeavesSecretsOut(t *testing.T) {
	f := setup(t)
	id, email := f.person(t)
	exp, err := f.svc.Export(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	if exp.Account["email"] != email {
		t.Errorf("account = %v", exp.Account)
	}
	for _, key := range []string{"password_hash", "passwordHash", "token_hash"} {
		if _, ok := exp.Account[key]; ok {
			t.Errorf("export contains %s", key)
		}
	}
	if len(exp.Sessions) != 1 || exp.Sessions[0]["ip"] != "203.0.113.9" {
		t.Errorf("sessions = %v", exp.Sessions)
	}
	if len(exp.Attributes) != 1 || len(exp.Groups) != 1 || len(exp.Roles) < 1 || len(exp.Content) != 1 || len(exp.Queries) != 1 {
		t.Errorf("attributes=%d groups=%d roles=%d content=%d queries=%d",
			len(exp.Attributes), len(exp.Groups), len(exp.Roles), len(exp.Content), len(exp.Queries))
	}
	if len(exp.Audit) != 2 || exp.Audit[0]["actorName"] != email || exp.Audit[0]["clientIp"] != "203.0.113.9" {
		t.Errorf("audit = %v", exp.Audit)
	}
	if n := count(t, f.db, `SELECT count(*) FROM audit_events WHERE action = 'privacy.export'`); n != 1 {
		t.Errorf("export audit events = %d, want 1", n)
	}
	if _, err := f.svc.Export(t.Context(), uuid.Must(uuid.NewV7())); !errors.Is(err, privacy.ErrNotFound) {
		t.Errorf("unknown user: %v", err)
	}
}

func TestEraseRemovesThePersonAndKeepsTheAuditChainValid(t *testing.T) {
	f := setup(t)
	id, email := f.person(t)
	other, otherEmail := f.person(t)
	_ = otherEmail

	if rep, err := audit.Verify(t.Context(), f.db.Pool); err != nil || !rep.OK() {
		t.Fatalf("chain before: %v %+v", err, rep)
	}
	if _, err := f.svc.Erase(t.Context(), id, "someone-else@example.test"); !errors.Is(err, privacy.ErrConfirmation) {
		t.Fatalf("wrong confirmation: %v", err)
	}
	res, err := f.svc.Erase(t.Context(), id, strings.ToUpper(email))
	if err != nil {
		t.Fatal(err)
	}
	if res.AuditEventsPseudonymised != 2 || res.QueriesDeleted != 1 {
		t.Errorf("result = %+v", res)
	}
	for table, where := range map[string]string{
		"users": "id", "sessions": "user_id", "user_attributes": "user_id", "group_members": "user_id",
	} {
		if n := count(t, f.db, `SELECT count(*) FROM `+table+` WHERE `+where+` = $1`, id); n != 0 {
			t.Errorf("%s still has %d rows", table, n)
		}
	}
	if n := count(t, f.db, `SELECT count(*) FROM role_assignments WHERE principal_id = $1`, id); n != 0 {
		t.Errorf("role assignments left: %d", n)
	}
	if n := count(t, f.db, `SELECT count(*) FROM query_history WHERE principal = $1`, id.String()); n != 0 {
		t.Errorf("query history left: %d", n)
	}
	// Personal data of the audit events is gone, the events are not.
	if n := count(t, f.db, `SELECT count(*) FROM audit_events WHERE actor_id = $1`, id.String()); n != 2 {
		t.Errorf("audit events = %d, want 2 kept", n)
	}
	if n := count(t, f.db, `SELECT count(*) FROM audit_event_personal p JOIN audit_events e ON e.seq = p.seq WHERE e.actor_id = $1`, id.String()); n != 0 {
		t.Errorf("personal audit rows left: %d", n)
	}
	// Acceptance criterion: erasure leaves the audit chain valid.
	rep, err := audit.Verify(t.Context(), f.db.Pool)
	if err != nil || !rep.OK() {
		t.Fatalf("chain after erasure: %v %+v", err, rep)
	}
	if rep.Pseudonymised < 2 {
		t.Errorf("verify reports %d pseudonymised events, want at least 2", rep.Pseudonymised)
	}
	// Other people and content authored by the erased person stay.
	if n := count(t, f.db, `SELECT count(*) FROM users WHERE id = $1`, other); n != 1 {
		t.Error("another user was affected")
	}
	if n := count(t, f.db, `SELECT count(*) FROM content_items WHERE created_by = $1`, id.String()); n != 1 {
		t.Error("authored content was removed")
	}
	if n := count(t, f.db, `SELECT count(*) FROM audit_events WHERE action = 'privacy.erase' AND target_id = $1`, id.String()); n != 1 {
		t.Errorf("erase audit events = %d, want 1", n)
	}
	if _, err := f.svc.Erase(t.Context(), id, email); !errors.Is(err, privacy.ErrNotFound) {
		t.Errorf("second erase: %v", err)
	}
}

func TestEraseRefusesSelfAndLastAdmin(t *testing.T) {
	f := setup(t)
	var adminEmail string
	if err := f.db.Pool.QueryRow(t.Context(), `SELECT email FROM users WHERE id = $1`, f.admin).Scan(&adminEmail); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Erase(t.Context(), f.admin, adminEmail); !errors.Is(err, privacy.ErrSelf) {
		t.Errorf("self: %v", err)
	}
	// A second administrator who is the only other one cannot be erased
	// when the caller is a different (non-admin) actor.
	second := f.db.NewUser(t)
	exec(t, f.db, `INSERT INTO role_assignments (role_id, principal_type, principal_id) SELECT id, 'user', $1 FROM roles WHERE key = 'admin'`, second)
	exec(t, f.db, `UPDATE users SET status = 'disabled' WHERE id = $1`, f.admin)
	var secondEmail string
	if err := f.db.Pool.QueryRow(t.Context(), `SELECT email FROM users WHERE id = $1`, second).Scan(&secondEmail); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Erase(t.Context(), second, secondEmail); !errors.Is(err, privacy.ErrLastAdmin) {
		t.Errorf("last admin: %v", err)
	}
}

func TestInventoryNamesRealTables(t *testing.T) {
	f := setup(t)
	f.person(t)
	inv, err := f.svc.Inventory(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(inv) != len(privacy.Categories()) {
		t.Fatalf("inventory = %d categories", len(inv))
	}
	var users int64
	for _, c := range inv {
		if c.Key == "account" {
			users = c.Records
		}
		for _, table := range c.Where {
			if n := count(t, f.db, `SELECT count(*) FROM information_schema.tables WHERE table_schema = current_schema() AND table_name = $1`, table); n != 1 {
				t.Errorf("category %s names table %q which does not exist", c.Key, table)
			}
		}
	}
	if users < 2 {
		t.Errorf("account records = %d", users)
	}
}

var todo = regexp.MustCompile(`TODO`)

func TestTemplates(t *testing.T) {
	f := setup(t)
	for _, kind := range []string{privacy.TemplateRoPA, privacy.TemplateDPIA} {
		doc, err := f.svc.Template(kind)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(doc, "# ") || !strings.Contains(doc, "Acme BI") || !strings.Contains(doc, "Audit log") || len(todo.FindAllString(doc, -1)) < 3 {
			t.Errorf("%s template looks wrong:\n%.400s", kind, doc)
		}
	}
	if _, err := f.svc.Template("nope"); err == nil {
		t.Error("unknown template accepted")
	}
}

func TestEraserRunsBeforeAccountDeletionAndFailureKeepsTheAccount(t *testing.T) {
	pgtest.Skip(t)
	db := pgtest.New(t)
	store := audit.NewStore(db.Pool)
	admin := db.NewUser(t)
	actor := func(context.Context) audit.Actor { return audit.Actor{Type: audit.ActorUser, ID: admin.String()} }
	var seen []uuid.UUID
	var failing bool
	svc := privacy.New(db.Pool, store, actor, privacy.WithEraser(privacy.Eraser{Name: "inputRows", Run: func(ctx context.Context, p uuid.UUID) (int64, error) {
		var n int64
		if err := db.Pool.QueryRow(ctx, `SELECT count(*) FROM users WHERE id = $1`, p).Scan(&n); err != nil || n != 1 {
			t.Errorf("account gone before the eraser ran: %v %d", err, n)
		}
		seen = append(seen, p)
		if failing {
			return 0, errors.New("boom")
		}
		return 3, nil
	}}))
	id := db.NewUser(t)
	var email string
	if err := db.Pool.QueryRow(t.Context(), `SELECT email FROM users WHERE id = $1`, id).Scan(&email); err != nil {
		t.Fatal(err)
	}
	// Refusals happen before any eraser runs.
	if _, err := svc.Erase(t.Context(), id, "wrong@example.test"); !errors.Is(err, privacy.ErrConfirmation) || len(seen) != 0 {
		t.Fatalf("confirmation: %v, erasers ran %d times", err, len(seen))
	}
	failing = true
	if _, err := svc.Erase(t.Context(), id, email); err == nil {
		t.Fatal("failing eraser did not fail the erasure")
	}
	if n := count(t, db, `SELECT count(*) FROM users WHERE id = $1`, id); n != 1 {
		t.Fatal("account deleted although an eraser failed")
	}
	failing = false
	res, err := svc.Erase(t.Context(), id, email)
	if err != nil || res.Others["inputRows"] != 3 {
		t.Fatalf("Erase = %+v, %v", res, err)
	}
	if n := count(t, db, `SELECT count(*) FROM audit_events WHERE action = 'privacy.erase' AND details::jsonb->>'inputRows' = '3'`); n != 1 {
		t.Errorf("audit event with the eraser's count: %d", n)
	}
}
