// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package dataapp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/AxelBroberg/kpivia/internal/audit"
	"github.com/AxelBroberg/kpivia/internal/authz"
	"github.com/AxelBroberg/kpivia/internal/content"
	"github.com/AxelBroberg/kpivia/internal/crypto"
	"github.com/AxelBroberg/kpivia/internal/dataapp/queries"
	"github.com/AxelBroberg/kpivia/internal/delivery"
	"github.com/AxelBroberg/kpivia/internal/input"
)

// Errors. Messages are written for clients and hold no internals.
var (
	ErrNotFound  = errors.New("app or request not found")
	ErrInvalid   = errors.New("invalid input")
	ErrConflict  = errors.New("request conflict")
	ErrForbidden = errors.New("not allowed")
)

func invalidf(format string, a ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalid, fmt.Sprintf(format, a...))
}

// Limits and defaults.
const (
	MaxComment  = 2000
	DefaultPage = 50
	MaxPage     = 200
	// MaxAttempts is how often a webhook is tried before it is given up.
	MaxAttempts = 8
)

// Request states.
const (
	StatePending  = "pending"
	StateApproved = "approved"
	StateRejected = "rejected"
)

// Auditor records events in a transaction, and on their own for refusals.
type Auditor interface {
	audit.Recorder
	audit.TxRecorder
}

// Apps loads app definitions, authorising the caller (view on the app).
type Apps interface {
	GetItem(ctx context.Context, kind string, id uuid.UUID) (content.Item, error)
	// RequireItem checks the caller's level on an app, for its settings.
	RequireItem(ctx context.Context, level authz.Level, kind string, id uuid.UUID) error
}

// Inputs reads input tables and rows with the caller's own access.
type Inputs interface {
	GetTable(ctx context.Context, id uuid.UUID) (input.Table, error)
	GetRow(ctx context.Context, tableID, rowID uuid.UUID) (input.Row, error)
}

// Roles returns the role keys of a user.
type Roles interface {
	RoleKeys(ctx context.Context, userID uuid.UUID) ([]string, error)
}

// Deps are the collaborators of Service.
type Deps struct {
	DB       *pgxpool.Pool
	Subject  authz.SubjectFunc
	Apps     Apps
	Inputs   Inputs
	Roles    Roles
	Audit    Auditor
	Delivery delivery.Delivery
	// Crypto seals webhook signing secrets; without it webhooks cannot be
	// signed and secrets cannot be set.
	Crypto *crypto.Service
	// PublicURL, when set, is the base of links in webhook messages.
	PublicURL string
	Now       func() time.Time
}

// Service runs requests and webhooks.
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

