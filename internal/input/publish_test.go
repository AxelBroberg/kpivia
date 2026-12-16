// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package input_test

import (
	"context"
	"encoding/csv"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/AxelBroberg/kpivia/internal/authz"
	"github.com/AxelBroberg/kpivia/internal/input"
)

type fakePublisher struct {
	mu      sync.Mutex
	tables  map[string]string
	dropped []string
	err     error
}

func (f *fakePublisher) Publish(_ context.Context, source uuid.UUID, table string, data []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return f.err
	}
	if f.tables == nil {
		f.tables = map[string]string{}
	}
	f.tables[source.String()+"/"+table] = string(data)
	return nil
}

func (f *fakePublisher) Drop(_ context.Context, source uuid.UUID, table string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.dropped = append(f.dropped, source.String()+"/"+table)
	delete(f.tables, source.String()+"/"+table)
	return nil
}

func (f *fakePublisher) get(source uuid.UUID, table string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.tables[source.String()+"/"+table]
}

// noSourceAdmin lacks datasources.manage.
type noSourceAdmin struct{ *checker }

func (c noSourceAdmin) Require(_ context.Context, p authz.Permission) error {
	if p == authz.DataSourcesManage {
		return authz.ErrDenied
	}
	return nil
}

func publishEnv(t *testing.T) (*env, *fakePublisher, uuid.UUID) {
	t.Helper()
	e := newEnv(t)
	pub := &fakePublisher{}
	e.svc = input.New(input.Deps{
		DB: e.db.Pool, Checker: e.chk, Grants: authz.NewService(e.db.Pool, subject, e.audit), Audit: e.audit, Subject: subject,
		Publisher: pub,
	})
	source := uuid.Must(uuid.NewV7())
	if _, err := e.db.Pool.Exec(t.Context(), `INSERT INTO data_sources (id, name, kind) VALUES ($1, 'Inputs', 'uploads')`, source); err != nil {
		t.Fatal(err)
	}
	return e, pub, source
}

func TestPublishLeavesOutPersonalAndRestrictedColumns(t *testing.T) {
	e, pub, source := publishEnv(t)
	tab := e.newTable(t, nil)
	if _, err := e.svc.InsertRow(as(e.ann), tab.ID, map[string]any{"region": "north", "amount": 10.5, "owner_email": "ann@example.test"}); err != nil {
		t.Fatal(err)
	}
	got, err := e.svc.Publish(as(e.admin), tab.ID, source, "forecast")
	if err != nil || got.Publication == nil || got.Publication.Pending {
		t.Fatalf("publish: %+v %v", got.Publication, err)
	}
	recs, err := csv.NewReader(strings.NewReader(pub.get(source, "forecast"))).ReadAll()
	if err != nil || len(recs) != 2 {
		t.Fatalf("csv: %v %v", recs, err)
	}
	if strings.Join(recs[0], ",") != "_id,_updated_at,region,amount" || recs[1][2] != "north" || recs[1][3] != "10.5" {
		t.Fatalf("csv = %v", recs)
	}
	if strings.Contains(pub.get(source, "forecast"), "ann@example.test") {
		t.Fatal("personal data was published")
	}
	if n := countAudit(t, e, "input.publish"); n != 1 {
		t.Fatalf("publish audit events: %d", n)
	}
}

