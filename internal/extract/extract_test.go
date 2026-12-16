// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package extract_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/AxelBroberg/kpivia/internal/audit"
	"github.com/AxelBroberg/kpivia/internal/authz"
	"github.com/AxelBroberg/kpivia/internal/extract"
	"github.com/AxelBroberg/kpivia/internal/testutil/pgtest"
)

func TestMain(m *testing.M) { pgtest.Main(m) }

// checker grants permissions and per-data-source levels from maps.
type checker struct {
	perms  map[authz.Permission]bool
	levels map[uuid.UUID]authz.Level
}

func (c *checker) Require(_ context.Context, p authz.Permission) error {
	if c.perms[p] {
		return nil
	}
	return authz.ErrDenied
}

func (c *checker) RequireResource(_ context.Context, l authz.Level, r authz.Resource) error {
	if c.levels[r.ID] >= l {
		return nil
	}
	return authz.ErrDenied
}

func (c *checker) Filter(_ context.Context, l authz.Level, _ string, ids []uuid.UUID) ([]uuid.UUID, error) {
	var out []uuid.UUID
	for _, id := range ids {
		if c.levels[id] >= l {
			out = append(out, id)
		}
	}
	return out, nil
}

type purger struct{ ids []uuid.UUID }

func (p *purger) Purge(_ context.Context, id uuid.UUID) error { p.ids = append(p.ids, id); return nil }

type env struct {
	svc *extract.Service
	chk *checker
	db  *pgtest.DB
	ds  uuid.UUID
	pg  *purger
}

type recorder struct{ actions []string }

func (r *recorder) Record(_ context.Context, e audit.Event) error {
	r.actions = append(r.actions, e.Action)
	return nil
}

func newEnv(t *testing.T) (*env, *recorder) {
	t.Helper()
	db := pgtest.New(t)
	ds := uuid.New()
	if _, err := db.Pool.Exec(t.Context(), "INSERT INTO data_sources (id, name, kind) VALUES ($1, 'warehouse', 'postgres')", ds); err != nil {
		t.Fatal(err)
	}
	chk := &checker{
		perms:  map[authz.Permission]bool{authz.ExtractsRead: true, authz.ExtractsManage: true},
		levels: map[uuid.UUID]authz.Level{ds: authz.LevelManage},
	}
	rec := &recorder{}
	pg := &purger{}
	svc := extract.New(extract.Deps{DB: db.Pool, Checker: chk, Audit: rec, Purger: pg, Enabled: true})
	return &env{svc: svc, chk: chk, db: db, ds: ds, pg: pg}, rec
}

func (e *env) input() extract.Input {
	return extract.Input{
		Name: "Orders", DataSourceID: e.ds, SourceKind: extract.SourceTable, SourceSchema: "public", SourceTable: "orders",
		Strategy: extract.StrategyFull, Cron: "0 * * * *", Timezone: "Europe/Stockholm",
		MaxStaleness: 2 * time.Hour, Enabled: true,
	}
}

func TestCreateVersionsAndAudits(t *testing.T) {
	e, rec := newEnv(t)
	ctx := t.Context()
	x, err := e.svc.Create(ctx, e.input())
	if err != nil {
		t.Fatal(err)
	}
	if x.Version != 1 || x.Status != extract.StatusIdle || x.NextRefresh == nil || x.Serving != nil {
		t.Fatalf("created: %+v", x)
	}
	in := e.input()
	in.Name, in.Version = "Orders v2", 1
	y, err := e.svc.Update(ctx, x.ID, in)
	if err != nil || y.Version != 2 || y.Input.Name != "Orders v2" {
		t.Fatalf("update: %+v %v", y, err)
	}
	vs, err := e.svc.Versions(ctx, x.ID)
	if err != nil || len(vs) != 2 || vs[0].Version != 2 {
		t.Fatalf("versions: %v %v", vs, err)
	}
	if want := []string{"extract.create", "extract.update"}; !slices.Equal(rec.actions, want) {
		t.Fatalf("audit: %v", rec.actions)
	}
}

func TestStaleVersionConflicts(t *testing.T) {
	e, _ := newEnv(t)
	x, _ := e.svc.Create(t.Context(), e.input())
	in := e.input()
	in.Version = 1
	if _, err := e.svc.Update(t.Context(), x.ID, in); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Update(t.Context(), x.ID, in); !errors.Is(err, extract.ErrConflict) {
		t.Fatalf("want conflict, got %v", err)
	}
}

