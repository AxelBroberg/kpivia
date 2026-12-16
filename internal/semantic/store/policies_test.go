// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package store_test

import (
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/AxelBroberg/kpivia/internal/semantic"
	"github.com/AxelBroberg/kpivia/internal/semantic/store"
	"github.com/AxelBroberg/kpivia/internal/testutil/pgtest"
)

func TestPolicies(t *testing.T) {
	db := pgtest.New(t)
	s := store.New(db.Pool, semantic.ValidateOptions{})
	ctx := t.Context()
	actor := uuid.Must(uuid.NewV7())

	empty, err := s.Policies(ctx)
	if err != nil || empty.Version != 0 || len(empty.Set.Rows)+len(empty.Set.Columns) != 0 {
		t.Fatalf("Policies() before save = %+v, %v", empty, err)
	}
	ps := &semantic.PolicySet{
		Rows: []*semantic.RowPolicy{{Name: "own_country", Model: "customers", Filters: []*semantic.PolicyFilter{
			{Dimension: "country", Op: semantic.OpIn, UserAttribute: "country"},
			{Dimension: "id", Op: semantic.OpNeq, Values: []any{9007199254740993}},
		}}},
		Columns: []*semantic.ColumnPolicy{{Name: "no_country", Model: "customers", Dimensions: []string{"country"}, Action: semantic.ColumnMask, ExemptGroups: []string{"hr"}}},
	}
	// Unknown model.
	var ve *semantic.ValidationError
	if _, _, err := s.SavePolicies(ctx, 0, ps, &actor); !errors.As(err, &ve) {
		t.Fatalf("SavePolicies without models: %v", err)
	}
	c, _, err := s.Create(ctx, customers(), &actor)
	if err != nil {
		t.Fatal(err)
	}
	saved, _, err := s.SavePolicies(ctx, 0, ps, &actor)
	if err != nil || saved.Version != 1 || *saved.UpdatedBy != actor {
		t.Fatalf("SavePolicies = %+v, %v", saved, err)
	}
	// A second "first" save and a stale version conflict.
	if _, _, err := s.SavePolicies(ctx, 0, ps, nil); !errors.Is(err, store.ErrConflict) {
		t.Errorf("SavePolicies(0) again: %v", err)
	}
	if _, _, err := s.SavePolicies(ctx, 7, ps, nil); !errors.Is(err, store.ErrConflict) {
		t.Errorf("SavePolicies(stale): %v", err)
	}
	ps.Columns = nil
	if saved, _, err = s.SavePolicies(ctx, 1, ps, nil); err != nil || saved.Version != 2 {
		t.Fatalf("SavePolicies(1) = %+v, %v", saved, err)
	}
	got, err := s.Policies(ctx)
	if err != nil || got.Version != 2 || len(got.Set.Rows) != 1 || len(got.Set.Columns) != 0 {
		t.Fatalf("Policies() = %+v, %v", got, err)
	}
	// Large integers survive the round trip exactly.
	if v := got.Set.Rows[0].Filters[1].Values[0]; v.(interface{ String() string }).String() != "9007199254740993" {
		t.Errorf("value = %v", v)
	}
	vs, err := s.PolicyVersions(ctx)
	if err != nil || len(vs) != 2 || vs[0].Version != 2 || len(vs[1].Set.Columns) != 1 {
		t.Fatalf("PolicyVersions = %+v, %v", vs, err)
	}

	// Models cannot change under the policies.
	m := customers()
	m.Dimensions = m.Dimensions[:1] // drops country
	if _, _, err := s.Update(ctx, c.ID, c.Version, m, nil); !errors.As(err, &ve) {
		t.Errorf("Update removing a policy dimension: %v", err)
	}
	if _, err := s.Delete(ctx, c.ID, c.Version); !errors.As(err, &ve) {
		t.Errorf("Delete of a model with policies: %v", err)
	}
	// Once the policies no longer need it, it can go.
	if _, _, err := s.SavePolicies(ctx, 2, &semantic.PolicySet{}, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Delete(ctx, c.ID, c.Version); err != nil {
		t.Errorf("Delete: %v", err)
	}
}
