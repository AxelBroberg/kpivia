// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package governance_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/AxelBroberg/kpivia/internal/audit"
	"github.com/AxelBroberg/kpivia/internal/governance"
	"github.com/AxelBroberg/kpivia/internal/testutil/pgtest"
)

func TestMain(m *testing.M) { pgtest.Main(m) }

type recorder struct{ events []audit.Event }

func (r *recorder) Record(_ context.Context, e audit.Event) error {
	r.events = append(r.events, e)
	return nil
}

func exec(t *testing.T, db *pgtest.DB, sql string, args ...any) {
	t.Helper()
	if _, err := db.Pool.Exec(t.Context(), sql, args...); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}

func TestAccessReview(t *testing.T) {
	pgtest.Skip(t)
	db := pgtest.New(t)
	now := time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)
	rec := &recorder{}
	svc := governance.New(db.Pool, rec, func(context.Context) audit.Actor { return audit.Actor{Type: audit.ActorSystem} },
		governance.WithClock(func() time.Time { return now }))

	admin := db.NewUser(t)    // admin, never signed in, no MFA
	viewer := db.NewUser(t)   // viewer through a group, signed in recently
	stale := db.NewUser(t)    // inactive
	disabled := db.NewUser(t) // disabled but still has a role
	bare := db.NewUser(t)     // no role at all
	exec(t, db, `UPDATE users SET last_login_at = $2 WHERE id = $1`, viewer, now.AddDate(0, 0, -1))
	exec(t, db, `UPDATE users SET last_login_at = $2 WHERE id = $1`, stale, now.AddDate(0, 0, -200))
	exec(t, db, `UPDATE users SET status = 'disabled', last_login_at = $2 WHERE id = $1`, disabled, now.AddDate(0, 0, -5))
	exec(t, db, `UPDATE users SET last_login_at = $2 WHERE id = $1`, bare, now)
	exec(t, db, `INSERT INTO role_assignments (role_id, principal_type, principal_id)
SELECT id, 'user', $1 FROM roles WHERE key = 'admin'`, admin)
	exec(t, db, `INSERT INTO role_assignments (role_id, principal_type, principal_id)
SELECT id, 'user', $1 FROM roles WHERE key = 'editor'`, disabled)
	exec(t, db, `INSERT INTO role_assignments (role_id, principal_type, principal_id)
SELECT id, 'user', $1 FROM roles WHERE key = 'viewer'`, stale)
	grp := uuid.Must(uuid.NewV7())
	exec(t, db, `INSERT INTO groups (id, name) VALUES ($1, 'Finance')`, grp)
	exec(t, db, `INSERT INTO group_members (group_id, user_id) VALUES ($1, $2)`, grp, viewer)
	exec(t, db, `INSERT INTO role_assignments (role_id, principal_type, principal_id)
SELECT id, 'group', $1 FROM roles WHERE key = 'viewer'`, grp)
	exec(t, db, `INSERT INTO resource_grants (resource_type, resource_id, principal_type, principal_id, level)
VALUES ('collection', $1, 'group', $2, 'view')`, uuid.Must(uuid.NewV7()), grp)

	rep, err := svc.AccessReview(t.Context(), 90)
	if err != nil {
		t.Fatal(err)
	}
	by := map[uuid.UUID]governance.AccessEntry{}
	for _, e := range rep.Entries {
		by[e.UserID] = e
	}
	want := map[uuid.UUID][]string{
		admin:    {governance.FlagNeverSignedIn, governance.FlagAdminWithoutMFA},
		viewer:   {},
		stale:    {governance.FlagInactive},
		disabled: {governance.FlagDisabledWithAccess},
		bare:     {governance.FlagNoRoles},
	}
	for id, flags := range want {
		got := strings.Join(by[id].Flags, ",")
		if got != strings.Join(flags, ",") {
			t.Errorf("user %s flags = %q, want %q", id, got, strings.Join(flags, ","))
		}
	}
	if v := by[viewer]; len(v.Groups) != 1 || v.Groups[0] != "Finance" || len(v.GroupRoles) != 1 || v.ResourceGrants != 1 {
		t.Errorf("viewer = %+v, want group Finance, one group role, one grant", v)
	}
	if rep.Flagged != 4 {
		t.Errorf("Flagged = %d, want 4", rep.Flagged)
	}

	// A confirmed second factor clears the admin warning.
	exec(t, db, `INSERT INTO user_totp (user_id, secret, confirmed_at) VALUES ($1, '\x00', now())`, admin)
	rep, err = svc.AccessReview(t.Context(), 90)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range rep.Entries {
		if e.UserID == admin && strings.Contains(strings.Join(e.Flags, ","), governance.FlagAdminWithoutMFA) {
			t.Errorf("admin with TOTP still flagged: %v", e.Flags)
		}
	}

	data, err := rep.CSV()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(data), "email,name,kind,status,last_sign_in,mfa,roles,groups,roles_via_groups,resource_grants,flags\n") {
		t.Errorf("CSV header: %q", strings.SplitN(string(data), "\n", 2)[0])
	}
	if err := svc.RecordExport(t.Context(), len(rep.Entries)); err != nil || len(rec.events) != 1 {
		t.Errorf("RecordExport: err=%v events=%d", err, len(rec.events))
	}
}

