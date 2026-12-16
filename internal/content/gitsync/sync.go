// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package gitsync

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/AxelBroberg/kpivia/internal/audit"
	"github.com/AxelBroberg/kpivia/internal/content"
	"github.com/AxelBroberg/kpivia/internal/content/queries"
)

// Kinds are the content kinds that sync handles. Items of other kinds are
// neither exported nor pruned.
var Kinds = []string{content.KindQuestion, content.KindDashboard, content.KindAnalysis, content.KindDocument}

// versionComment is stored with every version a push creates.
const versionComment = "Synced from git"

// Options control Apply.
type Options struct {
	// Prune deletes stored items of the synced kinds, and then empty
	// collections, that are not in the tree.
	Prune bool
	// DryRun validates and plans but stores nothing.
	DryRun bool
	// Approval, if set, is the digest of a plan someone approved (see
	// Plan.Digest). The push is refused with ErrNotApproved unless its plan
	// has exactly that digest. Real pushes are recorded as promotions either
	// way, with the approver named.
	Approval *Approval
}

// Plan lists what Apply changed, or with DryRun would change.
type Plan struct {
	Created, Updated, Moved, Deleted []string
	Unchanged                        int
	// Changes is the same list with the state before and after, for the diff,
	// the digest and rollback.
	Changes []Change
}

// Empty reports whether nothing changed.
func (p Plan) Empty() bool { return len(p.Created)+len(p.Updated)+len(p.Moved)+len(p.Deleted) == 0 }

// ValidationError lists everything wrong with a tree. Nothing is stored
// when it is returned.
type ValidationError struct{ Issues []string }

func (e *ValidationError) Error() string {
	return fmt.Sprintf("%d problem(s) in the content files", len(e.Issues))
}

var errDryRun = errors.New("dry run")

// LoadNames reads the names of semantic models and data sources.
func LoadNames(ctx context.Context, db *pgxpool.Pool) (Names, error) {
	load := func(table string) (map[uuid.UUID]string, error) {
		rows, err := db.Query(ctx, "SELECT id, name FROM "+table) //nolint:gosec // table is a constant below.
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		out := map[uuid.UUID]string{}
		for rows.Next() {
			var id uuid.UUID
			var name string
			if err := rows.Scan(&id, &name); err != nil {
				return nil, err
			}
			out[id] = name
		}
		return out, rows.Err()
	}
	models, err := load("semantic_models")
	if err != nil {
		return Names{}, err
	}
	sources, err := load("data_sources")
	if err != nil {
		return Names{}, err
	}
	return NewNames(models, sources), nil
}

// Export reads all collections and items of the synced kinds.
func Export(ctx context.Context, db *pgxpool.Pool, names Names) (*Tree, error) {
	q := queries.New(db)
	cols, err := q.ListCollections(ctx)
	if err != nil {
		return nil, err
	}
	paths := collectionPaths(cols)
	t := &Tree{}
	for _, c := range cols {
		t.Collections = append(t.Collections, Collection{Path: paths[c.ID], Description: c.Description})
	}
	items, err := listItems(ctx, db)
	if err != nil {
		return nil, err
	}
	for _, it := range items {
		v, err := jsonToValue(it.definition)
		if err != nil {
			return nil, fmt.Errorf("%s %q: %w", it.kind, it.name, err)
		}
		def, _ := v.(map[string]any)
		names.ToPortable(it.kind, def)
		var path []string
		if it.collection != nil {
			path = paths[*it.collection]
		}
		t.Items = append(t.Items, Item{
			ItemFile: ItemFile{Version: FormatVersion, Kind: it.kind, ID: it.id, Name: it.name, Description: it.description, Definition: def},
			Path:     path,
		})
	}
	return t, nil
}

