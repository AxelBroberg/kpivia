// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package content

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"

	"github.com/AxelBroberg/kpivia/internal/authz"
	"github.com/AxelBroberg/kpivia/internal/content/queries"
)

// ItemDefinition is an item with its stored definition.
type ItemDefinition struct {
	ID           uuid.UUID
	Kind         string
	CollectionID *uuid.UUID
	Name         string
	Definition   json.RawMessage
	// CreatedBy is the ID of the user who made the item.
	CreatedBy string
	UpdatedAt time.Time
}

// ListViewableDefinitions returns the items of the given kinds, with their
// definitions, that the subject can view: through their own grant or through
// a visible collection. It never returns an item the subject could not open
// (same rules as GetItem), so lineage built from it cannot reveal one.
func (s *Service) ListViewableDefinitions(ctx context.Context, kinds ...string) ([]ItemDefinition, error) {
	rows, err := s.q.ListItemDefinitions(ctx, kinds)
	if err != nil {
		return nil, err
	}
	cols, err := s.ListCollections(ctx)
	if err != nil {
		return nil, err
	}
	visibleCol := make(map[uuid.UUID]bool, len(cols))
	for _, c := range cols {
		visibleCol[c.ID] = true
	}
	byKind := map[string][]uuid.UUID{}
	for _, r := range rows {
		if r.CollectionID != nil && visibleCol[*r.CollectionID] {
			continue
		}
		byKind[r.Kind] = append(byKind[r.Kind], r.ID)
	}
	own := map[uuid.UUID]bool{}
	for k, ids := range byKind {
		got, err := s.deps.Checker.Filter(ctx, authz.LevelView, k, ids)
		if err != nil {
			return nil, err
		}
		for _, id := range got {
			own[id] = true
		}
	}
	out := make([]ItemDefinition, 0, len(rows))
	for _, r := range rows {
		if (r.CollectionID != nil && visibleCol[*r.CollectionID]) || own[r.ID] {
			out = append(out, toItemDefinition(r))
		}
	}
	return out, nil
}

func toItemDefinition(r queries.ListItemDefinitionsRow) ItemDefinition {
	return ItemDefinition{ID: r.ID, Kind: r.Kind, CollectionID: r.CollectionID, Name: r.Name, Definition: r.Definition, CreatedBy: r.CreatedBy, UpdatedAt: r.UpdatedAt}
}

// ListAllDefinitions returns every item of the given kinds with its
// definition, without checking access. It is for work done on behalf of the
// instance, such as telling owners that a change affects their content; its
// result must not be shown to a user as it is.
func (s *Service) ListAllDefinitions(ctx context.Context, kinds ...string) ([]ItemDefinition, error) {
	rows, err := s.q.ListItemDefinitions(ctx, kinds)
	if err != nil {
		return nil, err
	}
	out := make([]ItemDefinition, len(rows))
	for i, r := range rows {
		out[i] = toItemDefinition(r)
	}
	return out, nil
}
