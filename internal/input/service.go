// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package input

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/AxelBroberg/kpivia/internal/audit"
	"github.com/AxelBroberg/kpivia/internal/authz"
	"github.com/AxelBroberg/kpivia/internal/input/queries"
)

// ResourceType is the authz resource type of input tables.
const ResourceType = "input_table"

// Errors. Messages are written for clients and hold no internals.
var (
	ErrNotFound = errors.New("input table or row not found")
	ErrInvalid  = errors.New("invalid input")
	ErrConflict = errors.New("input conflict")
	// ErrVersion: the row (or table) changed since the version the caller
	// based its update on.
	ErrVersion = errors.New("changed by someone else, reload and try again")
)

func invalidf(format string, a ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalid, fmt.Sprintf(format, a...))
}

// Scopes of reading and writing rows.
const (
	ScopeAll = "all"
	ScopeOwn = "own"
)

// Page sizes.
const (
	DefaultPage = 100
	MaxPage     = 1000
)

// Auditor records events in a transaction, and on their own for refusals,
// which must outlive the rolled-back request. audit.Store implements it.
type Auditor interface {
	audit.Recorder
	audit.TxRecorder
}

// Deps are the collaborators of Service.
type Deps struct {
	DB      *pgxpool.Pool
	Checker authz.Checker
	Subject authz.SubjectFunc
	// Grants gives creators access to what they create and removes grants of
	// deleted tables.
	Grants *authz.Service
	Audit  Auditor
	// Publisher mirrors published tables into the semantic layer; nil
	// disables publication (ADR-0027).
	Publisher Publisher
	Now       func() time.Time
}

// Service manages input tables and their rows.
type Service struct {
	d Deps
	q *queries.Queries
}

// New returns a Service.
func New(d Deps) *Service {
	if d.Now == nil {
		d.Now = time.Now
	}
	return &Service{d: d, q: queries.New(d.DB)}
}

// Table is an input table definition.
type Table struct {
	ID            uuid.UUID
	Slug          string
	Name          string
	Description   string
	Columns       []Column
	ReadScope     string
	WriteScope    string
	RetentionDays *int
	Version       int
	CreatedAt     time.Time
	UpdatedAt     time.Time
	// Level is the caller's access level on the table.
	Level authz.Level
	// Publication is set when the table is mirrored into a data source.
	Publication *Publication
}

// TableInput creates or replaces a table definition.
type TableInput struct {
	Slug          string
	Name          string
	Description   string
	Columns       []Column
	ReadScope     string
	WriteScope    string
	RetentionDays *int
	// Version is the table version the update is based on.
	Version int
}

// Row is one row of an input table.
type Row struct {
	ID        uuid.UUID
	TableID   uuid.UUID
	Values    map[string]any
	OwnerID   *uuid.UUID
	Version   int
	CreatedAt time.Time
	UpdatedAt time.Time
}

// HistoryEntry is one change of a row.
type HistoryEntry struct {
	Seq      int64
	RowID    uuid.UUID
	Version  int
	Op       string
	ActorID  *uuid.UUID
	Changed  []string
	Before   map[string]any
	After    map[string]any
	At       time.Time
	Erased   bool
	ErasedAt *time.Time
}

func (s *Service) subject(ctx context.Context) (authz.Subject, error) {
	if s.d.Subject != nil {
		if sub, ok := s.d.Subject(ctx); ok {
			return sub, nil
		}
	}
	return authz.Subject{}, authz.ErrUnauthenticated
}

func (s *Service) actor(ctx context.Context) audit.Actor {
	if sub, err := s.subject(ctx); err == nil {
		t := audit.ActorUser
		if sub.Kind == authz.KindServiceAccount {
			t = audit.ActorServiceAccount
		}
		return audit.Actor{Type: t, ID: sub.UserID.String()}
	}
	return audit.Actor{Type: audit.ActorSystem}
}

func (s *Service) record(ctx context.Context, tx pgx.Tx, action string, id uuid.UUID, outcome audit.Outcome, details map[string]any) error {
	return s.d.Audit.RecordTx(ctx, tx, audit.Event{
		Actor: s.actor(ctx), Action: action, Target: audit.Target{Type: ResourceType, ID: id.String()},
		Outcome: outcome, Details: details,
	})
}