func collectionPaths(cols []queries.Collection) map[uuid.UUID][]string {
	byID := make(map[uuid.UUID]queries.Collection, len(cols))
	for _, c := range cols {
		byID[c.ID] = c
	}
	out := make(map[uuid.UUID][]string, len(cols))
	var path func(id uuid.UUID) []string
	path = func(id uuid.UUID) []string {
		if p, ok := out[id]; ok {
			return p
		}
		c := byID[id]
		var p []string
		if c.ParentID != nil {
			p = slices.Clone(path(*c.ParentID))
		}
		p = append(p, c.Name)
		out[id] = p
		return p
	}
	for _, c := range cols {
		path(c.ID)
	}
	return out
}

type storedItem struct {
	id                      uuid.UUID
	kind, name, description string
	collection              *uuid.UUID
	definition              json.RawMessage
}

func listItems(ctx context.Context, db interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}) ([]storedItem, error) {
	rows, err := db.Query(ctx, `SELECT id, kind, collection_id, name, description, definition
FROM content_items WHERE kind = ANY($1) ORDER BY id`, Kinds)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []storedItem
	for rows.Next() {
		var s storedItem
		if err := rows.Scan(&s.id, &s.kind, &s.collection, &s.name, &s.description, &s.definition); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// prepared is an item ready to store.
type prepared struct {
	Item
	definition json.RawMessage
}

// Validate checks the tree without a database connection beyond the names:
// kinds, definitions, references to models and data sources, and, given the
// questions that will exist, the questions that dashboards use.
func validate(t *Tree, names Names, otherQuestions map[uuid.UUID]bool) ([]prepared, []string) {
	var issues []string
	bad := func(it Item, format string, args ...any) {
		issues = append(issues, fmt.Sprintf("%s: %s", it.Source, fmt.Sprintf(format, args...)))
	}
	known := map[string]bool{}
	for _, k := range Kinds {
		known[k] = true
	}
	for _, c := range t.Collections {
		name := c.Path[len(c.Path)-1]
		if n := len([]rune(name)); n < 1 || n > content.MaxNameLen {
			issues = append(issues, fmt.Sprintf("collection %q: name must be 1 to %d characters", name, content.MaxNameLen))
		}
		if len([]rune(c.Description)) > content.MaxDescriptionLen {
			issues = append(issues, fmt.Sprintf("collection %q: description is longer than %d characters", name, content.MaxDescriptionLen))
		}
	}
	questions := map[uuid.UUID]bool{}
	for id := range otherQuestions {
		questions[id] = true
	}
	for _, it := range t.Items {
		if it.Kind == content.KindQuestion {
			questions[it.ID] = true
		}
	}
	validators := map[string]content.Validator{
		content.KindQuestion: content.ValidateQuestion, content.KindDashboard: content.ValidateDashboard, content.KindAnalysis: content.ValidateAnalysis, content.KindDocument: content.ValidateDocument,
	}
	var out []prepared
	for _, it := range t.Items {
		if !known[it.Kind] {
			bad(it, "unknown kind %q (expected one of %s)", it.Kind, strings.Join(Kinds, ", "))
			continue
		}
		if n := len([]rune(it.Name)); n < 1 || n > content.MaxNameLen {
			bad(it, "name must be 1 to %d characters", content.MaxNameLen)
		}
		if len([]rune(it.Description)) > content.MaxDescriptionLen {
			bad(it, "description is longer than %d characters", content.MaxDescriptionLen)
		}
		def, ok := it.Definition.(map[string]any)
		if !ok {
			bad(it, "definition must be a mapping")
			continue
		}
		def = deepCopy(def).(map[string]any)
		if err := names.FromPortable(it.Kind, def); err != nil {
			bad(it, "%v", err)
			continue
		}
		raw, err := json.Marshal(def)
		if err != nil {
			bad(it, "definition: %v", err)
			continue
		}
		if len(raw) > content.MaxDefinitionSize {
			bad(it, "definition is larger than %d KiB", content.MaxDefinitionSize>>10)
			continue
		}
		if err := validators[it.Kind](raw); err != nil {
			bad(it, "%v", strings.TrimPrefix(err.Error(), content.ErrInvalid.Error()+": "))
			continue
		}
		if it.Kind == content.KindDashboard {
			for _, id := range dashboardQuestions(def) {
				if !questions[id] {
					bad(it, "a card uses question %s, which is neither in the files nor stored", id)
				}
			}
		}
		out = append(out, prepared{Item: it, definition: raw})
	}
	slices.Sort(issues)
	return out, issues
}

func dashboardQuestions(def map[string]any) []uuid.UUID {
	var out []uuid.UUID
	for _, c := range asList(def["cards"]) {
		if s, ok := c["questionId"].(string); ok {
			if id, err := uuid.Parse(s); err == nil {
				out = append(out, id)
			}
		}
	}
	return out
}

func deepCopy(v any) any {
	switch x := v.(type) {
	case map[string]any:
		m := make(map[string]any, len(x))
		for k, e := range x {
			m[k] = deepCopy(e)
		}
		return m
	case []any:
		l := make([]any, len(x))
		for i, e := range x {
			l[i] = deepCopy(e)
		}
		return l
	}
	return v
}

func jsonEqual(a, b []byte) bool {
	var x, y any
	if json.Unmarshal(a, &x) != nil || json.Unmarshal(b, &y) != nil {
		return bytes.Equal(a, b)
	}
	return reflect.DeepEqual(x, y)
}

// Apply makes the stored content equal to the tree, in one transaction.
// Collections are matched by their path of names and items by ID. Items
// whose files equal what is stored create no new version, so applying twice
// changes nothing. Access grants are not part of the files: new collections
// and items start without any and are shared in the UI, and existing grants
// stay.
//
// Every change is recorded in the audit log as the system, in the same
// transaction. Problems in the tree are returned as *ValidationError and
// nothing is stored.
func Apply(ctx context.Context, db *pgxpool.Pool, rec audit.TxRecorder, t *Tree, names Names, opts Options) (Plan, error) {
	var plan Plan
	err := pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		p, err := apply(ctx, tx, rec, t, names, opts)
		plan = p
		if err != nil {
			return err
		}
		if opts.DryRun {
			return errDryRun
		}
		if opts.Approval != nil && opts.Approval.Digest != p.Digest() {
			return ErrNotApproved
		}
		return recordPromotion(ctx, tx, rec, p, opts.Approval)
	})
	if errors.Is(err, errDryRun) {
		err = nil
	}
	return plan, err
}

