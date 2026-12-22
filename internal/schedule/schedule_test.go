// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package schedule_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/AxelBroberg/kpivia/internal/audit"
	"github.com/AxelBroberg/kpivia/internal/authz"
	"github.com/AxelBroberg/kpivia/internal/content"
	"github.com/AxelBroberg/kpivia/internal/crypto"
	"github.com/AxelBroberg/kpivia/internal/delivery"
	"github.com/AxelBroberg/kpivia/internal/query"
	"github.com/AxelBroberg/kpivia/internal/schedule"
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

type recorder struct {
	mu      sync.Mutex
	actions []string
}

func (r *recorder) Record(_ context.Context, e audit.Event) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.actions = append(r.actions, e.Action)
	return e.Validate()
}

func (r *recorder) RecordTx(ctx context.Context, _ pgx.Tx, e audit.Event) error {
	return r.Record(ctx, e)
}

func (r *recorder) has(a string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, x := range r.actions {
		if x == a {
			return true
		}
	}
	return false
}

// fakeRunner returns a one-row table and records who ran it.
type fakeRunner struct {
	mu     sync.Mutex
	runs   []uuid.UUID
	warmed []uuid.UUID
	// value is returned in column n; rows=0 returns an empty table.
	value int64
	empty bool
}

func (f *fakeRunner) Run(ctx context.Context, _ content.Item, _ int64) (*schedule.Table, error) {
	s, _ := subject(ctx)
	f.mu.Lock()
	f.runs = append(f.runs, s.UserID)
	f.mu.Unlock()
	f.mu.Lock()
	v, empty := f.value, f.empty
	f.mu.Unlock()
	if empty {
		return &schedule.Table{Columns: []query.Column{{Name: "n", Type: "integer"}}, Data: [][]any{{}}}, nil
	}
	if v == 0 {
		v = 1
	}
	return &schedule.Table{Columns: []query.Column{{Name: "n", Type: "integer"}}, Data: [][]any{{v}}, Rows: 1}, nil
}

func (f *fakeRunner) Warm(ctx context.Context, _ content.Item, _ time.Duration) error {
	s, _ := subject(ctx)
	f.mu.Lock()
	f.warmed = append(f.warmed, s.UserID)
	f.mu.Unlock()
	return nil
}

// fakeReports renders a fixed PDF and records the items it was asked for.
type fakeReports struct {
	mu    sync.Mutex
	items []uuid.UUID
}

func (f *fakeReports) RenderTable(_ context.Context, it content.Item) (*schedule.Table, error) {
	f.mu.Lock()
	f.items = append(f.items, it.ID)
	f.mu.Unlock()
	return &schedule.Table{Columns: []query.Column{{Name: "n", Type: "integer"}}, Data: [][]any{{int64(1)}}, Rows: 1}, nil
}

func (f *fakeReports) RenderDocument(ctx context.Context, it content.Item) ([]byte, error) {
	return f.RenderPDF(ctx, it)
}

func (f *fakeReports) DocumentTable(context.Context, content.Item, string) (*schedule.Table, error) {
	return &schedule.Table{Columns: []query.Column{{Name: "orders.amount", Type: "float"}}, Data: [][]any{{10.0, 5.0}}, Rows: 2}, nil
}

func (f *fakeReports) RenderPDF(_ context.Context, it content.Item) ([]byte, error) {
	f.mu.Lock()
	f.items = append(f.items, it.ID)
	f.mu.Unlock()
	return []byte("%PDF-1.4 fake"), nil
}

type fakeMat struct {
	mu    sync.Mutex
	calls []string
	data  []byte
	as    uuid.UUID
}

func (f *fakeMat) Materialise(ctx context.Context, _ uuid.UUID, table string, _ int, data []byte) error {
	s, _ := subject(ctx)
	f.mu.Lock()
	f.calls, f.data, f.as = append(f.calls, table), data, s.UserID
	f.mu.Unlock()
	return nil
}

