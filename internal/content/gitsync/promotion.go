// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package gitsync

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.yaml.in/yaml/v3"

	"github.com/AxelBroberg/kpivia/internal/audit"
	"github.com/AxelBroberg/kpivia/internal/content"
	"github.com/AxelBroberg/kpivia/internal/content/queries"
)

// Actions of a change.
const (
	ActionCreated = "created"
	ActionUpdated = "updated"
	ActionMoved   = "moved"
	ActionDeleted = "deleted"
	// KindCollection is the kind of a change to a collection.
	KindCollection = content.CollectionResource
)

// State is an item or collection at a point in time. For a collection Path
// is its own path and Name is empty; for an item Path is the collection it
// is in.
type State struct {
	Path        []string        `json:"path,omitempty"`
	Name        string          `json:"name,omitempty"`
	Description string          `json:"description,omitempty"`
	Definition  json.RawMessage `json:"definition,omitempty"`
}

func itemState(path []string, name, description string, def json.RawMessage) *State {
	return &State{Path: slices.Clone(path), Name: name, Description: description, Definition: canon(def)}
}

// canon renders JSON with sorted keys and no spacing, so equal values are equal bytes.
func canon(raw []byte) json.RawMessage {
	var v any
	if json.Unmarshal(raw, &v) != nil {
		return raw
	}
	b, _ := json.Marshal(v)
	return b
}

// Change is one change a push makes. It is also what a rollback undoes.
type Change struct {
	Action string    `json:"action"`
	Kind   string    `json:"kind"`
	ID     uuid.UUID `json:"id"`
	Before *State    `json:"before,omitempty"`
	After  *State    `json:"after,omitempty"`
}

