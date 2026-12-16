// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package content

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/AxelBroberg/kpivia/internal/authz"
	"github.com/AxelBroberg/kpivia/internal/content/queries"
)

// CreateItem stores a new item of kind in collection (nil: the root, where
// only its owner and admins see it). Creating in a collection needs edit
// access on it; the creator gets manage on the item. The first version is
// stored with it.
func (s *Service) CreateItem(ctx context.Context, kind string, collection *uuid.UUID, in ItemInput) (Item, error) {
	if err := s.validateInput(kind, &in); err != nil {
		return Item{}, err
	}
	if collection != nil {
		if err := s.requireCollection(ctx, authz.LevelEdit, *collection); err != nil {
			return Item{}, err
		}
	}
	id, err := uuid.NewV7()
	if err != nil {
		return Item{}, err
	}
	actor := s.actorID(ctx)
	var row itemRow
	err = s.inTx(ctx, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		created, err := q.CreateItem(ctx, queries.CreateItemParams{
			ID: id, Kind: kind, CollectionID: collection, Name: in.Name, Description: in.Description,
			Definition: in.Definition, Actor: actor,
		})
		if err != nil {
			return mapDBError(err)
		}
		row = itemRow(created)
		if err := q.CreateVersion(ctx, queries.CreateVersionParams{
			ItemID: id, Version: 1, Name: in.Name, Description: in.Description, Definition: in.Definition,
			Comment: in.Comment, CreatedBy: actor,
		}); err != nil {
			return err
		}
		return s.record(ctx, tx, "content.create", kind, id, map[string]any{"name": in.Name, "collection": idString(collection)})
	})
	if err != nil {
		return Item{}, err
	}
	if err := s.deps.Grants.GrantCreator(ctx, authz.Resource{Type: kind, ID: id}, authz.LevelManage); err != nil {
		return Item{}, err
	}
	return toItem(row), nil
}

// GetItem returns an item the subject can view.
func (s *Service) GetItem(ctx context.Context, kind string, id uuid.UUID) (Item, error) {
	row, err := s.load(ctx, s.q, kind, id)
	if err != nil {
		return Item{}, err
	}
	if err := s.requireItem(ctx, authz.LevelView, kind, id, row.CollectionID); err != nil {
		return Item{}, err
	}
	return toItem(row), nil
}

func (s *Service) load(ctx context.Context, q *queries.Queries, kind string, id uuid.UUID) (itemRow, error) {
	row, err := q.GetItem(ctx, queries.GetItemParams{ID: id, Kind: kind})
	if errors.Is(err, pgx.ErrNoRows) {
		return row, fmt.Errorf("%w: %s", ErrNotFound, kind)
	}
	return row, err
}

// UpdateItem changes an item's name, description and definition. It needs
// edit access. version is the version the caller based the change on; if
// someone saved since, it fails with ErrConflict. A save that changes nothing
// returns the item without a new version.
func (s *Service) UpdateItem(ctx context.Context, kind string, id uuid.UUID, version int, in ItemInput) (Item, error) {
	if err := s.validateInput(kind, &in); err != nil {
		return Item{}, err
	}
	var out itemRow
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		cur, err := q.GetItemForUpdate(ctx, queries.GetItemForUpdateParams{ID: id, Kind: kind})
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("%w: %s", ErrNotFound, kind)
		}
		if err != nil {
			return err
		}
		if err := s.requireItem(ctx, authz.LevelEdit, kind, id, cur.CollectionID); err != nil {
			return err
		}
		if int(cur.Version) != version {
			return fmt.Errorf("%w: it was changed by someone else (now version %d); reload and try again", ErrConflict, cur.Version)
		}
		if cur.Name == in.Name && cur.Description == in.Description && jsonEqual(cur.Definition, in.Definition) {
			out = itemRow(cur)
			return nil
		}
		updated, err := q.UpdateItem(ctx, queries.UpdateItemParams{
			ID: id, Name: in.Name, Description: in.Description, Definition: in.Definition, Actor: s.actorID(ctx),
		})
		if err != nil {
			return err
		}
		out = itemRow(updated)
		if err := q.CreateVersion(ctx, queries.CreateVersionParams{
			ItemID: id, Version: out.Version, Name: in.Name, Description: in.Description,
			Definition: in.Definition, Comment: in.Comment, CreatedBy: s.actorID(ctx),
		}); err != nil {
			return err
		}
		return s.record(ctx, tx, "content.update", kind, id, map[string]any{"name": in.Name, "version": out.Version})
	})
	if err != nil {
		return Item{}, err
	}
	return toItem(out), nil
}

