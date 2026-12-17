// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package api

import (
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/AxelBroberg/kpivia/internal/content"
	"github.com/AxelBroberg/kpivia/internal/semantic"
)

// maxCascadeParentValues bounds the parent answer a request may carry.
const maxCascadeParentValues = 50

// cascadeFilter builds the filter that narrows the list of a cascading prompt
// (ADR-0029) for a viewer: the child prompt is named by its ID, found in the
// saved document, and the filter is built on the parent prompt's own stored
// field. The request supplies only the child prompt ID and the parent's
// answer; never a field, an operator or SQL. The answers are read by the
// parent's stored type and travel as typed values, which the semantic layer
// binds as parameters. It returns nil when the list is not narrowed (no
// promptId, or the parent has no answer yet).
func cascadeFilter(definition json.RawMessage, field, promptID string, parent []string) (*semantic.QueryFilter, error) {
	if promptID == "" {
		if len(parent) > 0 {
			return nil, clientError(http.StatusBadRequest, "A parent answer needs the promptId it narrows.")
		}
		return nil, nil
	}
	prompts := content.DocumentPrompts(definition)
	find := func(id string) (content.DocumentPrompt, bool) {
		for _, p := range prompts {
			if p.ID == id {
				return p, true
			}
		}
		return content.DocumentPrompt{}, false
	}
	fieldOf := func(p content.DocumentPrompt) (string, bool) {
		v := p.Values
		if v == nil || v.Kind != "field" || v.Model == "" || v.Field == "" {
			return "", false
		}
		return v.Model + "." + v.Field, true
	}
	notFound := clientError(http.StatusNotFound, "The document does not narrow the values of that field by that prompt.")
	child, ok := find(promptID)
	if !ok || child.DependsOn == "" {
		return nil, notFound
	}
	if f, ok := fieldOf(child); !ok || f != field {
		return nil, notFound
	}
	par, ok := find(child.DependsOn)
	if !ok {
		return nil, notFound
	}
	parentField, ok := fieldOf(par)
	if !ok {
		return nil, notFound
	}
	if len(parent) == 0 {
		return nil, nil
	}
	if len(parent) > maxCascadeParentValues {
		return nil, clientError(http.StatusBadRequest, fmt.Sprintf("A parent answer has at most %d values.", maxCascadeParentValues))
	}
	raws := make([]json.RawMessage, 0, len(parent))
	for _, s := range parent {
		raw, err := parentRaw(par.Type, s)
		if err != nil {
			return nil, err
		}
		raws = append(raws, raw)
	}
	vals, err := content.CheckPromptValues(par, raws)
	if err != nil {
		return nil, clientError(http.StatusBadRequest, "The parent answer "+err.Error()+".")
	}
	op := semantic.OpIn
	if len(vals) == 1 {
		op = semantic.OpEq
	}
	return &semantic.QueryFilter{Field: parentField, Op: op, Values: vals}, nil
}

// parentRaw reads one query parameter as a JSON value of the parent's stored
// type; the type check itself is content.CheckPromptValue's.
func parentRaw(typ, s string) (json.RawMessage, error) {
	switch typ {
	case "number", "boolean":
		// Only a JSON number or literal passes; anything else fails the check.
		if !json.Valid([]byte(s)) {
			return nil, clientError(http.StatusBadRequest, "The parent answer does not fit the parent prompt's type.")
		}
		return json.RawMessage(s), nil
	}
	b, err := json.Marshal(s)
	if err != nil {
		return nil, clientError(http.StatusBadRequest, "The parent answer is not valid text.")
	}
	return b, nil
}