// Request is an approval request.
type Request struct {
	ID          uuid.UUID
	AppID       uuid.UUID
	TableID     uuid.UUID
	RowID       uuid.UUID
	State       string
	SubmittedBy uuid.UUID
	AssigneeID  *uuid.UUID
	DecidedBy   *uuid.UUID
	DecidedAt   *time.Time
	Version     int
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// Event is one entry of a request's trail.
type Event struct {
	Seq        int64
	Action     string
	ActorID    uuid.UUID
	Comment    string
	AssigneeID *uuid.UUID
	At         time.Time
}

// ActionInput is an action on a request.
type ActionInput struct {
	// ActionID is the id of an action of the app definition.
	ActionID string
	Comment  string
	// Assignee is the user an assign action hands the request to.
	Assignee *uuid.UUID
}

type actionDef struct {
	ID             string   `json:"id"`
	Type           string   `json:"type"`
	VisibleTo      []string `json:"visibleTo"`
	RequireComment bool     `json:"requireComment"`
	Webhooks       []string `json:"webhooks"`
}

type definition struct {
	Actions  []actionDef `json:"actions"`
	Approval *struct {
		InputTableID  uuid.UUID `json:"inputTableId"`
		ApproverRoles []string  `json:"approverRoles"`
	} `json:"approval"`
	Webhooks []struct {
		ID  string `json:"id"`
		URL string `json:"url"`
	} `json:"webhooks"`
}

func toRequest(r queries.AppRequest) Request {
	return Request{
		ID: r.ID, AppID: r.AppID, TableID: r.TableID, RowID: r.RowID, State: r.State,
		SubmittedBy: r.SubmittedBy, AssigneeID: r.AssigneeID, DecidedBy: r.DecidedBy, DecidedAt: r.DecidedAt,
		Version: int(r.Version), CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
	}
}

func (s *Service) subject(ctx context.Context) (authz.Subject, error) {
	if s.d.Subject != nil {
		if sub, ok := s.d.Subject(ctx); ok {
			return sub, nil
		}
	}
	return authz.Subject{}, authz.ErrUnauthenticated
}

func (s *Service) actor(sub authz.Subject) audit.Actor {
	t := audit.ActorUser
	if sub.Kind == authz.KindServiceAccount {
		t = audit.ActorServiceAccount
	}
	return audit.Actor{Type: t, ID: sub.UserID.String()}
}

// load returns the app's definition for a caller who may view the app.
func (s *Service) load(ctx context.Context, appID uuid.UUID) (content.Item, definition, error) {
	item, err := s.d.Apps.GetItem(ctx, content.KindApp, appID)
	if errors.Is(err, content.ErrNotFound) {
		return content.Item{}, definition{}, ErrNotFound
	} else if err != nil {
		return content.Item{}, definition{}, err
	}
	var def definition
	if err := json.Unmarshal(item.Definition, &def); err != nil {
		return content.Item{}, definition{}, fmt.Errorf("dataapp: stored definition: %w", err)
	}
	return item, def, nil
}

// visible reports whether a visibleTo list includes one of the caller's roles;
// an empty list means everyone.
func visible(list, roles []string) bool {
	if len(list) == 0 {
		return true
	}
	for _, r := range roles {
		if slices.Contains(list, r) {
			return true
		}
	}
	return false
}

func (s *Service) record(ctx context.Context, tx pgx.Tx, sub authz.Subject, action string, appID uuid.UUID, outcome audit.Outcome, details map[string]any) error {
	return s.d.Audit.RecordTx(ctx, tx, audit.Event{
		Actor: s.actor(sub), Action: action, Target: audit.Target{Type: "app", ID: appID.String()},
		Outcome: outcome, Details: details,
	})
}

// deny records a refusal outside the request's transaction, which is rolled
// back, and returns ErrForbidden.
func (s *Service) deny(ctx context.Context, sub authz.Subject, action string, appID uuid.UUID, reason string) error {
	_ = s.d.Audit.Record(ctx, audit.Event{
		Actor: s.actor(sub), Action: action, Target: audit.Target{Type: "app", ID: appID.String()},
		Outcome: audit.Denied, Details: map[string]any{"reason": reason},
	})
	return ErrForbidden
}

func isUnique(err error) bool {
	var pe *pgconn.PgError
	return errors.As(err, &pe) && pe.Code == "23505"
}

func cleanComment(c string, required bool) (string, error) {
	c = strings.TrimSpace(c)
	if utf8.RuneCountInString(c) > MaxComment {
		return "", invalidf("a comment has at most %d characters", MaxComment)
	}
	if required && c == "" {
		return "", invalidf("this action needs a comment")
	}
	return c, nil
}

// Submit asks for approval of a row of the app's input table. The caller
// needs edit access to the table and must be able to read the row.
func (s *Service) Submit(ctx context.Context, appID uuid.UUID, actionID string, rowID uuid.UUID, comment string) (Request, error) {
	sub, err := s.subject(ctx)
	if err != nil {
		return Request{}, err
	}
	_, def, err := s.load(ctx, appID)
	if err != nil {
		return Request{}, err
	}
	roles, err := s.d.Roles.RoleKeys(ctx, sub.UserID)
	if err != nil {
		return Request{}, err
	}
	var act *int
	for i, a := range def.Actions {
		if a.ID == actionID && a.Type == content.ActionSubmit && visible(a.VisibleTo, roles) {
			act = &i
		}
	}
	if act == nil || def.Approval == nil {
		return Request{}, ErrNotFound
	}
	action := def.Actions[*act]
	comment, err = cleanComment(comment, action.RequireComment)
	if err != nil {
		return Request{}, err
	}
	t, err := s.d.Inputs.GetTable(ctx, def.Approval.InputTableID)
	if errors.Is(err, input.ErrNotFound) {
		return Request{}, ErrNotFound
	} else if err != nil {
		return Request{}, err
	}
	if _, err := s.d.Inputs.GetRow(ctx, t.ID, rowID); errors.Is(err, input.ErrNotFound) {
		return Request{}, ErrNotFound
	} else if err != nil {
		return Request{}, err
	}
	if t.Level < authz.LevelEdit {
		return Request{}, s.deny(ctx, sub, "app.request.submit", appID, "table_access")
	}
	var out Request
	err = pgx.BeginFunc(ctx, s.d.DB, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		r, err := q.InsertRequest(ctx, queries.InsertRequestParams{
			ID: newID(), AppID: appID, TableID: t.ID, RowID: rowID, SubmittedBy: sub.UserID,
		})
		if isUnique(err) {
			return fmt.Errorf("%w: this row already has an open request", ErrConflict)
		} else if err != nil {
			return err
		}
		ev, err := q.InsertEvent(ctx, queries.InsertEventParams{RequestID: r.ID, Action: content.ActionSubmit, ActorID: sub.UserID, Comment: comment})
		if err != nil {
			return err
		}
		if err := s.enqueue(ctx, q, def, action.Webhooks, appID, toRequest(r), ev, content.ActionSubmit); err != nil {
			return err
		}
		out = toRequest(r)
		return s.record(ctx, tx, sub, "app.request.submit", appID, audit.Success, map[string]any{
			"request": r.ID.String(), "table": t.ID.String(), "row": rowID.String(),
		})
	})
	return out, err
}

