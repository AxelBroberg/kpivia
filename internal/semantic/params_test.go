// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package semantic_test

import (
	"errors"
	"math"
	"strings"
	"testing"

	"github.com/AxelBroberg/kpivia/internal/semantic"
	"github.com/AxelBroberg/kpivia/internal/semantic/dialect/postgres"
)

const paramModel = `
version: 1
models:
  - name: sales
    data_source: warehouse
    table: {name: sales}
    measures:
      - {name: revenue, agg: sum, column: amount}
    parameters:
      - {name: growth, type: number, default: 0.05, min: -1, max: 1}
      - {name: months, type: integer, default: 12, min: 1, max: 60}
    metrics:
      - {name: forecast, type: derived, expr: "${revenue} * (1 + ${param:growth}) * ${param:months}"}
`

func paramProject(t *testing.T, yaml string) (*semantic.Project, semantic.Issues) {
	t.Helper()
	p, err := semantic.ParseYAML([]byte(yaml))
	if err != nil {
		t.Fatal(err)
	}
	return p, semantic.Validate(p, semantic.ValidateOptions{})
}

func TestWhatIfParametersAreBound(t *testing.T) {
	p, issues := paramProject(t, paramModel)
	if issues.HasErrors() {
		t.Fatal(issues)
	}
	d := postgres.New()
	c, err := semantic.Compile(p, d, &semantic.Query{Measures: []string{"sales.forecast"}}, semantic.CompileOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Args) != 2 || c.Args[0] != 0.05 || c.Args[1] != float64(12) {
		t.Errorf("defaults not bound: %v", c.Args)
	}
	c2, err := semantic.Compile(p, d, &semantic.Query{
		Measures:   []string{"sales.forecast"},
		Parameters: map[string]any{"sales.growth": 0.2},
	}, semantic.CompileOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if c2.Args[0] != 0.2 || c2.SQL != c.SQL {
		t.Errorf("value changed the SQL text or was not used: %v", c2.Args)
	}
	if c.CacheKey() == c2.CacheKey() {
		t.Error("different parameter values must not share a cache entry")
	}
	if strings.Contains(c2.SQL, "0.2") {
		t.Errorf("value interpolated into SQL: %s", c2.SQL)
	}
}

func TestWhatIfParameterErrors(t *testing.T) {
	p, _ := paramProject(t, paramModel)
	cases := map[string]map[string]any{
		"unknown":       {"sales.nope": 1.0},
		"unqualified":   {"growth": 0.1},
		"out of range":  {"sales.growth": 5.0},
		"not whole":     {"sales.months": 2.5},
		"wrong type":    {"sales.growth": "0.1"},
		"unknown model": {"other.growth": 0.1},
		"below minimum": {"sales.months": 0.0},
		"not finite":    {"sales.growth": math.Inf(1)},
	}
	for name, params := range cases {
		_, err := semantic.Compile(p, postgres.New(), &semantic.Query{Measures: []string{"sales.revenue"}, Parameters: params}, semantic.CompileOptions{})
		if !errors.Is(err, semantic.ErrInvalidQuery) {
			t.Errorf("%s: got %v, want ErrInvalidQuery", name, err)
		}
	}
}

func TestWhatIfParameterValidation(t *testing.T) {
	bad := map[string]string{
		"undeclared use": strings.Replace(paramModel, "${param:growth}", "${param:growht}", 1),
		"bad default":    strings.Replace(paramModel, "default: 0.05", "default: 5", 1),
		"bad type":       strings.Replace(paramModel, "type: integer", "type: text", 1),
		"min above max":  strings.Replace(paramModel, "min: -1, max: 1", "min: 2, max: 1", 1),
	}
	for name, y := range bad {
		if _, issues := paramProject(t, y); !issues.HasErrors() {
			t.Errorf("%s: expected a validation error", name)
		}
	}
}
