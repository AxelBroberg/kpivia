// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package seats_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/AxelBroberg/kpivia/internal/audit"
	"github.com/AxelBroberg/kpivia/internal/auth"
	"github.com/AxelBroberg/kpivia/internal/platform/license"
	"github.com/AxelBroberg/kpivia/internal/seats"
	"github.com/AxelBroberg/kpivia/internal/testutil/pgtest"
)

func TestMain(m *testing.M) { pgtest.Main(m) }

var now = time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)

type recorder struct {
	mu     sync.Mutex
	events []audit.Event
}

func (r *recorder) RecordTx(_ context.Context, _ pgx.Tx, e audit.Event) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.events = append(r.events, e)
	return e.Validate()
}

func (r *recorder) actions() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []string
	for _, e := range r.events {
		out = append(out, e.Action)
	}
	return out
}

type clock struct{ t time.Time }

func (c *clock) now() time.Time { return c.t }

func licensed(t *testing.T, seats, viewers int, c *clock) (*license.Manager, string) {
	t.Helper()
	pub, priv, err := license.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	tok, err := license.Sign(priv, "k1", license.Claims{
		ID: "lic-1", Company: "Acme AB", Plan: license.PlanBusiness, Seats: seats, ViewerSeats: viewers,
		NotBefore: now.Add(-time.Hour).Unix(), Expires: now.Add(365 * 24 * time.Hour).Unix(),
	})
	if err != nil {
		t.Fatal(err)
	}
	return license.NewManager(tok, license.Keyring{"k1": pub}, "", c.now), tok
}

func addUser(t *testing.T, db *pgtest.DB, role string, lastLogin time.Time) uuid.UUID {
	t.Helper()
	id := db.NewUser(t)
	if _, err := db.Pool.Exec(t.Context(), `UPDATE users SET last_login_at = $2, created_at = $2 WHERE id = $1`, id, lastLogin); err != nil {
		t.Fatal(err)
	}
	if role != "" {
		if _, err := db.Pool.Exec(t.Context(),
			`INSERT INTO role_assignments (role_id, principal_type, principal_id) SELECT id, 'user', $2 FROM roles WHERE key = $1`, role, id); err != nil {
			t.Fatal(err)
		}
	}
	return id
}

func guard(t *testing.T, svc *seats.Service, db *pgtest.DB) error {
	t.Helper()
	tx, err := db.Pool.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(t.Context()) }()
	return svc.Guard(t.Context(), tx)
}