// MoveItem moves an item to another collection (nil: the root). It needs
// edit access on the item and on the destination.
func (s *Service) MoveItem(ctx context.Context, kind string, id uuid.UUID, to *uuid.UUID) (Item, error) {
	var out itemRow
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		cur, err := q.GetItemForUpdate(ctx, queries.GetItemForUpdateParams{ID: id, Kind: kind})
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("%w: %s", ErrNotFound, kind)
		}
		if err != nil {
			return err
		}
		if err := s.requireItem(ctx, authz.LevelEdit, kind, id, cur.CollectionID); err != nil {
			return err
		}
		if to != nil {
			if err := s.requireCollection(ctx, authz.LevelEdit, *to); err != nil {
				return err
			}
		}
		if sameID(cur.CollectionID, to) {
			out = itemRow(cur)
			return nil
		}
		moved, err := q.MoveItem(ctx, queries.MoveItemParams{ID: id, CollectionID: to})
		if err != nil {
			return mapDBError(err)
		}
		out = itemRow(moved)
		return s.record(ctx, tx, "content.move", kind, id, map[string]any{"from": idString(cur.CollectionID), "to": idString(to)})
	})
	if err != nil {
		return Item{}, err
	}
	return toItem(out), nil
}

// DeleteItem deletes an item and its history. It needs manage access.
func (s *Service) DeleteItem(ctx context.Context, kind string, id uuid.UUID) error {
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		cur, err := q.GetItemForUpdate(ctx, queries.GetItemForUpdateParams{ID: id, Kind: kind})
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("%w: %s", ErrNotFound, kind)
		}
		if err != nil {
			return err
		}
		if err := s.requireItem(ctx, authz.LevelManage, kind, id, cur.CollectionID); err != nil {
			return err
		}
		if _, err := q.DeleteItem(ctx, queries.DeleteItemParams{ID: id, Kind: kind}); err != nil {
			return err
		}
		return s.record(ctx, tx, "content.delete", kind, id, map[string]any{"name": cur.Name})
	})
	if err != nil {
		return err
	}
	return s.deps.Grants.RemoveResource(ctx, authz.Resource{Type: kind, ID: id})
}

// ListItems returns the items of kind (all kinds when empty) in a collection,
// or at the root when collection is nil, that the subject can view.
func (s *Service) ListItems(ctx context.Context, kind string, collection *uuid.UUID) ([]ItemSummary, error) {
	rows, err := s.q.ListItems(ctx, queries.ListItemsParams{Kind: kind, Root: collection == nil, CollectionID: collection})
	if err != nil {
		return nil, err
	}
	whole := false
	if collection != nil {
		whole, err = s.canCollection(ctx, authz.LevelView, *collection)
		if err != nil {
			return nil, err
		}
	}
	out := make([]ItemSummary, 0, len(rows))
	if whole {
		for _, r := range rows {
			out = append(out, toSummary(r))
		}
		return out, nil
	}
	// Only items with a grant of their own: group ids by kind for Filter.
	byKind := map[string][]uuid.UUID{}
	for _, r := range rows {
		byKind[r.Kind] = append(byKind[r.Kind], r.ID)
	}
	allowed := map[uuid.UUID]bool{}
	for k, ids := range byKind {
		got, err := s.deps.Checker.Filter(ctx, authz.LevelView, k, ids)
		if err != nil {
			return nil, err
		}
		for _, id := range got {
			allowed[id] = true
		}
	}
	for _, r := range rows {
		if allowed[r.ID] {
			out = append(out, toSummary(r))
		}
	}
	return out, nil
}

func toSummary(r queries.ListItemsRow) ItemSummary {
	return ItemSummary{ID: r.ID, Kind: r.Kind, CollectionID: r.CollectionID, Name: r.Name, Description: r.Description,
		Version: int(r.Version), CreatedBy: r.CreatedBy, UpdatedBy: r.UpdatedBy, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt}
}

// ItemAccess returns the grants set on an item itself. It needs manage
// access.
func (s *Service) ItemAccess(ctx context.Context, kind string, id uuid.UUID) ([]authz.ResourceGrant, error) {
	row, err := s.load(ctx, s.q, kind, id)
	if err != nil {
		return nil, err
	}
	if err := s.requireItem(ctx, authz.LevelManage, kind, id, row.CollectionID); err != nil {
		return nil, err
	}
	return s.deps.Grants.ListGrants(ctx, authz.Resource{Type: kind, ID: id})
}

// SetItemAccess sets (or, with LevelNone, removes) a principal's level on an
// item. It needs manage access.
func (s *Service) SetItemAccess(ctx context.Context, kind string, id uuid.UUID, p authz.Principal, level authz.Level) error {
	row, err := s.load(ctx, s.q, kind, id)
	if err != nil {
		return err
	}
	if err := s.requireItem(ctx, authz.LevelManage, kind, id, row.CollectionID); err != nil {
		return err
	}
	return s.deps.Grants.Grant(ctx, authz.Resource{Type: kind, ID: id}, p, level)
}

// RequireItem returns nil when the caller holds at least level on an item,
// directly or through its collection, and ErrNotFound when they cannot see it.
// Other modules use it to guard their own settings for an item.
func (s *Service) RequireItem(ctx context.Context, level authz.Level, kind string, id uuid.UUID) error {
	row, err := s.load(ctx, s.q, kind, id)
	if err != nil {
		return err
	}
	return s.requireItem(ctx, level, kind, id, row.CollectionID)
}
