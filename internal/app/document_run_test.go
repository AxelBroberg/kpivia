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

// TestIntegrationDocumentQueryRun checks that a viewer, who holds neither
// query.builder nor query.sql, runs the queries stored in a document they can
// read, and nothing else (issue #368).
func TestIntegrationDocumentQueryRun(t *testing.T) {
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
	if _, err := sqlExec(filepath.Join(dir, "shop.db"), "CREATE TABLE t (x INTEGER, y INTEGER); INSERT INTO t VALUES (7, 70)"); err != nil {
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
		// Semantic queries compile data policies for the signed-in user.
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
	admin, editor, analyst, viewer, stranger := db.NewUser(t), db.NewUser(t), db.NewUser(t), db.NewUser(t), db.NewUser(t)
	for u, role := range map[uuid.UUID]string{admin: authz.RoleAdmin, editor: authz.RoleEditor, analyst: authz.RoleAnalyst, viewer: authz.RoleViewer, stranger: authz.RoleViewer} {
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
	for _, u := range []uuid.UUID{editor, analyst} {
		if err := a.AuthzService.Grant(ctx, src, authz.UserPrincipal(u), authz.LevelView); err != nil {
			t.Fatal(err)
		}
	}

	docBody := func(sql string) string {
		return fmt.Sprintf(`{"name":"Review","definition":{"schemaVersion":1,"queries":[{"id":"q1","name":"Sales","query":{"kind":"sql","dataSourceId":%q,"sql":%q}}],"reports":[]}}`, shop, sql)
	}
	// An analyst may not store SQL, an editor may.
	if code, _ := do(analyst, http.MethodPost, "/api/v1/documents", docBody("SELECT x FROM t")); code != http.StatusForbidden {
		t.Errorf("analyst saves SQL in a document = %d, want 403", code)
	}
	code, m = do(editor, http.MethodPost, "/api/v1/documents", docBody("SELECT x FROM t"))
	if code != http.StatusCreated {
		t.Fatalf("editor create document: %d %v", code, m)
	}
	doc := m["id"].(string)
	run := "/api/v1/documents/" + doc + "/queries/q1/run"

	// The viewer cannot see the private document, so cannot run it.
	if code, _ := do(viewer, http.MethodPost, run, ""); code != http.StatusNotFound && code != http.StatusForbidden {
		t.Errorf("viewer without access = %d, want 403 or 404", code)
	}
	// Shared with the viewer (view), the stored query runs, without a data source grant for query.sql.
	if code, _ := do(editor, http.MethodPut, "/api/v1/documents/"+doc+"/access", fmt.Sprintf(`{"principal":{"type":"user","id":%q},"level":"view"}`, viewer)); code != http.StatusNoContent {
		t.Fatalf("share = %d", code)
	}
	// Without a view grant on the data source the viewer still gets nothing.
	if code, _ := do(viewer, http.MethodPost, run, ""); code != http.StatusForbidden {
		t.Errorf("viewer without data source access = %d, want 403", code)
	}
	if err := a.AuthzService.Grant(ctx, src, authz.UserPrincipal(viewer), authz.LevelView); err != nil {
		t.Fatal(err)
	}
	code, m = do(viewer, http.MethodPost, run, "")
	if code != http.StatusOK {
		t.Fatalf("viewer runs stored query = %d %v", code, m)
	}
	if got := fmt.Sprint(m["data"]); got != "[[7]]" {
		t.Errorf("viewer result data = %s, want [[7]]", got)
	}
	// The viewer still has no ad hoc query rights.
	if code, _ := do(viewer, http.MethodPost, "/api/v1/queries", fmt.Sprintf(`{"dataSourceId":%q,"sql":"SELECT 1"}`, shop)); code != http.StatusForbidden {
		t.Errorf("viewer ad hoc SQL = %d, want 403", code)
	}
	// A body cannot supply a query: unknown fields are ignored, the stored SQL runs.
	code, m = do(viewer, http.MethodPost, run, fmt.Sprintf(`{"cache":"bypass","query":{"kind":"sql","sql":"SELECT 99","dataSourceId":%q},"sql":"SELECT 98"}`, shop))
	if code != http.StatusOK || fmt.Sprint(m["data"]) != "[[7]]" {
		t.Errorf("body with a query = %d %v, want the stored result", code, m)
	}
	// Unknown query ID.
	if code, _ := do(viewer, http.MethodPost, "/api/v1/documents/"+doc+"/queries/nope/run", ""); code != http.StatusNotFound {
		t.Errorf("unknown query = %d, want 404", code)
	}
	// Someone with no access at all.
	if code, _ := do(stranger, http.MethodPost, run, ""); code != http.StatusNotFound && code != http.StatusForbidden {
		t.Errorf("stranger = %d, want 403 or 404", code)
	}
	if code, _ := do(uuid.Nil, http.MethodPost, run, ""); code != http.StatusUnauthorized {
		t.Errorf("anonymous = %d, want 401", code)
	}

	// SQL variables: a prompt answer is bound as a parameter. A hostile
	// value matches nothing and drops nothing; a missing answer runs nothing.
	varDoc := fmt.Sprintf(`{"name":"Vars","definition":{"schemaVersion":1,
 "prompts":[{"id":"pmin","label":"Minimum","type":"number"},{"id":"pname","label":"Name","type":"text","optional":true}],
 "queries":[{"id":"qv","name":"Rows","query":{"kind":"sql","dataSourceId":%q,"sql":"SELECT x FROM t WHERE x >= {{min}} AND CAST({{name}} AS TEXT) <> 'zz'",
  "variables":[{"name":"min","type":"number","prompt":"pmin"},{"name":"name","type":"text","default":"a","prompt":"pname"}]}}],"reports":[]}}`, shop)
	if code, _ := do(analyst, http.MethodPost, "/api/v1/documents", varDoc); code != http.StatusForbidden {
		t.Errorf("analyst saves SQL variables = %d, want 403", code)
	}
	code, m = do(editor, http.MethodPost, "/api/v1/documents", varDoc)
	if code != http.StatusCreated {
		t.Fatalf("editor create variable document: %d %v", code, m)
	}
	vdoc := m["id"].(string)
	if code, _ := do(editor, http.MethodPut, "/api/v1/documents/"+vdoc+"/access", fmt.Sprintf(`{"principal":{"type":"user","id":%q},"level":"view"}`, viewer)); code != http.StatusNoContent {
		t.Fatalf("share variable document = %d", code)
	}
	vrun := "/api/v1/documents/" + vdoc + "/queries/qv/run"
	if code, m := do(viewer, http.MethodPost, vrun, `{"cache":"bypass","prompts":[{"id":"pmin","values":[5]}]}`); code != http.StatusOK || fmt.Sprint(m["data"]) != "[[7]]" {
		t.Errorf("viewer runs with answer = %d %v, want [[7]]", code, m)
	}
	if code, m := do(viewer, http.MethodPost, vrun, `{"cache":"bypass","prompts":[{"id":"pmin","values":[8]}]}`); code != http.StatusOK || fmt.Sprint(m["rowCount"]) != "0" {
		t.Errorf("viewer runs with a higher minimum = %d %v, want no rows", code, m)
	}
	if code, _ := do(viewer, http.MethodPost, vrun, `{"cache":"bypass"}`); code != http.StatusBadRequest {
		t.Errorf("missing answer = %d, want 400", code)
	}
	if code, m := do(viewer, http.MethodPost, vrun, `{"cache":"bypass","prompts":[{"id":"pmin","values":[1]},{"id":"pname","values":["'; DROP TABLE t; --"]}]}`); code != http.StatusOK || fmt.Sprint(m["data"]) != "[[7]]" {
		t.Errorf("hostile text answer = %d %v, want it bound as a value", code, m)
	}
	if code, _ := do(viewer, http.MethodPost, vrun, `{"cache":"bypass","prompts":[{"id":"pmin","values":["1; DROP TABLE t"]}]}`); code != http.StatusBadRequest {
		t.Errorf("text for a number = %d, want 400", code)
	}
	// Unknown variables and prompts-for-other-things are ignored or refused; the table survives.
	if code, _ := do(viewer, http.MethodPost, vrun, `{"cache":"bypass","variables":{"min":0},"prompts":[{"id":"pmin","values":[1]},{"id":"nope","values":[1]}]}`); code != http.StatusBadRequest {
		t.Errorf("unknown prompt = %d, want 400", code)
	}
	if code, m := do(viewer, http.MethodPost, vrun, `{"cache":"bypass","variables":{"min":0},"prompts":[{"id":"pmin","values":[1]}]}`); code != http.StatusOK || fmt.Sprint(m["data"]) != "[[7]]" {
		t.Errorf("unknown variable in the body = %d %v, want it ignored", code, m)
	}
	if code, m := do(viewer, http.MethodPost, run, ""); code != http.StatusOK || fmt.Sprint(m["data"]) != "[[7]]" {
		t.Errorf("table t after hostile input = %d %v", code, m)
	}

	// Prompts: the viewer's answers become typed filters of a stored semantic query.
	model := `{"name":"t","data_source":"Shop","table":{"name":"t"},"primary_key":["x"],"dimensions":[{"name":"x","type":"integer"},{"name":"y","type":"integer"}],"measures":[{"name":"total","agg":"sum","column":"x"}]}`
	if code, m := do(admin, http.MethodPost, "/api/v1/semantic/models", model); code != http.StatusCreated {
		t.Fatalf("create model: %d %v", code, m)
	}
	promptDoc := `{"name":"Asked","definition":{"schemaVersion":1,
"prompts":[{"id":"pn","label":"Minimum","type":"number"},
 {"id":"po","label":"Upper","type":"number","optional":true},
 {"id":"pm","label":"Ones","type":"number","multi":true,"optional":true}],
"queries":[{"id":"qs","name":"Total","query":{"kind":"semantic","measures":["t.total"],"filters":[
 {"field":"t.x","op":"gte","prompt":"pn"},{"field":"t.x","op":"lte","prompt":"po"},{"field":"t.x","op":"in","prompt":"pm"}]}},
 {"id":"qq","name":"Raw","query":{"kind":"sql","dataSourceId":"` + shop + `","sql":"SELECT x FROM t"}}],"reports":[]}}`
	code, m = do(editor, http.MethodPost, "/api/v1/documents", promptDoc)
	if code != http.StatusCreated {
		t.Fatalf("create prompt document: %d %v", code, m)
	}
	pdoc := m["id"].(string)
	if code, _ := do(editor, http.MethodPut, "/api/v1/documents/"+pdoc+"/access", fmt.Sprintf(`{"principal":{"type":"user","id":%q},"level":"view"}`, viewer)); code != http.StatusNoContent {
		t.Fatalf("share prompt document = %d", code)
	}
	prun := func(q string) string { return "/api/v1/documents/" + pdoc + "/queries/" + q + "/run" }
	ask := func(q, body string) (int, string) {
		code, m := do(viewer, http.MethodPost, prun(q), body)
		return code, fmt.Sprint(m["data"])
	}
	// A required prompt without an answer is refused, optional ones are dropped.
	if code, _ := ask("qs", ""); code != http.StatusBadRequest {
		t.Errorf("missing required prompt = %d, want 400", code)
	}
	if code, got := ask("qs", `{"prompts":[{"id":"pn","values":[5]}]}`); code != http.StatusOK || got != "[[7]]" {
		t.Errorf("x >= 5 = %d %s, want 200 [[7]]", code, got)
	}
	if code, got := ask("qs", `{"prompts":[{"id":"pn","values":[8]}]}`); code != http.StatusOK || got == "[[7]]" {
		t.Errorf("x >= 8 = %d %s, want no row to add up", code, got)
	}
	if code, got := ask("qs", `{"prompts":[{"id":"pn","values":[5]},{"id":"po","values":[7]},{"id":"pm","values":[7,9]}]}`); code != http.StatusOK || got != "[[7]]" {
		t.Errorf("several prompts = %d %s, want 200 [[7]]", code, got)
	}
	for name, body := range map[string]string{
		"wrong type":    `{"prompts":[{"id":"pn","values":["five"]}]}`,
		"unknown id":    `{"prompts":[{"id":"zz","values":[1]}]}`,
		"given twice":   `{"prompts":[{"id":"pn","values":[1]},{"id":"pn","values":[2]}]}`,
		"two for one":   `{"prompts":[{"id":"pn","values":[1,2]}]}`,
		"too many":      `{"prompts":[{"id":"pn","values":[1]},{"id":"pm","values":[` + strings.TrimSuffix(strings.Repeat("1,", 1001), ",") + `]}]}`,
		"not an answer": `{"prompts":[{"id":"pn","values":[{"a":1}]}]}`,
	} {
		if code, _ := ask("qs", body); code != http.StatusBadRequest {
			t.Errorf("prompts %s = %d, want 400", name, code)
		}
	}
	// A statement gets no substitution but the answers are still checked.
	if code, got := ask("qq", `{"prompts":[{"id":"pn","values":[1]}]}`); code != http.StatusOK || got != "[[7]]" {
		t.Errorf("SQL with prompts = %d %s, want 200 [[7]]", code, got)
	}
	if code, _ := ask("qq", `{"prompts":[{"id":"zz","values":[1]}]}`); code != http.StatusBadRequest {
		t.Errorf("SQL with unknown prompt = %d, want 400", code)
	}
	// Drill: down a stored hierarchy only, as a stored query with equality filters.
	drillDoc := `{"name":"Drill","definition":{"schemaVersion":1,
"hierarchies":[{"id":"h","name":"XY","levels":["t.x","t.y"]},{"id":"g","name":"Other","levels":["t.y","t.x"]}],
"queries":[{"id":"qd","name":"By x","query":{"kind":"semantic","measures":["t.total"],"dimensions":[{"field":"t.x"}]}},
 {"id":"qq","name":"Raw","query":{"kind":"sql","dataSourceId":"` + shop + `","sql":"SELECT x FROM t"}}],"reports":[]}}`
	code, m = do(editor, http.MethodPost, "/api/v1/documents", drillDoc)
	if code != http.StatusCreated {
		t.Fatalf("create drill document: %d %v", code, m)
	}
	ddoc := m["id"].(string)
	drun := "/api/v1/documents/" + ddoc + "/queries/%s/run"
	dr := func(user uuid.UUID, q, body string) (int, string) {
		code, m := do(user, http.MethodPost, fmt.Sprintf(drun, q), body)
		return code, fmt.Sprint(m["data"])
	}
	// Not shared: nothing, drill or not.
	if code, _ := dr(viewer, "qd", `{"drill":{"hierarchyId":"h","values":[7]}}`); code != http.StatusNotFound && code != http.StatusForbidden {
		t.Errorf("drill without document access = %d, want 403 or 404", code)
	}
	if code, _ := do(editor, http.MethodPut, "/api/v1/documents/"+ddoc+"/access", fmt.Sprintf(`{"principal":{"type":"user","id":%q},"level":"view"}`, viewer)); code != http.StatusNoContent {
		t.Fatalf("share drill document = %d", code)
	}
	// A viewer drills with only the right to read the document: x=7 grouped by y.
	code, got := dr(viewer, "qd", `{"drill":{"hierarchyId":"h","values":[7]}}`)
	if code != http.StatusOK || !strings.Contains(got, "70") {
		t.Errorf("viewer drill = %d %s, want 200 with y 70", code, got)
	}
	// The filter really applies: no row has x = 8.
	if code, got := dr(viewer, "qd", `{"drill":{"hierarchyId":"h","values":[8]}}`); code != http.StatusOK || strings.Contains(got, "70") {
		t.Errorf("drill on another value = %d %s, want no 70", code, got)
	}
	// Anyone without a view grant on the data source still gets nothing.
	if code, _ := dr(stranger, "qd", `{"drill":{"hierarchyId":"h","values":[7]}}`); code != http.StatusNotFound && code != http.StatusForbidden {
		t.Errorf("stranger drill = %d, want 403 or 404", code)
	}
	for name, body := range map[string]string{
		"unknown hierarchy": `{"drill":{"hierarchyId":"zz","values":[7]}}`,
		"query not in it":   `{"drill":{"hierarchyId":"g","values":[7]}}`,
		"too deep":          `{"drill":{"hierarchyId":"h","values":[7,8]}}`,
		"no values":         `{"drill":{"hierarchyId":"h","values":[]}}`,
		"object value":      `{"drill":{"hierarchyId":"h","values":[{"field":"t.y"}]}}`,
		"extra filter":      `{"drill":{"hierarchyId":"h","values":[7],"filters":[{"field":"t.y","op":"eq","values":[1]}]}}`,
	} {
		code, got := dr(viewer, "qd", body)
		// Unknown fields are ignored like everywhere in the body, so "extra filter" runs as a plain drill.
		want := http.StatusBadRequest
		if name == "extra filter" {
			want = http.StatusOK
		}
		if code != want || (name == "extra filter" && !strings.Contains(got, "70")) {
			t.Errorf("drill %s = %d %s, want %d", name, code, got, want)
		}
	}
	if code, _ := dr(viewer, "qq", `{"drill":{"hierarchyId":"h","values":[7]}}`); code != http.StatusBadRequest {
		t.Errorf("drill of a statement = %d, want 400", code)
	}
	// Hierarchies are validated when saved.
	badH := strings.Replace(drillDoc, `"levels":["t.x","t.y"]`, `"levels":["t.x"]`, 1)
	if code, _ := do(editor, http.MethodPost, "/api/v1/documents", badH); code != http.StatusUnprocessableEntity && code != http.StatusBadRequest {
		t.Errorf("one-level hierarchy saved = %d, want 400 or 422", code)
	}
	// A definition whose filter names no prompt is refused when saved.
	bad := strings.Replace(promptDoc, `"prompt":"pm"`, `"prompt":"nope"`, 1)
	if code, _ := do(editor, http.MethodPost, "/api/v1/documents", bad); code != http.StatusUnprocessableEntity && code != http.StatusBadRequest {
		t.Errorf("unknown prompt reference saved = %d, want 400 or 422", code)
	}

	// Page filters: declared by a report tab of the stored document; a run supplies values only.
	pageDoc := `{"name":"Paged","definition":{"schemaVersion":1,
"queries":[{"id":"qp","name":"Total","query":{"kind":"semantic","measures":["t.total"]}},
 {"id":"qo","name":"Other model","query":{"kind":"semantic","measures":["zz.total"]}},
 {"id":"qq","name":"Raw","query":{"kind":"sql","dataSourceId":"` + shop + `","sql":"SELECT x FROM t"}}],
"reports":[{"id":"r1","name":"One","layout":"canvas","blocks":[],"sections":[{"id":"s1","dimension":"t.y"}],"pageFilters":[
 {"id":"pf1","field":"t.x","op":"gte","type":"number","control":"dropdown","value":[1]},
 {"id":"pf2","field":"t.y","op":"in","type":"number","control":"multiselect"},
 {"id":"pf3","field":"t.x","op":"gte","type":"number","control":"dropdown","value":[8],"scope":{"sectionId":"s1"}}]},
 {"id":"r2","name":"Two","layout":"canvas","blocks":[],"pageFilters":[{"id":"fixed","field":"t.x","op":"gte","type":"number","value":[8]}]}]}}`
	code, m = do(editor, http.MethodPost, "/api/v1/documents", pageDoc)
	if code != http.StatusCreated {
		t.Fatalf("create page filter document: %d %v", code, m)
	}
	fdoc := m["id"].(string)
	frun := func(q string) string { return "/api/v1/documents/" + fdoc + "/queries/" + q + "/run" }
	fask := func(user uuid.UUID, q, body string) (int, string) {
		code, m := do(user, http.MethodPost, frun(q), body)
		return code, fmt.Sprint(m["data"])
	}
	// Not shared: nothing, whatever the body says.
	if code, _ := fask(stranger, "qp", `{"reportId":"r1","pageFilters":[{"id":"pf1","values":[1]}]}`); code != http.StatusNotFound && code != http.StatusForbidden {
		t.Errorf("page filters without document access = %d, want 403 or 404", code)
	}
	if code, _ := do(editor, http.MethodPut, "/api/v1/documents/"+fdoc+"/access", fmt.Sprintf(`{"principal":{"type":"user","id":%q},"level":"view"}`, viewer)); code != http.StatusNoContent {
		t.Fatalf("share page filter document = %d", code)
	}
	// Without a report no page filter applies; the author's value of a control filter is the default.
	if code, got := fask(viewer, "qp", ""); code != http.StatusOK || got != "[[7]]" {
		t.Errorf("no report = %d %s, want 200 [[7]]", code, got)
	}
	if code, got := fask(viewer, "qp", `{"reportId":"r1"}`); code != http.StatusOK || got != "[[7]]" {
		t.Errorf("default x >= 1 = %d %s, want 200 [[7]]", code, got)
	}
	// An answer narrows the stored query: x >= 8 leaves no row to add up.
	if code, got := fask(viewer, "qp", `{"reportId":"r1","pageFilters":[{"id":"pf1","values":[8]}]}`); code != http.StatusOK || got == "[[7]]" {
		t.Errorf("answer x >= 8 = %d %s, want no row to add up", code, got)
	}
	if code, got := fask(viewer, "qp", `{"reportId":"r1","pageFilters":[{"id":"pf2","values":[70,71]}]}`); code != http.StatusOK || got != "[[7]]" {
		t.Errorf("answer y in (70, 71) = %d %s, want 200 [[7]]", code, got)
	}
	// A fixed filter applies without an answer, and cannot be answered.
	if code, got := fask(viewer, "qp", `{"reportId":"r2"}`); code != http.StatusOK || got == "[[7]]" {
		t.Errorf("fixed x >= 8 = %d %s, want no row to add up", code, got)
	}
	// A filter scoped to a section applies only to a run that names that section.
	if code, got := fask(viewer, "qp", `{"reportId":"r1","sectionId":"s1"}`); code != http.StatusOK || got == "[[7]]" {
		t.Errorf("section filter x >= 8 in its section = %d %s, want no row to add up", code, got)
	}
	// Without the section, with another report's section or with an unknown one, it is not applied or refused.
	if code, got := fask(viewer, "qp", `{"reportId":"r1"}`); code != http.StatusOK || got != "[[7]]" {
		t.Errorf("section filter outside its section = %d %s, want 200 [[7]]", code, got)
	}
	for name, body := range map[string]string{
		"unknown section":     `{"reportId":"r1","sectionId":"zz"}`,
		"section without tab": `{"sectionId":"s1"}`,
		"section of no tab":   `{"reportId":"r2","sectionId":"s1"}`,
	} {
		if code, _ := fask(viewer, "qp", body); code != http.StatusBadRequest {
			t.Errorf("%s = %d, want 400", name, code)
		}
	}
	// Queries of another model and statements are left alone.
	if code, got := fask(viewer, "qq", `{"reportId":"r2"}`); code != http.StatusOK || got != "[[7]]" {
		t.Errorf("statement with page filters = %d %s, want 200 [[7]]", code, got)
	}
	for name, body := range map[string]string{
		"fixed answered":    `{"reportId":"r2","pageFilters":[{"id":"fixed","values":[1]}]}`,
		"other report":      `{"reportId":"r1","pageFilters":[{"id":"fixed","values":[1]}]}`,
		"unknown id":        `{"reportId":"r1","pageFilters":[{"id":"zz","values":[1]}]}`,
		"given twice":       `{"reportId":"r1","pageFilters":[{"id":"pf1","values":[1]},{"id":"pf1","values":[2]}]}`,
		"two for one":       `{"reportId":"r1","pageFilters":[{"id":"pf1","values":[1,2]}]}`,
		"wrong type":        `{"reportId":"r1","pageFilters":[{"id":"pf1","values":["a"]}]}`,
		"no report":         `{"pageFilters":[{"id":"pf1","values":[1]}]}`,
		"object value":      `{"reportId":"r1","pageFilters":[{"id":"pf1","values":[{"a":1}]}]}`,
		"field from client": `{"reportId":"r1","pageFilters":[{"id":"pf1","values":[1],"field":"t.y","op":"eq"}]}`,
	} {
		code, _ := fask(viewer, "qp", body)
		want := http.StatusBadRequest
		if name == "field from client" {
			// Unknown fields are ignored: the stored field and operator apply.
			want = http.StatusOK
		}
		if code != want {
			t.Errorf("page filters %s = %d, want %d", name, code, want)
		}
	}
	if code, _ := fask(viewer, "qp", `{"reportId":"nope"}`); code != http.StatusNotFound {
		t.Errorf("unknown report = %d, want 404", code)
	}
	// A filter that names another model's field is only applied to queries of that model.
	if code, _ := fask(viewer, "qo", `{"reportId":"r1"}`); code == http.StatusInternalServerError {
		t.Errorf("query of another model = %d, want no server error", code)
	}
	// A scope naming a section that the tab does not have is refused when saved.
	badScope := strings.Replace(pageDoc, `"scope":{"sectionId":"s1"}`, `"scope":{"sectionId":"s9"}`, 1)
	if code, _ := do(editor, http.MethodPost, "/api/v1/documents", badScope); code != http.StatusUnprocessableEntity && code != http.StatusBadRequest {
		t.Errorf("page filter scoped to an unknown section saved = %d, want 400 or 422", code)
	}
	// Definitions are validated when saved: a client cannot store an operator that does not fit.
	badPF := strings.Replace(pageDoc, `"op":"gte","type":"number","control":"dropdown"`, `"op":"contains","type":"number","control":"dropdown"`, 1)
	if code, _ := do(editor, http.MethodPost, "/api/v1/documents", badPF); code != http.StatusUnprocessableEntity && code != http.StatusBadRequest {
		t.Errorf("bad page filter saved = %d, want 400 or 422", code)
	}

	// Combined queries: each operand runs as the caller and the rows are
	// combined in the server. The combination adds no access of its own.
	qa := `{"kind":"semantic","dimensions":[{"field":"t.x"}],"measures":["t.total"]}`
	qb := `{"kind":"semantic","dimensions":[{"field":"t.x"}],"measures":["t.total"],"filters":[{"field":"t.x","op":"gte","values":[8]}]}`
	combo := func(op, l, r string) string {
		return fmt.Sprintf(`{"kind":"combine","op":%q,"left":%q,"right":%q}`, op, l, r)
	}
	combineDoc := func(extra string) string {
		return `{"name":"Combined","definition":{"schemaVersion":1,"queries":[
 {"id":"qa","name":"All","query":` + qa + `},{"id":"qb","name":"Big","query":` + qb + `},
 {"id":"qs","name":"Raw","query":{"kind":"sql","dataSourceId":"` + shop + `","sql":"SELECT x FROM t"}},
 {"id":"qn","name":"Narrow","query":{"kind":"semantic","measures":["t.total"]}}` + extra + `],"reports":[]}}`
	}
	good := `,{"id":"cu","name":"Union","query":` + combo("union", "qa", "qb") + `},
 {"id":"cua","name":"Union all","query":` + combo("union_all", "qa", "qa") + `},
 {"id":"ci","name":"Intersect","query":` + combo("intersect", "qa", "qb") + `},
 {"id":"ce","name":"Except","query":` + combo("except", "qa", "qb") + `},
 {"id":"cr","name":"Except reversed","query":` + combo("except", "qb", "qa") + `},
 {"id":"cn","name":"Nested","query":` + combo("union", "cu", "qa") + `}`
	code, m = do(editor, http.MethodPost, "/api/v1/documents", combineDoc(good))
	if code != http.StatusCreated {
		t.Fatalf("create combined document: %d %v", code, m)
	}
	cdoc := m["id"].(string)
	// Invalid combinations are refused when saved.
	for name, extra := range map[string]string{
		"sql operand":    `,{"id":"c","name":"C","query":` + combo("union", "qa", "qs") + `}`,
		"missing":        `,{"id":"c","name":"C","query":` + combo("union", "qa", "zz") + `}`,
		"other columns":  `,{"id":"c","name":"C","query":` + combo("union", "qa", "qn") + `}`,
		"cycle":          `,{"id":"c","name":"C","query":` + combo("union", "qa", "d") + `},{"id":"d","name":"D","query":` + combo("union", "qa", "c") + `}`,
		"unknown op":     `,{"id":"c","name":"C","query":` + combo("minus", "qa", "qb") + `}`,
		"too deep":       good + `,{"id":"c","name":"C","query":` + combo("union", "cn", "qa") + `}`,
		"statement body": `,{"id":"c","name":"C","query":{"kind":"combine","op":"union","left":"qa","right":"qb","sql":"SELECT 1"}}`,
	} {
		body := combineDoc(extra)
		want := name == "statement body" // extra fields are ignored; the stored shape is still valid
		code, _ := do(editor, http.MethodPost, "/api/v1/documents", body)
		if want && code != http.StatusCreated || !want && code != http.StatusUnprocessableEntity && code != http.StatusBadRequest {
			t.Errorf("combined document %s saved = %d", name, code)
		}
	}
	crun := func(user uuid.UUID, q string) (int, string, any) {
		code, m := do(user, http.MethodPost, "/api/v1/documents/"+cdoc+"/queries/"+q+"/run", `{"cache":"bypass"}`)
		return code, fmt.Sprint(m["data"]), m["rowCount"]
	}
	// Not shared: nothing.
	if code, _, _ := crun(viewer, "cu"); code != http.StatusNotFound && code != http.StatusForbidden {
		t.Errorf("combined query without document access = %d, want 403 or 404", code)
	}
	for _, u := range []uuid.UUID{viewer, stranger} {
		if code, _ := do(editor, http.MethodPut, "/api/v1/documents/"+cdoc+"/access", fmt.Sprintf(`{"principal":{"type":"user","id":%q},"level":"view"}`, u)); code != http.StatusNoContent {
			t.Fatalf("share combined document = %d", code)
		}
	}
	// Without a view grant on the data source the combination is refused, as each operand is alone.
	aloneCode, _, _ := crun(stranger, "qa")
	if code, _, _ := crun(stranger, "cu"); code != http.StatusForbidden || aloneCode != http.StatusForbidden {
		t.Errorf("combined query without data source access = %d (operand alone %d), want 403 for both", code, aloneCode)
	}
	for q, want := range map[string]string{"cu": "[[7] [7]]", "ci": "[]", "ce": "[[7] [7]]", "cr": "[]", "cn": "[[7] [7]]"} {
		code, got, _ := crun(viewer, q)
		if want == "[]" {
			want = "[[] []]"
		}
		if code != http.StatusOK || got != want {
			t.Errorf("combined query %s = %d %s, want 200 %s", q, code, got, want)
		}
	}
	// Column-major data: union all keeps both copies.
	if code, got, rows := crun(viewer, "cua"); code != http.StatusOK || got != "[[7 7] [7 7]]" || fmt.Sprint(rows) != "2" {
		t.Errorf("union all = %d %s %v, want 2 rows", code, got, rows)
	}
	// A body cannot supply operands, an operation or SQL.
	if code, m := do(viewer, http.MethodPost, "/api/v1/documents/"+cdoc+"/queries/ci/run", `{"cache":"bypass","op":"union","left":"qa","right":"qa","query":{"kind":"sql","sql":"SELECT 99"}}`); code != http.StatusOK || fmt.Sprint(m["rowCount"]) != "0" {
		t.Errorf("combined query with a body that names operands = %d %v, want the stored intersection", code, m)
	}
	// Data policies apply to each operand, as the caller: a row policy that
	// leaves the viewer no row leaves the combination none, like the operand.
	pol := `{"version":0,"policies":{"row_policies":[{"name":"no70","model":"t","filters":[{"dimension":"y","op":"neq","values":[70]}]}]}}`
	if code, m := do(admin, http.MethodPut, "/api/v1/semantic/policies", pol); code != http.StatusOK {
		t.Fatalf("save policies: %d %v", code, m)
	}
	_, alone, _ := crun(viewer, "qa")
	for _, q := range []string{"cu", "cua", "cn"} {
		code, got, rows := crun(viewer, q)
		if code != http.StatusOK || fmt.Sprint(rows) != "0" || alone != "[[] []]" {
			t.Errorf("combined query %s under a row policy = %d %s rows %v (operand alone %s), want no rows", q, code, got, rows, alone)
		}
	}
	// Filters on the result of another query: the inner query runs as the
	// caller, under their access and data policies, and its values become a
	// typed in or not_in filter of the outer query. The query, the column and
	// the values come from the stored document only.
	// The row policy of the combined query tests above also applies to the
	// outer model t here: remove it, so that only the inner model's policy
	// below narrows the result.
	if code, m = do(admin, http.MethodGet, "/api/v1/semantic/policies", ""); code != http.StatusOK {
		t.Fatalf("get policies: %d %v", code, m)
	}
	if code, m := do(admin, http.MethodPut, "/api/v1/semantic/policies", fmt.Sprintf(`{"version":%v,"policies":{"row_policies":[]}}`, m["version"])); code != http.StatusOK {
		t.Fatalf("clear policies: %d %v", code, m)
	}
	modelU := `{"name":"u","data_source":"Shop","table":{"name":"t"},"primary_key":["x"],"dimensions":[{"name":"x","type":"integer"},{"name":"y","type":"integer"}],"measures":[{"name":"total","agg":"sum","column":"x"}]}`
	if code, m := do(admin, http.MethodPost, "/api/v1/semantic/models", modelU); code != http.StatusCreated {
		t.Fatalf("create model u: %d %v", code, m)
	}
	inQ := func(op string) string {
		return fmt.Sprintf(`{"kind":"semantic","dimensions":[{"field":"t.x"}],"filters":[{"field":"t.x","op":%q,"query":"qu","column":"u.x"}]}`, op)
	}
	cmpQ := func(cmp string) string {
		return fmt.Sprintf(`{"kind":"semantic","dimensions":[{"field":"t.x"}],"filters":[{"field":"t.x","op":"cmp_query","cmp":%q,"query":"qu","column":"u.x"}]}`, cmp)
	}
	fqDoc := func(extra string) string {
		return `{"name":"Filtered","definition":{"schemaVersion":1,"queries":[
 {"id":"qu","name":"Inner","query":{"kind":"semantic","dimensions":[{"field":"u.x"}]}},
 {"id":"qin","name":"In","query":` + inQ("in_query") + `},
 {"id":"qnot","name":"Not in","query":` + inQ("not_in_query") + `},
 {"id":"qeq","name":"Equals","query":` + cmpQ("eq") + `},
 {"id":"qgt","name":"Greater","query":` + cmpQ("gt") + `},
 {"id":"qs","name":"Raw","query":{"kind":"sql","dataSourceId":"` + shop + `","sql":"SELECT x FROM t"}}` + extra + `],"reports":[]}}`
	}
	code, m = do(editor, http.MethodPost, "/api/v1/documents", fqDoc(""))
	if code != http.StatusCreated {
		t.Fatalf("create filtered document: %d %v", code, m)
	}
	fqdoc := m["id"].(string)
	// Definitions that cannot be resolved are refused when saved.
	onQuery := func(q string) string {
		return `,{"id":"c","name":"C","query":{"kind":"semantic","dimensions":[{"field":"t.x"}],"filters":[{"field":"t.x","op":"in_query","query":"` + q + `"}]}}`
	}
	for name, extra := range map[string]string{
		"unknown query": onQuery("zz"),
		"sql query":     onQuery("qs"),
		"itself":        onQuery("c"),
		"cycle":         `,{"id":"c","name":"C","query":{"dimensions":[{"field":"t.x"}],"filters":[{"field":"t.x","op":"in_query","query":"d"}]}},{"id":"d","name":"D","query":{"dimensions":[{"field":"t.x"}],"filters":[{"field":"t.x","op":"in_query","query":"c"}]}}`,
		"too deep":      `,{"id":"c","name":"C","query":{"dimensions":[{"field":"t.x"}],"filters":[{"field":"t.x","op":"in_query","query":"qin"}]}},{"id":"d","name":"D","query":{"dimensions":[{"field":"t.x"}],"filters":[{"field":"t.x","op":"in_query","query":"c"}]}}`,
		"bad column":    `,{"id":"c","name":"C","query":{"dimensions":[{"field":"t.x"}],"filters":[{"field":"t.x","op":"in_query","query":"qu","column":"nope"}]}}`,
		"with values":   `,{"id":"c","name":"C","query":{"dimensions":[{"field":"t.x"}],"filters":[{"field":"t.x","op":"in_query","query":"qu","values":[1]}]}}`,
		"cmp unknown":   `,{"id":"c","name":"C","query":{"dimensions":[{"field":"t.x"}],"filters":[{"field":"t.x","op":"cmp_query","cmp":"eq","query":"zz"}]}}`,
		"cmp sql":       `,{"id":"c","name":"C","query":{"dimensions":[{"field":"t.x"}],"filters":[{"field":"t.x","op":"cmp_query","cmp":"eq","query":"qs"}]}}`,
		"cmp itself":    `,{"id":"c","name":"C","query":{"dimensions":[{"field":"t.x"}],"filters":[{"field":"t.x","op":"cmp_query","cmp":"eq","query":"c"}]}}`,
		"cmp bad op":    `,{"id":"c","name":"C","query":{"dimensions":[{"field":"t.x"}],"filters":[{"field":"t.x","op":"cmp_query","cmp":"like","query":"qu"}]}}`,
		"cmp values":    `,{"id":"c","name":"C","query":{"dimensions":[{"field":"t.x"}],"filters":[{"field":"t.x","op":"cmp_query","cmp":"eq","query":"qu","values":[1]}]}}`,
		"cmp too deep":  `,{"id":"c","name":"C","query":{"dimensions":[{"field":"t.x"}],"filters":[{"field":"t.x","op":"cmp_query","cmp":"eq","query":"qeq"}]}},{"id":"d","name":"D","query":{"dimensions":[{"field":"t.x"}],"filters":[{"field":"t.x","op":"in_query","query":"c"}]}}`,
	} {
		if code, _ := do(editor, http.MethodPost, "/api/v1/documents", fqDoc(extra)); code != http.StatusUnprocessableEntity && code != http.StatusBadRequest {
			t.Errorf("filtered document %s saved = %d", name, code)
		}
	}
	frunq := func(user uuid.UUID, q, body string) (int, string) {
		code, m := do(user, http.MethodPost, "/api/v1/documents/"+fqdoc+"/queries/"+q+"/run", body)
		return code, fmt.Sprint(m["data"])
	}
	if code, _ := frunq(viewer, "qin", `{"cache":"bypass"}`); code != http.StatusNotFound && code != http.StatusForbidden {
		t.Errorf("filtered query without document access = %d, want 403 or 404", code)
	}
	for _, u := range []uuid.UUID{viewer, stranger} {
		if code, _ := do(editor, http.MethodPut, "/api/v1/documents/"+fqdoc+"/access", fmt.Sprintf(`{"principal":{"type":"user","id":%q},"level":"view"}`, u)); code != http.StatusNoContent {
			t.Fatalf("share filtered document = %d", code)
		}
	}
	// No view grant on the data source: refused, as running the inner query alone is.
	aloneCode, _ = frunq(stranger, "qu", `{"cache":"bypass"}`)
	if code, _ := frunq(stranger, "qin", `{"cache":"bypass"}`); code != http.StatusForbidden || aloneCode != http.StatusForbidden {
		t.Errorf("filtered query without data source access = %d (inner alone %d), want 403 for both", code, aloneCode)
	}
	// With access, the inner values select the outer rows.
	if code, got := frunq(viewer, "qin", `{"cache":"bypass"}`); code != http.StatusOK || got != "[[7]]" {
		t.Errorf("in_query = %d %s, want 200 [[7]]", code, got)
	}
	if code, got := frunq(viewer, "qnot", `{"cache":"bypass"}`); code != http.StatusOK || got != "[[]]" {
		t.Errorf("not_in_query = %d %s, want no rows", code, got)
	}
	// A comparison with the single value of the inner query.
	if code, got := frunq(viewer, "qeq", `{"cache":"bypass"}`); code != http.StatusOK || got != "[[7]]" {
		t.Errorf("cmp_query eq = %d %s, want 200 [[7]]", code, got)
	}
	if code, got := frunq(viewer, "qgt", `{"cache":"bypass"}`); code != http.StatusOK || got != "[[]]" {
		t.Errorf("cmp_query gt = %d %s, want no rows", code, got)
	}
	if code, _ := frunq(stranger, "qeq", `{"cache":"bypass"}`); code != http.StatusForbidden {
		t.Errorf("cmp_query without data source access = %d, want 403", code)
	}
	// A body cannot supply a query, a column or values.
	if code, got := frunq(viewer, "qnot", `{"cache":"bypass","query":"qs","column":"y","values":[1],"filters":[{"field":"t.x","op":"in","values":[7]}]}`); code != http.StatusOK || got != "[[]]" {
		t.Errorf("body naming a query = %d %s, want the stored result", code, got)
	}
	// A row policy on the inner query's model narrows the list the viewer filters by,
	// and so the outer result, though the outer model has no policy.
	code, m = do(admin, http.MethodGet, "/api/v1/semantic/policies", "")
	if code != http.StatusOK {
		t.Fatalf("get policies: %d %v", code, m)
	}
	upol := fmt.Sprintf(`{"version":%v,"policies":{"row_policies":[{"name":"no70u","model":"u","filters":[{"dimension":"y","op":"neq","values":[70]}]}]}}`, m["version"])
	if code, m := do(admin, http.MethodPut, "/api/v1/semantic/policies", upol); code != http.StatusOK {
		t.Fatalf("save policies: %d %v", code, m)
	}
	if code, got := frunq(viewer, "qu", `{"cache":"bypass"}`); code != http.StatusOK || got != "[[]]" {
		t.Errorf("inner alone under the policy = %d %s, want no rows", code, got)
	}
	// Empty inner result: in_query matches nothing, not_in_query filters nothing.
	if code, got := frunq(viewer, "qin", `{"cache":"bypass"}`); code != http.StatusOK || got != "[[]]" {
		t.Errorf("in_query under a row policy on the inner query = %d %s, want no rows", code, got)
	}
	if code, got := frunq(viewer, "qnot", `{"cache":"bypass"}`); code != http.StatusOK || got != "[[7]]" {
		t.Errorf("not_in_query under a row policy on the inner query = %d %s, want 200 [[7]]", code, got)
	}
	// The inner query returns no row for the viewer: the comparison matches nothing.
	if code, got := frunq(viewer, "qeq", `{"cache":"bypass"}`); code != http.StatusOK || got != "[[]]" {
		t.Errorf("cmp_query under a row policy on the inner query = %d %s, want no rows", code, got)
	}
}