func (s *Service) inTx(ctx context.Context, fn func(pgx.Tx, *queries.Queries) error) error {
	return pgx.BeginFunc(ctx, s.d.DB, func(tx pgx.Tx) error { return fn(tx, s.q.WithTx(tx)) })
}

// level returns the caller's highest level on a table without recording a
// denial.
func (s *Service) level(ctx context.Context, id uuid.UUID) (authz.Level, error) {
	ids := []uuid.UUID{id}
	for _, l := range []authz.Level{authz.LevelManage, authz.LevelEdit, authz.LevelView} {
		got, err := s.d.Checker.Filter(ctx, l, ResourceType, ids)
		if err != nil {
			return authz.LevelNone, err
		}
		if len(got) > 0 {
			return l, nil
		}
	}
	return authz.LevelNone, nil
}

// load returns a table the caller may at least view; tables they cannot see
// do not exist for them.
func (s *Service) load(ctx context.Context, q *queries.Queries, id uuid.UUID, forUpdate bool) (Table, error) {
	lvl, err := s.level(ctx, id)
	if err != nil {
		return Table{}, err
	}
	if lvl < authz.LevelView {
		return Table{}, ErrNotFound
	}
	get := q.GetTable
	if forUpdate {
		get = q.GetTableForUpdate
	}
	r, err := get(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Table{}, ErrNotFound
	} else if err != nil {
		return Table{}, err
	}
	t, err := toTable(r)
	t.Level = lvl
	return t, err
}

func toTable(r queries.InputTable) (Table, error) {
	t := Table{
		ID: r.ID, Slug: r.Slug, Name: r.Name, Description: r.Description, ReadScope: r.ReadScope, WriteScope: r.WriteScope,
		Version: int(r.Version), CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
	}
	if r.RetentionDays != nil {
		d := int(*r.RetentionDays)
		t.RetentionDays = &d
	}
	if err := json.Unmarshal(r.Columns, &t.Columns); err != nil {
		return Table{}, fmt.Errorf("input: stored columns: %w", err)
	}
	t.Publication = toPublication(r)
	return t, nil
}

func (s *Service) require(ctx context.Context, p authz.Permission) error {
	return s.d.Checker.Require(ctx, p)
}

func validateTableInput(in *TableInput) error {
	in.Name = strings.TrimSpace(in.Name)
	if n := len([]rune(in.Name)); n < 1 || n > maxNameLen {
		return invalidf("the name must be 1 to %d characters", maxNameLen)
	}
	if len([]rune(in.Description)) > maxDescription {
		return invalidf("the description is too long")
	}
	if in.ReadScope == "" {
		in.ReadScope = ScopeAll
	}
	if in.WriteScope == "" {
		in.WriteScope = ScopeOwn
	}
	for _, sc := range []string{in.ReadScope, in.WriteScope} {
		if sc != ScopeAll && sc != ScopeOwn {
			return invalidf("scope must be %q or %q", ScopeAll, ScopeOwn)
		}
	}
	// Writing other people's rows that one cannot see makes no sense.
	if in.ReadScope == ScopeOwn && in.WriteScope == ScopeAll {
		return invalidf("rows that people cannot read cannot be written by everyone")
	}
	if in.RetentionDays != nil && (*in.RetentionDays < 1 || *in.RetentionDays > 36500) {
		return invalidf("retention must be between 1 and 36500 days")
	}
	return ValidateColumns(in.Columns)
}

