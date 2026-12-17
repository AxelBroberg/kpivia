// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Package store persists semantic models and data policies in the PostgreSQL metadata
// database. Every write validates the whole project (all stored models plus
// the change) inside one transaction, so the stored project is always valid,
// and keeps the previous definition as a version for history and rollback.
//
// The store does not check permissions; the API layer does. With WithAudit,
// every change records an audit event in the same transaction, so a change
// is never stored unaudited.
package store

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/AxelBroberg/kpivia/internal/audit"
	"github.com/AxelBroberg/kpivia/internal/semantic"
	"github.com/AxelBroberg/kpivia/internal/semantic/queries"
)

// lockID is the advisory lock key serialising model writes ("kpsemmdl").
const lockID int64 = 0x6b7073656d6d646c

// Errors returned by the store. Validation failures are *semantic.ValidationError.
var (
	ErrNotFound = errors.New("semantic model not found")
	// ErrConflict means the model changed since the caller read it (the
	// expected version did not match) or the name is taken.
	ErrConflict = errors.New("semantic model was changed concurrently or its name is taken")
)

// Model is a stored model with its metadata.
type Model struct {
	ID        uuid.UUID
	Version   int
	Model     *semantic.Model
	CreatedBy *uuid.UUID
	UpdatedBy *uuid.UUID
	CreatedAt time.Time
	UpdatedAt time.Time
}

// Version is one historical definition of a model.
type Version struct {
	Version   int
	Model     *semantic.Model
	CreatedBy *uuid.UUID
	CreatedAt time.Time
}

// Store reads and writes semantic models.
type Store struct {
	pool  *pgxpool.Pool
	opts  semantic.ValidateOptions
	audit audit.TxRecorder
	actor func(context.Context) audit.Actor
}

// Option configures a Store.
type Option func(*Store)

// WithAudit records an audit event for every change, in the change's
// transaction. actor identifies who made it.
func WithAudit(rec audit.TxRecorder, actor func(context.Context) audit.Actor) Option {
	return func(s *Store) { s.audit, s.actor = rec, actor }
}

// New returns a store using pool. opts are applied whenever a write is validated.
func New(pool *pgxpool.Pool, opts semantic.ValidateOptions, options ...Option) *Store {
	s := &Store{pool: pool, opts: opts}
	for _, o := range options {
		o(s)
	}
	return s
}

// record writes an audit event in tx, if auditing is configured.
func (s *Store) record(ctx context.Context, tx pgx.Tx, action string, target audit.Target, details map[string]any) error {
	if s.audit == nil {
		return nil
	}
	actor := audit.Actor{Type: audit.ActorSystem}
	if s.actor != nil {
		actor = s.actor(ctx)
	}
	return s.audit.RecordTx(ctx, tx, audit.Event{Actor: actor, Action: action, Target: target, Outcome: audit.Success, Details: details})
}

func modelTarget(id uuid.UUID) audit.Target {
	return audit.Target{Type: "semantic_model", ID: id.String()}
}

// List returns every model, ordered by name.
func (s *Store) List(ctx context.Context) ([]Model, error) {
	return list(ctx, queries.New(s.pool))
}

// Project returns all stored models as a project.
func (s *Store) Project(ctx context.Context) (*semantic.Project, error) {
	ms, err := s.List(ctx)
	if err != nil {
		return nil, err
	}
	return project(ms, nil), nil
}

// Get returns the model with the given ID.
func (s *Store) Get(ctx context.Context, id uuid.UUID) (Model, error) {
	row, err := queries.New(s.pool).GetModel(ctx, id)
	if err != nil {
		return Model{}, notFound(err)
	}
	return fromRow(row)
}

// GetByName returns the model with the given name.
func (s *Store) GetByName(ctx context.Context, name string) (Model, error) {
	row, err := queries.New(s.pool).GetModelByName(ctx, name)
	if err != nil {
		return Model{}, notFound(err)
	}
	return fromRow(row)
}

// Versions returns the saved versions of a model, newest first.
func (s *Store) Versions(ctx context.Context, id uuid.UUID) ([]Version, error) {
	rows, err := queries.New(s.pool).ListModelVersions(ctx, id)
	if err != nil {
		return nil, err
	}
	out := make([]Version, 0, len(rows))
	for _, r := range rows {
		m, err := decode(r.Definition)
		if err != nil {
			return nil, err
		}
		out = append(out, Version{Version: int(r.Version), Model: m, CreatedBy: ptr(r.CreatedBy), CreatedAt: r.CreatedAt})
	}
	return out, nil
}

