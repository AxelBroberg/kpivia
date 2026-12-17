// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/AxelBroberg/kpivia/internal/auth/passwords"
	"github.com/AxelBroberg/kpivia/internal/crypto"
	"github.com/AxelBroberg/kpivia/internal/platform/config"
	"github.com/AxelBroberg/kpivia/internal/platform/database"
	"github.com/AxelBroberg/kpivia/internal/testutil/pgtest"
)

// newWorkspaceApp starts the app with workspaces enabled and a database role
// that does not bypass row-level security, like a production deployment.
func newWorkspaceApp(t *testing.T) (*pgtest.DB, *httptest.Server) {
	t.Helper()
	db := pgtest.New(t)
	role := fmt.Sprintf("kpivia_ws_%d_%s", os.Getpid(), db.Name)
	for _, q := range []string{
		"CREATE ROLE " + role + " NOSUPERUSER NOBYPASSRLS",
		"GRANT ALL ON ALL TABLES IN SCHEMA public TO " + role,
	} {
		if _, err := db.Pool.Exec(t.Context(), q); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		_, _ = db.Pool.Exec(context.Background(), "REVOKE ALL ON ALL TABLES IN SCHEMA public FROM "+role)
		_, _ = db.Pool.Exec(context.Background(), "DROP ROLE IF EXISTS "+role)
	})
	logger := slog.New(slog.DiscardHandler)
	cfg := config.Default()
	cfg.Auth.CookieSecure = false
	cfg.PublicURL = "http://localhost:8080"
	cfg.Workspaces.Enabled = true
	pc, err := database.PoolConfig(db.Config())
	if err != nil {
		t.Fatal(err)
	}
	pc.AfterConnect = func(ctx context.Context, c *pgx.Conn) error {
		_, err := c.Exec(ctx, "SET ROLE "+role)
		return err
	}
	pool, err := pgxpool.NewWithConfig(t.Context(), pc)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	entry, err := crypto.GenerateKeyEntry("k1")
	if err != nil {
		t.Fatal(err)
	}
	ring, err := crypto.ParseKeyring(entry)
	if err != nil {
		t.Fatal(err)
	}
	a, err := New(cfg, logger, WithDatabase(pool), WithCrypto(crypto.NewService(ring)),
		WithPasswordHasher(passwords.NewHasher(passwords.Params{Memory: 64, Time: 1, Threads: 1, KeyLen: 32, SaltLen: 16}, 4)))
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(a.Handler())
	t.Cleanup(srv.Close)
	return db, srv
}