// CreateTable creates a table; the caller becomes its manager.
func (s *Service) CreateTable(ctx context.Context, in TableInput) (Table, error) {
	if err := s.require(ctx, authz.InputManage); err != nil {
		return Table{}, err
	}
	if !nameRE.MatchString(in.Slug) {
		return Table{}, invalidf("the identifier must be lower case letters, digits and underscores, starting with a letter")
	}
	if err := validateTableInput(&in); err != nil {
		return Table{}, err
	}
	sub, err := s.subject(ctx)
	if err != nil {
		return Table{}, err
	}
	cols, _ := json.Marshal(in.Columns)
	id, err := uuid.NewV7()
	if err != nil {
		return Table{}, err
	}
	var out Table
	err = s.inTx(ctx, func(tx pgx.Tx, q *queries.Queries) error {
		r, err := q.InsertTable(ctx, queries.InsertTableParams{
			ID: id, Slug: in.Slug, Name: in.Name, Description: in.Description, Columns: cols,
			ReadScope: in.ReadScope, WriteScope: in.WriteScope, RetentionDays: toInt32(in.RetentionDays), CreatedBy: &sub.UserID,
		})
		if isUnique(err) {
			return fmt.Errorf("%w: an input table with this identifier exists", ErrConflict)
		} else if err != nil {
			return err
		}
		out, err = toTable(r)
		if err != nil {
			return err
		}
		return s.record(ctx, tx, "input.table.create", id, audit.Success, map[string]any{"slug": in.Slug, "columns": len(in.Columns)})
	})
	if err != nil {
		return Table{}, err
	}
	if err := s.d.Grants.GrantCreator(ctx, authz.Resource{Type: ResourceType, ID: id}, authz.LevelManage); err != nil {
		return Table{}, err
	}
	out.Level = authz.LevelManage
	return out, nil
}

// GetTable returns a table the caller can see.
func (s *Service) GetTable(ctx context.Context, id uuid.UUID) (Table, error) {
	if err := s.require(ctx, authz.InputRead); err != nil {
		return Table{}, err
	}
	return s.load(ctx, s.q, id, false)
}

// ListTables returns the tables the caller can see.
func (s *Service) ListTables(ctx context.Context) ([]Table, error) {
	if err := s.require(ctx, authz.InputRead); err != nil {
		return nil, err
	}
	rows, err := s.q.ListTables(ctx)
	if err != nil {
		return nil, err
	}
	ids := make([]uuid.UUID, len(rows))
	for i, r := range rows {
		ids[i] = r.ID
	}
	visible, err := s.d.Checker.Filter(ctx, authz.LevelView, ResourceType, ids)
	if err != nil {
		return nil, err
	}
	managed, err := s.d.Checker.Filter(ctx, authz.LevelManage, ResourceType, visible)
	if err != nil {
		return nil, err
	}
	out := make([]Table, 0, len(visible))
	for _, r := range rows {
		if !slices.Contains(visible, r.ID) {
			continue
		}
		t, err := toTable(r)
		if err != nil {
			return nil, err
		}
		t.Level = authz.LevelView
		if slices.Contains(managed, r.ID) {
			t.Level = authz.LevelManage
		}
		out = append(out, t)
	}
	return out, nil
}

// UpdateTable changes a table. Columns cannot be removed or retyped, and no
// required column can be added, while the table has rows.
func (s *Service) UpdateTable(ctx context.Context, id uuid.UUID, in TableInput) (Table, error) {
	if err := s.require(ctx, authz.InputManage); err != nil {
		return Table{}, err
	}
	if err := validateTableInput(&in); err != nil {
		return Table{}, err
	}
	var out Table
	err := s.inTx(ctx, func(tx pgx.Tx, q *queries.Queries) error {
		cur, err := s.load(ctx, q, id, true)
		if err != nil {
			return err
		}
		if cur.Level < authz.LevelManage {
			return s.denied(ctx, tx, "input.table.update", id, "manage")
		}
		if in.Version != cur.Version {
			return ErrVersion
		}
		if cur.Publication != nil && in.ReadScope != ScopeAll {
			return invalidf("a published table must keep read scope \"all\"; unpublish it first")
		}
		n, err := q.CountRows(ctx, id)
		if err != nil {
			return err
		}
		if n > 0 {
			if err := checkCompatible(cur.Columns, in.Columns); err != nil {
				return err
			}
		}
		cols, _ := json.Marshal(in.Columns)
		r, err := q.UpdateTable(ctx, queries.UpdateTableParams{
			ID: id, Name: in.Name, Description: in.Description, Columns: cols,
			ReadScope: in.ReadScope, WriteScope: in.WriteScope, RetentionDays: toInt32(in.RetentionDays),
		})
		if err != nil {
			return err
		}
		out, err = toTable(r)
		if err != nil {
			return err
		}
		out.Level = cur.Level
		return s.record(ctx, tx, "input.table.update", id, audit.Success, map[string]any{"version": out.Version, "columns": len(in.Columns)})
	})
	return out, err
}

