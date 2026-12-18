// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package licenseadmin_test

import (
	"context"
	"crypto/ed25519"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/AxelBroberg/kpivia/internal/audit"
	"github.com/AxelBroberg/kpivia/internal/crypto"
	"github.com/AxelBroberg/kpivia/internal/licenseadmin"
	"github.com/AxelBroberg/kpivia/internal/platform/license"
	"github.com/AxelBroberg/kpivia/internal/testutil/pgtest"
)

func TestMain(m *testing.M) { pgtest.Main(m) }

var now = time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)

type clock struct{ t time.Time }

func (c *clock) now() time.Time { return c.t }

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

func (r *recorder) find(action string) []audit.Event {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []audit.Event
	for _, e := range r.events {
		if e.Action == action {
			out = append(out, e)
		}
	}
	return out
}

type env struct {
	db   *pgtest.DB
	pub  ed25519.PublicKey
	priv ed25519.PrivateKey
	clk  *clock
	rec  *recorder
	ciph *crypto.Service
}

func newEnv(t *testing.T) *env {
	t.Helper()
	pgtest.Skip(t)
	pub, priv, err := license.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	entry, err := crypto.GenerateKeyEntry("k1")
	if err != nil {
		t.Fatal(err)
	}
	ring, err := crypto.ParseKeyring(entry)
	if err != nil {
		t.Fatal(err)
	}
	return &env{db: pgtest.New(t), pub: pub, priv: priv, clk: &clock{t: now}, rec: &recorder{}, ciph: crypto.NewService(ring)}
}

func (e *env) key(t *testing.T, id string, expires time.Time) string {
	t.Helper()
	tok, err := license.Sign(e.priv, "k1", license.Claims{
		ID: id, Company: "Acme AB", Plan: license.PlanBusiness, Seats: 10, ViewerSeats: 5,
		NotBefore: now.Add(-time.Hour).Unix(), Expires: expires.Unix(),
	})
	if err != nil {
		t.Fatal(err)
	}
	return tok
}

// replica builds a service like one server process would.
func (e *env) replica(envManaged bool, token string, cipher licenseadmin.Cipher) *licenseadmin.Service {
	m := license.NewManager(token, license.Keyring{"k1": e.pub}, "inst-1", e.clk.now)
	return licenseadmin.New(licenseadmin.Deps{
		DB: e.db.Pool, License: m, Cipher: cipher, Audit: e.rec, EnvManaged: envManaged,
		InstanceID: func(context.Context) string { return "inst-1" }, Now: e.clk.now,
		Actor: func(context.Context) audit.Actor { return audit.Actor{Type: audit.ActorSystem} },
	})
}

func TestUploadReplaceRemove(t *testing.T) {
	e := newEnv(t)
	ctx := t.Context()
	a := e.replica(false, "", e.ciph)
	if v := a.View(ctx); v.Source != licenseadmin.SourceNone || !v.CanReplace || v.InstanceID != "inst-1" || v.Snapshot.Status != license.StatusCommunity {
		t.Fatalf("view = %+v", v)
	}

	// A bad key changes nothing and is audited as a failure, without the key.
	if _, err := a.Install(ctx, "not-a-key"); !errors.Is(err, license.ErrKeyRejected) {
		t.Fatalf("bad key: %v", err)
	}
	if got := e.rec.find("license.change"); len(got) != 1 || got[0].Outcome != audit.Failure || got[0].Details["reason"] != "malformed" {
		t.Fatalf("audit = %+v", got)
	}
	if a.View(ctx).Snapshot.Status != license.StatusCommunity {
		t.Fatal("a rejected key must not change the license")
	}

	first := e.key(t, "lic-1", now.Add(90*24*time.Hour))
	v, err := a.Install(ctx, "  "+first+"\n")
	if err != nil {
		t.Fatal(err)
	}
	if v.Source != licenseadmin.SourceUploaded || v.Snapshot.Plan != license.PlanBusiness || v.Snapshot.LicenseID != "lic-1" {
		t.Fatalf("view = %+v", v)
	}
	// Stored encrypted: the plaintext key is nowhere in the table.
	var raw []byte
	if err := e.db.Pool.QueryRow(ctx, `SELECT token FROM license_key`).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), first[:40]) {
		t.Fatal("the key is stored in plaintext")
	}

	// Replace.
	second := e.key(t, "lic-2", now.Add(365*24*time.Hour))
	if v, err = a.Install(ctx, second); err != nil || v.Snapshot.LicenseID != "lic-2" {
		t.Fatalf("replace: %+v, %v", v, err)
	}
	changes := e.rec.find("license.change")
	last := changes[len(changes)-1]
	if last.Outcome != audit.Success || last.Details["previous_license_id"] != "lic-1" || last.Target.ID != "lic-2" {
		t.Fatalf("audit = %+v", last)
	}
	for _, ev := range e.rec.events {
		for _, v := range ev.Details {
			if s, ok := v.(string); ok && (s == first || s == second) {
				t.Fatal("the key is in an audit event")
			}
		}
	}

	// Another replica, started later, loads the stored key; one that is
	// already running picks up the change on its next reload.
	b := e.replica(false, "", e.ciph)
	if err := b.Load(ctx); err != nil {
		t.Fatal(err)
	}
	if b.View(ctx).Snapshot.LicenseID != "lic-2" || b.View(ctx).Source != licenseadmin.SourceUploaded {
		t.Fatalf("replica view = %+v", b.View(ctx))
	}
	if _, err := a.Remove(ctx); err != nil {
		t.Fatal(err)
	}
	if got := e.rec.find("license.remove"); len(got) != 1 {
		t.Fatalf("audit = %+v", got)
	}
	if err := b.Load(ctx); err != nil {
		t.Fatal(err)
	}
	if b.View(ctx).Snapshot.Status != license.StatusCommunity || a.View(ctx).Source != licenseadmin.SourceNone {
		t.Fatalf("after remove: %+v / %+v", b.View(ctx), a.View(ctx))
	}
	if _, err := a.Remove(ctx); !errors.Is(err, licenseadmin.ErrNoUploadedKey) {
		t.Fatalf("second remove: %v", err)
	}
}

