// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package content

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/AxelBroberg/kpivia/internal/audit"
	"github.com/AxelBroberg/kpivia/internal/authz"
	"github.com/AxelBroberg/kpivia/internal/content/queries"
)

// Errors returned by the service. Messages are safe to show to clients.
var (
	ErrNotFound = errors.New("not found")
	// ErrConflict: a sibling has the name, the item changed since the version
	// the caller read, or a collection is not empty.
	ErrConflict = errors.New("conflict")
	// ErrInvalid wraps validation errors.
	ErrInvalid = errors.New("invalid input")
)

// Resource types of collections; items use their kind.
const (
	CollectionResource = "collection"
	KindQuestion       = "question"
	KindDashboard      = "dashboard"
)

// Limits on user-supplied values.
const (
	MaxNameLen        = 200
	MaxDescriptionLen = 2000
	MaxCommentLen     = 500
	MaxDefinitionSize = 256 << 10
)

// Grants stores resource grants; *authz.Service implements it.
type Grants interface {
	ListGrants(ctx context.Context, r authz.Resource) ([]authz.ResourceGrant, error)
	Grant(ctx context.Context, r authz.Resource, p authz.Principal, level authz.Level) error
	GrantCreator(ctx context.Context, r authz.Resource, level authz.Level) error
	RemoveResource(ctx context.Context, r authz.Resource) error
}

// Validator checks the definition of an item kind. Errors should wrap
// ErrInvalid.
type Validator func(definition json.RawMessage) error

// Deps are the service's collaborators.
type Deps struct {
	DB      *pgxpool.Pool
	Checker authz.Checker
	Grants  Grants
	// Scoper identifies whose grants apply to search; search is unavailable
	// without it.
	Scoper Scoper
	Audit  audit.Recorder
	// Actor identifies who performs a change; defaults to anonymous.
	Actor func(ctx context.Context) audit.Actor
	// Validators check definitions per item kind. Kinds without a validator
	// cannot be stored.
	Validators map[string]Validator
}

// Service manages collections and content items. It is safe for concurrent
// use.
type Service struct {
	deps Deps
	q    *queries.Queries
}

// New returns a service. Question definitions are validated by default.
func New(deps Deps) *Service {
	if deps.Actor == nil {
		deps.Actor = func(context.Context) audit.Actor { return audit.Actor{Type: audit.ActorAnonymous} }
	}
	if deps.Audit == nil {
		deps.Audit = audit.Nop{}
	}
	v := map[string]Validator{KindQuestion: ValidateQuestion, KindDashboard: ValidateDashboard, KindAnalysis: ValidateAnalysis, KindReport: ValidateReport, KindDocument: ValidateDocument, KindApp: ValidateApp}
	for k, f := range deps.Validators {
		v[k] = f
	}
	deps.Validators = v
	return &Service{deps: deps, q: queries.New(deps.DB)}
}

