// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

//go:build cgo

package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/AxelBroberg/kpivia/internal/authz"
	"github.com/AxelBroberg/kpivia/internal/crypto"
	"github.com/AxelBroberg/kpivia/internal/platform/config"
	"github.com/AxelBroberg/kpivia/internal/testutil/pgtest"
)

func TestIntegrationUploadsAPI(t *testing.T) {
	db := pgtest.New(t)
	entry, err := crypto.GenerateKeyEntry("k1")
	if err != nil {
		t.Fatal(err)
	}
	ring, err := crypto.ParseKeyring(entry)
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.Default()
	cfg.DataSource.DataDir = t.TempDir()
	admin, editor := db.NewUser(t), db.NewUser(t)
	current := admin
	bootstrapping := true // role assignments of set-up run without a subject
	subject := func(context.Context) (authz.Subject, bool) {
		return authz.Subject{UserID: current, Kind: authz.KindUser}, !bootstrapping
	}
	a, err := New(cfg, slog.New(slog.DiscardHandler), WithDatabase(db.Pool), WithCrypto(crypto.NewService(ring)),
		WithSubjectFunc(subject))
	if err != nil {
		t.Fatal(err)
	}
	if err := a.AuthzService.AssignRole(t.Context(), authz.RoleAdmin, authz.UserPrincipal(admin)); err != nil {
		t.Fatal(err)
	}
	if err := a.AuthzService.AssignRole(t.Context(), authz.RoleEditor, authz.UserPrincipal(editor)); err != nil {
		t.Fatal(err)
	}
	bootstrapping = false
	h := a.Handler()
	serve := func(req *http.Request) (int, map[string]any, string) {
		t.Helper()
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		var m map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &m)
		return rec.Code, m, rec.Body.String()
	}
	do := func(method, path, body string) (int, map[string]any, string) {
		t.Helper()
		var r io.Reader
		if body != "" {
			r = strings.NewReader(body)
		}
		req := httptest.NewRequest(method, path, r)
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		return serve(req)
	}
	upload := func(path string, fields map[string]string, name, content string) (int, map[string]any, string) {
		t.Helper()
		var buf bytes.Buffer
		w := multipart.NewWriter(&buf)
		for _, k := range []string{"table", "mode", "retentionDays"} {
			if v, ok := fields[k]; ok {
				_ = w.WriteField(k, v)
			}
		}
		fw, err := w.CreateFormFile("file", name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = fw.Write([]byte(content))
		_ = w.Close()
		req := httptest.NewRequest(http.MethodPost, path, &buf)
		req.Header.Set("Content-Type", w.FormDataContentType())
		return serve(req)
	}

	code, m, raw := do(http.MethodPost, "/api/v1/datasources", `{"name":"Files","kind":"uploads"}`)
	if code != http.StatusCreated {
		t.Fatalf("create uploads source: %d %s", code, raw)
	}
	src := m["id"].(string)
	base := "/api/v1/datasources/" + src + "/uploads"

	// Before the first upload, queries explain that there is nothing yet.
	code, _, raw = do(http.MethodPost, "/api/v1/queries", `{"dataSourceId":"`+src+`","sql":"SELECT 42 AS n"}`)
	if code != http.StatusUnprocessableEntity || !strings.Contains(raw, "no files have been uploaded") {
		t.Fatalf("query empty source: %d %s", code, raw)
	}

	csv := "region,amount\nnorth,10\nsouth,20\nnorth,5\n"
	code, m, raw = upload(base+"/preview", nil, "sales.csv", csv)
	if code != http.StatusOK || len(m["columns"].([]any)) != 2 {
		t.Fatalf("preview: %d %s", code, raw)
	}
	code, m, raw = upload(base, map[string]string{"table": "sales", "retentionDays": "30"}, "sales.csv", csv)
	if code != http.StatusCreated || m["name"] != "sales" || m["rowCount"] != float64(3) || m["expiresAt"] == nil {
		t.Fatalf("upload: %d %s", code, raw)
	}
	code, _, raw = upload(base, map[string]string{"table": "sales"}, "sales.csv", csv)
	if code != http.StatusConflict {
		t.Fatalf("duplicate upload: %d %s", code, raw)
	}
	total := func() string {
		t.Helper()
		code, m, raw := do(http.MethodPost, "/api/v1/queries",
			`{"dataSourceId":"`+src+`","sql":"SELECT sum(amount) AS total FROM sales"}`)
		if code != http.StatusOK {
			t.Fatalf("query upload: %d %s", code, raw)
		}
		return fmt.Sprint(m["data"].([]any)[0].([]any)[0])
	}
	if got := total(); got != "35" {
		t.Fatalf("total before append: %s", got)
	}
	code, m, raw = upload(base, map[string]string{"table": "sales", "mode": "append"}, "more.csv", "region,amount\neast,7\n")
	if code != http.StatusOK && code != http.StatusCreated || m["rowCount"] != float64(4) {
		t.Fatalf("append: %d %s", code, raw)
	}
	code, _, raw = upload(base, map[string]string{"table": "Bad Name"}, "sales.csv", csv)
	if code != http.StatusUnprocessableEntity && code != http.StatusBadRequest {
		t.Fatalf("invalid table name: %d %s", code, raw)
	}
	code, _, raw = upload(base, map[string]string{"table": "bin"}, "data.exe", "MZ")
	if code != http.StatusUnprocessableEntity && code != http.StatusBadRequest {
		t.Fatalf("unsupported format: %d %s", code, raw)
	}

	// The append invalidated the cached total.
	if got := total(); got != "42" {
		t.Fatalf("total after append: %s", got)
	}
	code, _, raw = do(http.MethodPost, "/api/v1/queries",
		`{"dataSourceId":"`+src+`","sql":"CREATE TABLE x AS SELECT 1"}`)
	if code == http.StatusOK {
		t.Fatalf("write through query endpoint: %d %s", code, raw)
	}
	code, m, raw = do(http.MethodGet, base, "")
	if code != http.StatusOK || len(m["items"].([]any)) != 1 {
		t.Fatalf("list uploads: %d %s", code, raw)
	}

	// A large file sent in pieces.
	code, m, raw = do(http.MethodPost, base+"/pending", `{"fileName":"parts.csv","size":8}`)
	if code != http.StatusCreated {
		t.Fatalf("begin: %d %s", code, raw)
	}
	pending := m["uploadId"].(string)
	piece := func(offset int, content string) (int, map[string]any, string) {
		t.Helper()
		req := httptest.NewRequest(http.MethodPut,
			fmt.Sprintf("%s/pending/%s?offset=%d", base, pending, offset), strings.NewReader(content))
		req.Header.Set("Content-Type", "application/octet-stream")
		return serve(req)
	}
	for _, p := range []struct {
		offset       int
		content      string
		code, stored int
	}{{0, "n\n1\n", 200, 4}, {9, "x\n", 409, 0}, {4, "2\n", 200, 6}, {4, "2\n3\n", 200, 8}} {
		code, m, raw = piece(p.offset, p.content)
		if code != p.code || (code == http.StatusOK && m["received"] != float64(p.stored)) {
			t.Fatalf("piece at %d: %d %s", p.offset, code, raw)
		}
	}
	byID := func(path string, fields map[string]string) (int, map[string]any, string) {
		t.Helper()
		var buf bytes.Buffer
		w := multipart.NewWriter(&buf)
		for k, v := range fields {
			_ = w.WriteField(k, v)
		}
		_ = w.Close()
		req := httptest.NewRequest(http.MethodPost, path, &buf)
		req.Header.Set("Content-Type", w.FormDataContentType())
		return serve(req)
	}
	ref := map[string]string{"table": "parts", "uploadId": pending, "fileName": "parts.csv"}
	code, m, raw = byID(base+"/preview", ref)
	if code != http.StatusOK || len(m["rows"].([]any)) != 3 {
		t.Fatalf("preview pieces: %d %s", code, raw)
	}
	code, m, raw = byID(base, ref)
	if code != http.StatusCreated || m["rowCount"] != float64(3) || m["fileName"] != "parts.csv" {
		t.Fatalf("load pieces: %d %s", code, raw)
	}
	if code, _, raw = byID(base, ref); code != http.StatusNotFound {
		t.Fatalf("pending upload after load: %d %s", code, raw)
	}
	code, _, raw = do(http.MethodPost, base+"/pending", `{"fileName":"huge.csv","size":99999999999}`)
	if code != http.StatusRequestEntityTooLarge {
		t.Fatalf("over limit: %d %s", code, raw)
	}
	if code, _, raw = do(http.MethodDelete, base+"/parts", ""); code != http.StatusNoContent {
		t.Fatalf("drop parts: %d %s", code, raw)
	}

	// Deleting a source removes what was uploaded into it, but not while
	// another source shares the folder.
	newSource := func(name string) string {
		t.Helper()
		code, m, raw := do(http.MethodPost, "/api/v1/datasources", `{"name":"`+name+`","kind":"uploads","database":"shared"}`)
		if code != http.StatusCreated {
			t.Fatalf("create %s: %d %s", name, code, raw)
		}
		return m["id"].(string)
	}
	one, two := newSource("One"), newSource("Two")
	if code, _, raw = upload("/api/v1/datasources/"+one+"/uploads", map[string]string{"table": "t"}, "a.csv", csv); code != http.StatusCreated {
		t.Fatalf("upload to shared folder: %d %s", code, raw)
	}
	folder := filepath.Join(cfg.DataSource.DataDir, "shared")
	for _, step := range []struct {
		id   string
		kept bool
	}{{one, true}, {two, false}} {
		if code, _, raw = do(http.MethodDelete, "/api/v1/datasources/"+step.id, ""); code != http.StatusNoContent {
			t.Fatalf("delete source: %d %s", code, raw)
		}
		if _, err := os.Stat(folder); (err == nil) != step.kept {
			t.Fatalf("folder after delete: kept %t, %v", step.kept, err)
		}
	}

	// Uploads only work on uploads sources.
	code, m, raw = do(http.MethodPost, "/api/v1/datasources", `{"name":"Warehouse","kind":"postgres","host":"db.internal"}`)
	if code != http.StatusCreated {
		t.Fatalf("create postgres: %d %s", code, raw)
	}
	code, _, raw = upload("/api/v1/datasources/"+m["id"].(string)+"/uploads", map[string]string{"table": "t"}, "a.csv", csv)
	if code != http.StatusUnprocessableEntity && code != http.StatusConflict && code != http.StatusBadRequest {
		t.Fatalf("upload into postgres: %d %s", code, raw)
	}
	code, _, _ = do(http.MethodGet, "/api/v1/datasources/"+uuid.NewString()+"/uploads", "")
	if code != http.StatusNotFound {
		t.Fatalf("list unknown source: %d", code)
	}

	// An editor needs a view grant to list and an edit grant to upload.
	current = editor
	code, _, _ = do(http.MethodGet, base, "")
	if code != http.StatusForbidden {
		t.Fatalf("editor lists without grant: %d", code)
	}
	res := authz.Resource{Type: "datasource", ID: uuid.MustParse(src)}
	if err := a.AuthzService.Grant(t.Context(), res, authz.UserPrincipal(editor), authz.LevelView); err != nil {
		t.Fatal(err)
	}
	code, _, _ = do(http.MethodGet, base, "")
	if code != http.StatusOK {
		t.Fatalf("editor lists with view grant: %d", code)
	}
	code, _, _ = upload(base, map[string]string{"table": "other"}, "a.csv", csv)
	if code != http.StatusForbidden {
		t.Fatalf("editor uploads with view grant: %d", code)
	}
	if code, _, _ = do(http.MethodPost, base+"/pending", `{"fileName":"a.csv","size":1}`); code != http.StatusForbidden {
		t.Fatalf("editor begins with view grant: %d", code)
	}
	if code, _, _ = piece(0, "a"); code != http.StatusForbidden {
		t.Fatalf("editor writes with view grant: %d", code)
	}
	code, _, _ = do(http.MethodDelete, base+"/sales", "")
	if code != http.StatusForbidden {
		t.Fatalf("editor drops with view grant: %d", code)
	}
	current = admin

	code, _, _ = do(http.MethodDelete, base+"/sales", "")
	if code != http.StatusNoContent {
		t.Fatalf("drop: %d", code)
	}
	code, _, _ = do(http.MethodDelete, base+"/sales", "")
	if code != http.StatusNotFound {
		t.Fatalf("drop again: %d", code)
	}
}

