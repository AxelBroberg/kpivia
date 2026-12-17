// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package schedule_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/AxelBroberg/kpivia/internal/authz"
	"github.com/AxelBroberg/kpivia/internal/insight"
	"github.com/AxelBroberg/kpivia/internal/schedule"
)

// fakeDigests builds a canned digest and records who it was built for.
type fakeDigests struct {
	mu    sync.Mutex
	built []uuid.UUID
	freqs []insight.Frequency
	deny  map[uuid.UUID]bool
}

func (f *fakeDigests) Validate(_ context.Context, spec schedule.FollowSpec) error {
	if spec.Measure == "orders.nope" {
		return errors.Join(schedule.ErrInvalid, errors.New("unknown measure"))
	}
	return nil
}

func (f *fakeDigests) Build(ctx context.Context, spec schedule.FollowSpec, freq insight.Frequency, loc *time.Location, now time.Time) (*insight.Digest, error) {
	s, _ := subject(ctx)
	f.mu.Lock()
	defer f.mu.Unlock()
	f.built = append(f.built, s.UserID)
	f.freqs = append(f.freqs, freq)
	if f.deny[s.UserID] {
		return nil, authz.ErrDenied
	}
	v := 150.0
	d := &insight.Digest{Measure: spec.Measure, Label: "Revenue", Frequency: freq, Value: &v, Series: []float64{}, Drivers: []insight.DigestDriver{}}
	d.Current, d.Previous = freq.Periods(now, loc)
	return d, nil
}

func (f *fakeDigests) builtFor() []uuid.UUID {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]uuid.UUID(nil), f.built...)
}

func followInput(rs ...schedule.RecipientInput) schedule.FollowInput {
	return schedule.FollowInput{
		Name:       "Revenue",
		FollowSpec: schedule.FollowSpec{Measure: "orders.revenue", TimeDimension: "orders.created_at"},
		Frequency:  insight.Daily,
		Hour:       7,
		Timezone:   "UTC",
		Enabled:    true,
		Recipients: rs,
	}
}

func tokenIn(t *testing.T, text string) string {
	t.Helper()
	_, rest, ok := strings.Cut(text, "/digests/preferences#token=")
	if !ok {
		t.Fatalf("no preference link in %q", text)
	}
	tok, _, _ := strings.Cut(rest, "\n")
	return tok
}

// A digest is built once per recipient, as that recipient, and nobody gets
// numbers they cannot query themselves.
func TestIntegrationDigestNeverExceedsRecipientAccess(t *testing.T) {
	t.Parallel()
	e := newEnv(t, options{})
	aliceID, aliceEmail, alice := e.user(t, authz.RoleAnalyst)
	bobID, bobEmail, _ := e.user(t, authz.RoleAnalyst)      // policy denies the metric
	viewerID, viewerEmail, _ := e.user(t, authz.RoleViewer) // may not run semantic queries
	e.digests.deny[bobID] = true

	f, err := e.svc.CreateFollow(alice, followInput(userR(aliceID), userR(bobID), userR(viewerID), emailR("outsider@example.org")))
	if err != nil {
		t.Fatal(err)
	}
	if err := e.svc.ExecuteFollow(t.Context(), f.ID, e.now); err != nil {
		t.Fatal(err)
	}
	if got := e.deliv.to(aliceEmail); len(got) != 1 || !strings.Contains(got[0].msg.Text, "Value: 150") {
		t.Fatalf("alice: %+v", got)
	}
	if len(e.deliv.to(bobEmail)) != 0 || len(e.deliv.to(viewerEmail)) != 0 {
		t.Error("a recipient without access received a digest")
	}
	// The outsider has no account: a notice without numbers.
	out := e.deliv.to("outsider@example.org")
	if len(out) != 1 || strings.Contains(out[0].msg.Text, "Value: 150") || !strings.Contains(out[0].msg.Text, "no data") {
		t.Errorf("outsider: %+v", out)
	}
	// Built for alice and bob only: the viewer lacks query.builder and the
	// outsider has nobody to build as.
	built := e.digests.builtFor()
	if len(built) != 2 || built[0] == built[1] {
		t.Errorf("built for %v", built)
	}
	// Retrying the same run does not send again.
	if err := e.svc.ExecuteFollow(t.Context(), f.ID, e.now); err != nil {
		t.Fatal(err)
	}
	if len(e.deliv.to(aliceEmail)) != 1 || len(e.digests.builtFor()) != 2 {
		t.Error("retry re-sent or rebuilt")
	}
	if !e.rec.has("follow.create") || !e.rec.has("follow.send") {
		t.Errorf("audit actions: %v", e.rec.actions)
	}
}

