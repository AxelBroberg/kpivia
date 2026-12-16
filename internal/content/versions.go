// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package content

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/AxelBroberg/kpivia/internal/authz"
	"github.com/AxelBroberg/kpivia/internal/content/queries"
)

// Version is one saved state of an item.
type Version struct {
	VersionSummary
	Definition json.RawMessage
}

// VersionSummary is a version without its definition.
type VersionSummary struct {
	Version     int
	Name        string
	Description string
	Comment     string
	// RestoredFrom is the version this one restored, if it did.
	RestoredFrom *int
	CreatedBy    string
	CreatedAt    time.Time
}

// Change is one difference between two versions. Path is "name",
// "description" or "definition." followed by the dotted path of a JSON
// member (array indexes in brackets only when a whole array differs: arrays
// are compared as one value). Before or After is nil when the value was added
// or removed.
type Change struct {
	Path   string
	Before json.RawMessage
	After  json.RawMessage
}

// requireView checks that the subject can view the item.
func (s *Service) requireView(ctx context.Context, kind string, id uuid.UUID) error {
	row, err := s.load(ctx, s.q, kind, id)
	if err != nil {
		return err
	}
	return s.requireItem(ctx, authz.LevelView, kind, id, row.CollectionID)
}

// ListVersions returns an item's history, newest first.
func (s *Service) ListVersions(ctx context.Context, kind string, id uuid.UUID) ([]VersionSummary, error) {
	if err := s.requireView(ctx, kind, id); err != nil {
		return nil, err
	}
	rows, err := s.q.ListVersions(ctx, id)
	if err != nil {
		return nil, err
	}
	out := make([]VersionSummary, 0, len(rows))
	for _, r := range rows {
		out = append(out, VersionSummary{Version: int(r.Version), Name: r.Name, Description: r.Description,
			Comment: r.Comment, RestoredFrom: intPtr(r.RestoredFrom), CreatedBy: r.CreatedBy, CreatedAt: r.CreatedAt})
	}
	return out, nil
}

// GetVersion returns one version of an item the subject can view.
func (s *Service) GetVersion(ctx context.Context, kind string, id uuid.UUID, version int) (Version, error) {
	if err := s.requireView(ctx, kind, id); err != nil {
		return Version{}, err
	}
	return s.version(ctx, s.q, id, version)
}

func (s *Service) version(ctx context.Context, q *queries.Queries, id uuid.UUID, version int) (Version, error) {
	if version < 1 || version > 1<<30 {
		return Version{}, fmt.Errorf("%w: version", ErrNotFound)
	}
	r, err := q.GetVersion(ctx, queries.GetVersionParams{ItemID: id, Version: int32(version)}) // #nosec G115 -- range checked above
	if errors.Is(err, pgx.ErrNoRows) {
		return Version{}, fmt.Errorf("%w: version", ErrNotFound)
	}
	if err != nil {
		return Version{}, err
	}
	return Version{
		VersionSummary: VersionSummary{Version: int(r.Version), Name: r.Name, Description: r.Description,
			Comment: r.Comment, RestoredFrom: intPtr(r.RestoredFrom), CreatedBy: r.CreatedBy, CreatedAt: r.CreatedAt},
		Definition: r.Definition,
	}, nil
}

// DiffVersions lists what changed from version "from" to version "to".
func (s *Service) DiffVersions(ctx context.Context, kind string, id uuid.UUID, from, to int) ([]Change, error) {
	if err := s.requireView(ctx, kind, id); err != nil {
		return nil, err
	}
	a, err := s.version(ctx, s.q, id, from)
	if err != nil {
		return nil, err
	}
	b, err := s.version(ctx, s.q, id, to)
	if err != nil {
		return nil, err
	}
	return Diff(a, b), nil
}

