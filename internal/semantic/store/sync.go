// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package store

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/AxelBroberg/kpivia/internal/audit"
	"github.com/AxelBroberg/kpivia/internal/semantic"
	"github.com/AxelBroberg/kpivia/internal/semantic/queries"
)

// SyncOptions control Sync.
type SyncOptions struct {
	// Prune deletes stored models that are not in the desired set. Without
	// it they are kept, and the desired models are validated together with
	// them.
	Prune bool
	// DryRun computes and validates the changes but stores nothing.
	DryRun bool
	// Policies, if not nil, is the desired policy set. The models and the
	// policies are validated together, so a change that needs both (a new
	// dimension and a policy on it) succeeds in one step.
	Policies *semantic.PolicySet
}

// SyncPlan lists what Sync changed (or, with DryRun, would change), by name.
type SyncPlan struct {
	Created   []string
	Updated   []string
	Unchanged []string
	Deleted   []string
	// PoliciesChanged reports that the policy set was replaced.
	PoliciesChanged bool
}

// Empty reports whether nothing changed.
func (p SyncPlan) Empty() bool {
	return len(p.Created)+len(p.Updated)+len(p.Deleted) == 0 && !p.PoliciesChanged
}

var errDryRun = errors.New("dry run")

// Sync makes the stored models equal to desired, the way a git checkout of
// model files is meant to be applied (content as code). Models are matched
// by name; a model whose definition is already stored is left alone, so
// repeated syncs create no versions. All changes are validated as one
// project and applied in one transaction: either everything is stored or
// nothing is. Audit events are recorded per model, as for edits in the UI.
//
// Validation failures are *semantic.ValidationError, with issue paths that
// name the model ("orders: joins[0].model").
func (s *Store) Sync(ctx context.Context, desired []*semantic.Model, opts SyncOptions, actor *uuid.UUID) (SyncPlan, semantic.Issues, error) {
	seen := map[string]bool{}
	for _, m := range desired {
		if m == nil {
			return SyncPlan{}, nil, errors.New("sync: a model is missing")
		}
		if seen[m.Name] {
			return SyncPlan{}, nil, fmt.Errorf("sync: model %q appears twice", m.Name)
		}
		seen[m.Name] = true
	}

	var plan SyncPlan
	var issues semantic.Issues
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := queries.New(tx)
		if err := q.LockModels(ctx, lockID); err != nil {
			return err
		}
		stored, err := list(ctx, q)
		if err != nil {
			return err
		}
		byName := make(map[string]Model, len(stored))
		for _, m := range stored {
			byName[m.Model.Name] = m
		}

		final := make([]*semantic.Model, 0, len(desired)+len(stored))
		final = append(final, desired...)
		for _, m := range stored {
			if !seen[m.Model.Name] {
				if opts.Prune {
					plan.Deleted = append(plan.Deleted, m.Model.Name)
				} else {
					final = append(final, m.Model)
				}
			}
		}
		slices.SortFunc(final, func(a, b *semantic.Model) int { return strings.Compare(a.Name, b.Name) })

		cur, err := policies(ctx, q)
		if err != nil {
			return err
		}
		ps := cur.Set
		if opts.Policies != nil {
			ps = opts.Policies
		}
		issues = s.check(&semantic.Project{Version: semantic.CurrentVersion, Models: final}, ps, false)
		if err := issues.Err(); err != nil {
			return err
		}

		for _, m := range desired {
			def, err := json.Marshal(m)
			if err != nil {
				return err
			}
			old, exists := byName[m.Name]
			if !exists {
				plan.Created = append(plan.Created, m.Name)
				if opts.DryRun {
					continue
				}
				id, err := uuid.NewV7()
				if err != nil {
					return err
				}
				row, err := q.InsertModel(ctx, queries.InsertModelParams{ID: id, Name: m.Name, DataSource: m.DataSource, Definition: def, Actor: pgUUID(actor)})
				if err != nil {
					return conflict(err)
				}
				if err := q.InsertModelVersion(ctx, queries.InsertModelVersionParams{ModelID: id, Version: row.Version, Definition: def, Actor: pgUUID(actor)}); err != nil {
					return err
				}
				if err := s.record(ctx, tx, "semantic.model.create", modelTarget(id), map[string]any{"name": m.Name, "version": row.Version, "source": "sync"}); err != nil {
					return err
				}
				continue
			}
			oldDef, err := json.Marshal(old.Model)
			if err != nil {
				return err
			}
			if bytes.Equal(def, oldDef) {
				plan.Unchanged = append(plan.Unchanged, m.Name)
				continue
			}
			plan.Updated = append(plan.Updated, m.Name)
			if opts.DryRun {
				continue
			}
			row, err := q.UpdateModel(ctx, queries.UpdateModelParams{ID: old.ID, ExpectedVersion: int32(old.Version), Name: m.Name, DataSource: m.DataSource, Definition: def, Actor: pgUUID(actor)}) //nolint:gosec // Versions are small positive integers.
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrConflict
			}
			if err != nil {
				return conflict(err)
			}
			if err := q.InsertModelVersion(ctx, queries.InsertModelVersionParams{ModelID: old.ID, Version: row.Version, Definition: def, Actor: pgUUID(actor)}); err != nil {
				return err
			}
			if err := s.record(ctx, tx, "semantic.model.update", modelTarget(old.ID), map[string]any{"name": m.Name, "version": row.Version, "source": "sync"}); err != nil {
				return err
			}
		}

		for _, name := range plan.Deleted {
			if opts.DryRun {
				continue
			}
			old := byName[name]
			n, err := q.DeleteModel(ctx, queries.DeleteModelParams{ID: old.ID, ExpectedVersion: int32(old.Version)}) //nolint:gosec // Versions are small positive integers.
			if err != nil {
				return err
			}
			if n == 0 {
				return ErrConflict
			}
			if err := s.record(ctx, tx, "semantic.model.delete", modelTarget(old.ID), map[string]any{"name": name, "version": old.Version, "source": "sync"}); err != nil {
				return err
			}
		}

		if opts.Policies != nil {
			newDef, err := json.Marshal(opts.Policies)
			if err != nil {
				return err
			}
			curDef, err := json.Marshal(cur.Set)
			if err != nil {
				return err
			}
			if !bytes.Equal(newDef, curDef) {
				plan.PoliciesChanged = true
				if !opts.DryRun {
					row, err := q.SavePolicies(ctx, queries.SavePoliciesParams{Definition: newDef, Actor: pgUUID(actor), ExpectedVersion: int32(cur.Version)}) //nolint:gosec // Versions are small positive integers.
					if errors.Is(err, pgx.ErrNoRows) {
						return ErrConflict
					}
					if err != nil {
						return err
					}
					if err := q.InsertPolicyVersion(ctx, queries.InsertPolicyVersionParams{Version: row.Version, Definition: newDef, Actor: pgUUID(actor)}); err != nil {
						return err
					}
					if err := s.record(ctx, tx, "semantic.policies.update", audit.Target{Type: "data_policies"}, map[string]any{
						"version": row.Version, "row_policies": len(opts.Policies.Rows), "column_policies": len(opts.Policies.Columns), "source": "sync",
					}); err != nil {
						return err
					}
				}
			}
		}
		if opts.DryRun {
			return errDryRun
		}
		return nil
	})
	if errors.Is(err, errDryRun) {
		err = nil
	}
	return plan, issues, err
}
