// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package store

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/AxelBroberg/kpivia/internal/audit"
	"github.com/AxelBroberg/kpivia/internal/semantic"
	"github.com/AxelBroberg/kpivia/internal/semantic/queries"
)

// Policies is the stored policy set. Version is 0 before policies are
// first saved.
type Policies struct {
	Version   int
	Set       *semantic.PolicySet
	UpdatedBy *uuid.UUID
	UpdatedAt time.Time
}

// PolicyVersion is one historical policy set.
type PolicyVersion struct {
	Version   int
	Set       *semantic.PolicySet
	CreatedBy *uuid.UUID
	CreatedAt time.Time
}

// Policies returns the current policy set; an empty set at version 0 if
// none was saved.
func (s *Store) Policies(ctx context.Context) (Policies, error) {
	return policies(ctx, queries.New(s.pool))
}

func policies(ctx context.Context, q *queries.Queries) (Policies, error) {
	row, err := q.GetPolicies(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return Policies{Set: &semantic.PolicySet{}}, nil
	}
	if err != nil {
		return Policies{}, err
	}
	ps, err := decodePolicies(row.Definition)
	if err != nil {
		return Policies{}, err
	}
	return Policies{Version: int(row.Version), Set: ps, UpdatedBy: ptr(row.UpdatedBy), UpdatedAt: row.UpdatedAt}, nil
}

// SavePolicies validates ps against the stored models and replaces the
// policy set, which must still be at expectedVersion (0 for the first
// save). Validation failures are *semantic.ValidationError.
func (s *Store) SavePolicies(ctx context.Context, expectedVersion int, ps *semantic.PolicySet, actor *uuid.UUID) (Policies, semantic.Issues, error) {
	var out Policies
	var issues semantic.Issues
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := queries.New(tx)
		if err := q.LockModels(ctx, lockID); err != nil {
			return err
		}
		all, err := list(ctx, q)
		if err != nil {
			return err
		}
		issues = semantic.ValidatePolicies(project(all, nil), ps)
		if err := issues.Err(); err != nil {
			return err
		}
		def, err := json.Marshal(ps)
		if err != nil {
			return err
		}
		row, err := q.SavePolicies(ctx, queries.SavePoliciesParams{Definition: def, Actor: pgUUID(actor), ExpectedVersion: int32(expectedVersion)}) //nolint:gosec // Versions are small positive integers.
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrConflict
		}
		if err != nil {
			return err
		}
		if err := q.InsertPolicyVersion(ctx, queries.InsertPolicyVersionParams{Version: row.Version, Definition: def, Actor: pgUUID(actor)}); err != nil {
			return err
		}
		if err := s.record(ctx, tx, "semantic.policies.update", audit.Target{Type: "data_policies"}, map[string]any{
			"version": row.Version, "row_policies": len(ps.Rows), "column_policies": len(ps.Columns),
		}); err != nil {
			return err
		}
		out = Policies{Version: int(row.Version), Set: ps, UpdatedBy: ptr(row.UpdatedBy), UpdatedAt: row.UpdatedAt}
		return nil
	})
	return out, issues, err
}

// PolicyVersions returns the saved policy sets, newest first.
func (s *Store) PolicyVersions(ctx context.Context) ([]PolicyVersion, error) {
	rows, err := queries.New(s.pool).ListPolicyVersions(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]PolicyVersion, 0, len(rows))
	for _, r := range rows {
		ps, err := decodePolicies(r.Definition)
		if err != nil {
			return nil, err
		}
		out = append(out, PolicyVersion{Version: int(r.Version), Set: ps, CreatedBy: ptr(r.CreatedBy), CreatedAt: r.CreatedAt})
	}
	return out, nil
}

func decodePolicies(def json.RawMessage) (*semantic.PolicySet, error) {
	var ps semantic.PolicySet
	dec := json.NewDecoder(bytes.NewReader(def))
	dec.UseNumber()
	if err := dec.Decode(&ps); err != nil {
		return nil, err
	}
	return &ps, nil
}