func TestCSVNeutralisesFormulas(t *testing.T) {
	rep := &governance.AccessReview{Entries: []governance.AccessEntry{{Email: "a@example.test", DisplayName: "=HYPERLINK(\"x\")"}}}
	data, err := rep.CSV()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), ",=HYPERLINK") || !strings.Contains(string(data), "'=HYPERLINK") {
		t.Errorf("formula not neutralised: %s", data)
	}
}

func TestUsage(t *testing.T) {
	pgtest.Skip(t)
	db := pgtest.New(t)
	now := time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)
	svc := governance.New(db.Pool, &recorder{}, func(context.Context) audit.Actor { return audit.Actor{} },
		governance.WithClock(func() time.Time { return now }))
	u1, u2 := db.NewUser(t), db.NewUser(t)
	exec(t, db, `UPDATE users SET last_login_at = $2 WHERE id = $1`, u1, now.AddDate(0, 0, -2))
	insert := func(principal string, status string, at time.Time) {
		exec(t, db, `INSERT INTO query_history (id, principal, sql_text, sql_hash, status, started_at)
VALUES ($1, $2, 'select 1', 'h', $3, $4)`, uuid.Must(uuid.NewV7()), principal, status, at)
	}
	insert(u1.String(), "success", now.AddDate(0, 0, -1))
	insert(u1.String(), "failure", now.AddDate(0, 0, -1))
	insert(u2.String(), "success", now)
	insert("anonymous", "success", now.AddDate(0, 0, -100)) // outside the period
	exec(t, db, `INSERT INTO content_items (id, kind, name, definition, updated_at) VALUES ($1, 'dashboard', 'Old', '{}', $2)`,
		uuid.Must(uuid.NewV7()), now.AddDate(0, 0, -400))
	exec(t, db, `INSERT INTO content_items (id, kind, name, definition, updated_at) VALUES ($1, 'dashboard', 'New', '{}', $2)`,
		uuid.Must(uuid.NewV7()), now)

	u, err := svc.Usage(t.Context(), 7, 180)
	if err != nil {
		t.Fatal(err)
	}
	if len(u.Daily) != 7 || u.TotalQueries != 3 || u.TotalFailures != 1 || u.DistinctQueriers != 2 {
		t.Errorf("daily=%d total=%d failures=%d queriers=%d", len(u.Daily), u.TotalQueries, u.TotalFailures, u.DistinctQueriers)
	}
	if last := u.Daily[6]; last.Queries != 1 || !last.Day.Equal(time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("last day = %+v", last)
	}
	if len(u.TopQueriers) != 2 || u.TopQueriers[0].Queries != 2 || u.TopQueriers[0].DisplayName == "" {
		t.Errorf("top queriers = %+v", u.TopQueriers)
	}
	if u.Users.ActiveInPeriod != 1 || u.Users.Active != 2 || u.Users.NeverSignedIn != 1 {
		t.Errorf("users = %+v", u.Users)
	}
	if u.StaleItemsTotal != 1 || len(u.StaleItems) != 1 || u.StaleItems[0].Name != "Old" || len(u.Content) != 1 || u.Content[0].Count != 2 {
		t.Errorf("stale=%+v content=%+v", u.StaleItems, u.Content)
	}
}