func apply(ctx context.Context, tx pgx.Tx, rec audit.TxRecorder, t *Tree, names Names, opts Options) (Plan, error) {
	var plan Plan
	q := queries.New(tx)
	stored, err := listItems(ctx, tx)
	if err != nil {
		return plan, err
	}
	storedByID := make(map[uuid.UUID]storedItem, len(stored))
	otherQuestions := map[uuid.UUID]bool{}
	inTree := map[uuid.UUID]bool{}
	for _, it := range t.Items {
		inTree[it.ID] = true
	}
	for _, s := range stored {
		storedByID[s.id] = s
		if s.kind == content.KindQuestion && !inTree[s.id] && !opts.Prune {
			otherQuestions[s.id] = true
		}
	}
	items, issues := validate(t, names, otherQuestions)
	for _, it := range t.Items {
		if s, ok := storedByID[it.ID]; ok && s.kind != it.Kind {
			issues = append(issues, fmt.Sprintf("%s: id %s is stored as a %s, not a %s", it.Source, it.ID, s.kind, it.Kind))
		}
	}
	if len(issues) > 0 {
		return plan, &ValidationError{Issues: issues}
	}

	record := func(action, target string, id uuid.UUID, details map[string]any) error {
		details["source"] = "sync"
		return rec.RecordTx(ctx, tx, audit.Event{
			Actor: audit.Actor{Type: audit.ActorSystem}, Action: action,
			Target: audit.Target{Type: target, ID: id.String()}, Outcome: audit.Success, Details: details,
		})
	}

	// Collections, parents first.
	cols, err := q.ListCollections(ctx)
	if err != nil {
		return plan, err
	}
	paths := collectionPaths(cols)
	colByPath := map[string]queries.Collection{}
	for _, c := range cols {
		colByPath[pathKey(paths[c.ID])] = c
	}
	wanted := slices.Clone(t.Collections)
	slices.SortStableFunc(wanted, func(a, b Collection) int { return len(a.Path) - len(b.Path) })
	for _, c := range wanted {
		key := pathKey(c.Path)
		name := c.Path[len(c.Path)-1]
		if cur, ok := colByPath[key]; ok {
			if cur.Description != c.Description {
				if _, err := q.UpdateCollection(ctx, queries.UpdateCollectionParams{ID: cur.ID, ParentID: cur.ParentID, Name: cur.Name, Description: c.Description}); err != nil {
					return plan, err
				}
				if err := record("collection.update", content.CollectionResource, cur.ID, map[string]any{"name": cur.Name}); err != nil {
					return plan, err
				}
				plan.Updated = append(plan.Updated, "collection: "+strings.Join(c.Path, "/"))
				plan.Changes = append(plan.Changes, Change{Action: ActionUpdated, Kind: KindCollection, ID: cur.ID,
					Before: &State{Path: paths[cur.ID], Description: cur.Description}, After: &State{Path: c.Path, Description: c.Description}})
			} else {
				plan.Unchanged++
			}
			continue
		}
		var parent *uuid.UUID
		if len(c.Path) > 1 {
			p, ok := colByPath[pathKey(c.Path[:len(c.Path)-1])]
			if !ok {
				return plan, fmt.Errorf("collection %q has no parent", strings.Join(c.Path, "/"))
			}
			parent = &p.ID
		}
		id, err := uuid.NewV7()
		if err != nil {
			return plan, err
		}
		created, err := q.CreateCollection(ctx, queries.CreateCollectionParams{ID: id, ParentID: parent, Name: name, Description: c.Description})
		if err != nil {
			return plan, err
		}
		colByPath[key] = created
		if err := record("collection.create", content.CollectionResource, id, map[string]any{"name": name}); err != nil {
			return plan, err
		}
		plan.Created = append(plan.Created, "collection: "+strings.Join(c.Path, "/"))
		plan.Changes = append(plan.Changes, Change{Action: ActionCreated, Kind: KindCollection, ID: id, After: &State{Path: c.Path, Description: c.Description}})
	}

	// Items.
	for _, it := range items {
		var coll *uuid.UUID
		if len(it.Path) > 0 {
			c, ok := colByPath[pathKey(it.Path)]
			if !ok {
				return plan, fmt.Errorf("%s: collection %q was not created", it.Source, strings.Join(it.Path, "/"))
			}
			coll = &c.ID
		}
		label := it.Kind + ": " + it.Name
		cur, exists := storedByID[it.ID]
		if !exists {
			if _, err := q.CreateItem(ctx, queries.CreateItemParams{
				ID: it.ID, Kind: it.Kind, CollectionID: coll, Name: it.Name, Description: it.Description, Definition: it.definition,
			}); err != nil {
				return plan, fmt.Errorf("%s: %w", it.Source, err)
			}
			if err := q.CreateVersion(ctx, queries.CreateVersionParams{
				ItemID: it.ID, Version: 1, Name: it.Name, Description: it.Description, Definition: it.definition, Comment: versionComment,
			}); err != nil {
				return plan, err
			}
			if err := record("content.create", it.Kind, it.ID, map[string]any{"name": it.Name, "collection": idString(coll)}); err != nil {
				return plan, err
			}
			plan.Created = append(plan.Created, label)
			plan.Changes = append(plan.Changes, Change{Action: ActionCreated, Kind: it.Kind, ID: it.ID, After: itemState(it.Path, it.Name, it.Description, it.definition)})
			continue
		}
		changed, content := false, false
		before := itemState(pathOf(paths, cur.collection), cur.name, cur.description, cur.definition)
		if cur.name != it.Name || cur.description != it.Description || !jsonEqual(cur.definition, it.definition) {
			row, err := q.UpdateItem(ctx, queries.UpdateItemParams{ID: it.ID, Name: it.Name, Description: it.Description, Definition: it.definition})
			if err != nil {
				return plan, err
			}
			if err := q.CreateVersion(ctx, queries.CreateVersionParams{
				ItemID: it.ID, Version: row.Version, Name: it.Name, Description: it.Description, Definition: it.definition, Comment: versionComment,
			}); err != nil {
				return plan, err
			}
			if err := record("content.update", it.Kind, it.ID, map[string]any{"name": it.Name, "version": row.Version}); err != nil {
				return plan, err
			}
			plan.Updated = append(plan.Updated, label)
			changed, content = true, true
		}
		if !sameID(cur.collection, coll) {
			if _, err := q.MoveItem(ctx, queries.MoveItemParams{ID: it.ID, CollectionID: coll}); err != nil {
				return plan, err
			}
			if err := record("content.move", it.Kind, it.ID, map[string]any{"from": idString(cur.collection), "to": idString(coll)}); err != nil {
				return plan, err
			}
			plan.Moved = append(plan.Moved, label)
			changed = true
		}
		if !changed {
			plan.Unchanged++
		} else {
			action := ActionMoved
			if content {
				action = ActionUpdated
			}
			plan.Changes = append(plan.Changes, Change{Action: action, Kind: it.Kind, ID: it.ID, Before: before, After: itemState(it.Path, it.Name, it.Description, it.definition)})
		}
	}

	if opts.Prune {
		if err := prune(ctx, tx, q, record, t, stored, inTree, colByPath, paths, &plan); err != nil {
			return plan, err
		}
	}
	return plan, nil
}