func checkCompatible(old, next []Column) error {
	byName := map[string]Column{}
	for _, c := range next {
		byName[c.Name] = c
	}
	for _, o := range old {
		c, ok := byName[o.Name]
		if !ok {
			return fmt.Errorf("%w: column %q cannot be removed while the table has rows", ErrConflict, o.Name)
		}
		if c.Type != o.Type {
			return fmt.Errorf("%w: column %q cannot change type while the table has rows", ErrConflict, o.Name)
		}
		delete(byName, o.Name)
	}
	for name, c := range byName {
		if c.Required {
			return fmt.Errorf("%w: new column %q cannot be required while the table has rows", ErrConflict, name)
		}
	}
	return nil
}

// DeleteTable deletes a table with its rows and history.
func (s *Service) DeleteTable(ctx context.Context, id uuid.UUID) error {
	if err := s.require(ctx, authz.InputManage); err != nil {
		return err
	}
	var pub *Publication
	err := s.inTx(ctx, func(tx pgx.Tx, q *queries.Queries) error {
		cur, err := s.load(ctx, q, id, true)
		if err != nil {
			return err
		}
		if cur.Level < authz.LevelManage {
			return s.denied(ctx, tx, "input.table.delete", id, "manage")
		}
		if _, err := tx.Exec(ctx, "SELECT set_config('kpivia.input_purge', 'on', true)"); err != nil {
			return err
		}
		pub = cur.Publication
		if _, err := q.DeleteTable(ctx, id); err != nil {
			return err
		}
		return s.record(ctx, tx, "input.table.delete", id, audit.Success, map[string]any{"slug": cur.Slug})
	})
	if err != nil {
		return err
	}
	if pub != nil && s.d.Publisher != nil {
		_ = s.d.Publisher.Drop(ctx, pub.SourceID, pub.Table) // the copy may already be gone
	}
	return s.d.Grants.RemoveResource(ctx, authz.Resource{Type: ResourceType, ID: id})
}

// denied audits a refused action on a table and returns ErrDenied. The event
// is recorded outside the caller's transaction, which the error rolls back.
func (s *Service) denied(ctx context.Context, _ pgx.Tx, action string, id uuid.UUID, need string) error {
	err := s.d.Audit.Record(ctx, audit.Event{
		Actor: s.actor(ctx), Action: action, Target: audit.Target{Type: ResourceType, ID: id.String()},
		Outcome: audit.Denied, Details: map[string]any{"need": need},
	})
	if err != nil {
		return err
	}
	return authz.ErrDenied
}

func toInt32(p *int) *int32 {
	if p == nil {
		return nil
	}
	v := int32(min(max(*p, 0), 36500)) //nolint:gosec // bounded above
	return &v
}

