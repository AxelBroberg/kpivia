// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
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

	"github.com/AxelBroberg/kpivia/internal/auth"
	"github.com/AxelBroberg/kpivia/internal/authz"
	"github.com/AxelBroberg/kpivia/internal/crypto"
	"github.com/AxelBroberg/kpivia/internal/platform/config"
	"github.com/AxelBroberg/kpivia/internal/testutil/pgtest"
)

// TestIntegrationDocumentPageFilterValues checks that a page filter's choices
// come from a stored query of the document, run as the caller (issue #368):
// access, row policies, read-only enforcement and the caps all apply, and the
// request supplies nothing but the report, the filter and a search.
func TestIntegrationDocumentPageFilterValues(t *testing.T) {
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
	if _, err := sqlExec(filepath.Join(dir, "shop.db"), "CREATE TABLE r (id INTEGER, region TEXT); INSERT INTO r VALUES (1, 'EU'), (2, 'US'), (3, 'O''Brien 100%'), (4, 'EU')"); err != nil {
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
	do := func(user uuid.UUID, method, path, body string) (int, map[string]any) {
		t.Helper()
		current = user
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req = req.WithContext(auth.WithPrincipal(req.Context(), &auth.Principal{User: auth.User{ID: user, Kind: auth.KindUser}}))
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		var m map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &m)
		return rec.Code, m
	}
	ctx := t.Context()
	admin, editor, viewer, stranger := db.NewUser(t), db.NewUser(t), db.NewUser(t), db.NewUser(t)
	for u, role := range map[uuid.UUID]string{admin: authz.RoleAdmin, editor: authz.RoleEditor, viewer: authz.RoleViewer, stranger: authz.RoleViewer} {
		if err := a.AuthzService.AssignRole(ctx, role, authz.UserPrincipal(u)); err != nil {
			t.Fatal(err)
		}
	}
	code, m := do(admin, http.MethodPost, "/api/v1/datasources", `{"name":"Shop","kind":"sqlite","database":"shop.db"}`)
	if code != http.StatusCreated {
		t.Fatalf("create source: %d %v", code, m)
	}
	shop := m["id"].(string)
	src := authz.Resource{Type: "datasource", ID: uuid.MustParse(shop)}
	for _, u := range []uuid.UUID{editor, viewer} {
		if err := a.AuthzService.Grant(ctx, src, authz.UserPrincipal(u), authz.LevelView); err != nil {
			t.Fatal(err)
		}
	}
	model := `{"name":"r","data_source":"Shop","table":{"name":"r"},"primary_key":["id"],"dimensions":[{"name":"id","type":"integer"},{"name":"region","type":"string"}],"measures":[{"name":"n","agg":"count","column":"id"}]}`
	if code, m := do(admin, http.MethodPost, "/api/v1/semantic/models", model); code != http.StatusCreated {
		t.Fatalf("create model: %d %v", code, m)
	}

	definition := func(extraQueries string) string {
		return `{"schemaVersion":1,"queries":[
 {"id":"qsql","name":"Regions","query":{"kind":"sql","dataSourceId":"` + shop + `","sql":"SELECT region FROM r ORDER BY region"}},
 {"id":"qlab","name":"Labelled","query":{"kind":"sql","dataSourceId":"` + shop + `","sql":"SELECT id, region FROM r ORDER BY id"}},
 {"id":"qsem","name":"Semantic","query":{"kind":"semantic","dimensions":[{"field":"r.region"}]}},
 {"id":"qbig","name":"Many","query":{"kind":"sql","dataSourceId":"` + shop + `","sql":"WITH RECURSIVE c(n) AS (SELECT 1 UNION ALL SELECT n + 1 FROM c WHERE n < 1500) SELECT n FROM c"}},
 {"id":"qwrite","name":"Write","query":{"kind":"sql","dataSourceId":"` + shop + `","sql":"INSERT INTO r VALUES (99, 'HACK')"}}` + extraQueries + `],
"reports":[{"id":"r1","name":"One","layout":"canvas","blocks":[],"pageFilters":[
 {"id":"fsql","field":"r.region","op":"in","type":"text","control":"multiselect","valuesQueryId":"qsql"},
 {"id":"flab","field":"r.id","op":"eq","type":"number","control":"dropdown","valuesQueryId":"qlab"},
 {"id":"fsem","field":"r.region","op":"in","type":"text","control":"multiselect","valuesQueryId":"qsem"},
 {"id":"fbig","field":"r.id","op":"eq","type":"number","control":"dropdown","valuesQueryId":"qbig"},
 {"id":"fwrite","field":"r.region","op":"eq","type":"text","control":"dropdown","valuesQueryId":"qwrite"},
 {"id":"fplain","field":"r.region","op":"in","type":"text","control":"multiselect"},
 {"id":"ffixed","field":"r.region","op":"eq","type":"text","value":["EU"]}]}]}`
	}
	create := func(def string) string {
		t.Helper()
		code, m := do(editor, http.MethodPost, "/api/v1/documents", `{"name":"Values","definition":`+def+`}`)
		if code != http.StatusCreated {
			t.Fatalf("create document: %d %v", code, m)
		}
		return m["id"].(string)
	}
	doc := create(definition(""))
	vals := func(user uuid.UUID, doc, filter, body string) (int, map[string]any) {
		return do(user, http.MethodPost, "/api/v1/documents/"+doc+"/page-filters/"+filter+"/values", body)
	}
	labels := func(m map[string]any) string {
		var out []string
		for _, v := range m["values"].([]any) {
			e := v.(map[string]any)
			out = append(out, fmt.Sprintf("%v=%v", e["value"], e["label"]))
		}
		return strings.Join(out, ",")
	}

	// Not shared: nothing. Unknown document: nothing.
	if code, _ := vals(stranger, doc, "fsql", `{"reportId":"r1"}`); code != http.StatusNotFound && code != http.StatusForbidden {
		t.Errorf("stranger = %d, want 403 or 404", code)
	}
	if code, _ := vals(viewer, doc, "fsql", `{"reportId":"r1"}`); code != http.StatusNotFound && code != http.StatusForbidden {
		t.Errorf("viewer before sharing = %d, want 403 or 404", code)
	}
	if code, _ := vals(editor, uuid.NewString(), "fsql", `{"reportId":"r1"}`); code != http.StatusNotFound && code != http.StatusForbidden {
		t.Errorf("unknown document = %d, want 403 or 404", code)
	}
	if code, _ := do(editor, http.MethodPut, "/api/v1/documents/"+doc+"/access", fmt.Sprintf(`{"principal":{"type":"user","id":%q},"level":"view"}`, viewer)); code != http.StatusNoContent {
		t.Fatalf("share = %d", code)
	}
	if code, _ := do(uuid.Nil, http.MethodPost, "/api/v1/documents/"+doc+"/page-filters/fsql/values", `{"reportId":"r1"}`); code != http.StatusUnauthorized {
		t.Errorf("anonymous = %d, want 401", code)
	}

	// A viewer without query.sql gets the choices of a stored SQL query: distinct values.
	code, m = vals(viewer, doc, "fsql", `{"reportId":"r1"}`)
	if code != http.StatusOK || labels(m) != `EU=EU,O'Brien 100%=O'Brien 100%,US=US` || m["truncated"] != false {
		t.Fatalf("sql values = %d %v", code, m)
	}
	// Two columns: value and label.
	if code, m = vals(viewer, doc, "flab", `{"reportId":"r1"}`); code != http.StatusOK || labels(m) != `1=EU,2=US,3=O'Brien 100%,4=EU` {
		t.Errorf("labelled values = %d %v", code, m)
	}
	// Search is done by the server over the choices, as plain text.
	for search, want := range map[string]string{
		"eu": `EU=EU`, "us": `US=US`, "%": `O'Brien 100%=O'Brien 100%`, "'": `O'Brien 100%=O'Brien 100%`,
		"' OR '1'='1": ``, `"; DROP TABLE r; --`: ``, "_": ``,
	} {
		body, _ := json.Marshal(map[string]string{"reportId": "r1", "search": search})
		if code, m = vals(viewer, doc, "fsql", string(body)); code != http.StatusOK || labels(m) != want {
			t.Errorf("search %q = %d %v, want %q", search, code, m, want)
		}
	}
	// A semantic values query is compiled for the caller.
	if code, m = vals(viewer, doc, "fsem", `{"reportId":"r1"}`); code != http.StatusOK || !strings.Contains(labels(m), "EU=EU") {
		t.Errorf("semantic values = %d %v", code, m)
	}
	// The cap: 1500 rows give 1000 values and truncated.
	code, m = vals(viewer, doc, "fbig", `{"reportId":"r1"}`)
	if got, _ := m["values"].([]any); code != http.StatusOK || len(got) != 1000 || m["truncated"] != true {
		t.Errorf("capped values = %d, %d values, truncated %v", code, len(got), m["truncated"])
	}
	// A write statement stored as the source is refused by the same read-only
	// enforcement as the run endpoint, and changes nothing.
	runCode, _ := do(viewer, http.MethodPost, "/api/v1/documents/"+doc+"/queries/qwrite/run", `{"cache":"bypass"}`)
	if runCode == http.StatusOK {
		t.Fatalf("test setup: the run endpoint accepted a write")
	}
	if code, m = vals(viewer, doc, "fwrite", `{"reportId":"r1"}`); code != runCode {
		t.Errorf("write values source = %d %v, want %d as for the run endpoint", code, m, runCode)
	}
	if code, m = vals(viewer, doc, "fsql", `{"reportId":"r1"}`); code != http.StatusOK || strings.Contains(labels(m), "HACK") {
		t.Errorf("table after the write attempt = %d %v", code, m)
	}
	// Unknown report, filter, a filter without a values query or a fixed one, and a bad body.
	for name, c := range map[string]struct {
		filter, body string
		want         int
	}{
		"unknown report":  {"fsql", `{"reportId":"zz"}`, http.StatusNotFound},
		"unknown filter":  {"zz", `{"reportId":"r1"}`, http.StatusNotFound},
		"no values query": {"fplain", `{"reportId":"r1"}`, http.StatusNotFound},
		"fixed filter":    {"ffixed", `{"reportId":"r1"}`, http.StatusNotFound},
		"no report":       {"fsql", `{}`, http.StatusBadRequest},
		"long search":     {"fsql", `{"reportId":"r1","search":"` + strings.Repeat("a", 201) + `"}`, http.StatusBadRequest},
		"query from body": {"fwrite", `{"reportId":"r1","valuesQueryId":"qsql","sql":"SELECT 1","query":{"kind":"sql","sql":"SELECT 1"}}`, runCode},
	} {
		code, _ := vals(viewer, doc, c.filter, c.body)
		if code != c.want {
			t.Errorf("%s = %d, want %d", name, code, c.want)
		}
	}
	// A filter of another document's report is not found here.
	other := create(`{"schemaVersion":1,"queries":[],"reports":[{"id":"r1","name":"One","layout":"canvas","blocks":[]}]}`)
	if code, _ := do(editor, http.MethodPut, "/api/v1/documents/"+other+"/access", fmt.Sprintf(`{"principal":{"type":"user","id":%q},"level":"view"}`, viewer)); code != http.StatusNoContent {
		t.Fatalf("share other = %d", code)
	}
	if code, _ := vals(viewer, other, "fsql", `{"reportId":"r1"}`); code != http.StatusNotFound {
		t.Errorf("filter of another document = %d, want 404", code)
	}
	// Without a view grant on the data source the choices are refused, as the run is.
	if err := a.AuthzService.Grant(ctx, src, authz.UserPrincipal(viewer), authz.LevelNone); err != nil {
		t.Fatal(err)
	}
	if code, _ := vals(viewer, doc, "fsql", `{"reportId":"r1"}`); code != http.StatusForbidden {
		t.Errorf("values without data source access = %d, want 403", code)
	}
	if err := a.AuthzService.Grant(ctx, src, authz.UserPrincipal(viewer), authz.LevelView); err != nil {
		t.Fatal(err)
	}

	// A row policy narrows a semantic values query for the restricted viewer;
	// the administrator, who is exempt, sees every region.
	pols := `{"version":0,"policies":{"row_policies":[{"name":"only_eu","model":"r","filters":[{"dimension":"region","op":"eq","values":["EU"]}]}]}}`
	if code, m := do(admin, http.MethodPut, "/api/v1/semantic/policies", pols); code != http.StatusOK {
		t.Fatalf("save policies: %d %v", code, m)
	}
	if err := a.AuthzService.Grant(ctx, src, authz.UserPrincipal(admin), authz.LevelView); err != nil {
		t.Fatal(err)
	}
	if code, m = vals(viewer, doc, "fsem", `{"reportId":"r1","search":""}`); code != http.StatusOK || labels(m) != "EU=EU" {
		t.Errorf("row policy narrowing the values = %d %v, want only EU", code, m)
	}
	if code, m = vals(admin, doc, "fsem", `{"reportId":"r1"}`); code != http.StatusOK || !strings.Contains(labels(m), "US=US") {
		t.Errorf("exempt administrator values = %d %v, want every region", code, m)
	}
	// Another viewer's cached result is not shared with the restricted one.
	if code, m = vals(viewer, doc, "fsem", `{"reportId":"r1"}`); code != http.StatusOK || strings.Contains(labels(m), "US=US") {
		t.Errorf("restricted viewer after the administrator = %d %v", code, m)
	}

	// Saving: a values query that the document does not have, or on a filter without a list control, is refused.
	badRef := strings.Replace(definition(""), `"valuesQueryId":"qsem"`, `"valuesQueryId":"nope"`, 1)
	if code, _ := do(editor, http.MethodPost, "/api/v1/documents", `{"name":"Bad","definition":`+badRef+`}`); code != http.StatusUnprocessableEntity && code != http.StatusBadRequest {
		t.Errorf("unknown values query saved = %d, want 400 or 422", code)
	}
	noList := strings.Replace(definition(""), `{"id":"ffixed","field":"r.region","op":"eq","type":"text","value":["EU"]}`, `{"id":"ffixed","field":"r.region","op":"eq","type":"text","control":"text","valuesQueryId":"qsql"}`, 1)
	if code, _ := do(editor, http.MethodPost, "/api/v1/documents", `{"name":"Bad","definition":`+noList+`}`); code != http.StatusUnprocessableEntity && code != http.StatusBadRequest {
		t.Errorf("values query on a text control saved = %d, want 400 or 422", code)
	}
}
