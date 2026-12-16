// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package store_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/AxelBroberg/kpivia/internal/semantic"
	"github.com/AxelBroberg/kpivia/internal/semantic/store"
	"github.com/AxelBroberg/kpivia/internal/testutil/pgtest"
)

func TestSync(t *testing.T) {
	db := pgtest.New(t)
	s := store.New(db.Pool, semantic.ValidateOptions{})
	ctx := t.Context()
	actor := uuid.Must(uuid.NewV7())

	// A fresh installation: both models are created, orders joins customers.
	plan, _, err := s.Sync(ctx, []*semantic.Model{orders(), customers()}, store.SyncOptions{}, &actor)
	if err != nil || !slices.Equal(plan.Created, []string{"orders", "customers"}) || len(plan.Updated)+len(plan.Deleted)+len(plan.Unchanged) != 0 {
		t.Fatalf("first Sync = %+v, %v", plan, err)
	}
	stored, err := s.GetByName(ctx, "orders")
	if err != nil || stored.Version != 1 {
		t.Fatalf("GetByName = %+v, %v", stored, err)
	}

	// Syncing again changes nothing, not even versions.
	plan, _, err = s.Sync(ctx, []*semantic.Model{orders(), customers()}, store.SyncOptions{}, &actor)
	if err != nil || !plan.Empty() || len(plan.Unchanged) != 2 {
		t.Fatalf("second Sync = %+v, %v", plan, err)
	}
	if again, _ := s.GetByName(ctx, "orders"); again.Version != 1 {
		t.Errorf("orders version = %d after an unchanged sync, want 1", again.Version)
	}

	// A changed model becomes a new version; the dry run reports it only.
	changed := orders()
	changed.Description = "Sales orders"
	plan, _, err = s.Sync(ctx, []*semantic.Model{changed, customers()}, store.SyncOptions{DryRun: true}, &actor)
	if err != nil || !slices.Equal(plan.Updated, []string{"orders"}) {
		t.Fatalf("dry-run Sync = %+v, %v", plan, err)
	}
	if got, _ := s.GetByName(ctx, "orders"); got.Version != 1 || got.Model.Description != "" {
		t.Fatalf("dry run stored something: %+v", got)
	}
	if plan, _, err = s.Sync(ctx, []*semantic.Model{changed, customers()}, store.SyncOptions{}, &actor); err != nil || !slices.Equal(plan.Updated, []string{"orders"}) {
		t.Fatalf("Sync(update) = %+v, %v", plan, err)
	}
	if got, _ := s.GetByName(ctx, "orders"); got.Version != 2 || got.Model.Description != "Sales orders" {
		t.Fatalf("orders after update = %+v", got)
	}
	// Large filter values survive the round trip, so a sync of the same
	// definition stays a no-op.
	if plan, _, err = s.Sync(ctx, []*semantic.Model{changed, customers()}, store.SyncOptions{}, &actor); err != nil || !plan.Empty() {
		t.Fatalf("Sync after update = %+v, %v", plan, err)
	}

	// Models missing from the files are kept, and validated with, unless pruned.
	if plan, _, err = s.Sync(ctx, []*semantic.Model{changed}, store.SyncOptions{}, &actor); err != nil || !plan.Empty() {
		t.Fatalf("Sync without customers = %+v, %v", plan, err)
	}
	// Pruning customers while orders still joins it is refused, whole.
	var ve *semantic.ValidationError
	_, issues, err := s.Sync(ctx, []*semantic.Model{changed}, store.SyncOptions{Prune: true}, &actor)
	if !errors.As(err, &ve) || !slices.ContainsFunc(issues, func(i semantic.Issue) bool { return i.Path == "orders: joins[0].model" }) {
		t.Fatalf("Sync(prune) with a dangling join: %v, %v", issues, err)
	}
	if _, err := s.GetByName(ctx, "customers"); err != nil {
		t.Fatalf("a refused sync deleted customers: %v", err)
	}
	// Dropping the join and pruning in one sync works.
	standalone := orders()
	standalone.Joins = nil
	standalone.Measures[0].Filters = nil
	plan, _, err = s.Sync(ctx, []*semantic.Model{standalone}, store.SyncOptions{Prune: true}, &actor)
	if err != nil || !slices.Equal(plan.Updated, []string{"orders"}) || !slices.Equal(plan.Deleted, []string{"customers"}) {
		t.Fatalf("Sync(prune) = %+v, %v", plan, err)
	}
	if _, err := s.GetByName(ctx, "customers"); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("customers after prune: %v", err)
	}

	// Duplicate names are refused up front.
	if _, _, err := s.Sync(ctx, []*semantic.Model{customers(), customers()}, store.SyncOptions{}, nil); err == nil {
		t.Error("Sync accepted two models with the same name")
	}
}

func TestSyncPolicies(t *testing.T) {
	db := pgtest.New(t)
	s := store.New(db.Pool, semantic.ValidateOptions{})
	ctx := t.Context()

	ps := &semantic.PolicySet{Rows: []*semantic.RowPolicy{{
		Name: "own_country", Model: "customers",
		Filters: []*semantic.PolicyFilter{{Dimension: "country", Op: semantic.OpIn, UserAttribute: "country"}},
	}}}
	// A policy on a model that is not there is refused, and nothing is stored.
	var ve *semantic.ValidationError
	if _, _, err := s.Sync(ctx, []*semantic.Model{orders()}, store.SyncOptions{Policies: ps}, nil); !errors.As(err, &ve) {
		t.Fatalf("Sync with a dangling policy: %v", err)
	}
	if ms, _ := s.List(ctx); len(ms) != 0 {
		t.Fatalf("a refused sync stored %d models", len(ms))
	}
	// Models and the policy that needs them go in together.
	plan, _, err := s.Sync(ctx, []*semantic.Model{orders(), customers()}, store.SyncOptions{Policies: ps}, nil)
	if err != nil || !plan.PoliciesChanged {
		t.Fatalf("Sync = %+v, %v", plan, err)
	}
	if got, _ := s.Policies(ctx); got.Version != 1 || len(got.Set.Rows) != 1 {
		t.Fatalf("Policies = %+v", got)
	}
	// The same policies again change nothing; nil leaves them alone.
	for _, p := range []*semantic.PolicySet{ps, nil} {
		plan, _, err = s.Sync(ctx, []*semantic.Model{orders(), customers()}, store.SyncOptions{Policies: p}, nil)
		if err != nil || !plan.Empty() {
			t.Fatalf("repeat Sync = %+v, %v", plan, err)
		}
	}
	// Removing the policy dimension from the model while the policy stays is refused.
	broken := customers()
	broken.Dimensions = broken.Dimensions[:1]
	plain := orders()
	plain.Measures[0].Filters = nil
	if _, _, err := s.Sync(ctx, []*semantic.Model{plain, broken}, store.SyncOptions{}, nil); !errors.As(err, &ve) {
		t.Fatalf("Sync removing a protected dimension: %v", err)
	}
	// Replacing the policies with none lifts it.
	plan, _, err = s.Sync(ctx, []*semantic.Model{plain, broken}, store.SyncOptions{Policies: &semantic.PolicySet{}}, nil)
	if err != nil || !plan.PoliciesChanged {
		t.Fatalf("Sync(drop policy) = %+v, %v", plan, err)
	}
}