func isUnique(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

// visibleColumns removes restricted columns from values unless the caller
// manages the table.
func visibleColumns(t Table, values map[string]any) map[string]any {
	if t.Level >= authz.LevelManage {
		return values
	}
	out := make(map[string]any, len(values))
	for _, c := range t.Columns {
		if v, ok := values[c.Name]; ok && !c.Restricted {
			out[c.Name] = v
		}
	}
	return out
}

func toRow(t Table, r queries.InputRow) (Row, error) {
	var vals map[string]any
	if err := json.Unmarshal(r.Data, &vals); err != nil {
		return Row{}, fmt.Errorf("input: stored row: %w", err)
	}
	return Row{
		ID: r.ID, TableID: r.TableID, Values: visibleColumns(t, vals), OwnerID: r.OwnerID, Version: int(r.Version),
		CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
	}, nil
}

// ListRows returns rows after a cursor (the last row ID of the previous
// page), at most limit. People who may not read every row see their own.
func (s *Service) ListRows(ctx context.Context, tableID uuid.UUID, after *uuid.UUID, limit int) ([]Row, error) {
	if err := s.require(ctx, authz.InputRead); err != nil {
		return nil, err
	}
	t, err := s.load(ctx, s.q, tableID, false)
	if err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = DefaultPage
	}
	limit = min(limit, MaxPage)
	p := queries.ListRowsParams{TableID: tableID, AfterID: after, MaxRows: int32(limit)}
	if t.ReadScope == ScopeOwn && t.Level < authz.LevelManage {
		sub, err := s.subject(ctx)
		if err != nil {
			return nil, err
		}
		p.OwnerID = &sub.UserID
	}
	rows, err := s.q.ListRows(ctx, p)
	if err != nil {
		return nil, err
	}
	out := make([]Row, 0, len(rows))
	for _, r := range rows {
		row, err := toRow(t, r)
		if err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, nil
}

// GetRow returns one row the caller may read, with restricted columns hidden
// from people who do not manage the table. Rows they may not see do not exist
// for them.
func (s *Service) GetRow(ctx context.Context, tableID, rowID uuid.UUID) (Row, error) {
	if err := s.require(ctx, authz.InputRead); err != nil {
		return Row{}, err
	}
	t, err := s.load(ctx, s.q, tableID, false)
	if err != nil {
		return Row{}, err
	}
	sub, err := s.subject(ctx)
	if err != nil {
		return Row{}, err
	}
	r, err := s.q.GetRow(ctx, queries.GetRowParams{TableID: tableID, ID: rowID})
	if errors.Is(err, pgx.ErrNoRows) {
		return Row{}, ErrNotFound
	} else if err != nil {
		return Row{}, err
	}
	if !canSee(t, r.OwnerID, sub.UserID) {
		return Row{}, ErrNotFound
	}
	return toRow(t, r)
}

// canSee reports whether the caller may read a row of a table.
func canSee(t Table, owner *uuid.UUID, caller uuid.UUID) bool {
	return t.ReadScope == ScopeAll || t.Level >= authz.LevelManage || (owner != nil && *owner == caller)
}

// checkWriteColumns refuses restricted columns to people who do not manage
// the table.
func checkWriteColumns(t Table, values map[string]any) error {
	if t.Level >= authz.LevelManage {
		return nil
	}
	for _, c := range t.Columns {
		if _, ok := values[c.Name]; ok && c.Restricted {
			return authz.ErrDenied
		}
	}
	return nil
}

// InsertRow adds a row owned by the caller.
func (s *Service) InsertRow(ctx context.Context, tableID uuid.UUID, values map[string]any) (Row, error) {
	if err := s.require(ctx, authz.InputWrite); err != nil {
		return Row{}, err
	}
	sub, err := s.subject(ctx)
	if err != nil {
		return Row{}, err
	}
	rowID, err := uuid.NewV7()
	if err != nil {
		return Row{}, err
	}
	var out Row
	err = s.inTx(ctx, func(tx pgx.Tx, q *queries.Queries) error {
		t, err := s.load(ctx, q, tableID, false)
		if err != nil {
			return err
		}
		if t.Level < authz.LevelEdit {
			return s.denied(ctx, tx, "input.row.insert", tableID, "edit")
		}
		if err := checkWriteColumns(t, values); err != nil {
			return s.denied(ctx, tx, "input.row.insert", tableID, "restricted column")
		}
		norm, err := Normalise(t.Columns, values, false)
		if err != nil {
			return err
		}
		if err := s.checkUnique(ctx, q, t, rowID, norm); err != nil {
			return err
		}
		data, _ := json.Marshal(norm)
		r, err := q.InsertRow(ctx, queries.InsertRowParams{ID: rowID, TableID: tableID, Data: data, OwnerID: &sub.UserID})
		if err != nil {
			return err
		}
		if err := s.history(ctx, tx, q, t, r, "insert", nil, norm, keys(norm)); err != nil {
			return err
		}
		out, err = toRow(t, r)
		return err
	})
	return out, err
}

// UpdateRow replaces the values of a row. For people who do not manage the
// table, restricted columns keep their values. expectedVersion must be the
// version the caller last saw.
func (s *Service) UpdateRow(ctx context.Context, tableID, rowID uuid.UUID, values map[string]any, expectedVersion int) (Row, error) {
	if err := s.require(ctx, authz.InputWrite); err != nil {
		return Row{}, err
	}
	sub, err := s.subject(ctx)
	if err != nil {
		return Row{}, err
	}
	var out Row
	err = s.inTx(ctx, func(tx pgx.Tx, q *queries.Queries) error {
		t, cur, old, err := s.lockRow(ctx, tx, q, tableID, rowID, sub.UserID, "input.row.update")
		if err != nil {
			return err
		}
		if err := checkWriteColumns(t, values); err != nil {
			return s.denied(ctx, tx, "input.row.update", tableID, "restricted column")
		}
		if int(cur.Version) != expectedVersion {
			return ErrVersion
		}
		norm, err := Normalise(t.Columns, values, false)
		if err != nil {
			return err
		}
		if t.Level < authz.LevelManage {
			for _, c := range t.Columns {
				if v, ok := old[c.Name]; ok && c.Restricted {
					norm[c.Name] = v
				}
			}
		}
		if err := s.checkUnique(ctx, q, t, rowID, norm); err != nil {
			return err
		}
		changed := diff(old, norm)
		if len(changed) == 0 {
			out, err = toRow(t, cur)
			return err
		}
		data, _ := json.Marshal(norm)
		r, err := q.UpdateRow(ctx, queries.UpdateRowParams{TableID: tableID, ID: rowID, Data: data, UpdatedBy: &sub.UserID})
		if err != nil {
			return err
		}
		if err := s.history(ctx, tx, q, t, r, "update", old, norm, changed); err != nil {
			return err
		}
		out, err = toRow(t, r)
		return err
	})
	return out, err
}

// DeleteRow deletes a row; its history stays.
func (s *Service) DeleteRow(ctx context.Context, tableID, rowID uuid.UUID, expectedVersion int) error {
	if err := s.require(ctx, authz.InputWrite); err != nil {
		return err
	}
	sub, err := s.subject(ctx)
	if err != nil {
		return err
	}
	return s.inTx(ctx, func(tx pgx.Tx, q *queries.Queries) error {
		t, cur, old, err := s.lockRow(ctx, tx, q, tableID, rowID, sub.UserID, "input.row.delete")
		if err != nil {
			return err
		}
		if int(cur.Version) != expectedVersion {
			return ErrVersion
		}
		if err := q.DeleteRow(ctx, queries.DeleteRowParams{TableID: tableID, ID: rowID}); err != nil {
			return err
		}
		cur.Version++
		return s.history(ctx, tx, q, t, cur, "delete", old, nil, keys(old))
	})
}

// lockRow loads a row for change and applies the table's scopes: rows the
// caller may not read do not exist for them; rows they may read but not write
// are denied.
func (s *Service) lockRow(ctx context.Context, tx pgx.Tx, q *queries.Queries, tableID, rowID, caller uuid.UUID, action string) (Table, queries.InputRow, map[string]any, error) {
	t, err := s.load(ctx, q, tableID, false)
	if err != nil {
		return Table{}, queries.InputRow{}, nil, err
	}
	r, err := q.GetRowForUpdate(ctx, queries.GetRowForUpdateParams{TableID: tableID, ID: rowID})
	if errors.Is(err, pgx.ErrNoRows) {
		return Table{}, queries.InputRow{}, nil, ErrNotFound
	} else if err != nil {
		return Table{}, queries.InputRow{}, nil, err
	}
	if !canSee(t, r.OwnerID, caller) {
		return Table{}, queries.InputRow{}, nil, ErrNotFound
	}
	own := r.OwnerID != nil && *r.OwnerID == caller
	if t.Level < authz.LevelEdit || (t.Level < authz.LevelManage && t.WriteScope == ScopeOwn && !own) {
		return Table{}, queries.InputRow{}, nil, s.denied(ctx, tx, action, tableID, "edit own rows")
	}
	var old map[string]any
	if err := json.Unmarshal(r.Data, &old); err != nil {
		return Table{}, queries.InputRow{}, nil, err
	}
	return t, r, old, nil
}

func (s *Service) history(ctx context.Context, tx pgx.Tx, q *queries.Queries, t Table, r queries.InputRow, op string, before, after map[string]any, changed []string) error {
	sub, _ := s.subject(ctx)
	var b, a json.RawMessage
	if before != nil {
		b, _ = json.Marshal(before)
	}
	if after != nil {
		a, _ = json.Marshal(after)
	}
	slices.Sort(changed)
	if err := q.BumpChangeSeq(ctx, t.ID); err != nil {
		return err
	}
	h, err := q.InsertHistory(ctx, queries.InsertHistoryParams{
		TableID: t.ID, RowID: r.ID, Version: r.Version, Op: op, ActorID: &sub.UserID, Changed: changed, Before: b, After: a,
	})
	if err != nil {
		return err
	}
	// Audit events carry identifiers and column names only; the values are in
	// the history entry, which can be pseudonymised.
	return s.record(ctx, tx, "input.row."+op, t.ID, audit.Success, map[string]any{
		"rowId": r.ID.String(), "version": r.Version, "changed": changed, "historySeq": h.Seq,
	})
}

func (s *Service) checkUnique(ctx context.Context, q *queries.Queries, t Table, rowID uuid.UUID, vals map[string]any) error {
	var uniq []Column
	for _, c := range t.Columns {
		if c.Unique {
			uniq = append(uniq, c)
		}
	}
	if len(uniq) == 0 {
		return nil
	}
	if err := q.LockTable(ctx, t.ID.String()); err != nil {
		return err
	}
	for _, c := range uniq {
		v, ok := vals[c.Name]
		if !ok {
			continue
		}
		taken, err := q.ValueTaken(ctx, queries.ValueTakenParams{TableID: t.ID, ID: rowID, Col: c.Name, Val: scalarText(v)})
		if err != nil {
			return err
		}
		if taken {
			return fmt.Errorf("%w: column %q must be unique and this value is taken", ErrConflict, c.Name)
		}
	}
	return nil
}

// scalarText renders a normalised value the way jsonb's ->> operator does.
func scalarText(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case bool:
		if x {
			return "true"
		}
		return "false"
	default:
		b, _ := json.Marshal(x)
		return string(b)
	}
}