type sent struct {
	target delivery.Target
	msg    delivery.Message
}

// fakeDelivery records messages; failFirst makes the first call per kind fail.
type fakeDelivery struct {
	mu        sync.Mutex
	got       []sent
	failTimes int
}

func (f *fakeDelivery) Deliver(_ context.Context, t delivery.Target, m delivery.Message) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.failTimes > 0 {
		f.failTimes--
		return errors.New("boom")
	}
	f.got = append(f.got, sent{t, m})
	return nil
}

func (f *fakeDelivery) to(addr string) []sent {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []sent
	for _, s := range f.got {
		if s.target.Address == addr {
			out = append(out, s)
		}
	}
	return out
}

type fakeJobs struct {
	mu      sync.Mutex
	runs    []schedule.RunArgs
	follows []schedule.FollowArgs
}

func (f *fakeJobs) Insert(_ context.Context, a river.JobArgs, _ *river.InsertOpts) (*rivertype.JobInsertResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if r, ok := a.(schedule.RunArgs); ok {
		f.runs = append(f.runs, r)
	}
	if r, ok := a.(schedule.FollowArgs); ok {
		f.follows = append(f.follows, r)
	}
	return &rivertype.JobInsertResult{}, nil
}

func (f *fakeJobs) InsertTx(ctx context.Context, _ pgx.Tx, a river.JobArgs, o *river.InsertOpts) (*rivertype.JobInsertResult, error) {
	return f.Insert(ctx, a, o)
}

type env struct {
	db      *pgtest.DB
	svc     *schedule.Service
	content *content.Service
	az      *authz.Service
	runner  *fakeRunner
	reports *fakeReports
	deliv   *fakeDelivery
	jobs    *fakeJobs
	digests *fakeDigests
	mat     *fakeMat
	rec     *recorder
	now     time.Time
}

type options struct{ allowOwner bool }

func newEnv(t *testing.T, o options) *env {
	t.Helper()
	db := pgtest.New(t)
	rec := &recorder{}
	az := authz.NewService(db.Pool, subject, rec)
	checker := authz.NewAuthorizer(db.Pool, subject, rec)
	actor := func(ctx context.Context) audit.Actor {
		s, ok := subject(ctx)
		if !ok {
			return audit.Actor{Type: audit.ActorAnonymous}
		}
		return audit.Actor{Type: audit.ActorUser, ID: s.UserID.String()}
	}
	cs := content.New(content.Deps{DB: db.Pool, Checker: checker, Scoper: checker, Grants: az, Audit: rec, Actor: actor})
	kr, err := crypto.ParseKeyring("k1:" + base64.StdEncoding.EncodeToString(make([]byte, 32)))
	if err != nil {
		t.Fatal(err)
	}
	e := &env{db: db, content: cs, az: az, runner: &fakeRunner{}, reports: &fakeReports{}, deliv: &fakeDelivery{}, jobs: &fakeJobs{}, digests: &fakeDigests{deny: map[uuid.UUID]bool{}}, mat: &fakeMat{}, rec: rec,
		now: time.Date(2026, 12, 16, 7, 0, 0, 0, time.UTC)}
	dir := schedule.NewDBDirectory(db.Pool, func(ctx context.Context, u schedule.UserRef) context.Context { return as(ctx, u.ID) })
	e.svc = schedule.New(schedule.Deps{
		DB: db.Pool, Checker: checker, Subject: subject, Content: cs, Directory: dir, Runner: e.runner, Reports: e.reports, Digests: e.digests, Materialiser: e.mat, Delivery: e.deliv,
		Crypto: crypto.NewService(kr), Audit: rec, PublicURL: "https://bi.example.test",
		AllowSendAsOwner: o.allowOwner, EmailEnabled: true, Now: func() time.Time { return e.now },
	})
	e.svc.UseJobs(e.jobs)
	return e
}