// Every message carries working unsubscribe and frequency controls.
func TestIntegrationDigestPreferences(t *testing.T) {
	t.Parallel()
	e := newEnv(t, options{})
	aliceID, aliceEmail, alice := e.user(t, authz.RoleAnalyst)
	f, err := e.svc.CreateFollow(alice, followInput()) // personal: the caller alone
	if err != nil {
		t.Fatal(err)
	}
	if len(f.Recipients) != 1 || *f.Recipients[0].UserID != aliceID {
		t.Fatalf("recipients: %+v", f.Recipients)
	}
	mon := time.Date(2026, 12, 14, 7, 0, 0, 0, time.UTC) // a Monday
	tue := mon.AddDate(0, 0, 1)
	if err := e.svc.ExecuteFollow(t.Context(), f.ID, tue); err != nil {
		t.Fatal(err)
	}
	msgs := e.deliv.to(aliceEmail)
	if len(msgs) != 1 {
		t.Fatalf("messages: %d", len(msgs))
	}
	token := tokenIn(t, msgs[0].msg.Text)

	p, err := e.svc.GetPreferences(t.Context(), token)
	if err != nil || p.Frequency != insight.Daily || p.Unsubscribed || len(p.Allowed) != 3 {
		t.Fatalf("%+v %v", p, err)
	}
	// A bad token is the same error whatever is wrong with it.
	for _, bad := range []string{"", "x", token + "x", uuid.NewString() + ".abc", strings.Replace(token, ".", ".A", 1)} {
		if _, err := e.svc.GetPreferences(t.Context(), bad); !errors.Is(err, schedule.ErrBadToken) {
			t.Errorf("token %q: %v", bad, err)
		}
	}

	// Weekly: this daily follow now reaches alice on Mondays only, with a
	// digest for the week.
	if _, err := e.svc.SetPreferences(t.Context(), token, schedule.PreferenceChange{Frequency: insight.Weekly}); err != nil {
		t.Fatal(err)
	}
	e.digests.mu.Lock()
	e.digests.freqs = nil
	e.digests.mu.Unlock()
	if err := e.svc.ExecuteFollow(t.Context(), f.ID, tue.AddDate(0, 0, 1)); err != nil { // Wednesday
		t.Fatal(err)
	}
	if err := e.svc.ExecuteFollow(t.Context(), f.ID, mon.AddDate(0, 0, 7)); err != nil { // next Monday
		t.Fatal(err)
	}
	if got := e.deliv.to(aliceEmail); len(got) != 2 {
		t.Fatalf("messages after weekly: %d, want 2", len(got))
	}
	if len(e.digests.freqs) != 1 || e.digests.freqs[0] != insight.Weekly {
		t.Errorf("built with %v, want one weekly digest", e.digests.freqs)
	}
	// Choosing a frequency more often than the follow sends is refused.
	weeklyFollow := followInput()
	weeklyFollow.Frequency = insight.Weekly
	if _, err := e.svc.UpdateFollow(alice, f.ID, weeklyFollow); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.SetPreferences(t.Context(), token, schedule.PreferenceChange{Frequency: insight.Daily}); !errors.Is(err, schedule.ErrInvalid) {
		t.Errorf("daily on a weekly follow: %v", err)
	}

	// Unsubscribe stops everything, survives editing the follow, and can be
	// undone.
	if _, err := e.svc.SetPreferences(t.Context(), token, schedule.PreferenceChange{Unsubscribe: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.UpdateFollow(alice, f.ID, weeklyFollow); err != nil {
		t.Fatal(err)
	}
	before := len(e.deliv.to(aliceEmail))
	if err := e.svc.ExecuteFollow(t.Context(), f.ID, mon.AddDate(0, 0, 14)); err != nil {
		t.Fatal(err)
	}
	if len(e.deliv.to(aliceEmail)) != before {
		t.Error("sent to an unsubscribed recipient")
	}
	got, err := e.svc.GetFollow(alice, f.ID)
	if err != nil || !got.Recipients[0].Unsubscribed {
		t.Fatalf("unsubscribe lost on update: %+v %v", got.Recipients, err)
	}
	if _, err := e.svc.SetPreferences(t.Context(), token, schedule.PreferenceChange{Resubscribe: true}); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.ExecuteFollow(t.Context(), f.ID, mon.AddDate(0, 0, 21)); err != nil {
		t.Fatal(err)
	}
	if len(e.deliv.to(aliceEmail)) != before+1 {
		t.Error("resubscribed recipient got nothing")
	}
	if !e.rec.has("follow.preferences") {
		t.Error("preference changes are not audited")
	}
}

func TestIntegrationFollowRulesAndScheduling(t *testing.T) {
	t.Parallel()
	e := newEnv(t, options{})
	_, _, alice := e.user(t, authz.RoleAnalyst)
	_, _, bob := e.user(t, authz.RoleAnalyst)
	_, _, viewer := e.user(t, authz.RoleViewer)

	if _, err := e.svc.CreateFollow(viewer, followInput()); !errors.Is(err, authz.ErrDenied) {
		t.Errorf("viewer: %v", err)
	}
	bad := followInput()
	bad.Measure = "orders.nope"
	if _, err := e.svc.CreateFollow(alice, bad); !errors.Is(err, schedule.ErrInvalid) {
		t.Errorf("unknown measure: %v", err)
	}
	for name, mut := range map[string]func(*schedule.FollowInput){
		"frequency":   func(i *schedule.FollowInput) { i.Frequency = "hourly" },
		"hour":        func(i *schedule.FollowInput) { i.Hour = 24 },
		"zone":        func(i *schedule.FollowInput) { i.Timezone = "Mars/Olympus" },
		"name":        func(i *schedule.FollowInput) { i.Name = " " },
		"filters":     func(i *schedule.FollowInput) { i.Filters = []byte(`{"not":"a list"}`) },
		"sendAsOwner": func(i *schedule.FollowInput) { i.SendAsOwner = true }, // disabled on this server
	} {
		in := followInput()
		mut(&in)
		if _, err := e.svc.CreateFollow(alice, in); !errors.Is(err, schedule.ErrInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}

	f, err := e.svc.CreateFollow(alice, followInput())
	if err != nil {
		t.Fatal(err)
	}
	if f.NextRunAt == nil || f.NextRunAt.Hour() != 7 || !f.NextRunAt.After(e.now) {
		t.Fatalf("next run %v", f.NextRunAt)
	}
	// Only the owner (or an administrator) sees and changes it.
	if _, err := e.svc.GetFollow(bob, f.ID); !errors.Is(err, schedule.ErrNotFound) {
		t.Errorf("bob read alice's follow: %v", err)
	}
	if err := e.svc.DeleteFollow(bob, f.ID); !errors.Is(err, schedule.ErrNotFound) {
		t.Errorf("bob deleted alice's follow: %v", err)
	}
	if list, err := e.svc.ListFollows(bob, false); err != nil || len(list) != 0 {
		t.Errorf("bob's list: %v %v", list, err)
	}

	// The tick enqueues one send job for the due follow and moves it on.
	e.now = f.NextRunAt.Add(time.Minute)
	n, err := e.svc.TickFollows(t.Context())
	if err != nil || n != 1 || len(e.jobs.follows) != 1 || e.jobs.follows[0].FollowID != f.ID || !e.jobs.follows[0].ScheduledFor.Equal(*f.NextRunAt) {
		t.Fatalf("tick: %d %v %+v", n, err, e.jobs.follows)
	}
	again, _ := e.svc.GetFollow(alice, f.ID)
	if !again.NextRunAt.After(e.now) || again.LastRunAt == nil {
		t.Errorf("not advanced: %+v", again)
	}
	if n, _ := e.svc.TickFollows(t.Context()); n != 0 {
		t.Errorf("second tick enqueued %d", n)
	}

	if err := e.svc.DeleteFollow(alice, f.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.GetFollow(alice, f.ID); !errors.Is(err, schedule.ErrNotFound) {
		t.Errorf("after delete: %v", err)
	}
}
