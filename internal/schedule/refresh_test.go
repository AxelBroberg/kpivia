// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package schedule_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/AxelBroberg/kpivia/internal/authz"
	"github.com/AxelBroberg/kpivia/internal/schedule"
)

func TestIntegrationCacheWarmAsEachUser(t *testing.T) {
	t.Parallel()
	e := newEnv(t, options{})
	aliceID, _, alice := e.user(t, authz.RoleAnalyst)
	bobID, _, _ := e.user(t, authz.RoleAnalyst) // no access to the question
	_, _, admin := e.user(t, authz.RoleAdmin)
	q := e.question(alice, t)
	if err := e.az.Grant(alice, authz.Resource{Type: "question", ID: q.ID}, authz.UserPrincipal(adminID(admin, t)), authz.LevelView); err != nil {
		t.Fatal(err)
	}
	in := schedule.RefreshInput{Name: "Warm revenue", Kind: schedule.RefreshCacheWarm, TargetID: q.ID, Cron: "*/30 * * * *",
		Timezone: "UTC", Enabled: true, WarmUserIDs: []uuid.UUID{aliceID, bobID}, CacheTTLMinutes: 60}
	if _, err := e.svc.CreateRefresh(alice, in); !errors.Is(err, authz.ErrDenied) {
		t.Fatalf("analyst create refresh: %v", err)
	}
	j, err := e.svc.CreateRefresh(admin, in)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.svc.ExecuteRefresh(t.Context(), j.ID); err != nil {
		t.Fatal(err)
	}
	// Only alice may see the question: the cache is warmed for her alone.
	if len(e.runner.warmed) != 1 || e.runner.warmed[0] != aliceID {
		t.Errorf("warmed for %v, want only alice", e.runner.warmed)
	}
	got, _ := e.svc.GetRefresh(admin, j.ID)
	if got.LastStatus != "ok" || !strings.Contains(got.LastDetail, "warmed=1 skipped=1") {
		t.Errorf("status %q detail %q", got.LastStatus, got.LastDetail)
	}
	if !e.rec.has("refresh.create") || !e.rec.has("refresh.complete") {
		t.Errorf("audit = %v", e.rec.actions)
	}
	// Tick enqueues it when due.
	e.now = got.NextRunAt.Add(time.Second)
	if n, err := e.svc.TickRefresh(t.Context()); err != nil || n != 1 {
		t.Fatalf("tick = %d, %v", n, err)
	}
}

func TestIntegrationMaterialise(t *testing.T) {
	t.Parallel()
	e := newEnv(t, options{})
	_, _, admin := e.user(t, authz.RoleAdmin)
	adm := adminID(admin, t)
	q := e.question(admin, t)
	src := uuid.Must(uuid.NewV7())
	if _, err := e.db.Pool.Exec(t.Context(), `INSERT INTO data_sources (id, name, kind) VALUES ($1, 'Uploads', 'uploads')`, src); err != nil {
		t.Fatal(err)
	}
	bad := schedule.RefreshInput{Name: "m", Kind: schedule.RefreshMaterialise, TargetID: q.ID, Cron: "0 3 * * *", Timezone: "UTC", Enabled: true,
		DestSourceID: &src, DestTable: "Bad Name"}
	if _, err := e.svc.CreateRefresh(admin, bad); !errors.Is(err, schedule.ErrInvalid) {
		t.Errorf("bad table name: %v", err)
	}
	bad.DestTable = "revenue_daily"
	bad.RetentionDays = 30
	j, err := e.svc.CreateRefresh(admin, bad)
	if err != nil {
		t.Fatal(err)
	}
	e.runner.value = 42
	if err := e.svc.ExecuteRefresh(t.Context(), j.ID); err != nil {
		t.Fatal(err)
	}
	if len(e.mat.calls) != 1 || e.mat.calls[0] != "revenue_daily" || e.mat.as != adm {
		t.Errorf("materialise calls = %v as %v", e.mat.calls, e.mat.as)
	}
	if string(e.mat.data) != "n\n42\n" {
		t.Errorf("csv = %q", e.mat.data)
	}
	got, _ := e.svc.GetRefresh(admin, j.ID)
	if got.LastStatus != "ok" || got.LastRows == nil || *got.LastRows != 1 {
		t.Errorf("status %q rows %v", got.LastStatus, got.LastRows)
	}
	if err := e.svc.DeleteRefresh(admin, j.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.GetRefresh(admin, j.ID); !errors.Is(err, schedule.ErrNotFound) {
		t.Errorf("get after delete: %v", err)
	}
}
