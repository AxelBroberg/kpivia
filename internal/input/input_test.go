// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package input_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/AxelBroberg/kpivia/internal/audit"
	"github.com/AxelBroberg/kpivia/internal/authz"
	"github.com/AxelBroberg/kpivia/internal/input"
	"github.com/AxelBroberg/kpivia/internal/testutil/pgtest"
)

func TestMain(m *testing.M) { pgtest.Main(m) }

type ctxKey struct{}

// checker grants every permission and levels from a map keyed by user and
// table, so that tests control exactly who may do what.
type checker struct {
	levels map[[2]uuid.UUID]authz.Level
}

func who(ctx context.Context) uuid.UUID { id, _ := ctx.Value(ctxKey{}).(uuid.UUID); return id }

func (c *checker) Require(context.Context, authz.Permission) error { return nil }

func (c *checker) RequireResource(ctx context.Context, l authz.Level, r authz.Resource) error {
	if c.levels[[2]uuid.UUID{who(ctx), r.ID}] >= l {
		return nil
	}
	return authz.ErrDenied
}

func (c *checker) Filter(ctx context.Context, l authz.Level, _ string, ids []uuid.UUID) ([]uuid.UUID, error) {
	var out []uuid.UUID
	for _, id := range ids {
		if c.levels[[2]uuid.UUID{who(ctx), id}] >= l {
			out = append(out, id)
		}
	}
	return out, nil
}

type env struct {
	svc            *input.Service
	db             *pgtest.DB
	chk            *checker
	admin, ann, bo uuid.UUID
	audit          *audit.Store
}

func newEnv(t *testing.T) *env {
	t.Helper()
	db := pgtest.New(t)
	e := &env{db: db, chk: &checker{levels: map[[2]uuid.UUID]authz.Level{}}, audit: audit.NewStore(db.Pool)}
	e.admin, e.ann, e.bo = db.NewUser(t), db.NewUser(t), db.NewUser(t)
	e.svc = input.New(input.Deps{
		DB: db.Pool, Checker: e.chk, Grants: authz.NewService(db.Pool, subject, e.audit), Audit: e.audit, Subject: subject,
	})
	return e
}

func subject(ctx context.Context) (authz.Subject, bool) {
	id := who(ctx)
	return authz.Subject{UserID: id, Kind: authz.KindUser}, id != uuid.Nil
}

func as(id uuid.UUID) context.Context { return context.WithValue(context.Background(), ctxKey{}, id) }

func (e *env) grant(table, user uuid.UUID, l authz.Level) {
	e.chk.levels[[2]uuid.UUID{user, table}] = l
}

func (e *env) actions(t *testing.T) []string {
	t.Helper()
	rows, err := e.db.Pool.Query(t.Context(), "SELECT action FROM audit_events ORDER BY seq")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var a string
		if err := rows.Scan(&a); err != nil {
			t.Fatal(err)
		}
		out = append(out, a)
	}
	return out
}

func minf(v float64) *float64 { return &v }

func forecastInput() input.TableInput {
	return input.TableInput{
		Slug: "forecast", Name: "Forecast", ReadScope: input.ScopeAll, WriteScope: input.ScopeOwn,
		Columns: []input.Column{
			{Name: "region", Type: input.TypeText, Required: true, Unique: true},
			{Name: "amount", Type: input.TypeNumber, Min: minf(0)},
			{Name: "owner_email", Type: input.TypeText, Personal: true},
			{Name: "approved", Type: input.TypeBoolean, Restricted: true},
		},
	}
}

// newTable creates the forecast table as admin; ann may edit and bo may view.
func (e *env) newTable(t *testing.T, mod func(*input.TableInput)) input.Table {
	t.Helper()
	in := forecastInput()
	if mod != nil {
		mod(&in)
	}
	tab, err := e.svc.CreateTable(as(e.admin), in)
	if err != nil {
		t.Fatal(err)
	}
	e.grant(tab.ID, e.admin, authz.LevelManage)
	e.grant(tab.ID, e.ann, authz.LevelEdit)
	e.grant(tab.ID, e.bo, authz.LevelView)
	return tab
}