// Act applies an approve, reject, comment or assign action to a request.
func (s *Service) Act(ctx context.Context, appID, requestID uuid.UUID, in ActionInput) (Request, error) {
	sub, err := s.subject(ctx)
	if err != nil {
		return Request{}, err
	}
	_, def, err := s.load(ctx, appID)
	if err != nil {
		return Request{}, err
	}
	roles, err := s.d.Roles.RoleKeys(ctx, sub.UserID)
	if err != nil {
		return Request{}, err
	}
	idx := slices.IndexFunc(def.Actions, func(a actionDef) bool {
		return a.ID == in.ActionID && a.Type != content.ActionSubmit
	})
	if idx < 0 || !visible(def.Actions[idx].VisibleTo, roles) {
		return Request{}, ErrNotFound
	}
	action := def.Actions[idx]
	comment, err := cleanComment(in.Comment, action.RequireComment || action.Type == content.ActionComment)
	if err != nil {
		return Request{}, err
	}
	if action.Type == content.ActionAssign && in.Assignee == nil {
		return Request{}, invalidf("an assign action needs an assignee")
	}
	// The caller must still be able to see the table the request is about.
	if def.Approval == nil {
		return Request{}, ErrNotFound
	}
	if _, err := s.d.Inputs.GetTable(ctx, def.Approval.InputTableID); errors.Is(err, input.ErrNotFound) {
		return Request{}, ErrNotFound
	} else if err != nil {
		return Request{}, err
	}
	approver := false
	for _, r := range roles {
		if slices.Contains(def.Approval.ApproverRoles, r) {
			approver = true
		}
	}
	var out Request
	err = pgx.BeginFunc(ctx, s.d.DB, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		r, err := q.GetRequestForUpdate(ctx, queries.GetRequestForUpdateParams{AppID: appID, ID: requestID})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		} else if err != nil {
			return err
		}
		if action.Type != content.ActionComment && r.State != StatePending {
			return fmt.Errorf("%w: the request is already %s", ErrConflict, r.State)
		}
		switch action.Type {
		case content.ActionApprove, content.ActionReject:
			if !approver {
				return errDenied("approver_role")
			}
			if r.SubmittedBy == sub.UserID {
				return errDenied("four_eyes")
			}
			state := StateApproved
			if action.Type == content.ActionReject {
				state = StateRejected
			}
			r, err = q.DecideRequest(ctx, queries.DecideRequestParams{ID: r.ID, State: state, DecidedBy: &sub.UserID})
		case content.ActionAssign:
			r, err = q.AssignRequest(ctx, queries.AssignRequestParams{ID: r.ID, AssigneeID: in.Assignee})
		default:
			r, err = q.TouchRequest(ctx, r.ID)
		}
		if err != nil {
			return err
		}
		ev, err := q.InsertEvent(ctx, queries.InsertEventParams{
			RequestID: r.ID, Action: action.Type, ActorID: sub.UserID, Comment: comment, AssigneeID: in.Assignee,
		})
		if err != nil {
			return err
		}
		if err := s.enqueue(ctx, q, def, action.Webhooks, appID, toRequest(r), ev, action.Type); err != nil {
			return err
		}
		out = toRequest(r)
		return s.record(ctx, tx, sub, "app.request."+action.Type, appID, audit.Success, map[string]any{
			"request": r.ID.String(), "event": ev.Seq,
		})
	})
	var d deniedError
	if errors.As(err, &d) {
		return Request{}, s.deny(ctx, sub, "app.request."+action.Type, appID, string(d))
	}
	return out, err
}

