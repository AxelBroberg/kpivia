// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/AxelBroberg/kpivia/internal/auth"
	"github.com/AxelBroberg/kpivia/internal/authz"
	"github.com/AxelBroberg/kpivia/internal/crypto"
	"github.com/AxelBroberg/kpivia/internal/platform/config"
	"github.com/AxelBroberg/kpivia/internal/testutil/pgtest"
)

// TestIntegrationPublicLinks follows a public dashboard link through its life
// (ADR-0032): creating it, the password, opening it without signing in,
// running a card with the creator's access, revoking it, and the instance
// switch that turns every link off.
func TestIntegrationPublicLinks(t *testing.T) {
	db := pgtest.New(t)
	entry, err := crypto.GenerateKeyEntry("k1")
	if err != nil {
		t.Fatal(err)
	}
	ring, err := crypto.ParseKeyring(entry)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if _, err := sqlExec(filepath.Join(dir, "shop.db"), "CREATE TABLE t (x INTEGER); INSERT INTO t VALUES (7)"); err != nil {
		t.Fatal(err)
	}
	cfg := config.Default()
	cfg.DataSource.DataDir = dir
	cfg.PublicLinks.Enabled = true
	a, err := New(cfg, slog.New(slog.DiscardHandler), WithDatabase(db.Pool), WithCrypto(crypto.NewService(ring)))
	if err != nil {
		t.Fatal(err)
	}
	h := a.Handler()
	// user is the signed-in caller; uuid.Nil is an anonymous visitor.
	do := func(user uuid.UUID, method, path, body string, headers ...string) (int, map[string]any) {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		if user != uuid.Nil {
			req = req.WithContext(auth.WithPrincipal(req.Context(), &auth.Principal{User: auth.User{ID: user, Kind: auth.KindUser}}))
		}
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		for i := 0; i+1 < len(headers); i += 2 {
			req.Header.Set(headers[i], headers[i+1])
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		var m map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &m)
		return rec.Code, m
	}
	ctx := t.Context()
	admin, editor, viewer := db.NewUser(t), db.NewUser(t), db.NewUser(t)
	for u, role := range map[uuid.UUID]string{admin: authz.RoleAdmin, editor: authz.RoleEditor, viewer: authz.RoleViewer} {
		if err := a.AuthzService.AssignRole(ctx, role, authz.UserPrincipal(u)); err != nil {
			t.Fatal(err)
		}
	}
	code, m := do(admin, http.MethodPost, "/api/v1/datasources", `{"name":"Shop","kind":"sqlite","database":"shop.db"}`)
	if code != http.StatusCreated {
		t.Fatalf("create source: %d %v", code, m)
	}
	if err := a.AuthzService.Grant(ctx, authz.Resource{Type: "datasource", ID: uuid.MustParse(m["id"].(string))}, authz.UserPrincipal(editor), authz.LevelView); err != nil {
		t.Fatal(err)
	}
	model := `{"name":"t","data_source":"Shop","table":{"name":"t"},"primary_key":["x"],"dimensions":[{"name":"x","type":"integer"}],"measures":[{"name":"total","agg":"sum","column":"x"}]}`
	code, m = do(admin, http.MethodPost, "/api/v1/semantic/models", model)
	if code != http.StatusCreated {
		t.Fatalf("create model: %d %v", code, m)
	}
	modelID := m["id"].(string)
	create := func(path, body string) string {
		t.Helper()
		code, m := do(editor, http.MethodPost, path, body)
		if code != http.StatusCreated {
			t.Fatalf("POST %s = %d %v", path, code, m)
		}
		return m["id"].(string)
	}
	qID := create("/api/v1/questions", fmt.Sprintf(`{"name":"Total","definition":{"kind":"semantic","modelId":%q,"query":{"measures":["t.total"]},"visualisation":{"type":"kpi"}}}`, modelID))
	dashID := create("/api/v1/dashboards", fmt.Sprintf(`{"name":"Board","definition":{"schemaVersion":1,"tabs":[{"id":"t1","name":"Main"}],
"cards":[{"id":"cs","tab":"t1","type":"question","questionId":%q,"x":0,"y":0,"w":4,"h":3}]}}`, qID))
	links := "/api/v1/dashboards/" + dashID + "/public-links"

	// Only people who manage the dashboard make links.
	soon := time.Now().Add(24 * time.Hour).UTC().Format(time.RFC3339)
	if code, _ := do(viewer, http.MethodPost, links, fmt.Sprintf(`{"expiresAt":%q}`, soon)); code != http.StatusForbidden && code != http.StatusNotFound {
		t.Errorf("viewer creates a link = %d, want 403 or 404", code)
	}
	// A link must expire, and not too far ahead.
	for name, exp := range map[string]string{
		"past":   time.Now().Add(-time.Hour).UTC().Format(time.RFC3339),
		"far":    time.Now().Add(400 * 24 * time.Hour).UTC().Format(time.RFC3339),
		"nodate": "",
	} {
		body := fmt.Sprintf(`{"expiresAt":%q}`, exp)
		if exp == "" {
			body = `{}`
		}
		if code, _ := do(editor, http.MethodPost, links, body); code != http.StatusUnprocessableEntity && code != http.StatusBadRequest {
			t.Errorf("%s expiry = %d, want 422 or 400", name, code)
		}
	}
	if code, _ := do(editor, http.MethodPost, links, fmt.Sprintf(`{"expiresAt":%q,"password":"short"}`, soon)); code != http.StatusUnprocessableEntity {
		t.Errorf("short password = %d, want 422", code)
	}

	code, m = do(editor, http.MethodPost, links, fmt.Sprintf(`{"expiresAt":%q,"password":"correct horse battery"}`, soon))
	if code != http.StatusCreated {
		t.Fatalf("create link: %d %v", code, m)
	}
	secret := m["secret"].(string)
	linkID := m["link"].(map[string]any)["id"].(string)
	if !strings.HasPrefix(secret, "kpl_") {
		t.Fatalf("secret %q", secret)
	}
	if code, m = do(editor, http.MethodGet, links, ""); code != http.StatusOK || m["enabled"] != true || len(m["links"].([]any)) != 1 {
		t.Fatalf("list links: %d %v", code, m)
	} else if strings.Contains(fmt.Sprint(m), secret) {
		t.Fatal("the list shows the secret")
	}

	pub := "/api/v1/public/links/" + secret
	run := pub + "/cards/cs/run"
	// An anonymous visitor sees that a password is needed, and nothing else.
	if code, m = do(uuid.Nil, http.MethodGet, pub, ""); code != http.StatusOK || m["requiresPassword"] != true || m["definition"] != nil {
		t.Fatalf("locked link: %d %v", code, m)
	}
	if code, _ = do(uuid.Nil, http.MethodPost, run, ""); code != http.StatusUnauthorized {
		t.Errorf("run without password = %d, want 401", code)
	}
	if code, _ = do(uuid.Nil, http.MethodPost, pub+"/unlock", `{"password":"wrong"}`); code != http.StatusUnauthorized {
		t.Errorf("wrong password = %d, want 401", code)
	}
	code, m = do(uuid.Nil, http.MethodPost, pub+"/unlock", `{"password":"correct horse battery"}`)
	if code != http.StatusOK {
		t.Fatalf("unlock: %d %v", code, m)
	}
	unlock := []string{"X-Public-Link-Unlock", m["token"].(string)}
	code, m = do(uuid.Nil, http.MethodGet, pub, "", unlock...)
	if code != http.StatusOK || m["requiresPassword"] != false || m["name"] != "Board" || len(m["cards"].([]any)) != 1 {
		t.Fatalf("open link: %d %v", code, m)
	}
	code, m = do(uuid.Nil, http.MethodPost, run, "", unlock...)
	if code != http.StatusOK || fmt.Sprint(m["data"]) != "[[7]]" {
		t.Fatalf("run card: %d %v", code, m)
	}
	// Only the cards of this dashboard, and nothing else of the API.
	if code, _ = do(uuid.Nil, http.MethodPost, pub+"/cards/other/run", "", unlock...); code != http.StatusNotFound {
		t.Errorf("unknown card = %d, want 404", code)
	}
	if code, _ = do(uuid.Nil, http.MethodGet, "/api/v1/dashboards/"+dashID, ""); code != http.StatusUnauthorized {
		t.Errorf("the dashboard itself without sign-in = %d, want 401", code)
	}
	// A made-up secret is the same 404 as a revoked one.
	if code, _ = do(uuid.Nil, http.MethodGet, "/api/v1/public/links/kpl_nonexistentnonexistent", ""); code != http.StatusNotFound {
		t.Errorf("unknown link = %d, want 404", code)
	}

	// If the creator loses access to the dashboard, the link stops showing it.
	// (Revoking is the normal way; here the creator is disabled.)
	if _, err := db.Pool.Exec(ctx, `UPDATE users SET status = 'disabled' WHERE id = $1`, editor); err != nil {
		t.Fatal(err)
	}
	if code, _ = do(uuid.Nil, http.MethodGet, pub, "", unlock...); code != http.StatusNotFound {
		t.Errorf("link of a disabled creator = %d, want 404", code)
	}
	if _, err := db.Pool.Exec(ctx, `UPDATE users SET status = 'active' WHERE id = $1`, editor); err != nil {
		t.Fatal(err)
	}
	if code, _ = do(uuid.Nil, http.MethodGet, pub, "", unlock...); code != http.StatusOK {
		t.Fatalf("link of the re-enabled creator = %d, want 200", code)
	}

	// Revoking ends the link at once.
	if code, _ = do(editor, http.MethodDelete, links+"/"+linkID, ""); code != http.StatusNoContent {
		t.Fatalf("revoke = %d", code)
	}
	if code, _ = do(uuid.Nil, http.MethodGet, pub, "", unlock...); code != http.StatusNotFound {
		t.Errorf("revoked link = %d, want 404", code)
	}

	// With public links turned off, nothing can be created and no link works.
	cfg.PublicLinks.Enabled = false
	off, err := New(cfg, slog.New(slog.DiscardHandler), WithDatabase(db.Pool), WithCrypto(crypto.NewService(ring)))
	if err != nil {
		t.Fatal(err)
	}
	h = off.Handler()
	if code, _ = do(editor, http.MethodPost, links, fmt.Sprintf(`{"expiresAt":%q}`, soon)); code != http.StatusConflict {
		t.Errorf("create while disabled = %d, want 409", code)
	}
}
