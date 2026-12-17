// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package api

import (
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/AxelBroberg/kpivia/internal/content"
	"github.com/AxelBroberg/kpivia/internal/semantic/dialect"
)

func TestBindSQL(t *testing.T) {
	pg, _ := dialect.ByName("postgres")
	bq, _ := dialect.ByName("bigquery")
	prompts := []content.DocumentPrompt{
		{ID: "py", Label: "Year", Type: "number"},
		{ID: "pn", Label: "Name", Type: "text"},
	}
	vars := []content.SQLVariable{
		{Name: "year", Type: "number", Prompt: "py", Default: raws(`2020`)[0]},
		{Name: "name", Type: "text", Prompt: "pn"},
		{Name: "from", Type: "date", Default: raws(`"2026-01-02"`)[0]},
		{Name: "on", Type: "boolean", Default: raws(`true`)[0]},
	}
	sql := "select * from t where y = {{year}} and n = {{ name }} and d >= {{from}} and a = {{on}} and y2 = {{year}}"
	answers := map[string][]any{"py": {mustValue(t, "number", `2025`)}, "pn": {mustValue(t, "text", `"x"`)}}

	got, args, err := bindSQL(pg, sql, vars, prompts, answers)
	if err != nil {
		t.Fatal(err)
	}
	if want := "select * from t where y = $1 and n = $2 and d >= $3 and a = $4 and y2 = $5"; got != want {
		t.Errorf("sql = %q", got)
	}
	want := []any{int64(2025), "x", time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC), true, int64(2025)}
	if !reflect.DeepEqual(args, want) {
		t.Errorf("args = %#v", args)
	}
	// Positional dialects bind once per occurrence.
	got, args, err = bindSQL(bq, "select {{year}}, {{year}}", vars[:1], prompts, answers)
	if err != nil || got != "select ?, ?" || len(args) != 2 {
		t.Errorf("bigquery: %q %v %v", got, args, err)
	}
	// The default applies without an answer; a number keeps fractions.
	_, args, err = bindSQL(pg, "select {{year}}", vars[:1], prompts, nil)
	if err != nil || args[0] != int64(2020) {
		t.Errorf("default: %v %v", args, err)
	}
	_, args, _ = bindSQL(pg, "select {{year}}", vars[:1], prompts, map[string][]any{"py": {mustValue(t, "number", `1.5`)}})
	if args[0] != 1.5 {
		t.Errorf("fraction: %v", args)
	}
	// No placeholders: unchanged, no arguments.
	got, args, err = bindSQL(pg, "select 1", nil, nil, nil)
	if err != nil || got != "select 1" || args != nil {
		t.Errorf("plain: %q %v %v", got, args, err)
	}
}

func TestBindSQLErrors(t *testing.T) {
	pg, _ := dialect.ByName("postgres")
	prompts := []content.DocumentPrompt{{ID: "pn", Label: "Name", Type: "text"}}
	vars := []content.SQLVariable{{Name: "name", Type: "text", Prompt: "pn"}}
	// Required and unanswered: a clear 400 and nothing to run.
	_, _, err := bindSQL(pg, "select {{name}}", vars, prompts, nil)
	if err == nil || problemStatus(t, err) != http.StatusBadRequest || !strings.Contains(err.Error(), "Name") {
		t.Errorf("missing: %v", err)
	}
	// Undeclared in the stored statement: 422.
	_, _, err = bindSQL(pg, "select {{other}}", vars, prompts, map[string][]any{"pn": {"x"}})
	if err == nil || problemStatus(t, err) != http.StatusUnprocessableEntity {
		t.Errorf("undeclared: %v", err)
	}
	// No prompt and no default: 422.
	_, _, err = bindSQL(pg, "select {{a}}", []content.SQLVariable{{Name: "a", Type: "text"}}, nil, nil)
	if err == nil || problemStatus(t, err) != http.StatusUnprocessableEntity {
		t.Errorf("no value: %v", err)
	}
}

// A hostile answer is only ever a bound argument: the statement text never
// changes and never contains it.
func TestBindSQLInjection(t *testing.T) {
	prompts := []content.DocumentPrompt{{ID: "pn", Label: "Name", Type: "text"}}
	vars := []content.SQLVariable{{Name: "name", Type: "text", Prompt: "pn"}}
	evil := []string{`'; DROP TABLE x; --`, `" or 1=1 --`, "{{name}}", "\\'", `$$; select pg_sleep(9) $$`, "a\x00b"}
	for _, d := range dialect.All() {
		for _, e := range evil {
			answers, err := checkPromptAnswers(prompts, []promptAnswer{{ID: "pn", Values: raws(jsonString(t, e))}})
			if err != nil {
				continue // refused before binding
			}
			sql, args, err := bindSQL(d, "select * from t where n = {{name}} limit 5", vars, prompts, answers)
			if err != nil {
				t.Fatalf("%s: %v", d.Name(), err)
			}
			if strings.Contains(sql, "DROP") || strings.Contains(sql, "1=1") || strings.Contains(sql, "pg_sleep") || strings.Count(sql, "{{") > 0 {
				t.Errorf("%s: value leaked into SQL: %q", d.Name(), sql)
			}
			if len(args) != 1 || args[0] != e {
				t.Errorf("%s: args = %#v", d.Name(), args)
			}
		}
	}
}

func mustValue(t *testing.T, typ, raw string) any {
	t.Helper()
	v, err := content.CheckPromptValue(typ, []byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func jsonString(t *testing.T, s string) string {
	t.Helper()
	b, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