func TestSeatMetering(t *testing.T) {
	pgtest.Skip(t)
	db := pgtest.New(t)
	c := &clock{t: now}
	lic, token := licensed(t, 2, 1, c)
	rec := &recorder{}
	svc := seats.New(seats.Deps{DB: db.Pool, License: lic, Audit: rec, Now: c.now,
		InstanceID: func(context.Context) string { return "inst-1" }})
	ctx := t.Context()
	recent := now.Add(-24 * time.Hour)

	addUser(t, db, "analyst", recent)
	addUser(t, db, "viewer", recent)
	noRole := addUser(t, db, "", recent)               // no role counts as a viewer
	addUser(t, db, "admin", now.Add(-45*24*time.Hour)) // inactive for more than 30 days
	disabled := addUser(t, db, "admin", recent)
	if _, err := db.Pool.Exec(ctx, `UPDATE users SET status = 'disabled' WHERE id = $1`, disabled); err != nil {
		t.Fatal(err)
	}
	// A group role counts as well.
	grp := uuid.Must(uuid.NewV7())
	member := addUser(t, db, "", recent)
	for _, q := range []string{
		`INSERT INTO groups (id, name) VALUES ($1, 'Editors')`,
	} {
		if _, err := db.Pool.Exec(ctx, q, grp); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Pool.Exec(ctx, `INSERT INTO group_members (group_id, user_id) VALUES ($1, $2)`, grp, member); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Pool.Exec(ctx, `INSERT INTO role_assignments (role_id, principal_type, principal_id) SELECT id, 'group', $1 FROM roles WHERE key = 'editor'`, grp); err != nil {
		t.Fatal(err)
	}

	u, err := svc.Refresh(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if u.Named != 2 || u.Viewers != 2 || u.NamedLimit != 2 || u.ViewerLimit != 1 {
		t.Fatalf("usage = %+v", u)
	}
	// Named is at its limit, viewers are over theirs: over, courtesy window starts.
	if !u.Enforced || !u.AtLimit || !u.OverLimit || u.Blocking || u.OverSince.IsZero() {
		t.Fatalf("expected an overage inside the courtesy window: %+v", u)
	}
	if got := rec.actions(); len(got) != 1 || got[0] != "license.seat_overage" {
		t.Fatalf("audit = %v", got)
	}
	// Refreshing again does not record a second event.
	if _, err := svc.Refresh(ctx); err != nil {
		t.Fatal(err)
	}
	if got := rec.actions(); len(got) != 1 {
		t.Fatalf("audit = %v", got)
	}

	// Inside the courtesy window new people can be activated.
	if err := guard(t, svc, db); err != nil {
		t.Fatalf("guard inside the courtesy window: %v", err)
	}
	// After it they cannot, and everybody already active is untouched.
	c.t = now.Add(seats.Courtesy + time.Hour)
	err = guard(t, svc, db)
	if !errors.Is(err, auth.ErrSeatLimit) {
		t.Fatalf("guard after the courtesy window = %v, want ErrSeatLimit", err)
	}
	u, err = svc.Usage(ctx)
	if err != nil || !u.Blocking {
		t.Fatalf("usage = %+v, %v", u, err)
	}
	var active int
	if err := db.Pool.QueryRow(ctx, `SELECT count(*) FROM users WHERE status = 'active'`).Scan(&active); err != nil || active != 5 {
		t.Fatalf("active users = %d, %v: metering must never change them", active, err)
	}

	// Back within the seats: the window is cleared and activation works again.
	if _, err := db.Pool.Exec(ctx, `UPDATE users SET status = 'disabled' WHERE id = $1`, noRole); err != nil {
		t.Fatal(err)
	}
	u, err = svc.Refresh(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if u.OverLimit || u.Blocking {
		t.Fatalf("usage = %+v", u)
	}
	if err := guard(t, svc, db); err != nil {
		t.Fatalf("guard within the seats: %v", err)
	}
	if got := rec.actions(); got[len(got)-1] != "license.seat_overage.resolved" {
		t.Fatalf("audit = %v", got)
	}

	// The signed report holds counts only and verifies with the license key.
	rep, err := svc.Report(ctx)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := base64.RawURLEncoding.DecodeString(rep.Payload)
	if err != nil {
		t.Fatal(err)
	}
	if !license.VerifyReport(token, raw, rep.Signature) {
		t.Fatal("report signature does not verify")
	}
	var r seats.Report
	if err := json.Unmarshal(raw, &r); err != nil {
		t.Fatal(err)
	}
	if r.LicenseID != "lic-1" || r.InstanceID != "inst-1" || r.NamedLimit != 2 || r.WindowDays != 30 {
		t.Fatalf("report = %+v", r)
	}
}

func TestNoLimitsNoBlocking(t *testing.T) {
	pgtest.Skip(t)
	db := pgtest.New(t)
	c := &clock{t: now}
	rec := &recorder{}
	for name, lic := range map[string]*license.Manager{"community": license.NewManager("", nil, "", nil), "no limits": mustLicensed(t, c)} {
		svc := seats.New(seats.Deps{DB: db.Pool, License: lic, Audit: rec, Now: c.now})
		addUser(t, db, "admin", now)
		u, err := svc.Refresh(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		if u.Enforced || u.OverLimit || u.Blocking {
			t.Fatalf("%s: usage = %+v", name, u)
		}
		if err := guard(t, svc, db); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if _, err := svc.Report(t.Context()); name == "community" && !errors.Is(err, seats.ErrNoLicense) {
			t.Fatalf("report without a key = %v", err)
		}
	}
	if len(rec.actions()) != 0 {
		t.Fatalf("audit = %v", rec.actions())
	}
}

func mustLicensed(t *testing.T, c *clock) *license.Manager {
	m, _ := licensed(t, 0, 0, c)
	return m
}