// Digest identifies the changes a plan would make, to the bit: the same
// files against the same installation give the same digest, and anything
// that changes either gives another. It is what an approver approves.
func (p Plan) Digest() string {
	cs := slices.Clone(p.Changes)
	for i := range cs {
		if cs[i].Kind == KindCollection && cs[i].Action == ActionCreated {
			cs[i].ID = uuid.Nil // made up when applied; its path identifies it
		}
	}
	slices.SortFunc(cs, func(a, b Change) int {
		return strings.Compare(a.Kind+a.ID.String()+a.label(), b.Kind+b.ID.String()+b.label())
	})
	b, _ := json.Marshal(cs)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// Diff renders the changes as a text diff of the files they would write.
func (p Plan) Diff() string {
	var out strings.Builder
	for _, c := range p.Changes {
		fmt.Fprintf(&out, "--- %s %s: %s %s\n", c.Action, c.Kind, c.label(), c.ID)
		before, after := c.render(c.Before), c.render(c.After)
		for _, l := range lineDiff(before, after) {
			out.WriteString(l + "\n")
		}
	}
	return out.String()
}

func (c Change) label() string {
	for _, s := range []*State{c.After, c.Before} {
		if s != nil {
			if s.Name != "" {
				return s.Name
			}
			return strings.Join(s.Path, "/")
		}
	}
	return ""
}

func (c Change) render(s *State) []string {
	if s == nil {
		return nil
	}
	f := map[string]any{"in": strings.Join(s.Path, "/"), "name": s.Name, "description": s.Description}
	if len(s.Definition) > 0 {
		v, _ := jsonToValue(s.Definition)
		f["definition"] = v
	}
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	_ = enc.Encode(f)
	_ = enc.Close()
	return strings.Split(strings.TrimRight(buf.String(), "\n"), "\n")
}

// lineDiff is a minimal line diff (longest common subsequence): lines
// prefixed "- ", "+ " or "  ". Definitions are small enough for it.
func lineDiff(a, b []string) []string {
	n, m := len(a), len(b)
	lcs := make([][]int, n+1)
	for i := range lcs {
		lcs[i] = make([]int, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if a[i] == b[j] {
				lcs[i][j] = lcs[i+1][j+1] + 1
			} else {
				lcs[i][j] = max(lcs[i+1][j], lcs[i][j+1])
			}
		}
	}
	var out []string
	i, j := 0, 0
	for i < n && j < m {
		switch {
		case a[i] == b[j]:
			out = append(out, "  "+a[i])
			i++
			j++
		case lcs[i+1][j] >= lcs[i][j+1]:
			out = append(out, "- "+a[i])
			i++
		default:
			out = append(out, "+ "+b[j])
			j++
		}
	}
	for ; i < n; i++ {
		out = append(out, "- "+a[i])
	}
	for ; j < m; j++ {
		out = append(out, "+ "+b[j])
	}
	return out
}

// ErrNotApproved is returned when the approved digest is not the plan's.
var ErrNotApproved = errors.New("the plan is not the one that was approved")

// Promotion is a recorded push.
type Promotion struct {
	ID         uuid.UUID
	CreatedAt  time.Time
	ApprovedBy string
	Digest     string
	Changes    []Change
	RolledBack *time.Time
}

// Approval names who approved which plan.
type Approval struct {
	By     string
	Digest string
}

func recordPromotion(ctx context.Context, tx pgx.Tx, rec audit.TxRecorder, plan Plan, ap *Approval) error {
	if len(plan.Changes) == 0 {
		return nil
	}
	id, err := uuid.NewV7()
	if err != nil {
		return err
	}
	b, err := json.Marshal(plan.Changes)
	if err != nil {
		return err
	}
	by := ""
	if ap != nil {
		by = ap.By
	}
	if _, err := tx.Exec(ctx, `INSERT INTO content_promotions (id, approved_by, digest, changes) VALUES ($1, $2, $3, $4)`, id, by, plan.Digest(), b); err != nil {
		return err
	}
	return rec.RecordTx(ctx, tx, audit.Event{
		Actor: audit.Actor{Type: audit.ActorSystem}, Action: "content.promotion.apply",
		Target: audit.Target{Type: "content_promotion", ID: id.String()}, Outcome: audit.Success,
		Details: map[string]any{"digest": plan.Digest(), "approvedBy": by, "changes": len(plan.Changes), "source": "sync"},
	})
}

// Promotions lists recorded pushes, newest first.
func Promotions(ctx context.Context, db *pgxpool.Pool, limit int) ([]Promotion, error) {
	rows, err := db.Query(ctx, `SELECT id, created_at, approved_by, digest, changes, rolled_back_at
FROM content_promotions ORDER BY id DESC LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Promotion
	for rows.Next() {
		var p Promotion
		var raw []byte
		if err := rows.Scan(&p.ID, &p.CreatedAt, &p.ApprovedBy, &p.Digest, &raw, &p.RolledBack); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(raw, &p.Changes); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// Rollback undoes a promotion: created items are deleted, changed ones get
// their earlier content back as a new version, deleted ones are recreated
// with their id, and collections likewise. It refuses if anything it would
// touch changed since the promotion (a later push or an edit), unless force
// is set, and it can be done once. It is one transaction and audited.
func Rollback(ctx context.Context, db *pgxpool.Pool, rec audit.TxRecorder, id uuid.UUID, force bool) ([]string, error) {
	var done []string
	err := pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		var raw []byte
		var rolled *time.Time
		err := tx.QueryRow(ctx, `SELECT changes, rolled_back_at FROM content_promotions WHERE id = $1 FOR UPDATE`, id).Scan(&raw, &rolled)
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("%w: promotion", content.ErrNotFound)
		}
		if err != nil {
			return err
		}
		if rolled != nil {
			return fmt.Errorf("%w: promotion %s was already rolled back", content.ErrConflict, id)
		}
		var changes []Change
		if err := json.Unmarshal(raw, &changes); err != nil {
			return err
		}
		r := &roller{ctx: ctx, tx: tx, q: queries.New(tx), rec: rec, promo: id, force: force}
		if err := r.load(); err != nil {
			return err
		}
		// Items first (they sit in collections), then collections, in the reverse of the order they were made.
		slices.Reverse(changes)
		for _, c := range changes {
			if c.Kind != KindCollection {
				if err := r.undoItem(c); err != nil {
					return err
				}
			}
		}
		for _, c := range changes {
			if c.Kind == KindCollection {
				if err := r.undoCollection(c); err != nil {
					return err
				}
			}
		}
		slices.Reverse(changes)
		if _, err := tx.Exec(ctx, `UPDATE content_promotions SET rolled_back_at = now() WHERE id = $1`, id); err != nil {
			return err
		}
		done = r.done
		return rec.RecordTx(ctx, tx, audit.Event{
			Actor: audit.Actor{Type: audit.ActorSystem}, Action: "content.promotion.rollback",
			Target: audit.Target{Type: "content_promotion", ID: id.String()}, Outcome: audit.Success,
			Details: map[string]any{"changes": len(changes), "force": force, "source": "sync"},
		})
	})
	return done, err
}

type roller struct {
	ctx   context.Context
	tx    pgx.Tx
	q     *queries.Queries
	rec   audit.TxRecorder
	promo uuid.UUID
	force bool
	cols  map[string]queries.Collection
	done  []string
}

func (r *roller) load() error {
	cols, err := r.q.ListCollections(r.ctx)
	if err != nil {
		return err
	}
	paths := collectionPaths(cols)
	r.cols = map[string]queries.Collection{}
	for _, c := range cols {
		r.cols[pathKey(paths[c.ID])] = c
	}
	return nil
}

func (r *roller) record(action, target string, id uuid.UUID, details map[string]any) error {
	details["source"] = "rollback"
	details["promotion"] = r.promo.String()
	return r.rec.RecordTx(r.ctx, r.tx, audit.Event{
		Actor: audit.Actor{Type: audit.ActorSystem}, Action: action,
		Target: audit.Target{Type: target, ID: id.String()}, Outcome: audit.Success, Details: details,
	})
}

// ensure returns the id of the collection at path, creating it and its ancestors.
func (r *roller) ensure(path []string) (*uuid.UUID, error) {
	if len(path) == 0 {
		return nil, nil
	}
	if c, ok := r.cols[pathKey(path)]; ok {
		return &c.ID, nil
	}
	parent, err := r.ensure(path[:len(path)-1])
	if err != nil {
		return nil, err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return nil, err
	}
	c, err := r.q.CreateCollection(r.ctx, queries.CreateCollectionParams{ID: id, ParentID: parent, Name: path[len(path)-1]})
	if err != nil {
		return nil, err
	}
	r.cols[pathKey(path)] = c
	return &id, r.record("collection.create", content.CollectionResource, id, map[string]any{"name": c.Name})
}

func (r *roller) stale(what string) error {
	if r.force {
		return nil
	}
	return fmt.Errorf("%w: %s changed after the promotion; roll back later changes first or use -force", content.ErrConflict, what)
}

func (r *roller) undoItem(c Change) error {
	cur, err := r.q.GetItem(r.ctx, queries.GetItemParams{ID: c.ID, Kind: c.Kind})
	exists := err == nil
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	label := c.Kind + ": " + c.label()
	if c.After != nil { // it exists after the promotion: it must still be as the promotion left it
		if !exists {
			if err := r.stale(label + " was deleted"); err != nil {
				return err
			}
		} else if jsonDefDiffers(cur.Definition, c.After.Definition) || cur.Name != c.After.Name || cur.Description != c.After.Description {
			if err := r.stale(label + " was edited"); err != nil {
				return err
			}
		}
	}
	switch {
	case c.Before == nil: // created: delete
		if !exists {
			return nil
		}
		if _, err := r.q.DeleteItem(r.ctx, queries.DeleteItemParams{ID: c.ID, Kind: c.Kind}); err != nil {
			return err
		}
		if _, err := r.tx.Exec(r.ctx, "DELETE FROM resource_grants WHERE resource_type = $1 AND resource_id = $2", c.Kind, c.ID); err != nil {
			return err
		}
		if err := r.record("content.delete", c.Kind, c.ID, map[string]any{"name": cur.Name}); err != nil {
			return err
		}
	case !exists: // deleted: recreate
		coll, err := r.ensure(c.Before.Path)
		if err != nil {
			return err
		}
		if _, err := r.q.CreateItem(r.ctx, queries.CreateItemParams{ID: c.ID, Kind: c.Kind, CollectionID: coll, Name: c.Before.Name, Description: c.Before.Description, Definition: c.Before.Definition}); err != nil {
			return err
		}
		if err := r.q.CreateVersion(r.ctx, queries.CreateVersionParams{ItemID: c.ID, Version: 1, Name: c.Before.Name, Description: c.Before.Description, Definition: c.Before.Definition, Comment: "Restored by rollback"}); err != nil {
			return err
		}
		if err := r.record("content.create", c.Kind, c.ID, map[string]any{"name": c.Before.Name}); err != nil {
			return err
		}
	default: // updated or moved: restore
		coll, err := r.ensure(c.Before.Path)
		if err != nil {
			return err
		}
		if jsonDefDiffers(cur.Definition, c.Before.Definition) || cur.Name != c.Before.Name || cur.Description != c.Before.Description {
			row, err := r.q.UpdateItem(r.ctx, queries.UpdateItemParams{ID: c.ID, Name: c.Before.Name, Description: c.Before.Description, Definition: c.Before.Definition})
			if err != nil {
				return err
			}
			if err := r.q.CreateVersion(r.ctx, queries.CreateVersionParams{ItemID: c.ID, Version: row.Version, Name: c.Before.Name, Description: c.Before.Description, Definition: c.Before.Definition, Comment: "Rolled back"}); err != nil {
				return err
			}
			if err := r.record("content.update", c.Kind, c.ID, map[string]any{"name": c.Before.Name, "version": row.Version}); err != nil {
				return err
			}
		}
		if !sameID(cur.CollectionID, coll) {
			if _, err := r.q.MoveItem(r.ctx, queries.MoveItemParams{ID: c.ID, CollectionID: coll}); err != nil {
				return err
			}
			if err := r.record("content.move", c.Kind, c.ID, map[string]any{"to": idString(coll)}); err != nil {
				return err
			}
		}
	}
	r.done = append(r.done, "rolled back "+c.Action+" "+label)
	return nil
}

func jsonDefDiffers(a, b []byte) bool { return !jsonEqual(a, b) }

func (r *roller) undoCollection(c Change) error {
	switch {
	case c.Before == nil: // created: delete if empty
		cur, ok := r.cols[pathKey(c.After.Path)]
		if !ok {
			return nil
		}
		has, err := r.q.CollectionHasContent(r.ctx, cur.ID)
		if err != nil {
			return err
		}
		if has {
			return r.stale("collection " + strings.Join(c.After.Path, "/") + " has content added")
		}
		if _, err := r.q.DeleteCollection(r.ctx, cur.ID); err != nil {
			return err
		}
		if _, err := r.tx.Exec(r.ctx, "DELETE FROM resource_grants WHERE resource_type = $1 AND resource_id = $2", content.CollectionResource, cur.ID); err != nil {
			return err
		}
		delete(r.cols, pathKey(c.After.Path))
		if err := r.record("collection.delete", content.CollectionResource, cur.ID, map[string]any{"name": cur.Name}); err != nil {
			return err
		}
	case c.After == nil: // deleted: recreate
		if _, err := r.ensure(c.Before.Path); err != nil {
			return err
		}
		cur := r.cols[pathKey(c.Before.Path)]
		if cur.Description != c.Before.Description {
			if _, err := r.q.UpdateCollection(r.ctx, queries.UpdateCollectionParams{ID: cur.ID, ParentID: cur.ParentID, Name: cur.Name, Description: c.Before.Description}); err != nil {
				return err
			}
		}
	default: // description changed
		cur, ok := r.cols[pathKey(c.After.Path)]
		if !ok {
			return nil
		}
		if _, err := r.q.UpdateCollection(r.ctx, queries.UpdateCollectionParams{ID: cur.ID, ParentID: cur.ParentID, Name: cur.Name, Description: c.Before.Description}); err != nil {
			return err
		}
		if err := r.record("collection.update", content.CollectionResource, cur.ID, map[string]any{"name": cur.Name}); err != nil {
			return err
		}
	}
	r.done = append(r.done, "rolled back "+c.Action+" collection: "+strings.Join(pathOfState(c), "/"))
	return nil
}

func pathOfState(c Change) []string {
	if c.After != nil {
		return c.After.Path
	}
	return c.Before.Path
}
