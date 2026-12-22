// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/AxelBroberg/kpivia/internal/audit"
	"github.com/AxelBroberg/kpivia/internal/auth"
	"github.com/AxelBroberg/kpivia/internal/authz"
	"github.com/AxelBroberg/kpivia/internal/crypto"
	"github.com/AxelBroberg/kpivia/internal/platform/config"
	"github.com/AxelBroberg/kpivia/internal/testutil/pgtest"
)

// TestIntegrationDocumentExportPDF checks that a document report prints to PDF
// from the stored document and its stored queries, as the caller, and that the
// request cannot widen what the caller may see (issue #368).
func TestIntegrationDocumentExportPDF(t *testing.T) {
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
	if _, err := sqlExec(filepath.Join(dir, "shop.db"), "CREATE TABLE t (region TEXT, product TEXT, revenue INTEGER); INSERT INTO t VALUES ('North','Apples',10),('North','Pears',20),('South','Apples',30)"); err != nil {
		t.Fatal(err)
	}
	cfg := config.Default()
	cfg.DataSource.DataDir = dir
	var current uuid.UUID
	subject := func(context.Context) (authz.Subject, bool) {
		return authz.Subject{UserID: current, Kind: authz.KindUser}, current != uuid.Nil
	}
	a, err := New(cfg, slog.New(slog.DiscardHandler), WithDatabase(db.Pool), WithCrypto(crypto.NewService(ring)), WithSubjectFunc(subject))
	if err != nil {
		t.Fatal(err)
	}
	h := a.Handler()
	do := func(user uuid.UUID, method, path, body string) (int, []byte, http.Header) {
		t.Helper()
		current = user
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req = req.WithContext(auth.WithPrincipal(req.Context(), &auth.Principal{User: auth.User{ID: user, Kind: auth.KindUser}}))
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code, rec.Body.Bytes(), rec.Header()
	}
	ctx := t.Context()
	admin, editor, analyst, viewer, stranger := db.NewUser(t), db.NewUser(t), db.NewUser(t), db.NewUser(t), db.NewUser(t)
	for u, role := range map[uuid.UUID]string{admin: authz.RoleAdmin, editor: authz.RoleEditor, analyst: authz.RoleAnalyst, viewer: authz.RoleViewer, stranger: authz.RoleAnalyst} {
		if err := a.AuthzService.AssignRole(ctx, role, authz.UserPrincipal(u)); err != nil {
			t.Fatal(err)
		}
	}
	code, body, _ := do(admin, http.MethodPost, "/api/v1/datasources", `{"name":"Shop","kind":"sqlite","database":"shop.db"}`)
	if code != http.StatusCreated {
		t.Fatalf("create source: %d %s", code, body)
	}
	shop := jsonField(t, body, "id")
	src := authz.Resource{Type: "datasource", ID: uuid.MustParse(shop)}
	for _, u := range []uuid.UUID{editor, analyst, viewer} {
		if err := a.AuthzService.Grant(ctx, src, authz.UserPrincipal(u), authz.LevelView); err != nil {
			t.Fatal(err)
		}
	}
	definition := fmt.Sprintf(`{"schemaVersion":1,
"queries":[{"id":"q1","name":"Sales","query":{"kind":"sql","dataSourceId":%q,"sql":"SELECT region, product, revenue FROM t"}}],
"reports":[{"id":"r1","name":"Sales","layout":"print","print":{"page":{"size":"A4","orientation":"landscape"},"header":{"text":"Sales"}},
 "sections":[{"id":"s1","dimension":"region","queryId":"q1","break":true}],
 "blocks":[{"id":"t1","type":"table","kind":"vertical","queryId":"q1","sectionId":"s1","x":0,"y":0,"w":500,"h":200,"assignment":{"fields":["product","revenue"]}},
  {"id":"c1","type":"chart","kind":"column","queryId":"q1","sectionId":"s1","x":0,"y":210,"w":500,"h":200,"assignment":{"category":["product"],"values":["revenue"]}}]}]}`, shop)
	code, body, _ = do(editor, http.MethodPost, "/api/v1/documents", `{"name":"Sales","definition":`+definition+`}`)
	if code != http.StatusCreated {
		t.Fatalf("create document: %d %s", code, body)
	}
	doc := jsonField(t, body, "id")
	export := "/api/v1/documents/" + doc + "/export"
	req := `{"reportId":"r1","format":"pdf"}`

	// Private to the editor: nobody else can print it.
	if code, _, _ := do(analyst, http.MethodPost, export, req); code != http.StatusNotFound && code != http.StatusForbidden {
		t.Errorf("analyst without document access = %d, want 403 or 404", code)
	}
	for _, u := range []uuid.UUID{analyst, viewer} {
		if code, _, _ := do(editor, http.MethodPut, "/api/v1/documents/"+doc+"/access", fmt.Sprintf(`{"principal":{"type":"user","id":%q},"level":"view"}`, u)); code != http.StatusNoContent {
			t.Fatalf("share = %d", code)
		}
	}
	// A viewer reads the document but may not download: printing is an export.
	if code, _, _ := do(viewer, http.MethodPost, export, req); code != http.StatusForbidden {
		t.Errorf("viewer = %d, want 403", code)
	}
	code, pdfBytes, hdr := do(analyst, http.MethodPost, export, req)
	if code != http.StatusOK || !bytes.HasPrefix(pdfBytes, []byte("%PDF-")) || hdr.Get("Content-Type") != "application/pdf" {
		t.Fatalf("analyst export = %d %s %q", code, hdr.Get("Content-Type"), truncate(pdfBytes))
	}
	// The data formats hold the rows of the tables and charts: two sheets as
	// Excel, and no CSV because a CSV holds one table.
	code, book, hdr := do(analyst, http.MethodPost, export, `{"reportId":"r1","format":"xlsx"}`)
	if code != http.StatusOK || !bytes.HasPrefix(book, []byte("PK")) || !strings.Contains(hdr.Get("Content-Type"), "spreadsheetml") {
		t.Fatalf("xlsx export = %d %s %q", code, hdr.Get("Content-Type"), truncate(book))
	}
	if code, body, _ := do(analyst, http.MethodPost, export, `{"reportId":"r1","format":"csv"}`); code != http.StatusUnprocessableEntity || !strings.Contains(string(body), "one table") {
		t.Errorf("csv of two tables = %d %s, want 422", code, body)
	}
	one := strings.Replace(definition, `,
  {"id":"c1","type":"chart","kind":"column","queryId":"q1","sectionId":"s1","x":0,"y":210,"w":500,"h":200,"assignment":{"category":["product"],"values":["revenue"]}}`, "", 1)
	code, body, _ = do(editor, http.MethodPost, "/api/v1/documents", `{"name":"One","definition":`+one+`}`)
	if code != http.StatusCreated {
		t.Fatalf("create one-table document: %d %s", code, body)
	}
	code, text, hdr := do(editor, http.MethodPost, "/api/v1/documents/"+jsonField(t, body, "id")+"/export", `{"reportId":"r1","format":"csv"}`)
	want := "\ufeffregion,product,revenue\nNorth,Apples,10\nNorth,Pears,20\nSouth,Apples,30\n"
	if code != http.StatusOK || string(text) != want || !strings.HasPrefix(hdr.Get("Content-Type"), "text/csv") {
		t.Errorf("csv export = %d %q, want %q", code, text, want)
	}
	for _, format := range []string{"xlsx", "csv"} {
		for user, want := range map[uuid.UUID]int{viewer: http.StatusForbidden, uuid.Nil: http.StatusUnauthorized} {
			if code, _, _ := do(user, http.MethodPost, export, `{"reportId":"r1","format":"`+format+`"}`); code != want {
				t.Errorf("%s export without the right = %d, want %d", format, code, want)
			}
		}
	}

	// The preview is the same layout as pages, with settings for this export only.
	preview := export + "/preview"
	code, page, _ := do(analyst, http.MethodPost, preview, `{"reportId":"r1","format":"pdf","setup":{"page":{"size":"A5","orientation":"portrait"},"footer":{"text":"Draft"}}}`)
	if code != http.StatusOK || !strings.Contains(string(page), `"width":148`) || !strings.Contains(string(page), "Draft") {
		t.Errorf("preview = %d %s", code, truncate(page))
	}
	for user, want := range map[uuid.UUID]int{viewer: http.StatusForbidden, uuid.Nil: http.StatusUnauthorized} {
		if code, _, _ := do(user, http.MethodPost, preview, req); code != want {
			t.Errorf("preview without the right = %d, want %d", code, want)
		}
	}
	if code, _, _ := do(stranger, http.MethodPost, preview, req); code != http.StatusForbidden && code != http.StatusNotFound {
		t.Errorf("preview without data access = %d, want 403 or 404", code)
	}

	// A body cannot supply a query or a layout: unknown fields are ignored and the stored report prints.
	code, other, _ := do(analyst, http.MethodPost, export, fmt.Sprintf(`{"reportId":"r1","format":"pdf","query":{"kind":"sql","dataSourceId":%q,"sql":"SELECT 1"},"definition":{}}`, shop))
	if code != http.StatusOK || !bytes.Equal(pdfBytes, other) {
		t.Errorf("export with a supplied query = %d, want the same stored report", code)
	}
	// A report without blocks is refused rather than printed as a blank page.
	code, body, _ = do(editor, http.MethodPost, "/api/v1/documents", `{"name":"Empty","definition":{"schemaVersion":1,"queries":[],"reports":[{"id":"r1","name":"Report 1","layout":"canvas","blocks":[]}]}}`)
	if code != http.StatusCreated {
		t.Fatalf("create empty document: %d %s", code, body)
	}
	code, body, _ = do(editor, http.MethodPost, "/api/v1/documents/"+jsonField(t, body, "id")+"/export", req)
	if code != http.StatusUnprocessableEntity || !strings.Contains(string(body), "nothing to print") {
		t.Errorf("empty report export = %d %s, want 422", code, body)
	}
	for name, bad := range map[string]string{
		"unknown report": `{"reportId":"nope","format":"pdf"}`,
		"no format":      `{"reportId":"r1"}`,
		"bad format":     `{"reportId":"r1","format":"docx"}`,
		"bad prompt":     `{"reportId":"r1","format":"pdf","prompts":[{"id":"zz","values":[1]}]}`,
		"no body":        ``,
	} {
		want := http.StatusBadRequest
		if name == "unknown report" {
			want = http.StatusNotFound
		}
		if code, _, _ := do(analyst, http.MethodPost, export, bad); code != want {
			t.Errorf("export %s = %d, want %d", name, code, want)
		}
	}
	// A data source the caller may not view stays closed, whatever the document says.
	if code, _, _ := do(editor, http.MethodPut, "/api/v1/documents/"+doc+"/access", fmt.Sprintf(`{"principal":{"type":"user","id":%q},"level":"view"}`, stranger)); code != http.StatusNoContent {
		t.Fatalf("share = %d", code)
	}
	if code, _, _ := do(stranger, http.MethodPost, export, req); code != http.StatusForbidden {
		t.Errorf("analyst without data source access = %d, want 403", code)
	}
	if code, _, _ := do(uuid.Nil, http.MethodPost, export, req); code != http.StatusUnauthorized {
		t.Errorf("anonymous = %d, want 401", code)
	}
	// Every successful export is audited with the format and report, not the data.
	events, err := audit.Search(ctx, db.Pool, audit.Filter{Action: "content.export"})
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 4 {
		t.Fatalf("export audit events = %d, want 4", len(events))
	}
	if d := string(events[0].Details); !strings.Contains(d, "report") || strings.Contains(d, "Apples") {
		t.Errorf("audit details = %s", d)
	}
}

func truncate(b []byte) string {
	if len(b) > 120 {
		return string(b[:120])
	}
	return string(b)
}

func jsonField(t *testing.T, body []byte, key string) string {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(body, &m); err != nil {
		t.Fatal(err)
	}
	v, _ := m[key].(string)
	if v == "" {
		t.Fatalf("no %q in %s", key, body)
	}
	return v
}