func TestValidation(t *testing.T) {
	e, _ := newEnv(t)
	bad := map[string]func(*extract.Input){
		"empty name":     func(i *extract.Input) { i.Name = " " },
		"bad cron":       func(i *extract.Input) { i.Cron = "nope" },
		"too frequent":   func(i *extract.Input) { i.Cron = "* * * * *" },
		"bad zone":       func(i *extract.Input) { i.Timezone = "Mars/Base" },
		"staleness":      func(i *extract.Input) { i.MaxStaleness = time.Second },
		"quote in table": func(i *extract.Input) { i.SourceTable = "o'; drop" },
		"no table":       func(i *extract.Input) { i.SourceTable = "" },
		"unknown source": func(i *extract.Input) { i.DataSourceID = uuid.New() },
		"half window":    func(i *extract.Input) { i.WindowStart = "01:00" },
		"bad window":     func(i *extract.Input) { i.WindowStart, i.WindowEnd = "25:00", "02:00" },
		"append no mark": func(i *extract.Input) { i.Strategy = extract.StrategyAppend },
		"upsert no key": func(i *extract.Input) {
			i.Strategy = extract.StrategyUpsert
			i.StrategyCfg.WatermarkColumn = "updated_at"
		},
		"unknown strategy": func(i *extract.Input) { i.Strategy = "magic" },
		"model without id": func(i *extract.Input) { i.SourceKind = extract.SourceModel },
		"bad column":       func(i *extract.Input) { i.Columns = []string{"a;b"} },
		"filter on model":  func(i *extract.Input) { i.SourceKind = extract.SourceModel; i.Filter = "x = 1" },
		"negative limit":   func(i *extract.Input) { i.MaxRows = -1 },
		"unknown model":    func(i *extract.Input) { m := uuid.New(); i.SourceKind, i.ModelID = extract.SourceModel, &m },
	}
	for name, mod := range bad {
		in := e.input()
		mod(&in)
		if _, err := e.svc.Create(t.Context(), in); !errors.Is(err, extract.ErrInvalid) {
			t.Errorf("%s: want ErrInvalid, got %v", name, err)
		}
	}
	good := e.input()
	good.Strategy = extract.StrategyUpsert
	good.StrategyCfg = extract.StrategyConfig{WatermarkColumn: "updated_at", KeyColumns: []string{"id"}, LookbackSeconds: 3600}
	good.WindowStart, good.WindowEnd = "01:00", "05:00"
	if _, err := e.svc.Create(t.Context(), good); err != nil {
		t.Fatalf("valid upsert: %v", err)
	}
}

func TestDuplicateNameConflicts(t *testing.T) {
	e, _ := newEnv(t)
	if _, err := e.svc.Create(t.Context(), e.input()); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Create(t.Context(), e.input()); !errors.Is(err, extract.ErrConflict) {
		t.Fatalf("want conflict, got %v", err)
	}
}

func TestAuthorisation(t *testing.T) {
	e, _ := newEnv(t)
	ctx := t.Context()
	x, err := e.svc.Create(ctx, e.input())
	if err != nil {
		t.Fatal(err)
	}

	// Manage permission without manage rights on the data source.
	e.chk.levels[e.ds] = authz.LevelView
	if _, err := e.svc.Create(ctx, e.input()); !errors.Is(err, authz.ErrDenied) {
		t.Fatalf("create with view only: %v", err)
	}
	for name, fn := range map[string]func() error{
		"update":  func() error { in := e.input(); in.Version = 1; _, err := e.svc.Update(ctx, x.ID, in); return err },
		"pause":   func() error { _, err := e.svc.SetEnabled(ctx, x.ID, false); return err },
		"refresh": func() error { _, err := e.svc.RequestRefresh(ctx, x.ID); return err },
		"delete":  func() error { return e.svc.Delete(ctx, x.ID) },
		"mode": func() error {
			_, err := e.svc.SetMode(ctx, extract.ScopeDataSource, e.ds, extract.ModeAuto)
			return err
		},
	} {
		if err := fn(); !errors.Is(err, authz.ErrDenied) {
			t.Errorf("%s with view rights: %v", name, err)
		}
	}
	// ...but reading works.
	if _, err := e.svc.Get(ctx, x.ID); err != nil {
		t.Fatalf("get with view: %v", err)
	}
	if list, err := e.svc.List(ctx, nil); err != nil || len(list) != 1 {
		t.Fatalf("list with view: %v %v", list, err)
	}

	// Manage rights without the permission.
	e.chk.levels[e.ds] = authz.LevelManage
	e.chk.perms[authz.ExtractsManage] = false
	if _, err := e.svc.Create(ctx, e.input()); !errors.Is(err, authz.ErrDenied) {
		t.Fatalf("create without permission: %v", err)
	}

	// No access to the data source: the extract does not exist for the caller.
	e.chk.levels[e.ds] = authz.LevelNone
	if _, err := e.svc.Get(ctx, x.ID); !errors.Is(err, extract.ErrNotFound) {
		t.Fatalf("get without source access: %v", err)
	}
	if list, err := e.svc.List(ctx, nil); err != nil || len(list) != 0 {
		t.Fatalf("list without source access: %v %v", list, err)
	}
	if _, err := e.svc.GetMode(ctx, extract.ScopeDataSource, e.ds); !errors.Is(err, extract.ErrNotFound) {
		t.Fatalf("mode without source access: %v", err)
	}
	// No read permission at all.
	e.chk.perms[authz.ExtractsRead] = false
	if _, err := e.svc.List(ctx, nil); !errors.Is(err, authz.ErrDenied) {
		t.Fatalf("list without extracts.read: %v", err)
	}
}