func (e *env) user(t *testing.T, role string) (uuid.UUID, string, context.Context) {
	t.Helper()
	id := e.db.NewUser(t)
	if err := e.az.AssignRole(t.Context(), role, authz.UserPrincipal(id)); err != nil {
		t.Fatal(err)
	}
	var email string
	if err := e.db.Pool.QueryRow(t.Context(), `SELECT email FROM users WHERE id=$1`, id).Scan(&email); err != nil {
		t.Fatal(err)
	}
	return id, email, as(t.Context(), id)
}

func (e *env) question(ctx context.Context, t *testing.T) content.Item {
	t.Helper()
	def, _ := json.Marshal(map[string]any{"kind": "sql", "dataSourceId": uuid.NewString(), "sql": "select 1"})
	col, err := e.content.CreateCollection(ctx, content.CollectionInput{Name: "C" + uuid.NewString()[:8]})
	if err != nil {
		t.Fatal(err)
	}
	q, err := e.content.CreateItem(ctx, content.KindQuestion, &col.ID, content.ItemInput{Name: "Revenue", Definition: def})
	if err != nil {
		t.Fatal(err)
	}
	return q
}

func input(q content.Item, rs ...schedule.RecipientInput) schedule.Input {
	return schedule.Input{Name: "Weekly revenue", TargetID: q.ID, Cron: "0 8 * * 1", Timezone: "Europe/Stockholm",
		Format: schedule.FormatCSV, Enabled: true, Recipients: rs}
}

func userR(id uuid.UUID) schedule.RecipientInput {
	return schedule.RecipientInput{Kind: schedule.RecipientUser, UserID: &id}
}

func emailR(a string) schedule.RecipientInput {
	return schedule.RecipientInput{Kind: schedule.RecipientEmail, Email: a}
}

