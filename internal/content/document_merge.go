// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package content

import (
	"encoding/json"
	"fmt"
	"strings"
)

// Items of a block's data assignment that are not a plain result column of
// the block's own query: "m:<name>" is a merged dimension and
// "q:<queryId>:<column>" a column of another query (ADR-0029).
const (
	mergedItemPrefix = "m:"
	queryItemPrefix  = "q:"
	// variableItemPrefix marks "v:<variableId>", a calculated column defined
	// by one of the document's variables.
	variableItemPrefix = "v:"
)

// semanticDimensionColumns returns the result column names of the
// dimensions of a stored semantic query ("field", or "field__grain" for a
// time grain); ok is false for a SQL query, whose columns are only known
// when it runs.
func semanticDimensionColumns(query json.RawMessage) (cols map[string]bool, ok bool) {
	var q struct {
		Kind       string          `json:"kind"`
		SQL        json.RawMessage `json:"sql"`
		Dimensions []struct {
			Field string `json:"field"`
			Grain string `json:"grain"`
		} `json:"dimensions"`
	}
	// The columns of a combined query are those of its operands, which merge
	// keys can name directly.
	if json.Unmarshal(query, &q) != nil || q.Kind == "sql" || q.Kind == KindCombine || len(q.SQL) > 0 {
		return nil, false
	}
	cols = map[string]bool{}
	for _, d := range q.Dimensions {
		name := d.Field
		if d.Grain != "" {
			name += "__" + d.Grain
		}
		cols[name] = true
	}
	return cols, true
}

// validateMergeKeys checks the merged dimensions of a document: unique
// names, at most MaxDocumentMergeKeys, and each key joins at least two
// fields of different queries. A field of a semantic query must be one of
// its dimensions; the columns of a SQL query are only known when it runs.
func validateMergeKeys(d *documentDefinition, queries map[string]bool) error {
	bad := func(format string, a ...any) error {
		return fmt.Errorf("%w: document merge keys %s", ErrInvalid, fmt.Sprintf(format, a...))
	}
	if len(d.MergeKeys) > MaxDocumentMergeKeys {
		return bad("are at most %d", MaxDocumentMergeKeys)
	}
	dims := map[string]map[string]bool{}
	for _, q := range d.Queries {
		if cols, ok := semanticDimensionColumns(q.Query); ok {
			dims[q.ID] = cols
		}
	}
	names := map[string]bool{}
	for _, m := range d.MergeKeys {
		if m.Name == "" || len(m.Name) > 200 || names[m.Name] {
			return bad("need a unique name of 1 to 200 characters")
		}
		names[m.Name] = true
		from := map[string]bool{}
		for _, f := range m.Fields {
			if !queries[f.QueryID] || f.Field == "" || len(f.Field) > 200 {
				return bad("%q: every field must refer to a defined query and name a column", m.Name)
			}
			if cols, semantic := dims[f.QueryID]; semantic && !cols[f.Field] {
				return bad("%q: %q is not a dimension of query %s", m.Name, f.Field, f.QueryID)
			}
			if from[f.QueryID] {
				return bad("%q: takes at most one field of a query", m.Name)
			}
			from[f.QueryID] = true
		}
		if len(from) < 2 {
			return bad("%q: needs fields of at least two different queries", m.Name)
		}
	}
	return nil
}

// checkAssignmentRefs checks that the "m:", "q:" and "v:" items of a block's
// data assignment name a merged dimension, query or variable of the document.
func checkAssignmentRefs(assignment json.RawMessage, queries, merged, variables map[string]bool) error {
	if len(assignment) == 0 || string(assignment) == "null" {
		return nil
	}
	var slots map[string]json.RawMessage
	if json.Unmarshal(assignment, &slots) != nil {
		return nil // the caller reports the wrong shape
	}
	for _, raw := range slots {
		var items []string
		if json.Unmarshal(raw, &items) != nil {
			continue
		}
		for _, it := range items {
			if name, ok := strings.CutPrefix(it, mergedItemPrefix); ok && !merged[name] {
				return fmt.Errorf("refers to an unknown merged dimension")
			}
			if id, ok := strings.CutPrefix(it, variableItemPrefix); ok && !variables[id] {
				return fmt.Errorf("refers to an unknown variable")
			}
			if rest, ok := strings.CutPrefix(it, queryItemPrefix); ok {
				id, _, found := strings.Cut(rest, ":")
				if !found || !queries[id] {
					return fmt.Errorf("refers to an unknown query")
				}
			}
		}
	}
	return nil
}
