// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package content

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/AxelBroberg/kpivia/internal/authz"
	"github.com/AxelBroberg/kpivia/internal/content/queries"
)

// CollectionInput is the editable content of a collection.
type CollectionInput struct {
	ParentID    *uuid.UUID
	Name        string
	Description string
}

func (s *Service) checkCollectionInput(in CollectionInput) error {
	if err := checkName(in.Name, "name"); err != nil {
		return err
	}
	if len([]rune(in.Description)) > MaxDescriptionLen {
		return fmt.Errorf("%w: description is longer than %d characters", ErrInvalid, MaxDescriptionLen)
	}
	return nil
}

// CreateCollection creates a collection under in.ParentID (or at the root).
// Creating below a collection needs edit access on it; the creator gets
// manage on the new collection.
func (s *Service) CreateCollection(ctx context.Context, in CollectionInput) (Collection, error) {
	if err := s.checkCollectionInput(in); err != nil {
		return Collection{}, err
	}
	if in.ParentID != nil {
		if err := s.requireCollection(ctx, authz.LevelEdit, *in.ParentID); err != nil {
			return Collection{}, err
		}
	}
	id, err := uuid.NewV7()
	if err != nil {
		return Collection{}, err
	}
	var row queries.Collection
	err = s.inTx(ctx, func(tx pgx.Tx) error {
		var err error
		row, err = s.q.WithTx(tx).CreateCollection(ctx, queries.CreateCollectionParams{
			ID: id, ParentID: in.ParentID, Name: in.Name, Description: in.Description, CreatedBy: s.actorID(ctx),
		})
		if err != nil {
			return mapDBError(err)
		}
		return s.record(ctx, tx, "collection.create", CollectionResource, id, map[string]any{"name": in.Name})
	})
	if err != nil {
		return Collection{}, err
	}
	if err := s.deps.Grants.GrantCreator(ctx, authz.Resource{Type: CollectionResource, ID: id}, authz.LevelManage); err != nil {
		return Collection{}, err
	}
	return toCollection(row), nil
}

// ListCollections returns the collections the subject can see: those they
// hold a grant on and everything below them, by name.
func (s *Service) ListCollections(ctx context.Context) ([]Collection, error) {
	rows, err := s.q.ListCollections(ctx)
	if err != nil {
		return nil, err
	}
	ids := make([]uuid.UUID, len(rows))
	for i, r := range rows {
		ids[i] = r.ID
	}
	granted, err := s.deps.Checker.Filter(ctx, authz.LevelView, CollectionResource, ids)
	if err != nil {
		return nil, err
	}
	visible := make(map[uuid.UUID]bool, len(rows))
	for _, id := range granted {
		visible[id] = true
	}
	parent := make(map[uuid.UUID]*uuid.UUID, len(rows))
	for _, r := range rows {
		parent[r.ID] = r.ParentID
	}
	// A collection is visible when it or an ancestor is granted. Parents
	// form a tree (cycles are refused on write), so the walk ends.
	var seen func(id uuid.UUID, depth int) bool
	seen = func(id uuid.UUID, depth int) bool {
		if visible[id] {
			return true
		}
		p := parent[id]
		return p != nil && depth < len(rows) && seen(*p, depth+1)
	}
	out := make([]Collection, 0, len(granted))
	for _, r := range rows {
		if seen(r.ID, 0) {
			out = append(out, toCollection(r))
		}
	}
	return out, nil
}

// CollectionDetail is a collection with the visible path leading to it.
type CollectionDetail struct {
	Collection
	// Ancestors run from the outermost visible ancestor to the parent.
	Ancestors []Collection
}

// GetCollection returns a collection the subject can view.
func (s *Service) GetCollection(ctx context.Context, id uuid.UUID) (CollectionDetail, error) {
	if err := s.requireCollection(ctx, authz.LevelView, id); err != nil {
		return CollectionDetail{}, err
	}
	row, err := s.q.GetCollection(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return CollectionDetail{}, fmt.Errorf("%w: collection", ErrNotFound)
	}
	if err != nil {
		return CollectionDetail{}, err
	}
	d := CollectionDetail{Collection: toCollection(row), Ancestors: []Collection{}}
	chain, err := s.chain(ctx, s.q, id)
	if err != nil {
		return CollectionDetail{}, err
	}
	up := chain[1:]
	visible, err := s.deps.Checker.Filter(ctx, authz.LevelView, CollectionResource, up)
	if err != nil {
		return CollectionDetail{}, err
	}
	// An ancestor is shown only if the subject could see it on its own
	// (a grant above it), so the path never reveals hidden names.
	can := make(map[uuid.UUID]bool, len(up))
	for _, v := range visible {
		can[v] = true
	}
	shown := false
	for _, aid := range slices.Backward(up) {
		if can[aid] {
			shown = true
		}
		if !shown {
			continue
		}
		a, err := s.q.GetCollection(ctx, aid)
		if err != nil {
			return CollectionDetail{}, err
		}
		d.Ancestors = append(d.Ancestors, toCollection(a))
	}
	return d, nil
}