func countAudit(t *testing.T, e *env, action string) int {
	t.Helper()
	var n int
	if err := e.db.Pool.QueryRow(t.Context(), "SELECT count(*) FROM audit_events WHERE action = $1", action).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestPublishedCopyFollowsChanges(t *testing.T) {
	e, pub, source := publishEnv(t)
	tab := e.newTable(t, nil)
	if _, err := e.svc.Publish(as(e.admin), tab.ID, source, "forecast"); err != nil {
		t.Fatal(err)
	}
	row, err := e.svc.InsertRow(as(e.ann), tab.ID, map[string]any{"region": "north", "amount": 1.0})
	if err != nil {
		t.Fatal(err)
	}
	got, _ := e.svc.GetTable(as(e.admin), tab.ID)
	if got.Publication == nil || !got.Publication.Pending {
		t.Fatalf("a change must leave the copy pending: %+v", got.Publication)
	}
	if n, err := e.svc.PublishStale(t.Context(), 10); err != nil || n != 1 {
		t.Fatalf("stale: %d %v", n, err)
	}
	if !strings.Contains(pub.get(source, "forecast"), "north") {
		t.Fatal("copy not refreshed")
	}
	if n, _ := e.svc.PublishStale(t.Context(), 10); n != 0 {
		t.Fatalf("up to date table refreshed again: %d", n)
	}
	if err := e.svc.DeleteRow(as(e.ann), tab.ID, row.ID, row.Version); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.PublishStale(t.Context(), 10); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(pub.get(source, "forecast"), "north") {
		t.Fatal("deleted row still published")
	}
	// A failing publisher is reported, and retried later.
	pub.err = errors.New("disk full")
	if _, err := e.svc.InsertRow(as(e.ann), tab.ID, map[string]any{"region": "south"}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.PublishStale(t.Context(), 10); err != nil {
		t.Fatal(err)
	}
	got, _ = e.svc.GetTable(as(e.admin), tab.ID)
	if got.Publication == nil || got.Publication.Error == "" || !got.Publication.Pending {
		t.Fatalf("failure not recorded: %+v", got.Publication)
	}
	pub.err = nil
	if _, err := e.svc.PublishStale(t.Context(), 10); err != nil {
		t.Fatal(err)
	}
	got, _ = e.svc.GetTable(as(e.admin), tab.ID)
	if got.Publication.Error != "" || got.Publication.Pending {
		t.Fatalf("not recovered: %+v", got.Publication)
	}
}

func TestPublishRules(t *testing.T) {
	e, pub, source := publishEnv(t)
	own := e.newTable(t, func(in *input.TableInput) { in.ReadScope = input.ScopeOwn })
	if _, err := e.svc.Publish(as(e.admin), own.ID, source, "forecast"); !errors.Is(err, input.ErrInvalid) {
		t.Fatalf("own read scope: want ErrInvalid, got %v", err)
	}
	tab := e.newTable(t, func(in *input.TableInput) { in.Slug = "second" })
	if _, err := e.svc.Publish(as(e.ann), tab.ID, source, "forecast"); !errors.Is(err, authz.ErrDenied) {
		t.Fatalf("editor publishing: want ErrDenied, got %v", err)
	}
	if _, err := e.svc.Publish(as(e.admin), tab.ID, source, "Bad Name"); !errors.Is(err, input.ErrInvalid) {
		t.Fatalf("bad name: want ErrInvalid, got %v", err)
	}
	// Without permission to manage data sources.
	noDS := input.New(input.Deps{
		DB: e.db.Pool, Checker: noSourceAdmin{e.chk}, Audit: e.audit, Subject: subject, Publisher: pub,
		Grants: authz.NewService(e.db.Pool, subject, e.audit),
	})
	if _, err := noDS.Publish(as(e.admin), tab.ID, source, "forecast"); !errors.Is(err, authz.ErrDenied) {
		t.Fatalf("no data source permission: want ErrDenied, got %v", err)
	}
	// A failing first publication leaves the table unpublished.
	pub.err = errors.New("not an uploads source")
	if _, err := e.svc.Publish(as(e.admin), tab.ID, source, "forecast"); !errors.Is(err, input.ErrInvalid) {
		t.Fatalf("failing target: want ErrInvalid, got %v", err)
	}
	pub.err = nil
	if got, _ := e.svc.GetTable(as(e.admin), tab.ID); got.Publication != nil {
		t.Fatal("failed publication was kept")
	}
	// Published tables keep read scope all; unpublishing and deleting drop the copy.
	if _, err := e.svc.Publish(as(e.admin), tab.ID, source, "forecast"); err != nil {
		t.Fatal(err)
	}
	upd := input.TableInput{Name: tab.Name, Columns: tab.Columns, ReadScope: input.ScopeOwn, WriteScope: input.ScopeOwn, Version: tab.Version}
	if _, err := e.svc.UpdateTable(as(e.admin), tab.ID, upd); !errors.Is(err, input.ErrInvalid) {
		t.Fatalf("scope change on published table: want ErrInvalid, got %v", err)
	}
	if err := e.svc.Unpublish(as(e.admin), tab.ID); err != nil {
		t.Fatal(err)
	}
	if len(pub.dropped) != 1 {
		t.Fatalf("dropped = %v", pub.dropped)
	}
	if err := e.svc.Unpublish(as(e.admin), tab.ID); !errors.Is(err, input.ErrNotFound) {
		t.Fatalf("second unpublish: want ErrNotFound, got %v", err)
	}
	if _, err := e.svc.Publish(as(e.admin), tab.ID, source, "forecast"); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.DeleteTable(as(e.admin), tab.ID); err != nil {
		t.Fatal(err)
	}
	if len(pub.dropped) != 2 {
		t.Fatalf("copy kept after the table was deleted: %v", pub.dropped)
	}
}
