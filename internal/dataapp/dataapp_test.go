// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package dataapp_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/AxelBroberg/kpivia/internal/audit"
	"github.com/AxelBroberg/kpivia/internal/authz"
	"github.com/AxelBroberg/kpivia/internal/content"
	"github.com/AxelBroberg/kpivia/internal/crypto"
	"github.com/AxelBroberg/kpivia/internal/dataapp"
	"github.com/AxelBroberg/kpivia/internal/delivery"
	"github.com/AxelBroberg/kpivia/internal/input"
	"github.com/AxelBroberg/kpivia/internal/testutil/pgtest"
)

func TestMain(m *testing.M) { pgtest.Main(m) }

type ctxKey struct{}

func as(id uuid.UUID) context.Context { return context.WithValue(context.Background(), ctxKey{}, id) }

func subject(ctx context.Context) (authz.Subject, bool) {
	id, _ := ctx.Value(ctxKey{}).(uuid.UUID)
	return authz.Subject{UserID: id, Kind: authz.KindUser}, id != uuid.Nil
}

type fakeApps struct {
	def json.RawMessage
	// manager lists the users who manage the app.
	manager map[uuid.UUID]bool
}

func (f fakeApps) RequireItem(ctx context.Context, _ authz.Level, kind string, _ uuid.UUID) error {
	sub, _ := subject(ctx)
	if kind != content.KindApp {
		return content.ErrNotFound
	}
	if !f.manager[sub.UserID] {
		return authz.ErrDenied
	}
	return nil
}

func (f fakeApps) GetItem(_ context.Context, kind string, id uuid.UUID) (content.Item, error) {
	if kind != content.KindApp {
		return content.Item{}, content.ErrNotFound
	}
	return content.Item{ItemSummary: content.ItemSummary{ID: id, Kind: kind}, Definition: f.def}, nil
}

// fakeInputs lets a test choose the caller's level on the table and which rows
// exist for them.
type fakeInputs struct {
	level authz.Level
	rows  map[uuid.UUID]bool
}

func (f fakeInputs) GetTable(_ context.Context, id uuid.UUID) (input.Table, error) {
	if f.level == authz.LevelNone {
		return input.Table{}, input.ErrNotFound
	}
	return input.Table{ID: id, Level: f.level}, nil
}

func (f fakeInputs) GetRow(_ context.Context, t, r uuid.UUID) (input.Row, error) {
	if !f.rows[r] {
		return input.Row{}, input.ErrNotFound
	}
	return input.Row{ID: r, TableID: t}, nil
}

type fakeRoles map[uuid.UUID][]string

func (f fakeRoles) RoleKeys(_ context.Context, id uuid.UUID) ([]string, error) { return f[id], nil }

type fakeDelivery struct {
	mu      sync.Mutex
	sent    []delivery.Message
	urls    []string
	secrets []string
	err     error
}

func (f *fakeDelivery) Deliver(_ context.Context, t delivery.Target, m delivery.Message) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return f.err
	}
	f.sent = append(f.sent, m)
	f.urls = append(f.urls, t.URL)
	f.secrets = append(f.secrets, t.Secret)
	return nil
}

type env struct {
	svc                       *dataapp.Service
	db                        *pgtest.DB
	app, table, row           uuid.UUID
	maker, approver, outsider uuid.UUID
	dlv                       *fakeDelivery
	inputs                    *fakeInputs
	now                       time.Time
}

func testCrypto(t *testing.T) *crypto.Service {
	t.Helper()
	kr, err := crypto.ParseKeyring("k1:" + strings.Repeat("A", 43) + "=")
	if err != nil {
		t.Fatal(err)
	}
	return crypto.NewService(kr)
}

func definition(table uuid.UUID, hookURL string) json.RawMessage {
	return json.RawMessage(fmt.Sprintf(`{"schemaVersion":1,"pages":[{"id":"p","name":"Requests"}],
	"actions":[
	 {"id":"submit","type":"submit","label":"Submit","webhooks":["erp"]},
	 {"id":"approve","type":"approve","label":"Approve","visibleTo":["editor","admin"],"webhooks":["erp"]},
	 {"id":"reject","type":"reject","label":"Reject","visibleTo":["editor","admin"],"requireComment":true},
	 {"id":"comment","type":"comment","label":"Comment"},
	 {"id":"assign","type":"assign","label":"Assign"}],
	"approval":{"inputTableId":%q,"approverRoles":["editor","admin"]},
	"webhooks":[{"id":"erp","name":"ERP","url":%q}]}`, table, hookURL))
}