// UpdateCollection renames, describes and moves a collection. It needs edit
// access on the collection and, when moving, on the new parent.
func (s *Service) UpdateCollection(ctx context.Context, id uuid.UUID, in CollectionInput) (Collection, error) {
	if err := s.checkCollectionInput(in); err != nil {
		return Collection{}, err
	}
	if err := s.requireCollection(ctx, authz.LevelEdit, id); err != nil {
		return Collection{}, err
	}
	var row queries.Collection
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		cur, err := q.GetCollection(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("%w: collection", ErrNotFound)
		}
		if err != nil {
			return err
		}
		moved := !sameID(cur.ParentID, in.ParentID)
		if moved {
			if in.ParentID != nil {
				if err := s.requireCollection(ctx, authz.LevelEdit, *in.ParentID); err != nil {
					return err
				}
				below, err := q.CollectionDescendants(ctx, id)
				if err != nil {
					return err
				}
				if slices.Contains(below, *in.ParentID) {
					return fmt.Errorf("%w: a collection cannot be moved into itself or its own subcollections", ErrInvalid)
				}
			} else if err := s.requireRootMove(ctx, id); err != nil {
				return err
			}
		}
		row, err = q.UpdateCollection(ctx, queries.UpdateCollectionParams{
			ID: id, ParentID: in.ParentID, Name: in.Name, Description: in.Description,
		})
		if err != nil {
			return mapDBError(err)
		}
		action := "collection.update"
		details := map[string]any{"name": in.Name}
		if moved {
			action = "collection.move"
			details["from"] = idString(cur.ParentID)
			details["to"] = idString(in.ParentID)
		}
		return s.record(ctx, tx, action, CollectionResource, id, details)
	})
	if err != nil {
		return Collection{}, err
	}
	return toCollection(row), nil
}

// requireRootMove: moving a collection to the root makes only its own
// grants apply, so it needs manage on it.
func (s *Service) requireRootMove(ctx context.Context, id uuid.UUID) error {
	return s.requireCollection(ctx, authz.LevelManage, id)
}

// DeleteCollection deletes an empty collection. It needs manage access.
func (s *Service) DeleteCollection(ctx context.Context, id uuid.UUID) error {
	if err := s.requireCollection(ctx, authz.LevelManage, id); err != nil {
		return err
	}
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		cur, err := q.GetCollection(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("%w: collection", ErrNotFound)
		}
		if err != nil {
			return err
		}
		used, err := q.CollectionHasContent(ctx, id)
		if err != nil {
			return err
		}
		if used {
			return fmt.Errorf("%w: the collection is not empty; move or delete its contents first", ErrConflict)
		}
		if _, err := q.DeleteCollection(ctx, id); err != nil {
			return err
		}
		return s.record(ctx, tx, "collection.delete", CollectionResource, id, map[string]any{"name": cur.Name})
	})
	if err != nil {
		return err
	}
	return s.deps.Grants.RemoveResource(ctx, authz.Resource{Type: CollectionResource, ID: id})
}

// CollectionAccess returns the grants set on a collection itself. It needs
// manage access.
func (s *Service) CollectionAccess(ctx context.Context, id uuid.UUID) ([]authz.ResourceGrant, error) {
	if err := s.requireCollection(ctx, authz.LevelManage, id); err != nil {
		return nil, err
	}
	return s.deps.Grants.ListGrants(ctx, authz.Resource{Type: CollectionResource, ID: id})
}

// SetCollectionAccess sets (or, with LevelNone, removes) a principal's level
// on a collection. It needs manage access.
func (s *Service) SetCollectionAccess(ctx context.Context, id uuid.UUID, p authz.Principal, level authz.Level) error {
	if err := s.requireCollection(ctx, authz.LevelManage, id); err != nil {
		return err
	}
	return s.deps.Grants.Grant(ctx, authz.Resource{Type: CollectionResource, ID: id}, p, level)
}

func sameID(a, b *uuid.UUID) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

func idString(id *uuid.UUID) string {
	if id == nil {
		return ""
	}
	return id.String()
}