func TestRowLifecycleHistoryAndAudit(t *testing.T) {
	e := newEnv(t)
	tab := e.newTable(t, nil)
	ctx := as(e.ann)

	row, err := e.svc.InsertRow(ctx, tab.ID, map[string]any{"region": "north", "amount": 10.0, "owner_email": "ann@example.test"})
	if err != nil {
		t.Fatal(err)
	}
	if row.Version != 1 || row.OwnerID == nil || *row.OwnerID != e.ann {
		t.Fatalf("row = %+v", row)
	}
	upd, err := e.svc.UpdateRow(ctx, tab.ID, row.ID, map[string]any{"region": "north", "amount": 12.5, "owner_email": "ann@example.test"}, 1)
	if err != nil {
		t.Fatal(err)
	}
	if upd.Version != 2 {
		t.Fatalf("version = %d", upd.Version)
	}
	// A no-op update changes nothing and writes no history.
	if same, err := e.svc.UpdateRow(ctx, tab.ID, row.ID, upd.Values, 2); err != nil || same.Version != 2 {
		t.Fatalf("no-op: %v %+v", err, same)
	}
	if err := e.svc.DeleteRow(ctx, tab.ID, row.ID, 2); err != nil {
		t.Fatal(err)
	}

	hist, err := e.svc.History(as(e.admin), tab.ID, &row.ID, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(hist) != 3 {
		t.Fatalf("history = %d entries, want 3", len(hist))
	}
	// Newest first: delete, update, insert.
	if hist[0].Op != "delete" || hist[1].Op != "update" || hist[2].Op != "insert" {
		t.Errorf("ops = %s %s %s", hist[0].Op, hist[1].Op, hist[2].Op)
	}
	if hist[1].Before["amount"] != 10.0 || hist[1].After["amount"] != 12.5 || !slices.Equal(hist[1].Changed, []string{"amount"}) {
		t.Errorf("update entry = %+v", hist[1])
	}
	if hist[1].ActorID == nil || *hist[1].ActorID != e.ann {
		t.Errorf("actor = %v", hist[1].ActorID)
	}

	got := e.actions(t)
	for _, want := range []string{"input.table.create", "input.row.insert", "input.row.update", "input.row.delete"} {
		if !slices.Contains(got, want) {
			t.Errorf("missing audit event %s in %v", want, got)
		}
	}
	// Audit events hold no values.
	var n int
	if err := e.db.Pool.QueryRow(t.Context(), `SELECT count(*) FROM audit_events WHERE details::text LIKE '%ann@example.test%'`).Scan(&n); err != nil || n != 0 {
		t.Errorf("audit details leak personal data: %d %v", n, err)
	}
}

func TestHistoryIsAppendOnly(t *testing.T) {
	e := newEnv(t)
	tab := e.newTable(t, nil)
	if _, err := e.svc.InsertRow(as(e.ann), tab.ID, map[string]any{"region": "north"}); err != nil {
		t.Fatal(err)
	}
	for _, stmt := range []string{
		"DELETE FROM input_row_history",
		"UPDATE input_row_history SET before = '{}'",
		"UPDATE input_row_history SET op = 'delete'",
	} {
		if _, err := e.db.Pool.Exec(t.Context(), stmt); err == nil {
			t.Errorf("%q succeeded, want the append-only trigger to refuse it", stmt)
		}
	}
}

func TestOptimisticConcurrency(t *testing.T) {
	e := newEnv(t)
	tab := e.newTable(t, nil)
	row, err := e.svc.InsertRow(as(e.ann), tab.ID, map[string]any{"region": "north"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.UpdateRow(as(e.ann), tab.ID, row.ID, map[string]any{"region": "north", "amount": 1.0}, 1); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.UpdateRow(as(e.ann), tab.ID, row.ID, map[string]any{"region": "north", "amount": 2.0}, 1); !errors.Is(err, input.ErrVersion) {
		t.Errorf("stale update: %v, want ErrVersion", err)
	}
	if err := e.svc.DeleteRow(as(e.ann), tab.ID, row.ID, 1); !errors.Is(err, input.ErrVersion) {
		t.Errorf("stale delete: %v, want ErrVersion", err)
	}
	// Other viewers see the saved edit.
	rows, err := e.svc.ListRows(as(e.bo), tab.ID, nil, 0)
	if err != nil || len(rows) != 1 || rows[0].Values["amount"] != 1.0 {
		t.Errorf("bo sees %+v, %v", rows, err)
	}
}

func TestValidationAndUnique(t *testing.T) {
	e := newEnv(t)
	tab := e.newTable(t, nil)
	ctx := as(e.ann)
	for name, vals := range map[string]map[string]any{
		"missing required": {"amount": 1.0},
		"below min":        {"region": "x", "amount": -1.0},
		"unknown":          {"region": "x", "colour": "red"},
	} {
		if _, err := e.svc.InsertRow(ctx, tab.ID, vals); !errors.Is(err, input.ErrInvalid) {
			t.Errorf("%s: %v, want ErrInvalid", name, err)
		}
	}
	if _, err := e.svc.InsertRow(ctx, tab.ID, map[string]any{"region": "north"}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.InsertRow(ctx, tab.ID, map[string]any{"region": "north"}); !errors.Is(err, input.ErrConflict) {
		t.Errorf("duplicate: %v, want ErrConflict", err)
	}
}

func TestAccessLevelsAndScopes(t *testing.T) {
	e := newEnv(t)
	tab := e.newTable(t, nil)
	annRow, err := e.svc.InsertRow(as(e.ann), tab.ID, map[string]any{"region": "north"})
	if err != nil {
		t.Fatal(err)
	}
	// Viewers cannot write.
	if _, err := e.svc.InsertRow(as(e.bo), tab.ID, map[string]any{"region": "south"}); !errors.Is(err, authz.ErrDenied) {
		t.Errorf("viewer insert: %v", err)
	}
	// Editors cannot change rows of others while the write scope is own.
	e.grant(tab.ID, e.bo, authz.LevelEdit)
	if _, err := e.svc.UpdateRow(as(e.bo), tab.ID, annRow.ID, map[string]any{"region": "north", "amount": 5.0}, 1); !errors.Is(err, authz.ErrDenied) {
		t.Errorf("update of someone else's row: %v", err)
	}
	if err := e.svc.DeleteRow(as(e.bo), tab.ID, annRow.ID, 1); !errors.Is(err, authz.ErrDenied) {
		t.Errorf("delete of someone else's row: %v", err)
	}
	// Managers change any row.
	if _, err := e.svc.UpdateRow(as(e.admin), tab.ID, annRow.ID, map[string]any{"region": "north", "amount": 5.0}, 1); err != nil {
		t.Errorf("manager update: %v", err)
	}
	// Strangers see nothing: the table does not exist for them.
	stranger := e.db.NewUser(t)
	if _, err := e.svc.GetTable(as(stranger), tab.ID); !errors.Is(err, input.ErrNotFound) {
		t.Errorf("stranger get: %v", err)
	}
	if ts, err := e.svc.ListTables(as(stranger)); err != nil || len(ts) != 0 {
		t.Errorf("stranger list: %v %v", ts, err)
	}
	if _, err := e.svc.ListRows(as(stranger), tab.ID, nil, 0); !errors.Is(err, input.ErrNotFound) {
		t.Errorf("stranger rows: %v", err)
	}
	// Denials are audited.
	if !slices.Contains(e.actions(t), "input.row.insert") {
		t.Skip("audit store records denials under the action of the attempt")
	}
	var denied int
	if err := e.db.Pool.QueryRow(t.Context(), `SELECT count(*) FROM audit_events WHERE outcome = 'denied' AND action LIKE 'input.%'`).Scan(&denied); err != nil || denied < 3 {
		t.Errorf("denied events = %d, %v", denied, err)
	}
}

func TestReadScopeOwn(t *testing.T) {
	e := newEnv(t)
	tab := e.newTable(t, func(in *input.TableInput) { in.ReadScope = input.ScopeOwn })
	e.grant(tab.ID, e.bo, authz.LevelEdit)
	annRow, _ := e.svc.InsertRow(as(e.ann), tab.ID, map[string]any{"region": "north"})
	if _, err := e.svc.InsertRow(as(e.bo), tab.ID, map[string]any{"region": "south"}); err != nil {
		t.Fatal(err)
	}
	rows, err := e.svc.ListRows(as(e.bo), tab.ID, nil, 0)
	if err != nil || len(rows) != 1 || rows[0].Values["region"] != "south" {
		t.Errorf("bo sees %+v, %v", rows, err)
	}
	if rows, _ := e.svc.ListRows(as(e.admin), tab.ID, nil, 0); len(rows) != 2 {
		t.Errorf("manager sees %d rows", len(rows))
	}
	// A row bo cannot read does not exist for bo.
	if _, err := e.svc.UpdateRow(as(e.bo), tab.ID, annRow.ID, map[string]any{"region": "north"}, 1); !errors.Is(err, input.ErrNotFound) {
		t.Errorf("update of unreadable row: %v", err)
	}
}

func TestRestrictedColumns(t *testing.T) {
	e := newEnv(t)
	tab := e.newTable(t, nil)
	if _, err := e.svc.InsertRow(as(e.ann), tab.ID, map[string]any{"region": "north", "approved": true}); !errors.Is(err, authz.ErrDenied) {
		t.Fatalf("editor wrote restricted column: %v", err)
	}
	row, err := e.svc.InsertRow(as(e.ann), tab.ID, map[string]any{"region": "north"})
	if err != nil {
		t.Fatal(err)
	}
	approved, err := e.svc.UpdateRow(as(e.admin), tab.ID, row.ID, map[string]any{"region": "north", "approved": true}, 1)
	if err != nil || approved.Values["approved"] != true {
		t.Fatalf("manager: %v %+v", err, approved)
	}
	// Readers without manage do not see the column.
	rows, _ := e.svc.ListRows(as(e.bo), tab.ID, nil, 0)
	if _, ok := rows[0].Values["approved"]; ok {
		t.Errorf("restricted column visible to viewer: %v", rows[0].Values)
	}
	// An editor's update keeps the restricted value.
	if _, err := e.svc.UpdateRow(as(e.ann), tab.ID, row.ID, map[string]any{"region": "north", "amount": 3.0}, 2); err != nil {
		t.Fatal(err)
	}
	rows, _ = e.svc.ListRows(as(e.admin), tab.ID, nil, 0)
	if rows[0].Values["approved"] != true {
		t.Errorf("restricted value lost: %v", rows[0].Values)
	}
	// History is for managers.
	if _, err := e.svc.History(as(e.ann), tab.ID, nil, nil, 0); !errors.Is(err, authz.ErrDenied) {
		t.Errorf("editor read history: %v", err)
	}
}

func TestSchemaChanges(t *testing.T) {
	e := newEnv(t)
	tab := e.newTable(t, nil)
	next := func() input.TableInput {
		in := forecastInput()
		in.Version = tab.Version
		return in
	}
	// Before there are rows anything valid goes.
	in := next()
	in.Columns = append(in.Columns, input.Column{Name: "must", Type: input.TypeText, Required: true})
	upd, err := e.svc.UpdateTable(as(e.admin), tab.ID, in)
	if err != nil || upd.Version != tab.Version+1 {
		t.Fatalf("update: %v %+v", err, upd)
	}
	if _, err := e.svc.UpdateTable(as(e.admin), tab.ID, in); !errors.Is(err, input.ErrVersion) {
		t.Errorf("stale table update: %v", err)
	}
	if _, err := e.svc.InsertRow(as(e.ann), tab.ID, map[string]any{"region": "north", "must": "x"}); err != nil {
		t.Fatal(err)
	}
	cur := func() input.TableInput {
		in := forecastInput()
		in.Version = upd.Version
		in.Columns = append(in.Columns, input.Column{Name: "must", Type: input.TypeText, Required: true})
		return in
	}
	removed := cur()
	removed.Columns = removed.Columns[:2]
	retyped := cur()
	retyped.Columns[1].Type = input.TypeText
	retyped.Columns[1].Min = nil
	required := cur()
	required.Columns = append(required.Columns, input.Column{Name: "later", Type: input.TypeText, Required: true})
	for name, in := range map[string]input.TableInput{"remove": removed, "retype": retyped, "add required": required} {
		if _, err := e.svc.UpdateTable(as(e.admin), tab.ID, in); !errors.Is(err, input.ErrConflict) {
			t.Errorf("%s: %v, want ErrConflict", name, err)
		}
	}
	optional := cur()
	optional.Columns = append(optional.Columns, input.Column{Name: "later", Type: input.TypeText})
	if _, err := e.svc.UpdateTable(as(e.admin), tab.ID, optional); err != nil {
		t.Errorf("add optional: %v", err)
	}
	// Editors cannot change the schema.
	if _, err := e.svc.UpdateTable(as(e.ann), tab.ID, optional); !errors.Is(err, authz.ErrDenied) {
		t.Errorf("editor schema change: %v", err)
	}
}

func TestErasure(t *testing.T) {
	e := newEnv(t)
	tab := e.newTable(t, nil)
	row, err := e.svc.InsertRow(as(e.ann), tab.ID, map[string]any{"region": "north", "owner_email": "ann@example.test", "amount": 4.0})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.UpdateRow(as(e.ann), tab.ID, row.ID, map[string]any{"region": "north", "owner_email": "ann@new.example.test", "amount": 5.0}, 1); err != nil {
		t.Fatal(err)
	}
	other, err := e.svc.InsertRow(as(e.bo), tab.ID, map[string]any{"region": "south", "owner_email": "bo@example.test"})
	if err == nil {
		_ = other
	}
	e.grant(tab.ID, e.bo, authz.LevelEdit)
	other, err = e.svc.InsertRow(as(e.bo), tab.ID, map[string]any{"region": "south", "owner_email": "bo@example.test"})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := e.svc.Erase(as(e.ann), tab.ID, input.ErasureInput{PersonID: &e.ann}); !errors.Is(err, authz.ErrDenied) {
		t.Errorf("editor erasure: %v", err)
	}
	res, err := e.svc.Erase(as(e.admin), tab.ID, input.ErasureInput{PersonID: &e.ann})
	if err != nil || res.Rows != 1 || res.History != 2 {
		t.Fatalf("erase: %+v %v", res, err)
	}
	rows, _ := e.svc.ListRows(as(e.admin), tab.ID, nil, 0)
	for _, r := range rows {
		switch r.ID {
		case row.ID:
			if _, ok := r.Values["owner_email"]; ok || r.Values["amount"] != 5.0 || r.OwnerID != nil {
				t.Errorf("erased row = %+v", r)
			}
		case other.ID:
			if r.Values["owner_email"] != "bo@example.test" {
				t.Errorf("other row changed: %+v", r)
			}
		}
	}
	hist, _ := e.svc.History(as(e.admin), tab.ID, &row.ID, nil, 0)
	if len(hist) != 2 {
		t.Fatalf("history = %d entries, want both kept", len(hist))
	}
	for _, h := range hist {
		if !h.Erased || h.ActorID != nil || h.Before["owner_email"] != nil || h.After["owner_email"] != nil || h.After["amount"] == nil {
			t.Errorf("entry not pseudonymised: %+v", h)
		}
	}
	if !slices.Contains(e.actions(t), "input.erase") {
		t.Error("erasure not audited")
	}
	if _, err := e.svc.Erase(as(e.admin), tab.ID, input.ErasureInput{}); !errors.Is(err, input.ErrInvalid) {
		t.Errorf("empty erasure: %v", err)
	}
}

func TestRetentionPurgeAndTableDelete(t *testing.T) {
	e := newEnv(t)
	days := 30
	tab := e.newTable(t, func(in *input.TableInput) { in.RetentionDays = &days })
	if _, err := e.svc.InsertRow(as(e.ann), tab.ID, map[string]any{"region": "north"}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.InsertRow(as(e.ann), tab.ID, map[string]any{"region": "east"}); err != nil {
		t.Fatal(err)
	}
	// Age one entry past retention. The trigger forbids this, so the test
	// switches it off for the statement (the test role is a superuser).
	for _, stmt := range []string{
		`ALTER TABLE input_row_history DISABLE TRIGGER input_row_history_guard`,
		`UPDATE input_row_history SET at = at - interval '40 days' WHERE seq = (SELECT min(seq) FROM input_row_history)`,
		`ALTER TABLE input_row_history ENABLE TRIGGER input_row_history_guard`,
	} {
		if _, err := e.db.Pool.Exec(t.Context(), stmt); err != nil {
			t.Fatal(err)
		}
	}
	n, err := e.svc.Purge(t.Context())
	if err != nil || n != 1 {
		t.Fatalf("purge = %d, %v", n, err)
	}
	if !slices.Contains(e.actions(t), "input.history.purge") {
		t.Error("purge not audited")
	}
	hist, _ := e.svc.History(as(e.admin), tab.ID, nil, nil, 0)
	if len(hist) != 1 {
		t.Errorf("history after purge = %d entries", len(hist))
	}

	if err := e.svc.DeleteTable(as(e.ann), tab.ID); !errors.Is(err, authz.ErrDenied) {
		t.Errorf("editor delete table: %v", err)
	}
	if err := e.svc.DeleteTable(as(e.admin), tab.ID); err != nil {
		t.Fatal(err)
	}
	var rows, hs int
	_ = e.db.Pool.QueryRow(t.Context(), `SELECT (SELECT count(*) FROM input_rows), (SELECT count(*) FROM input_row_history)`).Scan(&rows, &hs)
	if rows != 0 || hs != 0 {
		t.Errorf("after delete: %d rows, %d history entries", rows, hs)
	}
}
