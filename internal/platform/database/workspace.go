// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package database

import (
	"context"
	"sync"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// workspaceSetting is the PostgreSQL session setting the row-level security
// policies read (see the workspaces migration).
const workspaceSetting = "kpivia.workspace_id"

type workspaceKey struct{}

// WithWorkspace returns a context whose database work is confined to the
// workspace by row-level security. The pool applies it to every connection
// it hands out for that context.
func WithWorkspace(ctx context.Context, id uuid.UUID) context.Context {
	return context.WithValue(ctx, workspaceKey{}, id)
}

// WithoutWorkspace returns a context whose database work is not confined to
// any workspace (platform administration, background jobs, login lookups),
// even when an outer context was scoped.
func WithoutWorkspace(ctx context.Context) context.Context {
	return context.WithValue(ctx, workspaceKey{}, uuid.Nil)
}

// WorkspaceFrom reports the workspace a context is confined to.
func WorkspaceFrom(ctx context.Context) (uuid.UUID, bool) {
	id, ok := ctx.Value(workspaceKey{}).(uuid.UUID)
	return id, ok && id != uuid.Nil
}

// workspaceTracker remembers which workspace each pooled connection is set
// to so the setting is only re-sent when it changes.
type workspaceTracker struct {
	mu    sync.Mutex
	state map[*pgx.Conn]uuid.UUID
}

// installWorkspaceHooks makes the pool apply the context's workspace to each
// connection on acquire. A connection never keeps a previous request's
// workspace: a context without one resets the setting.
func installWorkspaceHooks(pc *pgxpool.Config) {
	t := &workspaceTracker{state: map[*pgx.Conn]uuid.UUID{}}
	prev := pc.PrepareConn
	pc.PrepareConn = func(ctx context.Context, c *pgx.Conn) (bool, error) {
		if prev != nil {
			if ok, err := prev(ctx, c); !ok || err != nil {
				return ok, err
			}
		}
		want, _ := WorkspaceFrom(ctx)
		t.mu.Lock()
		have := t.state[c]
		t.mu.Unlock()
		if have == want {
			return true, nil
		}
		value := ""
		if want != uuid.Nil {
			value = want.String()
		}
		// Not transaction-local: the setting must survive across statements
		// and transactions until the next acquire changes it.
		if _, err := c.Exec(ctx, "SELECT set_config($1, $2, false)", workspaceSetting, value); err != nil {
			return false, err
		}
		t.mu.Lock()
		t.state[c] = want
		t.mu.Unlock()
		return true, nil
	}
	prevClose := pc.BeforeClose
	pc.BeforeClose = func(c *pgx.Conn) {
		t.mu.Lock()
		delete(t.state, c)
		t.mu.Unlock()
		if prevClose != nil {
			prevClose(c)
		}
	}
}