// start creates a run for sub and executes it.
func (e *env) execute(ctx context.Context, t *testing.T, id uuid.UUID) (string, map[uuid.UUID]schedule.DeliveryResult) {
	t.Helper()
	runID, err := e.svc.RunNow(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	err = e.svc.Execute(context.Background(), runID)
	runs, rerr := e.svc.Runs(ctx, id, 5)
	if rerr != nil || len(runs) == 0 {
		t.Fatalf("runs: %v %v", runs, rerr)
	}
	_ = err
	out := map[uuid.UUID]schedule.DeliveryResult{}
	for _, r := range runs {
		if r.ID == runID {
			for _, d := range r.Deliveries {
				out[d.RecipientID] = d
			}
			return r.Status, out
		}
	}
	t.Fatal("run not listed")
	return "", nil
}

// Recipients never receive data they could not see themselves.
func TestIntegrationRecipientsOnlyGetWhatTheyMaySee(t *testing.T) {
	t.Parallel()
	e := newEnv(t, options{})
	aliceID, aliceEmail, alice := e.user(t, authz.RoleAnalyst)
	bobID, bobEmail, _ := e.user(t, authz.RoleAnalyst)      // no grant on the question
	_, carolEmail, _ := e.user(t, authz.RoleAnalyst)        // no grant either; reached by email address
	viewerID, viewerEmail, _ := e.user(t, authz.RoleViewer) // may not export
	q := e.question(alice, t)
	// Grant the viewer access to the question's data so only the export
	// permission differs.
	if err := e.az.Grant(alice, authz.Resource{Type: content.KindQuestion, ID: q.ID}, authz.UserPrincipal(viewerID), authz.LevelView); err != nil {
		t.Fatal(err)
	}

	sub, err := e.svc.Create(alice, input(q, userR(aliceID), userR(bobID), emailR(carolEmail), userR(viewerID), emailR("outsider@example.org")))
	if err != nil {
		t.Fatal(err)
	}
	status, res := e.execute(alice, t, sub.ID)
	if status != "succeeded" {
		t.Errorf("status = %s", status)
	}
	byAddr := func(a string) int { return len(e.deliv.to(a)) }
	if byAddr(aliceEmail) != 1 || len(e.deliv.to(aliceEmail)[0].msg.Attachments) != 1 {
		t.Errorf("alice should get the report with its file: %+v", e.deliv.to(aliceEmail))
	}
	for name, addr := range map[string]string{"bob (no grant)": bobEmail, "carol (no grant, by email)": carolEmail, "viewer (no export)": viewerEmail} {
		if byAddr(addr) != 0 {
			t.Errorf("%s received a message", name)
		}
	}
	// The outsider has no account and send-as-owner is off: a notice
	// without data or attachment.
	out := e.deliv.to("outsider@example.org")
	if len(out) != 1 || len(out[0].msg.Attachments) != 0 {
		t.Errorf("outsider got %+v, want one notice without attachment", out)
	}
	// Only alice's evaluation ran the query (as alice).
	if len(e.runner.runs) != 1 || e.runner.runs[0] != aliceID {
		t.Errorf("query ran as %v, want only alice", e.runner.runs)
	}
	reasons := map[string]int{}
	for _, d := range res {
		reasons[d.Status+":"+d.Reason]++
	}
	if reasons["skipped:no_access"] != 3 || reasons["sent:"] != 1 || reasons["sent:notice_only"] != 1 {
		t.Errorf("outcomes = %v", reasons)
	}
	if !e.rec.has("report.send") || !e.rec.has("schedule.create") {
		t.Errorf("audit actions = %v", e.rec.actions)
	}
}

func TestIntegrationSendAsOwner(t *testing.T) {
	t.Parallel()
	e := newEnv(t, options{allowOwner: true})
	ownerID, _, owner := e.user(t, authz.RoleAnalyst)
	_, _, admin := e.user(t, authz.RoleAdmin)
	q := e.question(owner, t)
	in := input(q, emailR("outsider@example.org"))
	in.SendAsOwner = true
	// The owner cannot turn it on; only an admin can.
	if _, err := e.svc.Create(owner, in); !errors.Is(err, authz.ErrDenied) {
		t.Fatalf("analyst enabling send-as-owner: %v", err)
	}
	// An admin has to be able to see the question to subscribe to it.
	if err := e.az.Grant(owner, authz.Resource{Type: content.KindQuestion, ID: q.ID}, authz.UserPrincipal(adminID(admin, t)), authz.LevelView); err != nil {
		t.Fatal(err)
	}
	sub, err := e.svc.Create(admin, in)
	if err != nil {
		t.Fatal(err)
	}
	_ = ownerID
	// The admin is the owner of this subscription, so the query runs as them.
	_, _ = e.execute(admin, t, sub.ID)
	o := e.deliv.to("outsider@example.org")
	if len(o) != 1 || len(o[0].msg.Attachments) != 1 {
		t.Fatalf("outsider got %+v, want data with attachment", o)
	}
	if len(e.runner.runs) != 1 || e.runner.runs[0] != sub.OwnerID {
		t.Errorf("ran as %v, want the subscription owner %v", e.runner.runs, sub.OwnerID)
	}

	// Disabled on the server: rejected even for admins.
	off := newEnv(t, options{})
	_, _, a2 := off.user(t, authz.RoleAdmin)
	q2 := off.question(a2, t)
	in2 := input(q2, emailR("x@example.org"))
	in2.SendAsOwner = true
	if _, err := off.svc.Create(a2, in2); !errors.Is(err, schedule.ErrInvalid) {
		t.Errorf("send-as-owner while disabled: %v", err)
	}
}

func adminID(ctx context.Context, t *testing.T) uuid.UUID {
	t.Helper()
	s, _ := subject(ctx)
	return s.UserID
}

func TestIntegrationOwnershipAndValidation(t *testing.T) {
	t.Parallel()
	e := newEnv(t, options{})
	aliceID, _, alice := e.user(t, authz.RoleAnalyst)
	_, _, bob := e.user(t, authz.RoleAnalyst)
	_, _, viewer := e.user(t, authz.RoleViewer)
	_, _, admin := e.user(t, authz.RoleAdmin)
	q := e.question(alice, t)

	if _, err := e.svc.Create(viewer, input(q, userR(aliceID))); !errors.Is(err, authz.ErrDenied) {
		t.Errorf("viewer create: %v", err)
	}
	// Bob cannot see the question, so cannot subscribe to it, nor learn it exists.
	if _, err := e.svc.Create(bob, input(q, userR(aliceID))); !errors.Is(err, schedule.ErrInvalid) {
		t.Errorf("bob create on invisible question: %v", err)
	}
	bad := input(q, userR(aliceID))
	bad.Cron = "* * * * *"
	if _, err := e.svc.Create(alice, bad); !errors.Is(err, schedule.ErrInvalid) {
		t.Errorf("every-minute cron: %v", err)
	}
	bad = input(q, userR(aliceID))
	bad.Timezone = "Mars/Base"
	if _, err := e.svc.Create(alice, bad); !errors.Is(err, schedule.ErrInvalid) {
		t.Errorf("bad zone: %v", err)
	}
	bad = input(q)
	if _, err := e.svc.Create(alice, bad); !errors.Is(err, schedule.ErrInvalid) {
		t.Errorf("no recipients: %v", err)
	}

	sub, err := e.svc.Create(alice, input(q, userR(aliceID)))
	if err != nil {
		t.Fatal(err)
	}
	// Mon 08:00 Stockholm (UTC+1 in December) = 07:00 UTC; now is Wed 2026-12-16.
	if sub.NextRunAt == nil || !sub.NextRunAt.Equal(time.Date(2026, 12, 21, 7, 0, 0, 0, time.UTC)) {
		t.Errorf("next run = %v", sub.NextRunAt)
	}
	if _, err := e.svc.Get(bob, sub.ID); !errors.Is(err, schedule.ErrNotFound) {
		t.Errorf("bob get: %v", err)
	}
	if err := e.svc.Delete(bob, sub.ID); !errors.Is(err, schedule.ErrNotFound) {
		t.Errorf("bob delete: %v", err)
	}
	if _, err := e.svc.Get(admin, sub.ID); err != nil {
		t.Errorf("admin get: %v", err)
	}
	if l, _ := e.svc.List(bob, true); len(l) != 0 {
		t.Errorf("bob lists %d", len(l))
	}
	if l, _ := e.svc.List(admin, true); len(l) != 1 {
		t.Errorf("admin lists %d", len(l))
	}
	if err := e.svc.Delete(alice, sub.ID); err != nil {
		t.Fatal(err)
	}
	if !e.rec.has("schedule.delete") {
		t.Error("delete not audited")
	}
}

func TestIntegrationTickAndRetry(t *testing.T) {
	t.Parallel()
	e := newEnv(t, options{})
	aliceID, aliceEmail, alice := e.user(t, authz.RoleAnalyst)
	bobID, bobEmail, bob := e.user(t, authz.RoleAnalyst)
	q := e.question(alice, t)
	if err := e.az.Grant(alice, authz.Resource{Type: content.KindQuestion, ID: q.ID}, authz.UserPrincipal(bobID), authz.LevelView); err != nil {
		t.Fatal(err)
	}
	_ = bob
	sub, err := e.svc.Create(alice, input(q, userR(aliceID), userR(bobID)))
	if err != nil {
		t.Fatal(err)
	}
	if n, err := e.svc.Tick(t.Context()); err != nil || n != 0 {
		t.Fatalf("early tick = %d, %v", n, err)
	}
	e.now = sub.NextRunAt.Add(time.Minute)
	if n, err := e.svc.Tick(t.Context()); err != nil || n != 1 {
		t.Fatalf("tick = %d, %v", n, err)
	}
	if n, _ := e.svc.Tick(t.Context()); n != 0 {
		t.Errorf("second tick enqueued %d, want 0 (schedule advanced)", n)
	}
	if len(e.jobs.runs) != 1 {
		t.Fatalf("jobs = %d", len(e.jobs.runs))
	}
	got, _ := e.svc.Get(alice, sub.ID)
	if got.NextRunAt == nil || !got.NextRunAt.After(e.now) {
		t.Errorf("next run %v not after now", got.NextRunAt)
	}

	// The first delivery fails: the run is retried and nobody gets a duplicate.
	e.deliv.failTimes = 1
	run := e.jobs.runs[0].RunID
	if err := e.svc.Execute(t.Context(), run); err == nil {
		t.Fatal("want an error so River retries")
	}
	if err := e.svc.Execute(t.Context(), run); err != nil {
		t.Fatal(err)
	}
	if len(e.deliv.to(aliceEmail)) != 1 || len(e.deliv.to(bobEmail)) != 1 {
		t.Errorf("deliveries alice=%d bob=%d, want 1 each", len(e.deliv.to(aliceEmail)), len(e.deliv.to(bobEmail)))
	}
	// Running a finished job again sends nothing new.
	if err := e.svc.Execute(t.Context(), run); err != nil {
		t.Fatal(err)
	}
	if len(e.deliv.to(aliceEmail)) != 1 || len(e.deliv.to(bobEmail)) != 1 {
		t.Error("duplicate delivery on repeat")
	}
}

func TestIntegrationChannelsAreEncrypted(t *testing.T) {
	t.Parallel()
	e := newEnv(t, options{})
	_, _, alice := e.user(t, authz.RoleAnalyst)
	_, _, admin := e.user(t, authz.RoleAdmin)
	in := schedule.ChannelInput{Name: "Ops", Kind: delivery.KindSlack, URL: "https://hooks.slack.test/services/T000/B000/SECRETTOKEN"}
	if _, err := e.svc.CreateChannel(alice, in); !errors.Is(err, authz.ErrDenied) {
		t.Errorf("analyst creating a channel: %v", err)
	}
	if _, err := e.svc.CreateChannel(admin, schedule.ChannelInput{Name: "x", Kind: delivery.KindSlack, URL: "http://insecure.test/x"}); !errors.Is(err, schedule.ErrInvalid) {
		t.Errorf("http url: %v", err)
	}
	ch, err := e.svc.CreateChannel(admin, in)
	if err != nil {
		t.Fatal(err)
	}
	var blob []byte
	if err := e.db.Pool.QueryRow(t.Context(), `SELECT secrets FROM delivery_channels WHERE id=$1`, ch.ID).Scan(&blob); err != nil {
		t.Fatal(err)
	}
	if string(blob) == "" || containsToken(blob) {
		t.Error("channel URL is stored in the clear")
	}
	list, err := e.svc.Channels(alice)
	if err != nil || len(list) != 1 || list[0].Name != "Ops" {
		t.Errorf("list = %v, %v", list, err)
	}
	if !e.rec.has("delivery.channel.create") {
		t.Error("channel create not audited")
	}
}

func containsToken(b []byte) bool {
	s := string(b)
	for i := 0; i+11 <= len(s); i++ {
		if s[i:i+11] == "SECRETTOKEN" {
			return true
		}
	}
	return false
}

func (e *env) report(ctx context.Context, t *testing.T) content.Item {
	t.Helper()
	def := []byte(`{"schemaVersion":1,"page":{"size":"A4","orientation":"portrait","margins":{"top":10,"left":10}},
"datasets":[{"name":"main","query":{"model":"sales"}}],
"bands":[{"id":"d","type":"detail","height":6,"elements":[{"type":"field","field":"amount"}]}]}`)
	col, err := e.content.CreateCollection(ctx, content.CollectionInput{Name: "R" + uuid.NewString()[:8]})
	if err != nil {
		t.Fatal(err)
	}
	r, err := e.content.CreateItem(ctx, content.KindReport, &col.ID, content.ItemInput{Name: "Invoice list", Definition: def})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestIntegrationScheduledReportPDF(t *testing.T) {
	t.Parallel()
	e := newEnv(t, options{})
	aliceID, aliceEmail, alice := e.user(t, authz.RoleAnalyst)
	_, bobEmail, _ := e.user(t, authz.RoleAnalyst) // no grant on the report
	r := e.report(alice, t)

	in := input(r, userR(aliceID), emailR(bobEmail))
	in.TargetKind = schedule.TargetReport
	in.Format = "zip"
	if _, err := e.svc.Create(alice, in); err == nil {
		t.Fatal("unknown format accepted for a report")
	}
	in.Format = schedule.FormatPDF
	sub, err := e.svc.Create(alice, in)
	if err != nil {
		t.Fatal(err)
	}
	if status, _ := e.execute(alice, t, sub.ID); status != "succeeded" {
		t.Errorf("status = %s", status)
	}
	got := e.deliv.to(aliceEmail)
	if len(got) != 1 || len(got[0].msg.Attachments) != 1 {
		t.Fatalf("alice should get one message with a PDF: %+v", got)
	}
	if a := got[0].msg.Attachments[0]; a.ContentType != "application/pdf" || !strings.HasSuffix(a.Name, ".pdf") {
		t.Errorf("attachment = %s %s", a.Name, a.ContentType)
	}
	if want := "/reports/" + r.ID.String(); !strings.Contains(got[0].msg.Link, want) {
		t.Errorf("link = %s, want %s", got[0].msg.Link, want)
	}
	if len(e.deliv.to(bobEmail)) != 0 {
		t.Error("recipient without access received the report")
	}
	// The same report as an Excel attachment.
	in.Format = schedule.FormatXLSX
	in.Name = "Invoices xlsx"
	xs, err := e.svc.Create(alice, in)
	if err != nil {
		t.Fatal(err)
	}
	e.execute(alice, t, xs.ID)
	var xl bool
	for _, m := range e.deliv.to(aliceEmail) {
		for _, a := range m.msg.Attachments {
			xl = xl || strings.HasSuffix(a.Name, ".xlsx")
		}
	}
	if !xl {
		t.Error("no .xlsx attachment delivered")
	}
	// A question cannot be sent as a PDF.
	q := e.question(alice, t)
	bad := input(q, userR(aliceID))
	bad.Format = schedule.FormatPDF
	if _, err := e.svc.Create(alice, bad); err == nil {
		t.Error("pdf format accepted for a question")
	}
}

// A schedule with a rule is stored, ticks, and makes its last run when it ends.
func TestIntegrationRuleSchedule(t *testing.T) {
	t.Parallel()
	e := newEnv(t, options{})
	aliceID, _, alice := e.user(t, authz.RoleAnalyst)
	q := e.question(alice, t)
	in := input(q, userR(aliceID))
	in.Cron = ""
	in.Rule = &schedule.Rule{Repeat: schedule.RepeatDaily, Times: []string{"09:00"}, End: "2026-12-16"}
	sub, err := e.svc.Create(alice, in)
	if err != nil {
		t.Fatal(err)
	}
	// The clock is 07:00 UTC on 16 December, which is 08:00 in Stockholm, so
	// the only run is the one at 09:00.
	if sub.Rule == nil || sub.Cron != "" || sub.NextRunAt == nil || !sub.NextRunAt.Equal(e.now.Add(time.Hour)) {
		t.Fatalf("created: %+v", sub)
	}
	e.now = *sub.NextRunAt
	if n, err := e.svc.Tick(t.Context()); err != nil || n != 1 {
		t.Fatalf("tick: %d %v", n, err)
	}
	got, err := e.svc.Get(alice, sub.ID)
	if err != nil || got.NextRunAt != nil {
		t.Fatalf("after the end: %+v %v", got, err)
	}
	both := input(q, userR(aliceID))
	both.Rule = in.Rule
	if _, err := e.svc.Create(alice, both); !errors.Is(err, schedule.ErrInvalid) {
		t.Errorf("cron and rule: %v", err)
	}
}

// A document is sent as a PDF of its tabs, rendered as each recipient.
func TestIntegrationScheduledDocument(t *testing.T) {
	t.Parallel()
	e := newEnv(t, options{})
	aliceID, aliceEmail, alice := e.user(t, authz.RoleAnalyst)
	col, err := e.content.CreateCollection(alice, content.CollectionInput{Name: "Docs"})
	if err != nil {
		t.Fatal(err)
	}
	def := json.RawMessage(`{"schemaVersion":1,"queries":[],"reports":[{"id":"r1","name":"Report 1","layout":"canvas","blocks":[]}]}`)
	doc, err := e.content.CreateItem(alice, content.KindDocument, &col.ID, content.ItemInput{Name: "Sales", Definition: def})
	if err != nil {
		t.Fatal(err)
	}
	in := input(doc, userR(aliceID))
	in.TargetKind, in.Format = schedule.TargetDocument, schedule.FormatCSV
	if _, err := e.svc.Create(alice, in); !errors.Is(err, schedule.ErrInvalid) {
		t.Fatalf("csv document: %v", err)
	}
	in.Format = schedule.FormatPDF
	sub, err := e.svc.Create(alice, in)
	if err != nil {
		t.Fatal(err)
	}
	if status, _ := e.execute(alice, t, sub.ID); status != "succeeded" {
		t.Fatalf("status = %s", status)
	}
	got := e.deliv.to(aliceEmail)
	if len(got) != 1 || len(got[0].msg.Attachments) != 1 || got[0].msg.Attachments[0].ContentType != "application/pdf" ||
		!strings.HasSuffix(got[0].msg.Link, "/documents/"+doc.ID.String()) {
		t.Fatalf("delivery: %+v", got)
	}
}

// An alert watches one table or chart of a document.
func TestIntegrationDocumentAlert(t *testing.T) {
	t.Parallel()
	e := newEnv(t, options{})
	aliceID, aliceEmail, alice := e.user(t, authz.RoleAnalyst)
	col, err := e.content.CreateCollection(alice, content.CollectionInput{Name: "Docs"})
	if err != nil {
		t.Fatal(err)
	}
	def := json.RawMessage(`{"schemaVersion":1,"queries":[{"id":"q1","name":"Q","query":{"kind":"builder"}}],"reports":[{"id":"r1","name":"R","layout":"canvas","blocks":[{"id":"b1","type":"table","kind":"vertical","queryId":"q1","x":0,"y":0,"w":6,"h":4}]}]}`)
	doc, err := e.content.CreateItem(alice, content.KindDocument, &col.ID, content.ItemInput{Name: "Sales", Definition: def})
	if err != nil {
		t.Fatal(err)
	}
	in := alertInput(doc, `{"kind":"threshold","column":"orders.amount","aggregate":"sum","op":"gt","value":12}`, userR(aliceID))
	in.TargetKind, in.TargetBlock = schedule.TargetDocument, "nope"
	if _, err := e.svc.CreateAlert(alice, in); !errors.Is(err, schedule.ErrInvalid) {
		t.Fatalf("unknown block: %v", err)
	}
	in.TargetBlock = "b1"
	a, err := e.svc.CreateAlert(alice, in)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.svc.EvaluateAlert(t.Context(), a.ID); err != nil {
		t.Fatal(err)
	}
	got := e.deliv.to(aliceEmail)
	if len(got) != 1 || !strings.HasSuffix(got[0].msg.Link, "/documents/"+doc.ID.String()) {
		t.Fatalf("delivery: %+v", got)
	}
}