// Create validates and stores a new model. Warnings are returned alongside
// the stored model; errors are returned as *semantic.ValidationError.
func (s *Store) Create(ctx context.Context, m *semantic.Model, actor *uuid.UUID) (Model, semantic.Issues, error) {
	var out Model
	issues, err := s.write(ctx, func(ctx context.Context, tx pgx.Tx, q *queries.Queries, all []Model) (*semantic.Project, func() error) {
		return project(all, m), func() error {
			def, err := json.Marshal(m)
			if err != nil {
				return err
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
			if err := s.record(ctx, tx, "semantic.model.create", modelTarget(id), map[string]any{"name": m.Name, "version": row.Version}); err != nil {
				return err
			}
			out, err = fromRow(row)
			return err
		}
	})
	return out, issues, err
}

// Update replaces the definition of model id, which must still be at
// expectedVersion (optimistic concurrency).
func (s *Store) Update(ctx context.Context, id uuid.UUID, expectedVersion int, m *semantic.Model, actor *uuid.UUID) (Model, semantic.Issues, error) {
	return s.update(ctx, id, expectedVersion, m, actor, "", nil)
}

// UpdateWithEvent is Update, and also records the audit event action with
// details in the same transaction, for changes that deserve their own entry in
// the audit log (such as a dimension made from a group in the analysis grid).
func (s *Store) UpdateWithEvent(ctx context.Context, id uuid.UUID, expectedVersion int, m *semantic.Model, actor *uuid.UUID, action string, details map[string]any) (Model, semantic.Issues, error) {
	return s.update(ctx, id, expectedVersion, m, actor, action, details)
}

func (s *Store) update(ctx context.Context, id uuid.UUID, expectedVersion int, m *semantic.Model, actor *uuid.UUID, action string, details map[string]any) (Model, semantic.Issues, error) {
	var out Model
	issues, err := s.write(ctx, func(ctx context.Context, tx pgx.Tx, q *queries.Queries, all []Model) (*semantic.Project, func() error) {
		others := make([]Model, 0, len(all))
		found := false
		for _, x := range all {
			if x.ID == id {
				found = true
				continue
			}
			others = append(others, x)
		}
		if !found {
			return nil, func() error { return ErrNotFound }
		}
		return project(others, m), func() error {
			def, err := json.Marshal(m)
			if err != nil {
				return err
			}
			row, err := q.UpdateModel(ctx, queries.UpdateModelParams{ID: id, ExpectedVersion: int32(expectedVersion), Name: m.Name, DataSource: m.DataSource, Definition: def, Actor: pgUUID(actor)}) //nolint:gosec // Versions are small positive integers.
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrConflict
			}
			if err != nil {
				return conflict(err)
			}
			if err := q.InsertModelVersion(ctx, queries.InsertModelVersionParams{ModelID: id, Version: row.Version, Definition: def, Actor: pgUUID(actor)}); err != nil {
				return err
			}
			if err := s.record(ctx, tx, "semantic.model.update", modelTarget(id), map[string]any{"name": m.Name, "version": row.Version}); err != nil {
				return err
			}
			if action != "" {
				d := map[string]any{"model": m.Name, "version": row.Version}
				for k, v := range details {
					d[k] = v
				}
				if err := s.record(ctx, tx, action, modelTarget(id), d); err != nil {
					return err
				}
			}
			out, err = fromRow(row)
			return err
		}
	})
	return out, issues, err
}

// Delete removes model id at expectedVersion. It fails validation if other
// models still join to it or filter on it.
func (s *Store) Delete(ctx context.Context, id uuid.UUID, expectedVersion int) (semantic.Issues, error) {
	return s.write(ctx, func(ctx context.Context, tx pgx.Tx, q *queries.Queries, all []Model) (*semantic.Project, func() error) {
		others := make([]Model, 0, len(all))
		found := false
		for _, x := range all {
			if x.ID == id {
				found = true
				continue
			}
			others = append(others, x)
		}
		if !found {
			return nil, func() error { return ErrNotFound }
		}
		return project(others, nil), func() error {
			n, err := q.DeleteModel(ctx, queries.DeleteModelParams{ID: id, ExpectedVersion: int32(expectedVersion)}) //nolint:gosec // Versions are small positive integers.
			if err != nil {
				return err
			}
			if n == 0 {
				return ErrConflict
			}
			return s.record(ctx, tx, "semantic.model.delete", modelTarget(id), map[string]any{"version": expectedVersion})
		}
	})
}

