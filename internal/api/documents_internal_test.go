// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package api

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/AxelBroberg/kpivia/internal/authz"
)

func TestRequireSQLAuthoring(t *testing.T) {
	noSQL := NewServer(Deps{Authz: checkerFunc(func(p authz.Permission) error {
		if p == authz.QuerySQL {
			return authz.ErrDenied
		}
		return nil
	})})
	withSQL := NewServer(Deps{Authz: checkerFunc(func(authz.Permission) error { return nil })})
	def := func(sql string) json.RawMessage {
		return json.RawMessage(`{"queries":[{"id":"a","query":{"kind":"semantic","measures":["m.x"]}},{"id":"b","query":{"kind":"sql","dataSourceId":"d","sql":"` + sql + `"}}]}`)
	}
	semanticOnly := json.RawMessage(`{"queries":[{"id":"a","query":{"measures":["m.x"]}}]}`)
	withVars := func(vars string) json.RawMessage {
		return json.RawMessage(`{"queries":[{"id":"b","query":{"kind":"sql","dataSourceId":"d","sql":"SELECT {{a}}","variables":` + vars + `}}]}`)
	}
	cases := []struct {
		name       string
		s          *Server
		next, prev json.RawMessage
		denied     bool
	}{
		{"new SQL without query.sql", noSQL, def("SELECT 1"), nil, true},
		{"new SQL with query.sql", withSQL, def("SELECT 1"), nil, false},
		{"changed SQL without query.sql", noSQL, def("SELECT 2"), def("SELECT 1"), true},
		{"unchanged SQL without query.sql", noSQL, def("SELECT 1"), def("SELECT 1"), false},
		{"changed variable default without query.sql", noSQL, withVars(`[{"name":"a","type":"number","default":2}]`), withVars(`[{"name":"a","type":"number","default":1}]`), true},
		{"unchanged variables without query.sql", noSQL, withVars(`[{"name":"a","type":"number","default":1}]`), withVars(`[{"name":"a","type":"number","default":1}]`), false},
		{"semantic only without query.sql", noSQL, semanticOnly, nil, false},
	}
	for _, c := range cases {
		err := c.s.requireSQLAuthoring(t.Context(), c.next, c.prev)
		if got := errors.Is(err, authz.ErrDenied); got != c.denied {
			t.Errorf("%s: denied = %v (%v), want %v", c.name, got, err, c.denied)
		}
	}
}