func keys(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

func diff(old, next map[string]any) []string {
	var out []string
	for k, v := range next {
		if ov, ok := old[k]; !ok || !jsonEqual(ov, v) {
			out = append(out, k)
		}
	}
	for k := range old {
		if _, ok := next[k]; !ok {
			out = append(out, k)
		}
	}
	return out
}

func jsonEqual(a, b any) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return string(x) == string(y)
}

// History returns the changes of a table, newest first, optionally of one
// row. Before and after values include restricted and personal columns, so it
// needs manage on the table. beforeSeq pages backwards.
func (s *Service) History(ctx context.Context, tableID uuid.UUID, rowID *uuid.UUID, beforeSeq *int64, limit int) ([]HistoryEntry, error) {
	if err := s.require(ctx, authz.InputRead); err != nil {
		return nil, err
	}
	t, err := s.load(ctx, s.q, tableID, false)
	if err != nil {
		return nil, err
	}
	if t.Level < authz.LevelManage {
		return nil, s.denied(ctx, nil, "input.history.read", tableID, "manage")
	}
	if limit <= 0 {
		limit = DefaultPage
	}
	rows, err := s.q.ListHistory(ctx, queries.ListHistoryParams{TableID: tableID, RowID: rowID, BeforeSeq: beforeSeq, MaxRows: int32(min(limit, MaxPage))})
	if err != nil {
		return nil, err
	}
	out := make([]HistoryEntry, 0, len(rows))
	for _, h := range rows {
		e := HistoryEntry{Seq: h.Seq, RowID: h.RowID, Version: int(h.Version), Op: h.Op, ActorID: h.ActorID, Changed: h.Changed, At: h.At}
		if h.ErasedAt.Valid {
			e.Erased = true
			at := h.ErasedAt.Time
			e.ErasedAt = &at
		}
		if h.Before != nil {
			_ = json.Unmarshal(h.Before, &e.Before)
		}
		if h.After != nil {
			_ = json.Unmarshal(h.After, &e.After)
		}
		out = append(out, e)
	}
	return out, nil
}

