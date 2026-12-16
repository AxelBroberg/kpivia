package content

import (
	"context"
	"encoding/json"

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
	return ItemDefinition{ID: r.ID, Kind: r.Kind, CollectionID: r.CollectionID, Name: r.Name, Definition: r.Definition}
}
