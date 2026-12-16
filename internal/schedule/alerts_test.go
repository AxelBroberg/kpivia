// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package schedule_test

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/AxelBroberg/kpivia/internal/authz"
	"github.com/AxelBroberg/kpivia/internal/content"
	"github.com/AxelBroberg/kpivia/internal/schedule"
)

func alertInput(q content.Item, cond string, rs ...schedule.RecipientInput) schedule.AlertInput {
	return schedule.AlertInput{Name: "Low revenue", TargetID: q.ID, Condition: json.RawMessage(cond), Cron: "*/15 * * * *",
		Timezone: "UTC", NotifyOnRecovery: true, Enabled: true, Recipients: rs}
}

const lowRevenue = `{"kind":"threshold","column":"n","aggregate":"first","op":"lt","value":100}`

func TestIntegrationAlertStateMachine(t *testing.T) {
	t.Parallel()
	e := newEnv(t, options{})
	aliceID, aliceEmail, alice := e.user(t, authz.RoleAnalyst)
	q := e.question(alice, t)
	a, err := e.svc.CreateAlert(alice, alertInput(q, lowRevenue, userR(aliceID)))
	if err != nil {
		t.Fatal(err)
	}
	eval := func(v int64, empty bool) {
		t.Helper()
		e.runner.mu.Lock()
		e.runner.value, e.runner.empty = v, empty
		e.runner.mu.Unlock()
		e.now = e.now.Add(15 * time.Minute)
		if err := e.svc.EvaluateAlert(t.Context(), a.ID); err != nil {
			t.Fatal(err)
		}
	}
	count := func() int { return len(e.deliv.to(aliceEmail)) }

	eval(500, false) // ok, nothing to say
	if count() != 0 {
		t.Fatalf("notice while ok")
	}
	eval(50, false) // ok -> firing: one notice
	if count() != 1 {
		t.Fatalf("notices = %d, want 1 on firing", count())
	}
	eval(40, false) // still firing: de-duplicated
	eval(30, false)
	if count() != 1 {
		t.Fatalf("notices = %d, want 1 (de-duplicated)", count())
	}
	eval(0, true) // firing -> no_data
	if count() != 2 {
		t.Fatalf("notices = %d, want 2 after no_data", count())
	}
	eval(500, false) // no_data -> ok: recovery
	if count() != 3 {
		t.Fatalf("notices = %d, want 3 after recovery", count())
	}

	// Snooze: the change is recorded, the notice held back and sent after
	// the snooze if the state still holds.
	until := e.now.Add(time.Hour)
	if _, err := e.svc.Snooze(alice, a.ID, &until); err != nil {
		t.Fatal(err)
	}
	eval(10, false)
	if count() != 3 {
		t.Fatalf("notice sent while snoozed")
	}
	e.now = e.now.Add(2 * time.Hour)
	eval(10, false)
	if count() != 4 {
		t.Fatalf("notices = %d, want 4 after snooze ended", count())
	}
	hist, err := e.svc.AlertHistory(alice, a.ID)
	if err != nil || len(hist) == 0 {
		t.Fatalf("history = %v, %v", hist, err)
	}
	if !hist[0].Own || hist[0].To != schedule.StateFiring {
		t.Errorf("latest event = %+v", hist[0])
	}
	if !e.rec.has("alert.notify") || !e.rec.has("alert.snooze") || !e.rec.has("alert.create") {
		t.Errorf("audit = %v", e.rec.actions)
	}
	got, _ := e.svc.GetAlert(alice, a.ID)
	if got.State != schedule.StateFiring {
		t.Errorf("own state = %q", got.State)
	}
}

func TestIntegrationAlertRepeat(t *testing.T) {
	t.Parallel()
	e := newEnv(t, options{})
	aliceID, aliceEmail, alice := e.user(t, authz.RoleAnalyst)
	q := e.question(alice, t)
	in := alertInput(q, lowRevenue, userR(aliceID))
	in.RepeatMinutes = 60
	a, err := e.svc.CreateAlert(alice, in)
	if err != nil {
		t.Fatal(err)
	}
	e.runner.value = 5
	for i := 0; i < 6; i++ { // 6 x 15 minutes
		e.now = e.now.Add(15 * time.Minute)
		if err := e.svc.EvaluateAlert(t.Context(), a.ID); err != nil {
			t.Fatal(err)
		}
	}
	// Firing at minute 15, repeated at minute 75 (60 minutes later).
	if n := len(e.deliv.to(aliceEmail)); n != 2 {
		t.Errorf("notices = %d, want 2", n)
	}
}

// The condition is data: only recipients who may see the question learn about it.
func TestIntegrationAlertPermissionSafety(t *testing.T) {
	t.Parallel()
	e := newEnv(t, options{})
	aliceID, aliceEmail, alice := e.user(t, authz.RoleAnalyst)
	bobID, bobEmail, _ := e.user(t, authz.RoleAnalyst) // no grant
	q := e.question(alice, t)
	e.runner.value = 5
	a, err := e.svc.CreateAlert(alice, alertInput(q, lowRevenue, userR(aliceID), userR(bobID), emailR("outsider@example.org")))
	if err != nil {
		t.Fatal(err)
	}
	if err := e.svc.EvaluateAlert(t.Context(), a.ID); err != nil {
		t.Fatal(err)
	}
	if len(e.deliv.to(aliceEmail)) != 1 {
		t.Error("alice not notified")
	}
	if len(e.deliv.to(bobEmail)) != 0 || len(e.deliv.to("outsider@example.org")) != 0 {
		t.Error("someone without access was notified")
	}
	for _, r := range e.runner.runs {
		if r != aliceID {
			t.Errorf("query ran as %v", r)
		}
	}
	// Bob cannot see or touch alice's alert.
	_, _, bobCtx := e.user(t, authz.RoleAnalyst)
	if _, err := e.svc.GetAlert(bobCtx, a.ID); !errors.Is(err, schedule.ErrNotFound) {
		t.Errorf("other user get: %v", err)
	}
	if _, err := e.svc.Snooze(bobCtx, a.ID, nil); !errors.Is(err, schedule.ErrNotFound) {
		t.Errorf("other user snooze: %v", err)
	}
	bad := alertInput(q, `{"kind":"threshold","column":"n"}`, userR(aliceID))
	if _, err := e.svc.CreateAlert(alice, bad); !errors.Is(err, schedule.ErrInvalid) {
		t.Errorf("bad condition: %v", err)
	}
}

func TestIntegrationAlertTick(t *testing.T) {
	t.Parallel()
	e := newEnv(t, options{})
	aliceID, _, alice := e.user(t, authz.RoleAnalyst)
	q := e.question(alice, t)
	a, err := e.svc.CreateAlert(alice, alertInput(q, lowRevenue, userR(aliceID)))
	if err != nil {
		t.Fatal(err)
	}
	e.now = a.NextRunAt.Add(time.Second)
	if n, err := e.svc.TickAlerts(t.Context()); err != nil || n != 1 {
		t.Fatalf("tick = %d, %v", n, err)
	}
	if n, _ := e.svc.TickAlerts(t.Context()); n != 0 {
		t.Errorf("second tick = %d", n)
	}
}