// write runs a validated change in a transaction. plan receives all current
// models and returns the project as it would be after the change (nil to
// skip validation) and the function that applies it.
func (s *Store) write(ctx context.Context, plan func(context.Context, pgx.Tx, *queries.Queries, []Model) (*semantic.Project, func() error)) (semantic.Issues, error) {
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
		p, apply := plan(ctx, tx, q, all)
		if p != nil {
			pol, err := policies(ctx, q)
			if err != nil {
				return err
			}
			// Create and Update append the written model; Delete does not.
			draft := len(p.Models) > 0 && !slices.ContainsFunc(all, func(x Model) bool { return x.Model == p.Models[len(p.Models)-1] })
			issues = s.check(p, pol.Set, draft)
			if err := issues.Err(); err != nil {
				return err
			}
		}
		return apply()
	})
	return issues, err
}

// check validates project p and policies ps. With draft, the last model of
// p is the one being written, and its issues get paths relative to the
// model ("dimensions[1].type"); issues of other models are prefixed with
// the model's name ("orders: joins[0].model"), and policy issues with
// "data_policies.". Models must not change under the policies: a policy on
// a removed model or dimension would silently stop protecting.
func (s *Store) check(p *semantic.Project, ps *semantic.PolicySet, draft bool) semantic.Issues {
	issues := semantic.Validate(p, s.opts)
	for i := range issues {
		path := issues[i].Path
		rest, ok := strings.CutPrefix(path, "models[")
		if !ok {
			continue
		}
		idx, tail, ok := strings.Cut(rest, "]")
		n, err := strconv.Atoi(idx)
		if !ok || err != nil || n < 0 || n >= len(p.Models) {
			continue
		}
		tail = strings.TrimPrefix(tail, ".")
		switch {
		case draft && n == len(p.Models)-1:
			issues[i].Path = tail
		default:
			issues[i].Path = p.Models[n].Name + ": " + tail
		}
	}
	if issues.HasErrors() {
		return issues
	}
	for _, is := range semantic.ValidatePolicies(p, ps) {
		is.Path = "data_policies." + is.Path
		issues = append(issues, is)
	}
	return issues
}

// Check validates draft as if it were saved, replacing the stored model
// replaces (if not nil), without storing anything.
func (s *Store) Check(ctx context.Context, draft *semantic.Model, replaces *uuid.UUID) (semantic.Issues, error) {
	q := queries.New(s.pool)
	all, err := list(ctx, q)
	if err != nil {
		return nil, err
	}
	pol, err := policies(ctx, q)
	if err != nil {
		return nil, err
	}
	others := make([]Model, 0, len(all))
	for _, x := range all {
		if replaces != nil && x.ID == *replaces {
			continue
		}
		others = append(others, x)
	}
	return s.check(project(others, draft), pol.Set, true), nil
}

func list(ctx context.Context, q *queries.Queries) ([]Model, error) {
	rows, err := q.ListModels(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Model, 0, len(rows))
	for _, r := range rows {
		m, err := fromRow(r)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, nil
}

func project(ms []Model, extra *semantic.Model) *semantic.Project {
	p := &semantic.Project{Version: semantic.CurrentVersion}
	for _, m := range ms {
		p.Models = append(p.Models, m.Model)
	}
	if extra != nil {
		p.Models = append(p.Models, extra)
	}
	return p
}

func fromRow(r queries.SemanticModel) (Model, error) {
	m, err := decode(r.Definition)
	if err != nil {
		return Model{}, fmt.Errorf("semantic model %s: %w", r.ID, err)
	}
	return Model{
		ID: r.ID, Version: int(r.Version), Model: m,
		CreatedBy: ptr(r.CreatedBy), UpdatedBy: ptr(r.UpdatedBy),
		CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
	}, nil
}

func decode(def json.RawMessage) (*semantic.Model, error) {
	var m semantic.Model
	dec := json.NewDecoder(bytes.NewReader(def))
	dec.UseNumber() // keep filter values exact (no float64 rounding)
	if err := dec.Decode(&m); err != nil {
		return nil, err
	}
	return &m, nil
}

func pgUUID(id *uuid.UUID) pgtype.UUID {
	if id == nil {
		return pgtype.UUID{}
	}
	return pgtype.UUID{Bytes: *id, Valid: true}
}

func ptr(id pgtype.UUID) *uuid.UUID {
	if !id.Valid {
		return nil
	}
	u := uuid.UUID(id.Bytes)
	return &u
}

func notFound(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

func conflict(err error) error {
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok && pgErr.Code == "23505" { // unique_violation
		return ErrConflict
	}
	return err
}