// ErasureInput selects whose personal data to erase.
type ErasureInput struct {
	// PersonID erases the personal columns of the rows this person owns and
	// of history entries about them or made by them, and detaches them.
	PersonID *uuid.UUID
	// RowIDs additionally erases the personal columns of these rows.
	RowIDs []uuid.UUID
}

// ErasureResult counts what erasure changed.
type ErasureResult struct {
	Rows    int
	History int
}

// Erase pseudonymises personal data (GDPR Art. 17): the values of personal
// columns are removed from the selected rows and their history entries, which
// stay as evidence of what changed and when. Needs manage on the table.
func (s *Service) Erase(ctx context.Context, tableID uuid.UUID, in ErasureInput) (ErasureResult, error) {
	if err := s.require(ctx, authz.InputManage); err != nil {
		return ErasureResult{}, err
	}
	if in.PersonID == nil && len(in.RowIDs) == 0 {
		return ErasureResult{}, invalidf("name a person or rows to erase")
	}
	if len(in.RowIDs) > MaxPage {
		return ErasureResult{}, invalidf("erase at most %d rows at a time", MaxPage)
	}
	var res ErasureResult
	err := s.inTx(ctx, func(tx pgx.Tx, q *queries.Queries) error {
		t, err := s.load(ctx, q, tableID, true)
		if err != nil {
			return err
		}
		if t.Level < authz.LevelManage {
			return s.denied(ctx, tx, "input.erase", tableID, "manage")
		}
		var personal []string
		for _, c := range t.Columns {
			if c.Personal {
				personal = append(personal, c.Name)
			}
		}
		if personal == nil {
			personal = []string{}
		}
		rowIDs := slices.Clone(in.RowIDs)
		if rowIDs == nil {
			rowIDs = []uuid.UUID{}
		}
		if in.PersonID != nil {
			owned, err := q.RowIDsOwnedBy(ctx, queries.RowIDsOwnedByParams{TableID: tableID, OwnerID: in.PersonID})
			if err != nil {
				return err
			}
			rowIDs = append(rowIDs, owned...)
		}
		if _, err := tx.Exec(ctx, "SELECT set_config('kpivia.input_erase', 'on', true)"); err != nil {
			return err
		}
		given := slices.Clone(in.RowIDs)
		if given == nil {
			given = []uuid.UUID{}
		}
		n, err := q.ErasePersonalRows(ctx, queries.ErasePersonalRowsParams{Columns: personal, TableID: tableID, OwnerID: in.PersonID, RowIds: given})
		if err != nil {
			return err
		}
		h, err := q.ErasePersonalHistory(ctx, queries.ErasePersonalHistoryParams{Columns: personal, PersonID: in.PersonID, TableID: tableID, RowIds: rowIDs})
		if err != nil {
			return err
		}
		if in.PersonID != nil {
			if err := q.EraseOwnerLinks(ctx, queries.EraseOwnerLinksParams{TableID: tableID, OwnerID: in.PersonID}); err != nil {
				return err
			}
		}
		if err := q.BumpChangeSeq(ctx, tableID); err != nil {
			return err
		}
		res = ErasureResult{Rows: int(n), History: int(h)}
		return s.record(ctx, tx, "input.erase", tableID, audit.Success, map[string]any{
			"rows": res.Rows, "historyEntries": res.History, "columns": personal, "byPerson": in.PersonID != nil,
		})
	})
	return res, err
}

