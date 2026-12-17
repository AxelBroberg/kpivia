// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/AxelBroberg/kpivia/internal/content"
	"github.com/AxelBroberg/kpivia/internal/semantic"
)

// bindSQLVariables turns the `{{name}}` placeholders of a stored statement
// into the parameter placeholders of the data source's dialect and returns
// the values in order. The statement is the stored one; the values are the
// viewer's prompt answers or the declared defaults, checked against the
// declared type, and are only ever passed as bound arguments (the same
// markers and BindParams that compiled semantic queries use), never written
// into the SQL text. A statement without placeholders is returned unchanged.
func (s *Server) bindSQLVariables(ctx context.Context, dataSourceID uuid.UUID, sql string, vars []content.SQLVariable, prompts []content.DocumentPrompt, answers map[string][]any) (string, []any, error) {
	if found, _ := content.ScanSQLPlaceholders(sql); len(found) == 0 {
		return sql, nil, nil
	}
	d, err := s.sourceDialect(ctx, dataSourceID)
	if err != nil {
		return "", nil, err
	}
	return bindSQL(d, sql, vars, prompts, answers)
}

// bindSQL is bindSQLVariables for a known dialect.
func bindSQL(d semantic.Dialect, sql string, vars []content.SQLVariable, prompts []content.DocumentPrompt, answers map[string][]any) (string, []any, error) {
	found, _ := content.ScanSQLPlaceholders(sql)
	if len(found) == 0 {
		return sql, nil, nil
	}
	values, err := sqlVariableValues(vars, prompts, answers)
	if err != nil {
		return "", nil, err
	}
	// A marker replaces each placeholder; its number indexes the argument.
	var b strings.Builder
	args := make([]any, 0, len(found))
	last := 0
	for _, f := range found {
		v, ok := values[f.Name]
		if !ok {
			return "", nil, clientError(http.StatusUnprocessableEntity, fmt.Sprintf("The stored query uses the undeclared variable %q.", f.Name))
		}
		b.WriteString(sql[last:f.Start])
		b.WriteString(semantic.ParamMarker(len(args)))
		args = append(args, v)
		last = f.End
	}
	b.WriteString(sql[last:])
	out, bound, err := semantic.BindParams(d, b.String(), args)
	if err != nil {
		return "", nil, clientError(http.StatusUnprocessableEntity, "The stored statement cannot take variables.")
	}
	return out, bound, nil
}

// sourceDialect returns the parameter dialect of a data source.
func (s *Server) sourceDialect(ctx context.Context, id uuid.UUID) (semantic.Dialect, error) {
	if s.deps.DataSources == nil {
		return nil, errNoDataSources
	}
	src, err := s.deps.DataSources.Get(ctx, id)
	if err != nil {
		return nil, dataSourceError(err)
	}
	d, err := s.dialectOf(src.Kind)
	if err != nil {
		return nil, clientError(http.StatusUnprocessableEntity, fmt.Sprintf("SQL variables are not supported for %q data sources.", src.Kind))
	}
	return d, nil
}

// sqlVariableValues resolves each declared variable to the Go value that is
// bound: the answer of its prompt, else its default. A variable with neither
// is a client error naming it, and nothing runs.
func sqlVariableValues(vars []content.SQLVariable, prompts []content.DocumentPrompt, answers map[string][]any) (map[string]any, error) {
	label := map[string]string{}
	for _, p := range prompts {
		label[p.ID] = p.Label
	}
	out := make(map[string]any, len(vars))
	for _, v := range vars {
		var raw any
		if v.Prompt != "" {
			if a := answers[v.Prompt]; len(a) == 1 {
				raw = a[0]
			}
		}
		if raw == nil && len(v.Default) > 0 && string(v.Default) != "null" {
			d, err := content.CheckPromptValue(v.Type, v.Default)
			if err != nil {
				return nil, clientError(http.StatusUnprocessableEntity, fmt.Sprintf("The default of the variable %q %s.", v.Name, err))
			}
			raw = d
		}
		if raw == nil {
			if v.Prompt != "" {
				return nil, clientError(http.StatusBadRequest, fmt.Sprintf("The variable %q needs an answer to the prompt %q.", v.Name, label[v.Prompt]))
			}
			return nil, clientError(http.StatusUnprocessableEntity, fmt.Sprintf("The variable %q has no value.", v.Name))
		}
		bound, err := sqlArg(v.Type, raw)
		if err != nil {
			return nil, clientError(http.StatusBadRequest, fmt.Sprintf("The variable %q %s.", v.Name, err))
		}
		out[v.Name] = bound
	}
	return out, nil
}

// sqlArg converts a checked prompt value to the argument type the drivers
// bind: string, int64 or float64, bool or time.Time.
func sqlArg(typ string, v any) (any, error) {
	switch typ {
	case "number":
		n, ok := v.(json.Number)
		if !ok {
			return nil, fmt.Errorf("takes a number")
		}
		if i, err := n.Int64(); err == nil {
			return i, nil
		}
		f, err := n.Float64()
		if err != nil {
			return nil, fmt.Errorf("takes a finite number")
		}
		return f, nil
	case "date":
		s, _ := v.(string)
		for _, layout := range []string{time.DateOnly, time.RFC3339Nano} {
			if t, err := time.Parse(layout, s); err == nil {
				return t, nil
			}
		}
		return nil, fmt.Errorf("takes a date")
	case "boolean":
		b, ok := v.(bool)
		if !ok {
			return nil, fmt.Errorf("takes true or false")
		}
		return b, nil
	}
	s, ok := v.(string)
	if !ok {
		return nil, fmt.Errorf("takes text")
	}
	return s, nil
}
