// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Package workspace implements optional multi-tenancy: an instance can be
// divided into workspaces whose users and content cannot see each other.
// Isolation is enforced by PostgreSQL row-level security (see the workspaces
// migration and internal/platform/database/workspace.go); this package
// manages the workspaces, assigns people to them and scopes each request.
package workspace

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/AxelBroberg/kpivia/internal/audit"
	"github.com/AxelBroberg/kpivia/internal/platform/database"
	"github.com/AxelBroberg/kpivia/internal/platform/problem"
)

// DefaultID is the workspace every existing and unassigned row belongs to.
var DefaultID = uuid.MustParse("00000000-0000-7000-8000-000000000001")

// Errors; their messages are safe to show.
var (
	ErrDisabled   = errors.New("workspace: workspaces are not enabled (set KPIVIA_WORKSPACES_ENABLED=true)")
	ErrNotFound   = errors.New("workspace: not found")
	ErrInvalid    = errors.New("workspace: the name must be 1 to 100 characters and the slug lowercase letters, digits and hyphens")
	ErrSlugTaken  = errors.New("workspace: that slug is already in use")
	ErrDefault    = errors.New("workspace: the default workspace cannot be deleted")
	ErrNotEmpty   = errors.New("workspace: it still contains users or content; move or delete them first")
	ErrUserAbsent = errors.New("workspace: user not found")
)

var slugRE = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`)

// scopedTables are the tables that carry workspace_id; a workspace can only
// be deleted when none of them references it.
var scopedTables = []string{
	"users", "groups", "collections", "content_items", "data_sources",
	"semantic_models", "semantic_policies", "query_history", "input_tables",
	"report_subscriptions", "alerts",
}

// Workspace is one tenant.
type Workspace struct {
	ID        uuid.UUID
	Name      string
	Slug      string
	Users     int
	CreatedAt time.Time
}

// Service manages workspaces.
type Service struct {
	db      *pgxpool.Pool
	audit   audit.Recorder
	actor   func(context.Context) audit.Actor
	enabled bool

	mu    sync.Mutex
	cache map[uuid.UUID]cached
}

type cached struct {
	ws      uuid.UUID
	expires time.Time
}

const cacheTTL = 30 * time.Second

// New returns a Service. With enabled false requests are not scoped and
// workspaces cannot be created or assigned.
func New(db *pgxpool.Pool, rec audit.Recorder, actor func(context.Context) audit.Actor, enabled bool) *Service {
	return &Service{db: db, audit: rec, actor: actor, enabled: enabled, cache: map[uuid.UUID]cached{}}
}

// Enabled reports whether workspaces are on.
func (s *Service) Enabled() bool { return s.enabled }

func (s *Service) record(ctx context.Context, action string, id uuid.UUID, details map[string]any) error {
	return s.audit.Record(ctx, audit.Event{
		Actor: s.actor(ctx), Action: action, Outcome: audit.Success, Details: details,
		Target: audit.Target{Type: "workspace", ID: id.String()},
	})
}

// List returns every workspace with its number of users.
func (s *Service) List(ctx context.Context) ([]Workspace, error) {
	ctx = database.WithoutWorkspace(ctx)
	rows, err := s.db.Query(ctx, `
		SELECT w.id, w.name, w.slug, w.created_at, count(u.id)
		  FROM workspaces w LEFT JOIN users u ON u.workspace_id = w.id
		 GROUP BY w.id ORDER BY w.created_at, w.name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Workspace{}
	for rows.Next() {
		var w Workspace
		if err := rows.Scan(&w.ID, &w.Name, &w.Slug, &w.CreatedAt, &w.Users); err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

func valid(name, slug string) (string, bool) {
	name = strings.TrimSpace(name)
	return name, name != "" && len([]rune(name)) <= 100 && slugRE.MatchString(slug)
}

func isUnique(err error) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.Code == "23505"
}

// Create adds a workspace.
func (s *Service) Create(ctx context.Context, name, slug string) (Workspace, error) {
	if !s.enabled {
		return Workspace{}, ErrDisabled
	}
	name, ok := valid(name, slug)
	if !ok {
		return Workspace{}, ErrInvalid
	}
	ctx = database.WithoutWorkspace(ctx)
	w := Workspace{ID: uuid.Must(uuid.NewV7()), Name: name, Slug: slug}
	err := s.db.QueryRow(ctx, `INSERT INTO workspaces (id, name, slug) VALUES ($1, $2, $3) RETURNING created_at`,
		w.ID, name, slug).Scan(&w.CreatedAt)
	if isUnique(err) {
		return Workspace{}, ErrSlugTaken
	}
	if err != nil {
		return Workspace{}, err
	}
	return w, s.record(ctx, "workspace.create", w.ID, map[string]any{"slug": slug})
}