func TestEnvironmentAndEncryption(t *testing.T) {
	e := newEnv(t)
	ctx := t.Context()
	token := e.key(t, "lic-env", now.Add(90*24*time.Hour))
	managed := e.replica(true, token, e.ciph)
	if v := managed.View(ctx); v.Source != licenseadmin.SourceEnvironment || v.CanReplace || v.Snapshot.LicenseID != "lic-env" {
		t.Fatalf("view = %+v", v)
	}
	if _, err := managed.Install(ctx, e.key(t, "x", now.Add(24*time.Hour))); !errors.Is(err, licenseadmin.ErrManagedByEnvironment) {
		t.Fatalf("install: %v", err)
	}
	if _, err := managed.Remove(ctx); !errors.Is(err, licenseadmin.ErrManagedByEnvironment) {
		t.Fatalf("remove: %v", err)
	}
	if err := managed.Load(ctx); err != nil {
		t.Fatal(err)
	}
	if managed.View(ctx).Snapshot.LicenseID != "lic-env" {
		t.Fatal("Load must not replace an environment key")
	}

	plain := e.replica(false, "", nil)
	if _, err := plain.Install(ctx, token); !errors.Is(err, licenseadmin.ErrNoEncryption) {
		t.Fatalf("install without encryption: %v", err)
	}
}

func TestExpiryWarningsOnce(t *testing.T) {
	e := newEnv(t)
	ctx := t.Context()
	token := e.key(t, "lic-1", now.Add(40*24*time.Hour))
	a := e.replica(true, token, nil)

	check := func(want string) {
		t.Helper()
		got, err := a.CheckExpiry(ctx)
		if err != nil || got != want {
			t.Fatalf("stage = %q, %v; want %q", got, err, want)
		}
	}
	check("") // far off
	e.clk.t = now.Add(20 * 24 * time.Hour)
	check("expires_30d")
	check("expires_30d") // same stage: not recorded again
	e.clk.t = now.Add(35 * 24 * time.Hour)
	check("expires_7d")
	e.clk.t = now.Add(41 * 24 * time.Hour)
	check("expired")
	e.clk.t = now.Add(75 * 24 * time.Hour)
	check("grace_ended")

	var stages []string
	for _, ev := range e.rec.find("license.expiry_warning") {
		stages = append(stages, ev.Details["stage"].(string))
	}
	want := []string{"expires_30d", "expires_7d", "expired", "grace_ended"}
	if !slices.Equal(stages, want) {
		t.Fatalf("stages = %v, want %v", stages, want)
	}

	// A renewed license (same id, later expiry) warns afresh.
	renewed := e.replica(true, e.key(t, "lic-1", now.Add(78*24*time.Hour)), nil)
	if got, err := renewed.CheckExpiry(ctx); err != nil || got != "expires_7d" {
		t.Fatalf("renewed: %q, %v", got, err)
	}
	if n := len(e.rec.find("license.expiry_warning")); n != 5 {
		t.Fatalf("events = %d, want 5", n)
	}
	// Community never warns.
	if got, _ := e.replica(false, "", nil).CheckExpiry(ctx); got != "" {
		t.Fatalf("community stage = %q", got)
	}
}
