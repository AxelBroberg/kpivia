// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Package report holds what report running needs besides layout and output:
// parameter values and their binding into dataset queries (ADR-0028).
package report

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// ErrParam is returned for unknown or badly typed parameter values.
var ErrParam = errors.New("report: invalid parameter")

// MaxParamValueLen bounds one supplied value.
const MaxParamValueLen = 500

type declared struct {
	Name    string          `json:"name"`
	Type    string          `json:"type"`
	Default json.RawMessage `json:"default"`
}

// ResolveParams returns the value of every parameter declared by the report
// definition: a supplied "name=value" wins over the declared default, and a
// parameter without either is nil. Values are typed (number, boolean, date
// as YYYY-MM-DD text, or text) and unknown names are refused.
func ResolveParams(definition json.RawMessage, supplied []string) (map[string]any, error) {
	var d struct {
		Parameters []declared `json:"parameters"`
	}
	if err := json.Unmarshal(definition, &d); err != nil {
		return nil, fmt.Errorf("%w: definition", ErrParam)
	}
	byName := make(map[string]declared, len(d.Parameters))
	out := make(map[string]any, len(d.Parameters))
	for _, p := range d.Parameters {
		byName[p.Name] = p
		out[p.Name] = nil
		if len(p.Default) > 0 && string(p.Default) != "null" {
			var raw any
			if err := json.Unmarshal(p.Default, &raw); err == nil {
				if v, err := coerce(p, fmt.Sprint(raw)); err == nil {
					out[p.Name] = v
				}
			}
		}
	}
	seen := map[string]bool{}
	for _, kv := range supplied {
		name, val, ok := strings.Cut(kv, "=")
		p, known := byName[name]
		if !ok || !known || seen[name] {
			return nil, fmt.Errorf("%w: %q is not a declared parameter or is given twice", ErrParam, truncate(name))
		}
		seen[name] = true
		v, err := coerce(p, val)
		if err != nil {
			return nil, err
		}
		out[name] = v
	}
	return out, nil
}

func truncate(s string) string {
	if len(s) > 40 {
		return s[:40]
	}
	return s
}

func coerce(p declared, val string) (any, error) {
	if len(val) > MaxParamValueLen {
		return nil, fmt.Errorf("%w: %s is too long", ErrParam, p.Name)
	}
	switch p.Type {
	case "number":
		f, err := strconv.ParseFloat(strings.TrimSpace(val), 64)
		if err != nil {
			return nil, fmt.Errorf("%w: %s must be a number", ErrParam, p.Name)
		}
		return f, nil
	case "boolean":
		b, err := strconv.ParseBool(strings.TrimSpace(val))
		if err != nil {
			return nil, fmt.Errorf("%w: %s must be true or false", ErrParam, p.Name)
		}
		return b, nil
	case "date":
		if _, err := time.Parse(time.DateOnly, val); err != nil {
			return nil, fmt.Errorf("%w: %s must be a date as YYYY-MM-DD", ErrParam, p.Name)
		}
		return val, nil
	}
	return val, nil
}

// Bind replaces every string "@name" in a dataset query, where name is a
// parameter, by the parameter's typed value. The result is parsed by the
// semantic layer like any query, so values are bound there and never
// interpolated into SQL. A "@name" that is not a parameter stays as text.
func Bind(query json.RawMessage, params map[string]any) (json.RawMessage, error) {
	var v any
	if err := json.Unmarshal(query, &v); err != nil {
		return nil, fmt.Errorf("%w: dataset query", ErrParam)
	}
	return json.Marshal(bind(v, params))
}

func bind(v any, params map[string]any) any {
	switch x := v.(type) {
	case string:
		if name, ok := strings.CutPrefix(x, "@"); ok {
			if val, ok := params[name]; ok {
				return val
			}
		}
	case []any:
		for i := range x {
			x[i] = bind(x[i], params)
		}
	case map[string]any:
		for k := range x {
			x[k] = bind(x[k], params)
		}
	}
	return v
}