// Rename changes a workspace's display name.
func (s *Service) Rename(ctx context.Context, id uuid.UUID, name string) error {
	if !s.enabled {
		return ErrDisabled
	}
	name = strings.TrimSpace(name)
	if name == "" || len([]rune(name)) > 100 {
		return ErrInvalid
	}
	ctx = database.WithoutWorkspace(ctx)
	tag, err := s.db.Exec(ctx, `UPDATE workspaces SET name = $2 WHERE id = $1`, id, name)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return s.record(ctx, "workspace.rename", id, nil)
}

// Delete removes an empty workspace.
func (s *Service) Delete(ctx context.Context, id uuid.UUID) error {
	if !s.enabled {
		return ErrDisabled
	}
	if id == DefaultID {
		return ErrDefault
	}
	ctx = database.WithoutWorkspace(ctx)
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var exists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM workspaces WHERE id = $1)`, id).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		return ErrNotFound
	}
	for _, t := range scopedTables {
		var used bool
		// Table names come from the fixed list above.
		if err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM "+t+" WHERE workspace_id = $1)", id).Scan(&used); err != nil { // #nosec G202
			return err
		}
		if used {
			return ErrNotEmpty
		}
	}
	if _, err := tx.Exec(ctx, `DELETE FROM workspaces WHERE id = $1`, id); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	return s.record(ctx, "workspace.delete", id, nil)
}

// AssignUser moves a person into a workspace. Their groups and content stay
// where they are, so move or recreate those separately.
func (s *Service) AssignUser(ctx context.Context, userID, workspaceID uuid.UUID) error {
	if !s.enabled {
		return ErrDisabled
	}
	ctx = database.WithoutWorkspace(ctx)
	var exists bool
	if err := s.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM workspaces WHERE id = $1)`, workspaceID).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		return ErrNotFound
	}
	tag, err := s.db.Exec(ctx, `UPDATE users SET workspace_id = $2 WHERE id = $1`, userID, workspaceID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrUserAbsent
	}
	s.mu.Lock()
	delete(s.cache, userID)
	s.mu.Unlock()
	return s.record(ctx, "workspace.assign_user", workspaceID, map[string]any{"user": userID.String()})
}

// UserWorkspace returns the workspace a person belongs to (cached briefly).
func (s *Service) UserWorkspace(ctx context.Context, userID uuid.UUID) (uuid.UUID, error) {
	s.mu.Lock()
	c, ok := s.cache[userID]
	s.mu.Unlock()
	if ok && time.Now().Before(c.expires) {
		return c.ws, nil
	}
	var ws uuid.UUID
	err := s.db.QueryRow(database.WithoutWorkspace(ctx), `SELECT workspace_id FROM users WHERE id = $1`, userID).Scan(&ws)
	if errors.Is(err, pgx.ErrNoRows) {
		return DefaultID, nil
	}
	if err != nil {
		return uuid.Nil, err
	}
	s.mu.Lock()
	s.cache[userID] = cached{ws: ws, expires: time.Now().Add(cacheTTL)}
	s.mu.Unlock()
	return ws, nil
}

// Middleware confines each signed-in request to its user's workspace. userID
// reports the caller; platform reports whether they administer the whole
// instance (such callers are not confined). Requests without a user, and
// all requests when workspaces are disabled, pass through unscoped. If the
// workspace cannot be determined the request fails closed.
func (s *Service) Middleware(userID func(context.Context) (uuid.UUID, bool), platform func(context.Context) (bool, error)) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		if !s.enabled {
			return next
		}
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := r.Context()
			id, ok := userID(ctx)
			if !ok {
				next.ServeHTTP(w, r)
				return
			}
			admin, err := platform(ctx)
			if err != nil {
				problem.Error(w, r, http.StatusInternalServerError, "The workspace could not be determined.")
				return
			}
			if admin {
				next.ServeHTTP(w, r)
				return
			}
			ws, err := s.UserWorkspace(ctx, id)
			if err != nil {
				problem.Error(w, r, http.StatusInternalServerError, "The workspace could not be determined.")
				return
			}
			next.ServeHTTP(w, r.WithContext(database.WithWorkspace(ctx, ws)))
		})
	}
}