func TestIntegrationWorkspaceTenantIsolation(t *testing.T) {
	db, srv := newWorkspaceApp(t)
	const pw = "glacier-trumpet-velvet"
	ctx := t.Context()

	admin := newClient(t, srv)
	code, body := admin.do("POST", "/api/v1/auth/setup", map[string]any{"email": "root@example.com", "displayName": "Root", "password": pw})
	expect(t, "setup", code, 201, body)

	code, body = admin.do("POST", "/api/v1/workspaces", map[string]any{"name": "Acme", "slug": "acme"})
	expect(t, "create acme", code, 201, body)
	acme := body["id"].(string)
	code, body = admin.do("POST", "/api/v1/workspaces", map[string]any{"name": "Globex", "slug": "globex"})
	expect(t, "create globex", code, 201, body)
	globex := body["id"].(string)
	code, body = admin.do("POST", "/api/v1/workspaces", map[string]any{"name": "Dupe", "slug": "acme"})
	expect(t, "duplicate slug", code, 409, body)

	// Two tenant users with the Auditor role (users.read) and the admin's
	// password, one per workspace.
	auditor := "01940000-0000-7000-8000-000000000005"
	for _, u := range []struct{ email, ws string }{{"ann@acme.test", acme}, {"gus@globex.test", globex}} {
		id := uuid.Must(uuid.NewV7())
		if _, err := db.Pool.Exec(ctx, `INSERT INTO users (id, email, display_name, status, password_hash, workspace_id)
			SELECT $1, $2, $2, 'active', password_hash, $3 FROM users WHERE email = 'root@example.com'`, id, u.email, u.ws); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Pool.Exec(ctx, `INSERT INTO role_assignments (role_id, principal_type, principal_id) VALUES ($1, 'user', $2)`, auditor, id); err != nil {
			t.Fatal(err)
		}
	}

	emails := func(c *client) string {
		code, _, raw := rawGet(t, c, "/api/v1/users")
		if code != 200 {
			t.Fatalf("list users: %d %s", code, raw)
		}
		return raw
	}

	// The platform administrator is not confined and sees everyone.
	all := emails(admin)
	for _, e := range []string{"root@example.com", "ann@acme.test", "gus@globex.test"} {
		if !strings.Contains(all, e) {
			t.Errorf("platform admin does not see %s", e)
		}
	}

	ann := newClient(t, srv)
	code, body = ann.do("POST", "/api/v1/auth/login", map[string]any{"email": "ann@acme.test", "password": pw})
	expect(t, "ann login", code, 200, body)
	list := emails(ann)
	if !strings.Contains(list, "ann@acme.test") || strings.Contains(list, "gus@globex.test") || strings.Contains(list, "root@example.com") {
		t.Errorf("acme user sees: %s", list)
	}
	// A tenant user cannot reach another workspace's user by ID either, and
	// cannot manage workspaces.
	var gusID string
	if err := db.Pool.QueryRow(ctx, `SELECT id::text FROM users WHERE email = 'gus@globex.test'`).Scan(&gusID); err != nil {
		t.Fatal(err)
	}
	code, body = ann.do("GET", "/api/v1/users/"+gusID+"/attributes", nil)
	if code != 404 {
		t.Errorf("cross-tenant user lookup = %d, want 404 (%v)", code, body)
	}
	code, body = ann.do("GET", "/api/v1/workspaces", nil)
	expect(t, "tenant lists workspaces", code, 403, body)

	gus := newClient(t, srv)
	code, body = gus.do("POST", "/api/v1/auth/login", map[string]any{"email": "gus@globex.test", "password": pw})
	expect(t, "gus login", code, 200, body)
	list = emails(gus)
	if !strings.Contains(list, "gus@globex.test") || strings.Contains(list, "ann@acme.test") {
		t.Errorf("globex user sees: %s", list)
	}

	// Moving a user between workspaces takes effect for their next request.
	code, body = admin.do("PUT", "/api/v1/users/"+gusID+"/workspace", map[string]any{"workspaceId": acme})
	expect(t, "move gus", code, 204, body)
	list = emails(gus)
	if !strings.Contains(list, "ann@acme.test") || !strings.Contains(list, "gus@globex.test") {
		t.Errorf("gus after move sees: %s", list)
	}

	// A workspace with people in it cannot be deleted; an empty one can.
	code, body = admin.do("DELETE", "/api/v1/workspaces/"+acme, nil)
	expect(t, "delete non-empty", code, 409, body)
	code, body = admin.do("DELETE", "/api/v1/workspaces/"+globex, nil)
	expect(t, "delete empty", code, 204, body)
	code, body = admin.do("DELETE", "/api/v1/workspaces/00000000-0000-7000-8000-000000000001", nil)
	expect(t, "delete default", code, 409, body)

	var n int
	if err := db.Pool.QueryRow(ctx, `SELECT count(*) FROM audit_events WHERE action LIKE 'workspace.%'`).Scan(&n); err != nil || n < 4 {
		t.Errorf("workspace audit events = %d, %v; want at least 4", n, err)
	}
}

// rawGet fetches a path with the client's cookies and returns the raw body.
func rawGet(t *testing.T, c *client, path string) (int, map[string]any, string) {
	t.Helper()
	req, _ := httptestNewRequest(t, "GET", c.base+path)
	resp, err := c.http.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	var sb strings.Builder
	buf := make([]byte, 4096)
	for {
		n, err := resp.Body.Read(buf)
		sb.Write(buf[:n])
		if err != nil {
			break
		}
	}
	return resp.StatusCode, nil, sb.String()
}

func httptestNewRequest(t *testing.T, method, url string) (*http.Request, error) {
	t.Helper()
	return http.NewRequestWithContext(t.Context(), method, url, nil)
}