// Collection is a folder.
type Collection struct {
	ID          uuid.UUID
	ParentID    *uuid.UUID
	Name        string
	Description string
	CreatedBy   string
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

func toCollection(c queries.Collection) Collection {
	return Collection{ID: c.ID, ParentID: c.ParentID, Name: c.Name, Description: c.Description,
		CreatedBy: c.CreatedBy, CreatedAt: c.CreatedAt, UpdatedAt: c.UpdatedAt}
}

// Item is a content item with its current definition.
type Item struct {
	ItemSummary
	Definition json.RawMessage
}

// ItemSummary is an item without its definition.
type ItemSummary struct {
	ID           uuid.UUID
	Kind         string
	CollectionID *uuid.UUID
	Name         string
	Description  string
	Version      int
	CreatedBy    string
	UpdatedBy    string
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// itemRow is the item row every item query returns; their generated row types
// have identical fields, so they convert to it.
type itemRow = queries.GetItemRow

func toItem(i itemRow) Item {
	return Item{
		ItemSummary: ItemSummary{ID: i.ID, Kind: i.Kind, CollectionID: i.CollectionID, Name: i.Name,
			Description: i.Description, Version: int(i.Version), CreatedBy: i.CreatedBy, UpdatedBy: i.UpdatedBy,
			CreatedAt: i.CreatedAt, UpdatedAt: i.UpdatedAt},
		Definition: i.Definition,
	}
}

// ItemInput is the editable content of an item.
type ItemInput struct {
	Name        string
	Description string
	Definition  json.RawMessage
	// Comment describes the change in the version history (optional).
	Comment string
}

func (s *Service) validateInput(kind string, in *ItemInput) error {
	if err := checkName(in.Name, "name"); err != nil {
		return err
	}
	if utf8.RuneCountInString(in.Description) > MaxDescriptionLen {
		return fmt.Errorf("%w: description is longer than %d characters", ErrInvalid, MaxDescriptionLen)
	}
	if utf8.RuneCountInString(in.Comment) > MaxCommentLen {
		return fmt.Errorf("%w: comment is longer than %d characters", ErrInvalid, MaxCommentLen)
	}
	validate, ok := s.deps.Validators[kind]
	if !ok {
		return fmt.Errorf("%w: unknown content kind %q", ErrInvalid, kind)
	}
	if len(in.Definition) > MaxDefinitionSize {
		return fmt.Errorf("%w: definition is larger than %d KiB", ErrInvalid, MaxDefinitionSize>>10)
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(in.Definition, &obj); err != nil || obj == nil {
		return fmt.Errorf("%w: definition must be a JSON object", ErrInvalid)
	}
	// Store a normalised copy so equal definitions compare equal.
	var buf bytes.Buffer
	if err := json.Compact(&buf, in.Definition); err != nil {
		return fmt.Errorf("%w: definition is not valid JSON", ErrInvalid)
	}
	in.Definition = buf.Bytes()
	return validate(in.Definition)
}

func checkName(name, what string) error {
	n := utf8.RuneCountInString(strings.TrimSpace(name))
	if n < 1 || utf8.RuneCountInString(name) > MaxNameLen {
		return fmt.Errorf("%w: %s must be 1 to %d characters", ErrInvalid, what, MaxNameLen)
	}
	return nil
}

// --- access -----------------------------------------------------------

// chain returns a collection and its ancestors, nearest first.
func (s *Service) chain(ctx context.Context, q *queries.Queries, id uuid.UUID) ([]uuid.UUID, error) {
	ids, err := q.CollectionChain(ctx, id)
	if err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return nil, fmt.Errorf("%w: collection", ErrNotFound)
	}
	return ids, nil
}

// canCollection reports whether the subject holds level on the collection,
// directly or through an ancestor.
func (s *Service) canCollection(ctx context.Context, level authz.Level, id uuid.UUID) (bool, error) {
	ids, err := s.chain(ctx, s.q, id)
	if err != nil {
		return false, err
	}
	got, err := s.deps.Checker.Filter(ctx, level, CollectionResource, ids)
	if err != nil {
		return false, err
	}
	return len(got) > 0, nil
}

// requireCollection returns ErrNotFound when the subject cannot view the
// collection and authz.ErrDenied (audited) when they hold less than level.
func (s *Service) requireCollection(ctx context.Context, level authz.Level, id uuid.UUID) error {
	ids, err := s.chain(ctx, s.q, id)
	if err != nil {
		return err
	}
	return s.require(ctx, level, CollectionResource, id, ids[1:], nil)
}

// requireItem is requireCollection for an item; collection is its
// collection, if any.
func (s *Service) requireItem(ctx context.Context, level authz.Level, kind string, id uuid.UUID, collection *uuid.UUID) error {
	var ids []uuid.UUID
	if collection != nil {
		var err error
		if ids, err = s.chain(ctx, s.q, *collection); err != nil {
			return err
		}
	}
	return s.require(ctx, level, kind, id, nil, ids)
}

// require checks level on the resource itself, then (for items) on the
// collections above it. ancestors are same-type ancestors; via are
// collections whose grants also apply.
func (s *Service) require(ctx context.Context, level authz.Level, typ string, id uuid.UUID, ancestors, via []uuid.UUID) error {
	has := func(l authz.Level) (bool, error) {
		own, err := s.deps.Checker.Filter(ctx, l, typ, append([]uuid.UUID{id}, ancestors...))
		if err != nil || len(own) > 0 {
			return len(own) > 0, err
		}
		if len(via) == 0 {
			return false, nil
		}
		got, err := s.deps.Checker.Filter(ctx, l, CollectionResource, via)
		return len(got) > 0, err
	}
	ok, err := has(authz.LevelView)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("%w: %s", ErrNotFound, typ)
	}
	if level == authz.LevelView {
		return nil
	}
	if ok, err = has(level); err != nil {
		return err
	} else if ok {
		return nil
	}
	// Let authz record the denial.
	if err := s.deps.Checker.RequireResource(ctx, level, authz.Resource{Type: typ, ID: id, Ancestors: ancestors}); err != nil {
		return err
	}
	return authz.ErrDenied
}

// --- helpers ----------------------------------------------------------

func (s *Service) inTx(ctx context.Context, fn func(pgx.Tx) error) error {
	return pgx.BeginFunc(ctx, s.deps.DB, fn)
}

func (s *Service) record(ctx context.Context, tx pgx.Tx, action, targetType string, id uuid.UUID, details map[string]any) error {
	e := audit.Event{
		Actor: s.deps.Actor(ctx), Action: action,
		Target: audit.Target{Type: targetType, ID: id.String()}, Outcome: audit.Success, Details: details,
	}
	if r, ok := s.deps.Audit.(audit.TxRecorder); ok {
		return r.RecordTx(ctx, tx, e)
	}
	return s.deps.Audit.Record(ctx, e)
}

// mapDBError turns constraint violations into client errors.
func mapDBError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "23505":
			return fmt.Errorf("%w: a collection with this name already exists here", ErrConflict)
		case "23503":
			return fmt.Errorf("%w: collection", ErrNotFound)
		}
	}
	return err
}

func (s *Service) actorID(ctx context.Context) string { return s.deps.Actor(ctx).ID }