// Purge deletes history older than each table's retention and returns how
// many entries it removed.
func (s *Service) Purge(ctx context.Context) (int64, error) {
	var n int64
	err := s.inTx(ctx, func(tx pgx.Tx, q *queries.Queries) error {
		if _, err := tx.Exec(ctx, "SELECT set_config('kpivia.input_purge', 'on', true)"); err != nil {
			return err
		}
		var err error
		if n, err = q.PurgeHistory(ctx); err != nil || n == 0 {
			return err
		}
		return s.d.Audit.RecordTx(ctx, tx, audit.Event{
			Actor: audit.Actor{Type: audit.ActorSystem}, Action: "input.history.purge",
			Target: audit.Target{Type: "input_history"}, Outcome: audit.Success, Details: map[string]any{"entries": n},
		})
	})
	return n, err
}

// Run purges expired history periodically until ctx ends.
func (s *Service) Run(ctx context.Context) error {
	t := time.NewTicker(time.Hour)
	defer t.Stop()
	pub := time.NewTicker(20 * time.Second)
	defer pub.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-t.C:
			_, _ = s.Purge(ctx)
		case <-pub.C:
			if _, err := s.PublishStale(ctx, 10); err != nil && ctx.Err() == nil {
				slog.Default().Warn("input: publishing tables failed", "error", err)
			}
		}
	}
}