type deniedError string

func (e deniedError) Error() string { return "denied: " + string(e) }

func errDenied(reason string) error { return deniedError(reason) }

// List returns the app's requests, newest first.
func (s *Service) List(ctx context.Context, appID uuid.UUID, state string, after *uuid.UUID, limit int) ([]Request, error) {
	if _, _, err := s.load(ctx, appID); err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = DefaultPage
	}
	p := queries.ListRequestsParams{AppID: appID, AfterID: after, MaxRows: int32(min(limit, MaxPage))} //nolint:gosec // bounded by MaxPage
	if state != "" {
		if state != StatePending && state != StateApproved && state != StateRejected {
			return nil, invalidf("unknown state")
		}
		p.State = &state
	}
	rows, err := s.q.ListRequests(ctx, p)
	if err != nil {
		return nil, err
	}
	out := make([]Request, len(rows))
	for i, r := range rows {
		out[i] = toRequest(r)
	}
	return out, nil
}

// Events returns the trail of a request.
func (s *Service) Events(ctx context.Context, appID, requestID uuid.UUID) ([]Event, error) {
	if _, _, err := s.load(ctx, appID); err != nil {
		return nil, err
	}
	if _, err := s.q.GetRequest(ctx, queries.GetRequestParams{AppID: appID, ID: requestID}); errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	} else if err != nil {
		return nil, err
	}
	rows, err := s.q.ListEvents(ctx, requestID)
	if err != nil {
		return nil, err
	}
	out := make([]Event, len(rows))
	for i, e := range rows {
		out[i] = Event{Seq: e.Seq, Action: e.Action, ActorID: e.ActorID, Comment: e.Comment, AssigneeID: e.AssigneeID, At: e.At}
	}
	return out, nil
}

// ViewerRoles returns the role keys of the caller, for an app they may view.
func (s *Service) ViewerRoles(ctx context.Context, appID uuid.UUID) ([]string, error) {
	sub, err := s.subject(ctx)
	if err != nil {
		return nil, err
	}
	if _, _, err := s.load(ctx, appID); err != nil {
		return nil, err
	}
	return s.d.Roles.RoleKeys(ctx, sub.UserID)
}
