// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"testing"

	"github.com/google/uuid"

	"github.com/AxelBroberg/kpivia/internal/api/gen"
	"github.com/AxelBroberg/kpivia/internal/authz"
)

func raws(vs ...string) []json.RawMessage {
	out := make([]json.RawMessage, len(vs))
	for i, v := range vs {
		out[i] = json.RawMessage(v)
	}
	return out
}

func status(err error) int {
	var he *httpError
	if errors.As(err, &he) {
		return he.status
	}
	var br *badRequestError
	if errors.As(err, &br) {
		return http.StatusBadRequest
	}
	return 0
}

func TestCheckFilterValues(t *testing.T) {
	cases := []struct {
		name, typ, op string
		in            []json.RawMessage
		bad           bool
	}{
		{"number ok", "number", "gte", raws(`3`), false},
		{"number given text", "number", "gte", raws(`"3"`), true},
		{"two for eq", "number", "eq", raws(`1`, `2`), true},
		{"none for eq", "number", "eq", nil, true},
		{"between needs two", "number", "between", raws(`1`), true},
		{"between ok", "number", "between", raws(`1`, `2`), false},
		{"in ok", "text", "in", raws(`"a"`, `"b"`), false},
		{"in empty", "text", "in", nil, true},
		{"text given number", "text", "eq", raws(`1`), true},
		{"boolean ok", "boolean", "eq", raws(`true`), false},
		{"boolean given text", "boolean", "eq", raws(`"true"`), true},
		{"date ok", "date", "gte", raws(`"2026-01-31"`), false},
		{"date rfc3339", "date", "lt", raws(`"2026-01-31T10:00:00Z"`), false},
		{"date bad", "date", "gte", raws(`"yesterday"`), true},
		{"object", "text", "eq", raws(`{"a":1}`), true},
	}
	for _, c := range cases {
		_, err := checkFilterValues(c.typ, c.op, c.in)
		if (err != nil) != c.bad || (c.bad && status(err) != http.StatusBadRequest) {
			t.Errorf("%s: err = %v, want bad = %v (400)", c.name, err, c.bad)
		}
	}
}

func TestDashboardSemanticQuery(t *testing.T) {
	model := uuid.New()
	other := uuid.New()
	var dash storedDashboard
	err := json.Unmarshal([]byte(`{"filters":[
{"id":"f1","type":"number","op":"gte","mappings":[{"modelId":"`+model.String()+`","field":"sales.amount"}]},
{"id":"f2","type":"text","op":"eq","mappings":[{"modelId":"`+other.String()+`","field":"x.y"}]}],
"parameters":[{"id":"p1","key":"sales.rate","default":1,"min":0,"max":2},{"id":"p2","key":"other.k","default":0}]}`), &dash)
	if err != nil {
		t.Fatal(err)
	}
	query := map[string]any{"measures": []any{"sales.total"}}
	def := gen.QuestionDefinition{Kind: "semantic", ModelId: &model, Query: &query}
	s := NewServer(Deps{})
	run := func(body string) (*struct{ filters, params int }, error) {
		var b gen.RunDashboardCardRequest
		if err := json.Unmarshal([]byte(body), &b); err != nil {
			t.Fatal(err)
		}
		q, err := s.dashboardSemanticQuery(def, dash, &b)
		if err != nil {
			return nil, err
		}
		return &struct{ filters, params int }{len(q.Filters), len(q.Parameters)}, nil
	}

	got, err := run(`{"filters":[{"id":"f1","values":[5]},{"id":"f2","values":["a"]}],"parameters":[{"id":"p1","value":1.5},{"id":"p2","value":3}]}`)
	if err != nil {
		t.Fatal(err)
	}
	// f2 maps another model and p2 a model the query does not read: both ignored.
	if got.filters != 1 || got.params != 1 {
		t.Errorf("applied = %+v, want 1 filter and 1 parameter", got)
	}
	// A parameter left at its default is not sent on.
	if got, err := run(`{"parameters":[{"id":"p1","value":1}]}`); err != nil || got.params != 0 {
		t.Errorf("default parameter = %+v, %v", got, err)
	}
	for name, body := range map[string]string{
		"unknown filter":    `{"filters":[{"id":"zz","values":[1]}]}`,
		"duplicate filter":  `{"filters":[{"id":"f1","values":[1]},{"id":"f1","values":[2]}]}`,
		"wrong type":        `{"filters":[{"id":"f1","values":["a"]}]}`,
		"unknown parameter": `{"parameters":[{"id":"zz","value":1}]}`,
		"above max":         `{"parameters":[{"id":"p1","value":2.5}]}`,
		"below min":         `{"parameters":[{"id":"p1","value":-1}]}`,
	} {
		if _, err := run(body); status(err) != http.StatusBadRequest {
			t.Errorf("%s: err = %v, want 400", name, err)
		}
	}
}

func TestRequireQuestionSQLAuthoring(t *testing.T) {
	noSQL := NewServer(Deps{Authz: checkerFunc(func(p authz.Permission) error {
		if p == authz.QuerySQL {
			return authz.ErrDenied
		}
		return nil
	})})
	withSQL := NewServer(Deps{Authz: checkerFunc(func(authz.Permission) error { return nil })})
	sql := func(s string) json.RawMessage {
		return json.RawMessage(`{"kind":"sql","dataSourceId":"d","sql":"` + s + `","visualisation":{"type":"table"}}`)
	}
	semantic := json.RawMessage(`{"kind":"semantic","modelId":"m","query":{}}`)
	cases := []struct {
		name       string
		s          *Server
		next, prev json.RawMessage
		denied     bool
	}{
		{"new SQL without query.sql", noSQL, sql("SELECT 1"), nil, true},
		{"new SQL with query.sql", withSQL, sql("SELECT 1"), nil, false},
		{"changed SQL without query.sql", noSQL, sql("SELECT 2"), sql("SELECT 1"), true},
		{"unchanged SQL without query.sql", noSQL, sql("SELECT 1"), sql("SELECT 1"), false},
		{"semantic to SQL without query.sql", noSQL, sql("SELECT 1"), semantic, true},
		{"semantic without query.sql", noSQL, semantic, nil, false},
	}
	for _, c := range cases {
		err := c.s.requireQuestionSQLAuthoring(t.Context(), c.next, c.prev)
		if got := errors.Is(err, authz.ErrDenied); got != c.denied {
			t.Errorf("%s: denied = %v (%v), want %v", c.name, got, err, c.denied)
		}
	}
}