// A server without KPIVIA_DATA_DIR says what is missing, not "Internal
// Server Error".
func TestIntegrationUploadsWithoutDataDir(t *testing.T) {
	db := pgtest.New(t)
	entry, err := crypto.GenerateKeyEntry("k1")
	if err != nil {
		t.Fatal(err)
	}
	ring, err := crypto.ParseKeyring(entry)
	if err != nil {
		t.Fatal(err)
	}
	admin := db.NewUser(t)
	bootstrapping := true
	subject := func(context.Context) (authz.Subject, bool) {
		return authz.Subject{UserID: admin, Kind: authz.KindUser}, !bootstrapping
	}
	a, err := New(config.Default(), slog.New(slog.DiscardHandler), WithDatabase(db.Pool),
		WithCrypto(crypto.NewService(ring)), WithSubjectFunc(subject))
	if err != nil {
		t.Fatal(err)
	}
	if err := a.AuthzService.AssignRole(t.Context(), authz.RoleAdmin, authz.UserPrincipal(admin)); err != nil {
		t.Fatal(err)
	}
	bootstrapping = false
	serve := func(method, path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		rec := httptest.NewRecorder()
		a.Handler().ServeHTTP(rec, req)
		return rec
	}
	rec := serve(http.MethodPost, "/api/v1/datasources", `{"name":"Files","kind":"uploads"}`)
	var src struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &src); err != nil || rec.Code != http.StatusCreated {
		t.Fatalf("create uploads source: %d %s", rec.Code, rec.Body)
	}
	rec = serve(http.MethodGet, "/api/v1/datasources/"+src.ID+"/uploads", "")
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "KPIVIA_DATA_DIR") {
		t.Fatalf("list without data directory: %d %s", rec.Code, rec.Body)
	}
}
