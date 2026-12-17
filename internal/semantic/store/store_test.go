// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package store_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/AxelBroberg/kpivia/internal/audit"
	"github.com/AxelBroberg/kpivia/internal/semantic"
	"github.com/AxelBroberg/kpivia/internal/semantic/store"
	"github.com/AxelBroberg/kpivia/internal/testutil/pgtest"
)

func TestMain(m *testing.M) { pgtest.Main(m) }

func customers() *semantic.Model {
	return &semantic.Model{
		Name: "customers", DataSource: "dw", Table: &semantic.TableRef{Name: "customers"},
		PrimaryKey: []string{"id"},
		Dimensions: []*semantic.Dimension{{Name: "id", Type: semantic.TypeInteger}, {Name: "country", Type: semantic.TypeString}},
	}
}

func orders() *semantic.Model {
	return &semantic.Model{
		Name: "orders", DataSource: "dw", Table: &semantic.TableRef{Schema: "shop", Name: "orders"},
		PrimaryKey: []string{"id"},
		Dimensions: []*semantic.Dimension{{Name: "id", Type: semantic.TypeInteger}, {Name: "customer_id", Type: semantic.TypeInteger}},
		Measures: []*semantic.Measure{{
			Name: "big_revenue", Agg: semantic.AggSum, Column: "amount",
			Filters: []*semantic.Filter{{Dimension: "customers.country", Op: semantic.OpIn, Values: []any{"SE", 9007199254740993}}},
		}},
		Joins: []*semantic.Join{{Model: "customers", Relationship: semantic.ManyToOne, On: []semantic.JoinKey{{From: "customer_id", To: "id"}}}},
	}
}

func TestStore(t *testing.T) {
	db := pgtest.New(t)
	s := store.New(db.Pool, semantic.ValidateOptions{})
	ctx := t.Context()
	actor := uuid.Must(uuid.NewV7())

	// orders joins customers, which does not exist yet.
	_, _, err := s.Create(ctx, orders(), &actor)
	var ve *semantic.ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("Create(orders) before customers: %v", err)
	}

	c, issues, err := s.Create(ctx, customers(), &actor)
	if err != nil || len(issues) != 0 || c.Version != 1 || *c.CreatedBy != actor {
		t.Fatalf("Create(customers) = %+v, %v, %v", c, issues, err)
	}
	o, _, err := s.Create(ctx, orders(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Create(ctx, customers(), nil); !errors.Is(err, semantic.ErrInvalidIdentifier) && !errors.As(err, &ve) {
		t.Fatalf("duplicate create: %v", err)
	}

	got, err := s.GetByName(ctx, "orders")
	if err != nil {
		t.Fatal(err)
	}
	vals := got.Model.Measures[0].Filters[0].Values
	if vals[0] != "SE" || vals[1] != json.Number("9007199254740993") {
		t.Errorf("filter values = %#v", vals)
	}

	// Deleting customers would break the join in orders.
	if _, err := s.Delete(ctx, c.ID, c.Version); !errors.As(err, &ve) {
		t.Fatalf("Delete(customers) while joined: %v", err)
	}

	// Optimistic concurrency.
	m := got.Model
	m.Label = "Orders"
	u, _, err := s.Update(ctx, o.ID, o.Version, m, &actor)
	if err != nil || u.Version != 2 || u.Model.Label != "Orders" {
		t.Fatalf("Update = %+v, %v", u, err)
	}
	if _, _, err := s.Update(ctx, o.ID, o.Version, m, &actor); !errors.Is(err, store.ErrConflict) {
		t.Fatalf("stale Update: %v", err)
	}
	if _, _, err := s.Update(ctx, uuid.Must(uuid.NewV7()), 1, m, nil); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("Update unknown: %v", err)
	}

	vs, err := s.Versions(ctx, o.ID)
	if err != nil || len(vs) != 2 || vs[0].Version != 2 || vs[1].Model.Label != "" {
		t.Fatalf("Versions = %+v, %v", vs, err)
	}

	p, err := s.Project(ctx)
	if err != nil || len(p.Models) != 2 || semantic.Validate(p, semantic.ValidateOptions{}).HasErrors() {
		t.Fatalf("Project = %+v, %v", p, err)
	}

	if _, err := s.Delete(ctx, o.ID, 2); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Get(ctx, o.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("Get after delete: %v", err)
	}
	if _, err := s.Delete(ctx, c.ID, c.Version); err != nil {
		t.Fatal(err)
	}
}

// TestConcurrentWrites checks that writers are serialised: two models that
// are each valid alone but conflict together (same name) never both land.
func TestConcurrentWrites(t *testing.T) {
	db := pgtest.New(t)
	s := store.New(db.Pool, semantic.ValidateOptions{})
	var wg sync.WaitGroup
	errs := make([]error, 8)
	for i := range errs {
		wg.Go(func() { _, _, errs[i] = s.Create(t.Context(), customers(), nil) })
	}
	wg.Wait()
	ok := 0
	for _, err := range errs {
		if err == nil {
			ok++
		}
	}
	if ok != 1 {
		t.Fatalf("%d concurrent creates succeeded, want 1: %v", ok, errs)
	}
}

type recorder struct{ events []audit.Event }

func (r *recorder) RecordTx(_ context.Context, _ pgx.Tx, e audit.Event) error {
	r.events = append(r.events, e)
	return e.Validate()
}

// A dimension made from a group is audited twice in the change's own
// transaction: as the model update it is, and as the event that names the
// dimension, so the log answers who added a band and when (#148).
func TestUpdateWithEventIsAudited(t *testing.T) {
	db := pgtest.New(t)
	rec := &recorder{}
	who := uuid.Must(uuid.NewV7())
	s := store.New(db.Pool, semantic.ValidateOptions{}, store.WithAudit(rec, func(context.Context) audit.Actor {
		return audit.Actor{Type: audit.ActorUser, ID: who.String()}
	}))
	ctx := t.Context()
	c, _, err := s.Create(ctx, customers(), &who)
	if err != nil {
		t.Fatal(err)
	}
	next := customers()
	next.Dimensions = append(next.Dimensions, &semantic.Dimension{Name: "band", Type: semantic.TypeString, Expr: "'x'"})
	u, _, err := s.UpdateWithEvent(ctx, c.ID, c.Version, next, &who, "semantic.dimension.create_from_group", map[string]any{"dimension": "band", "method": "edges"})
	if err != nil || u.Version != 2 {
		t.Fatalf("UpdateWithEvent = %+v, %v", u, err)
	}
	var got []string
	for _, e := range rec.events {
		got = append(got, e.Action)
	}
	want := "semantic.model.create,semantic.model.update,semantic.dimension.create_from_group"
	if strings.Join(got, ",") != want {
		t.Fatalf("audit actions = %v, want %s", got, want)
	}
	last := rec.events[len(rec.events)-1]
	if last.Details["dimension"] != "band" || last.Details["model"] != "customers" || last.Target.ID != c.ID.String() {
		t.Fatalf("event = %+v", last)
	}
	// A stale version stores and audits nothing.
	n := len(rec.events)
	if _, _, err := s.UpdateWithEvent(ctx, c.ID, c.Version, next, &who, "semantic.dimension.create_from_group", nil); !errors.Is(err, store.ErrConflict) {
		t.Fatalf("stale UpdateWithEvent: %v", err)
	}
	if len(rec.events) != n {
		t.Fatalf("a failed update was audited: %v", rec.events[n:])
	}
}
