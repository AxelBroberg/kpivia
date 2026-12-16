// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package api

import (
	"errors"
	"net/http"
	"testing"

	"github.com/AxelBroberg/kpivia/internal/authz"
	"github.com/AxelBroberg/kpivia/internal/semantic"
	"github.com/AxelBroberg/kpivia/internal/semantic/store"
)

func TestRequireRawSQL(t *testing.T) {
	noSQL := checkerFunc(func(p authz.Permission) error {
		if p == authz.QuerySQL {
			return authz.ErrDenied
		}
		return nil
	})
	plain := &semantic.Model{Name: "m", Dimensions: []*semantic.Dimension{{Name: "a", Type: semantic.TypeString}}}
	raw := []*semantic.Model{
		{Name: "m", SQL: "SELECT 1 AS a"},
		{Name: "m", Dimensions: []*semantic.Dimension{nil, {Name: "a", Type: semantic.TypeString, Expr: "upper(${a})"}}},
		{Name: "m", Measures: []*semantic.Measure{{Name: "x", Agg: semantic.AggSum, Expr: "${a} * 2"}}},
	}
	s := NewServer(Deps{Authz: noSQL})
	if err := s.requireRawSQL(t.Context(), plain); err != nil {
		t.Errorf("plain model: %v", err)
	}
	for i, m := range raw {
		if err := s.requireRawSQL(t.Context(), m); !errors.Is(err, authz.ErrDenied) {
			t.Errorf("raw model %d without query.sql: %v", i, err)
		}
	}
	all := NewServer(Deps{Authz: checkerFunc(func(authz.Permission) error { return nil })})
	if err := all.requireRawSQL(t.Context(), raw[0]); err != nil {
		t.Errorf("with query.sql: %v", err)
	}
	if err := NewServer(Deps{}).requireRawSQL(t.Context(), raw[0]); !errors.Is(err, authz.ErrDenied) {
		t.Errorf("no checker: %v", err)
	}
}

func TestSemanticProblem(t *testing.T) {
	cases := []struct {
		err    error
		status int
		code   string
	}{
		{store.ErrNotFound, http.StatusNotFound, "not_found"},
		{store.ErrConflict, http.StatusConflict, "conflict"},
		{&semantic.ValidationError{}, http.StatusUnprocessableEntity, "invalid_model"},
		{&policyValidationError{err: &semantic.ValidationError{}}, http.StatusUnprocessableEntity, "invalid_policies"},
		{errors.Join(semantic.ErrPolicyDenied, semantic.ErrInvalidQuery), http.StatusForbidden, "policy_denied"},
		{semantic.ErrInvalidQuery, http.StatusUnprocessableEntity, "invalid_query"},
		{&badRequestError{msg: "x"}, http.StatusBadRequest, "invalid_request"},
	}
	for _, c := range cases {
		p, ok := semanticProblem(c.err)
		if !ok || p.Status != c.status || p.Code != c.code {
			t.Errorf("%v: %d %q, want %d %q", c.err, p.Status, p.Code, c.status, c.code)
		}
	}
	if _, ok := semanticProblem(errors.New("db down")); ok {
		t.Error("internal error mapped to a client problem")
	}
}