func newEnv(t *testing.T, hookURL string, dlv delivery.Delivery) *env {
	t.Helper()
	db := pgtest.New(t)
	e := &env{db: db, app: uuid.New(), table: uuid.New(), row: uuid.New(), now: time.Now(), dlv: &fakeDelivery{}}
	e.maker, e.approver, e.outsider = db.NewUser(t), db.NewUser(t), db.NewUser(t)
	e.inputs = &fakeInputs{level: authz.LevelEdit, rows: map[uuid.UUID]bool{e.row: true}}
	if dlv == nil {
		dlv = e.dlv
	}
	e.svc = dataapp.New(dataapp.Deps{
		DB: db.Pool, Subject: subject, Apps: fakeApps{def: definition(e.table, hookURL), manager: map[uuid.UUID]bool{e.approver: true}}, Inputs: e.inputs,
		Roles: fakeRoles{e.maker: {"analyst"}, e.approver: {"editor"}, e.outsider: {"viewer"}}, Crypto: testCrypto(t),
		Audit: audit.NewStore(db.Pool), Delivery: dlv, Now: func() time.Time { return e.now },
	})
	return e
}

func (e *env) count(t *testing.T, q string, args ...any) int {
	t.Helper()
	var n int
	if err := e.db.Pool.QueryRow(t.Context(), q, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestApprovalFlowTrailAndWebhooks(t *testing.T) {
	e := newEnv(t, "https://erp.example.com/hook", nil)
	req, err := e.svc.Submit(as(e.maker), e.app, "submit", e.row, "please approve")
	if err != nil || req.State != dataapp.StatePending {
		t.Fatalf("submit: %+v %v", req, err)
	}
	if _, err := e.svc.Submit(as(e.maker), e.app, "submit", e.row, ""); !errors.Is(err, dataapp.ErrConflict) {
		t.Fatalf("second open request: want ErrConflict, got %v", err)
	}
	// The submitter may not approve their own request, nor may a non-approver.
	if _, err := e.svc.Act(as(e.maker), e.app, req.ID, dataapp.ActionInput{ActionID: "approve"}); !errors.Is(err, dataapp.ErrNotFound) {
		t.Fatalf("approve hidden from analyst: want ErrNotFound, got %v", err)
	}
	if _, err := e.svc.Act(as(e.outsider), e.app, req.ID, dataapp.ActionInput{ActionID: "approve"}); !errors.Is(err, dataapp.ErrNotFound) {
		t.Fatalf("approve hidden from viewer: want ErrNotFound, got %v", err)
	}
	got, err := e.svc.Act(as(e.approver), e.app, req.ID, dataapp.ActionInput{ActionID: "approve", Comment: "ok"})
	if err != nil || got.State != dataapp.StateApproved || got.DecidedBy == nil || *got.DecidedBy != e.approver {
		t.Fatalf("approve: %+v %v", got, err)
	}
	if _, err := e.svc.Act(as(e.approver), e.app, req.ID, dataapp.ActionInput{ActionID: "approve"}); !errors.Is(err, dataapp.ErrConflict) {
		t.Fatalf("decided twice: want ErrConflict, got %v", err)
	}
	// Comments stay possible after a decision.
	if _, err := e.svc.Act(as(e.outsider), e.app, req.ID, dataapp.ActionInput{ActionID: "comment", Comment: "thanks"}); err != nil {
		t.Fatalf("comment: %v", err)
	}
	events, err := e.svc.Events(as(e.maker), e.app, req.ID)
	if err != nil || len(events) != 3 || events[0].Action != "submit" || events[1].Action != "approve" || events[2].Action != "comment" {
		t.Fatalf("trail: %+v %v", events, err)
	}
	// Audit events exist for each action and carry no comment text.
	if n := e.count(t, "SELECT count(*) FROM audit_events WHERE action LIKE 'app.request.%' AND outcome = 'success'"); n != 3 {
		t.Fatalf("audit events: %d", n)
	}
	if n := e.count(t, "SELECT count(*) FROM audit_events WHERE details::text LIKE '%thanks%' OR details::text LIKE '%please approve%'"); n != 0 {
		t.Fatal("comment text leaked into the audit log")
	}
	// Webhooks: submit and approve queue one each, delivered once.
	n, err := e.svc.DeliverDue(t.Context(), 10)
	if err != nil || n != 2 || len(e.dlv.sent) != 2 || e.dlv.urls[0] != "https://erp.example.com/hook" {
		t.Fatalf("deliver: n=%d err=%v sent=%d", n, err, len(e.dlv.sent))
	}
	if n, _ := e.svc.DeliverDue(t.Context(), 10); n != 0 {
		t.Fatalf("delivered again: %d", n)
	}
	if e.dlv.sent[0].Event != "app.request.submit" || e.dlv.sent[0].ID == "" {
		t.Fatalf("message: %+v", e.dlv.sent[0])
	}
}

func TestFourEyesAndDenialsAreAudited(t *testing.T) {
	e := newEnv(t, "https://erp.example.com/hook", nil)
	// The approver also submits; they may not approve their own request.
	req, err := e.svc.Submit(as(e.approver), e.app, "submit", e.row, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Act(as(e.approver), e.app, req.ID, dataapp.ActionInput{ActionID: "approve"}); !errors.Is(err, dataapp.ErrForbidden) {
		t.Fatalf("self approval: want ErrForbidden, got %v", err)
	}
	if n := e.count(t, "SELECT count(*) FROM audit_events WHERE action = 'app.request.approve' AND outcome = 'denied'"); n != 1 {
		t.Fatalf("denial not audited: %d", n)
	}
	if got, _ := e.svc.List(as(e.approver), e.app, "pending", nil, 10); len(got) != 1 || got[0].State != dataapp.StatePending {
		t.Fatalf("request changed by the refused action: %+v", got)
	}
	// Reject needs a comment; assign needs an assignee.
	if _, err := e.svc.Act(as(e.maker), e.app, req.ID, dataapp.ActionInput{ActionID: "reject"}); !errors.Is(err, dataapp.ErrNotFound) {
		t.Fatalf("reject hidden from analyst: %v", err)
	}
	other := e.db.NewUser(t)
	e.svc = dataapp.New(dataapp.Deps{
		DB: e.db.Pool, Subject: subject, Apps: fakeApps{def: definition(e.table, "https://erp.example.com/hook")}, Inputs: e.inputs,
		Roles: fakeRoles{other: {"admin"}}, Audit: audit.NewStore(e.db.Pool), Delivery: e.dlv,
	})
	if _, err := e.svc.Act(as(other), e.app, req.ID, dataapp.ActionInput{ActionID: "reject"}); !errors.Is(err, dataapp.ErrInvalid) {
		t.Fatalf("reject without comment: want ErrInvalid, got %v", err)
	}
	if _, err := e.svc.Act(as(other), e.app, req.ID, dataapp.ActionInput{ActionID: "assign"}); !errors.Is(err, dataapp.ErrInvalid) {
		t.Fatalf("assign without assignee: want ErrInvalid, got %v", err)
	}
	a := other
	if r, err := e.svc.Act(as(other), e.app, req.ID, dataapp.ActionInput{ActionID: "assign", Assignee: &a}); err != nil || r.AssigneeID == nil || *r.AssigneeID != other {
		t.Fatalf("assign: %+v %v", r, err)
	}
	if r, err := e.svc.Act(as(other), e.app, req.ID, dataapp.ActionInput{ActionID: "reject", Comment: "no"}); err != nil || r.State != dataapp.StateRejected {
		t.Fatalf("reject: %+v %v", r, err)
	}
}

func TestSubmitNeedsTableAccess(t *testing.T) {
	e := newEnv(t, "https://erp.example.com/hook", nil)
	e.inputs.level = authz.LevelView
	if _, err := e.svc.Submit(as(e.maker), e.app, "submit", e.row, ""); !errors.Is(err, dataapp.ErrForbidden) {
		t.Fatalf("view-only submitter: want ErrForbidden, got %v", err)
	}
	e.inputs.level = authz.LevelNone
	if _, err := e.svc.Submit(as(e.maker), e.app, "submit", e.row, ""); !errors.Is(err, dataapp.ErrNotFound) {
		t.Fatalf("invisible table: want ErrNotFound, got %v", err)
	}
	e.inputs.level = authz.LevelEdit
	if _, err := e.svc.Submit(as(e.maker), e.app, "submit", uuid.New(), ""); !errors.Is(err, dataapp.ErrNotFound) {
		t.Fatalf("unseen row: want ErrNotFound, got %v", err)
	}
	if _, err := e.svc.Submit(context.Background(), e.app, "submit", e.row, ""); !errors.Is(err, authz.ErrUnauthenticated) {
		t.Fatalf("anonymous: %v", err)
	}
	if n := e.count(t, "SELECT count(*) FROM app_requests"); n != 0 {
		t.Fatalf("refused submissions left %d requests", n)
	}
}

func TestTrailIsAppendOnly(t *testing.T) {
	e := newEnv(t, "https://erp.example.com/hook", nil)
	if _, err := e.svc.Submit(as(e.maker), e.app, "submit", e.row, ""); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		"UPDATE app_request_events SET comment = 'changed'",
		"DELETE FROM app_request_events",
		"TRUNCATE app_request_events",
	} {
		if _, err := e.db.Pool.Exec(t.Context(), q); err == nil {
			t.Errorf("%q succeeded on an append-only trail", q)
		}
	}
	// The request cannot be deleted while its trail exists.
	if _, err := e.db.Pool.Exec(t.Context(), "DELETE FROM app_requests"); err == nil {
		t.Error("request deleted although its trail references it")
	}
}

func TestWebhookEgressPolicyAndRetries(t *testing.T) {
	// Real router: loopback and metadata destinations are refused and the
	// delivery is given up, not retried.
	for _, url := range []string{"https://127.0.0.1/hook", "https://169.254.169.254/latest", "https://10.0.0.5/x"} {
		eg, err := delivery.NewEgress(nil)
		if err != nil {
			t.Fatal(err)
		}
		e := newEnv(t, url, delivery.NewRouter(nil, eg))
		if _, err := e.svc.Submit(as(e.maker), e.app, "submit", e.row, ""); err != nil {
			t.Fatal(err)
		}
		if n, err := e.svc.DeliverDue(t.Context(), 10); err != nil || n != 1 {
			t.Fatalf("%s: n=%d err=%v", url, n, err)
		}
		if got := e.count(t, "SELECT count(*) FROM app_outbox WHERE state = 'failed' AND attempts = 1"); got != 1 {
			t.Errorf("%s: delivery not refused by the egress policy", url)
		}
	}
	// Transient errors back off and are retried, then given up.
	e := newEnv(t, "https://erp.example.com/hook", nil)
	e.dlv.err = errors.New("endpoint answered HTTP 503")
	if _, err := e.svc.Submit(as(e.maker), e.app, "submit", e.row, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.DeliverDue(t.Context(), 10); err != nil {
		t.Fatal(err)
	}
	if n := e.count(t, "SELECT count(*) FROM app_outbox WHERE state = 'pending' AND attempts = 1 AND next_at > now()"); n != 1 {
		t.Fatal("transient failure not scheduled for retry")
	}
	for range dataapp.MaxAttempts {
		if _, err := e.db.Pool.Exec(t.Context(), "UPDATE app_outbox SET next_at = now() - interval '1 second' WHERE state = 'pending'"); err != nil {
			t.Fatal(err)
		}
		if _, err := e.svc.DeliverDue(t.Context(), 10); err != nil {
			t.Fatal(err)
		}
	}
	if n := e.count(t, "SELECT count(*) FROM app_outbox WHERE state = 'failed'"); n != 1 {
		t.Fatal("delivery not given up after the maximum attempts")
	}
}

func TestWebhookSigningSecrets(t *testing.T) {
	e := newEnv(t, "https://erp.example.com/hook", nil)
	// Only managers of the app may see or change secrets.
	if _, err := e.svc.RotateWebhookSecret(as(e.maker), e.app, "erp"); !errors.Is(err, authz.ErrDenied) {
		t.Fatalf("non-manager: want ErrDenied, got %v", err)
	}
	if _, err := e.svc.RotateWebhookSecret(as(e.approver), e.app, "nope"); !errors.Is(err, dataapp.ErrNotFound) {
		t.Fatalf("unknown webhook: want ErrNotFound, got %v", err)
	}
	list, err := e.svc.Webhooks(as(e.approver), e.app)
	if err != nil || len(list) != 1 || list[0].Signed {
		t.Fatalf("before: %+v %v", list, err)
	}
	// Unsigned until a secret is set.
	if _, err := e.svc.Submit(as(e.maker), e.app, "submit", e.row, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.DeliverDue(t.Context(), 10); err != nil || len(e.dlv.secrets) != 1 || e.dlv.secrets[0] != "" {
		t.Fatalf("unsigned delivery: %v %v", e.dlv.secrets, err)
	}
	secret, err := e.svc.RotateWebhookSecret(as(e.approver), e.app, "erp")
	if err != nil || !strings.HasPrefix(secret, "whsec_") || len(secret) < 40 {
		t.Fatalf("secret = %q, %v", secret, err)
	}
	// Stored encrypted, never in the audit log.
	var stored []byte
	if err := e.db.Pool.QueryRow(t.Context(), "SELECT secret FROM app_webhook_secrets").Scan(&stored); err != nil || strings.Contains(string(stored), secret) {
		t.Fatalf("secret stored in the clear: %v", err)
	}
	if n := e.count(t, "SELECT count(*) FROM audit_events WHERE details::text LIKE '%' || $1 || '%'", secret); n != 0 {
		t.Fatal("secret leaked into the audit log")
	}
	list, _ = e.svc.Webhooks(as(e.approver), e.app)
	if !list[0].Signed {
		t.Fatal("webhook not reported as signed")
	}
	// New events are signed with the secret.
	e.inputs.rows[uuid.Max] = true
	if _, err := e.svc.Submit(as(e.maker), e.app, "submit", uuid.Max, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.DeliverDue(t.Context(), 10); err != nil || e.dlv.secrets[len(e.dlv.secrets)-1] != secret {
		t.Fatalf("signed delivery: %v %v", e.dlv.secrets, err)
	}
	// Rotation replaces it; clearing removes it.
	second, err := e.svc.RotateWebhookSecret(as(e.approver), e.app, "erp")
	if err != nil || second == secret {
		t.Fatalf("rotation: %q %v", second, err)
	}
	if n := e.count(t, "SELECT count(*) FROM app_webhook_secrets"); n != 1 {
		t.Fatalf("rotation left %d secrets", n)
	}
	if err := e.svc.ClearWebhookSecret(as(e.approver), e.app, "erp"); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.ClearWebhookSecret(as(e.approver), e.app, "erp"); !errors.Is(err, dataapp.ErrNotFound) {
		t.Fatalf("second clear: want ErrNotFound, got %v", err)
	}
	if n := e.count(t, "SELECT count(*) FROM audit_events WHERE action IN ('app.webhook.secret.set', 'app.webhook.secret.clear')"); n != 3 {
		t.Fatalf("audit events: %d", n)
	}
}

func TestSignedWebhookIsNeverSentUnsigned(t *testing.T) {
	e := newEnv(t, "https://erp.example.com/hook", nil)
	if _, err := e.svc.RotateWebhookSecret(as(e.approver), e.app, "erp"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Submit(as(e.maker), e.app, "submit", e.row, ""); err != nil {
		t.Fatal(err)
	}
	// A service without the keys cannot decrypt, so the delivery waits.
	blind := dataapp.New(dataapp.Deps{DB: e.db.Pool, Subject: subject, Delivery: e.dlv, Audit: audit.NewStore(e.db.Pool)})
	if _, err := blind.DeliverDue(t.Context(), 10); err != nil {
		t.Fatal(err)
	}
	if len(e.dlv.sent) != 0 {
		t.Fatal("a signed webhook was sent without its signature")
	}
	if n := e.count(t, "SELECT count(*) FROM app_outbox WHERE state = 'pending' AND attempts = 1"); n != 1 {
		t.Fatal("delivery not scheduled for retry")
	}
}

func TestOrphanSecretsArePurged(t *testing.T) {
	e := newEnv(t, "https://erp.example.com/hook", nil)
	if _, err := e.svc.RotateWebhookSecret(as(e.approver), e.app, "erp"); err != nil {
		t.Fatal(err)
	}
	// The app in this test is not a content item, so its secret is an orphan.
	n, err := e.svc.PurgeOrphanSecrets(t.Context())
	if err != nil || n != 1 {
		t.Fatalf("purge: %d %v", n, err)
	}
	if got := e.count(t, "SELECT count(*) FROM app_webhook_secrets"); got != 0 {
		t.Fatalf("%d secrets left", got)
	}
	// A secret of an existing app stays.
	id := uuid.Must(uuid.NewV7())
	if _, err := e.db.Pool.Exec(t.Context(), `INSERT INTO content_items (id, kind, name, definition, created_by, updated_by) VALUES ($1, 'app', 'A', '{}', 'u', 'u')`, id); err != nil {
		t.Skipf("cannot create a content item here: %v", err)
	}
	if _, err := e.db.Pool.Exec(t.Context(), `INSERT INTO app_webhook_secrets (id, app_id, webhook_id, secret) VALUES ($1, $2, 'erp', '\x00')`, uuid.Must(uuid.NewV7()), id); err != nil {
		t.Fatal(err)
	}
	if n, err := e.svc.PurgeOrphanSecrets(t.Context()); err != nil || n != 0 {
		t.Fatalf("purged the secret of a live app: %d %v", n, err)
	}
}
