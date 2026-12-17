// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"slices"

	"github.com/AxelBroberg/kpivia/internal/content"
)

// drillRequest is a viewer's drill down a hierarchy of the document: the
// values of the levels already drilled through, from the query's own level.
type drillRequest struct {
	HierarchyID string
	Values      []json.RawMessage
}

// drillQuery returns the stored semantic query drilled down one hierarchy.
// The stored query must group by exactly one level i of the hierarchy. For
// the n values it gains an equality filter on level i+j for each value j, and
// groups by level i+n in place of level i. This is all a drill can do: the
// client names a hierarchy of the stored document and plain values, never a
// field, filter operator or query, so the run stays a stored query (ADR-0029).
func drillQuery(stored json.RawMessage, hierarchies []content.DocumentHierarchy, d drillRequest) (json.RawMessage, error) {
	bad := func(msg string) error { return clientError(http.StatusBadRequest, msg) }
	var h *content.DocumentHierarchy
	for i := range hierarchies {
		if hierarchies[i].ID == d.HierarchyID {
			h = &hierarchies[i]
			break
		}
	}
	if h == nil {
		return nil, bad("The document has no such hierarchy.")
	}
	n := len(d.Values)
	if n == 0 || n >= len(h.Levels) {
		return nil, bad("The drill does not fit the hierarchy.")
	}
	values := make([]any, n)
	for i, raw := range d.Values {
		v, err := drillValue(raw)
		if err != nil {
			return nil, bad("A drill value " + err.Error() + ".")
		}
		values[i] = v
	}
	var q map[string]json.RawMessage
	if json.Unmarshal(stored, &q) != nil {
		return nil, clientError(http.StatusUnprocessableEntity, "The stored query is not a semantic query.")
	}
	var dims []map[string]json.RawMessage
	if raw, ok := q["dimensions"]; ok && json.Unmarshal(raw, &dims) != nil {
		return nil, clientError(http.StatusUnprocessableEntity, "The stored query is not a semantic query.")
	}
	at, start := -1, -1
	for i, dim := range dims {
		var field string
		if json.Unmarshal(dim["field"], &field) != nil {
			return nil, clientError(http.StatusUnprocessableEntity, "The stored query is not a semantic query.")
		}
		if l := slices.Index(h.Levels, field); l >= 0 {
			if at >= 0 {
				return nil, bad("The query groups by more than one level of the hierarchy.")
			}
			at, start = i, l
		}
	}
	if at < 0 {
		return nil, bad("The query does not group by a level of the hierarchy.")
	}
	if start+n >= len(h.Levels) {
		return nil, bad("There is no level below that to drill into.")
	}
	next := h.Levels[start+n]
	for _, dim := range dims {
		var field string
		_ = json.Unmarshal(dim["field"], &field)
		if field == next {
			return nil, bad("The query already groups by the level below.")
		}
	}
	// The dimension changes level; a time grain belongs to the old field.
	prev := h.Levels[start]
	field, err := json.Marshal(next)
	if err != nil {
		return nil, err
	}
	dims[at] = map[string]json.RawMessage{"field": field}
	if q["dimensions"], err = json.Marshal(dims); err != nil {
		return nil, err
	}
	var filters []json.RawMessage
	if raw, ok := q["filters"]; ok && json.Unmarshal(raw, &filters) != nil {
		return nil, clientError(http.StatusUnprocessableEntity, "The stored query is not a semantic query.")
	}
	for i, v := range values {
		f, err := json.Marshal(struct {
			Field  string `json:"field"`
			Op     string `json:"op"`
			Values []any  `json:"values"`
		}{h.Levels[start+i], "eq", []any{v}})
		if err != nil {
			return nil, err
		}
		filters = append(filters, f)
	}
	if q["filters"], err = json.Marshal(filters); err != nil {
		return nil, err
	}
	// A sort on the level that was replaced follows the new level.
	if raw, ok := q["sort"]; ok {
		var sorts []map[string]json.RawMessage
		if json.Unmarshal(raw, &sorts) != nil {
			return nil, clientError(http.StatusUnprocessableEntity, "The stored query is not a semantic query.")
		}
		for _, s := range sorts {
			var f string
			if json.Unmarshal(s["field"], &f) == nil && f == prev {
				s["field"] = field
				delete(s, "grain")
			}
		}
		if q["sort"], err = json.Marshal(sorts); err != nil {
			return nil, err
		}
	}
	return json.Marshal(q)
}

// drillValue checks that a drill value is text, a finite number or a boolean
// and returns it as the semantic query takes it.
func drillValue(raw json.RawMessage) (any, error) {
	typ := "text"
	switch t := bytes.TrimSpace(raw); {
	case len(t) > 0 && (t[0] == '-' || (t[0] >= '0' && t[0] <= '9')):
		typ = "number"
	case string(t) == "true" || string(t) == "false":
		typ = "boolean"
	}
	v, err := content.CheckPromptValue(typ, raw)
	if err != nil {
		return nil, err
	}
	return v, nil
}