// RestoreVersion makes an earlier version current again by saving its content
// as a new version. It needs edit access. current is the version the caller
// sees as latest (ErrConflict if it moved on).
func (s *Service) RestoreVersion(ctx context.Context, kind string, id uuid.UUID, version, current int) (Item, error) {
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
		if int(cur.Version) != current {
			return fmt.Errorf("%w: it was changed by someone else (now version %d); reload and try again", ErrConflict, cur.Version)
		}
		old, err := s.version(ctx, q, id, version)
		if err != nil {
			return err
		}
		updated, err := q.UpdateItem(ctx, queries.UpdateItemParams{
			ID: id, Name: old.Name, Description: old.Description, Definition: old.Definition, Actor: s.actorID(ctx),
		})
		if err != nil {
			return err
		}
		out = itemRow(updated)
		from := int32(version) // #nosec G115 -- version exists, so it fits
		if err := q.CreateVersion(ctx, queries.CreateVersionParams{
			ItemID: id, Version: out.Version, Name: old.Name, Description: old.Description, Definition: old.Definition,
			Comment: "Restored version " + strconv.Itoa(version), RestoredFrom: &from, CreatedBy: s.actorID(ctx),
		}); err != nil {
			return err
		}
		return s.record(ctx, tx, "content.restore", kind, id, map[string]any{"restoredVersion": version, "version": out.Version})
	})
	if err != nil {
		return Item{}, err
	}
	return toItem(out), nil
}

func intPtr(v *int32) *int {
	if v == nil {
		return nil
	}
	i := int(*v)
	return &i
}

// Diff compares two versions member by member.
func Diff(a, b Version) []Change {
	var out []Change
	if a.Name != b.Name {
		out = append(out, Change{Path: "name", Before: jsonString(a.Name), After: jsonString(b.Name)})
	}
	if a.Description != b.Description {
		out = append(out, Change{Path: "description", Before: jsonString(a.Description), After: jsonString(b.Description)})
	}
	fa, fb := flatten("definition", a.Definition), flatten("definition", b.Definition)
	paths := make([]string, 0, len(fa)+len(fb))
	for p := range fa {
		paths = append(paths, p)
	}
	for p := range fb {
		if _, ok := fa[p]; !ok {
			paths = append(paths, p)
		}
	}
	sort.Strings(paths)
	for _, p := range paths {
		x, hasA := fa[p]
		y, hasB := fb[p]
		switch {
		case hasA && hasB && jsonEqual(x, y):
		case hasA && hasB:
			out = append(out, Change{Path: p, Before: x, After: y})
		case hasA:
			out = append(out, Change{Path: p, Before: x})
		default:
			out = append(out, Change{Path: p, After: y})
		}
	}
	return out
}

func jsonString(s string) json.RawMessage {
	b, _ := json.Marshal(s)
	return b
}

// flatten maps the dotted path of every leaf (scalars, arrays and empty
// objects) of a JSON document to its value.
func flatten(prefix string, raw json.RawMessage) map[string]json.RawMessage {
	out := map[string]json.RawMessage{}
	var walk func(path string, v json.RawMessage)
	walk = func(path string, v json.RawMessage) {
		var obj map[string]json.RawMessage
		if json.Unmarshal(v, &obj) == nil && len(obj) > 0 {
			keys := make([]string, 0, len(obj))
			for k := range obj {
				keys = append(keys, k)
			}
			slices.Sort(keys)
			for _, k := range keys {
				walk(path+"."+strings.ReplaceAll(k, ".", "\\."), obj[k])
			}
			return
		}
		out[path] = v
	}
	walk(prefix, raw)
	return out
}

// jsonEqual reports whether two JSON documents are equal ignoring
// formatting and member order.
func jsonEqual(a, b json.RawMessage) bool {
	var x, y any
	if json.Unmarshal(a, &x) != nil || json.Unmarshal(b, &y) != nil {
		return bytes.Equal(a, b)
	}
	ax, _ := json.Marshal(x)
	by, _ := json.Marshal(y)
	return bytes.Equal(ax, by)
}