func prune(ctx context.Context, tx pgx.Tx, q *queries.Queries, record func(string, string, uuid.UUID, map[string]any) error,
	t *Tree, stored []storedItem, inTree map[uuid.UUID]bool, colByPath map[string]queries.Collection, paths map[uuid.UUID][]string, plan *Plan) error {
	for _, s := range stored {
		if inTree[s.id] {
			continue
		}
		if _, err := q.DeleteItem(ctx, queries.DeleteItemParams{ID: s.id, Kind: s.kind}); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "DELETE FROM resource_grants WHERE resource_type = $1 AND resource_id = $2", s.kind, s.id); err != nil {
			return err
		}
		if err := record("content.delete", s.kind, s.id, map[string]any{"name": s.name}); err != nil {
			return err
		}
		plan.Deleted = append(plan.Deleted, s.kind+": "+s.name)
		plan.Changes = append(plan.Changes, Change{Action: ActionDeleted, Kind: s.kind, ID: s.id, Before: itemState(pathOf(paths, s.collection), s.name, s.description, s.definition)})
	}
	// Collections that are not in the tree go when nothing is left in them;
	// deepest first so a branch of empty collections goes as a whole.
	want := map[string]bool{}
	for _, c := range t.Collections {
		want[pathKey(c.Path)] = true
	}
	var gone []string
	for key := range colByPath {
		if !want[key] {
			gone = append(gone, key)
		}
	}
	slices.SortFunc(gone, func(a, b string) int { return strings.Count(b, "\x00") - strings.Count(a, "\x00") })
	for _, key := range gone {
		c := colByPath[key]
		has, err := q.CollectionHasContent(ctx, c.ID)
		if err != nil {
			return err
		}
		if has { // holds items of other kinds or content that was kept
			continue
		}
		if _, err := q.DeleteCollection(ctx, c.ID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "DELETE FROM resource_grants WHERE resource_type = $1 AND resource_id = $2", content.CollectionResource, c.ID); err != nil {
			return err
		}
		if err := record("collection.delete", content.CollectionResource, c.ID, map[string]any{"name": c.Name}); err != nil {
			return err
		}
		plan.Deleted = append(plan.Deleted, "collection: "+c.Name)
		plan.Changes = append(plan.Changes, Change{Action: ActionDeleted, Kind: KindCollection, ID: c.ID, Before: &State{Path: paths[c.ID], Description: c.Description}})
	}
	return nil
}

func idString(id *uuid.UUID) string {
	if id == nil {
		return ""
	}
	return id.String()
}

func sameID(a, b *uuid.UUID) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

func pathOf(paths map[uuid.UUID][]string, id *uuid.UUID) []string {
	if id == nil {
		return nil
	}
	return paths[*id]
}