func TestPauseResumeRefreshDelete(t *testing.T) {
	e, rec := newEnv(t)
	ctx := t.Context()
	x, _ := e.svc.Create(ctx, e.input())

	p, err := e.svc.SetEnabled(ctx, x.ID, false)
	if err != nil || p.Input.Enabled || p.NextRefresh != nil || p.Version != 2 {
		t.Fatalf("pause: %+v %v", p, err)
	}
	r, err := e.svc.SetEnabled(ctx, x.ID, true)
	if err != nil || !r.Input.Enabled || r.NextRefresh == nil {
		t.Fatalf("resume: %+v %v", r, err)
	}
	q, err := e.svc.RequestRefresh(ctx, x.ID)
	if err != nil || q.Status != extract.StatusQueued || q.RequestedAt == nil {
		t.Fatalf("refresh: %+v %v", q, err)
	}
	if _, err := e.svc.RequestRefresh(ctx, x.ID); !errors.Is(err, extract.ErrConflict) {
		t.Fatalf("second refresh: %v", err)
	}
	if err := e.svc.Delete(ctx, x.ID); err != nil {
		t.Fatal(err)
	}
	if len(e.pg.ids) != 1 || e.pg.ids[0] != x.ID {
		t.Fatalf("generations not purged: %v", e.pg.ids)
	}
	if _, err := e.svc.Get(ctx, x.ID); !errors.Is(err, extract.ErrNotFound) {
		t.Fatalf("after delete: %v", err)
	}
	want := []string{"extract.create", "extract.pause", "extract.resume", "extract.refresh.request", "extract.delete"}
	if !slices.Equal(rec.actions, want) {
		t.Fatalf("audit: %v", rec.actions)
	}
}

func TestRefreshNeedsStorage(t *testing.T) {
	e, _ := newEnv(t)
	off := extract.New(extract.Deps{DB: e.db.Pool, Checker: e.chk, Audit: &recorder{}})
	x, _ := off.Create(t.Context(), e.input())
	if _, err := off.RequestRefresh(t.Context(), x.ID); !errors.Is(err, extract.ErrInvalid) {
		t.Fatalf("refresh without storage: %v", err)
	}
	if _, err := off.SetMode(t.Context(), extract.ScopeDataSource, e.ds, extract.ModeAuto); !errors.Is(err, extract.ErrInvalid) {
		t.Fatalf("auto without storage: %v", err)
	}
	if m, err := off.SetMode(t.Context(), extract.ScopeDataSource, e.ds, extract.ModeLive); err != nil || m.Mode != "live" {
		t.Fatalf("live without storage: %v", err)
	}
}

func TestModes(t *testing.T) {
	e, rec := newEnv(t)
	ctx := t.Context()
	m, err := e.svc.GetMode(ctx, extract.ScopeDataSource, e.ds)
	if err != nil || m.Mode != extract.ModeLive {
		t.Fatalf("default: %+v %v", m, err)
	}
	if _, err := e.svc.SetMode(ctx, extract.ScopeDataSource, e.ds, "turbo"); !errors.Is(err, extract.ErrInvalid) {
		t.Fatalf("bad mode: %v", err)
	}
	if _, err := e.svc.SetMode(ctx, extract.ScopeDataSource, e.ds, extract.ModeAuto); err != nil {
		t.Fatal(err)
	}
	if m, _ = e.svc.GetMode(ctx, extract.ScopeDataSource, e.ds); m.Mode != extract.ModeAuto {
		t.Fatalf("after set: %+v", m)
	}
	if _, err := e.svc.GetMode(ctx, extract.ScopeDataSource, uuid.New()); !errors.Is(err, extract.ErrNotFound) {
		t.Fatalf("unknown scope: %v", err)
	}
	if !slices.Contains(rec.actions, "extract.mode.set") {
		t.Fatalf("not audited: %v", rec.actions)
	}
}

func TestModelExtractUsesModelDataSource(t *testing.T) {
	e, _ := newEnv(t)
	ctx := t.Context()
	model := uuid.New()
	if _, err := e.db.Pool.Exec(ctx, "INSERT INTO semantic_models (id, name, data_source, definition) VALUES ($1, 'sales', 'warehouse', '{}')", model); err != nil {
		t.Fatal(err)
	}
	in := extract.Input{Name: "Sales model", DataSourceID: uuid.New(), SourceKind: extract.SourceModel, ModelID: &model,
		Strategy: extract.StrategyFull, Cron: "0 3 * * *", Timezone: "UTC", MaxStaleness: 24 * time.Hour, Enabled: true}
	x, err := e.svc.Create(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	if x.DataSourceID != e.ds {
		t.Fatalf("data source %s, want the model's %s", x.DataSourceID, e.ds)
	}
	if m, err := e.svc.GetMode(ctx, extract.ScopeModel, model); err != nil || m.Mode != extract.ModeLive {
		t.Fatalf("model mode: %+v %v", m, err)
	}
}
