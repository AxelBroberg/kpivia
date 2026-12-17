// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package content

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// Filters on the result of another query (ADR-0029, "Filter on the result of
// another query"). A stored semantic query of a document may carry, among its
// `filters`, a condition of the shape
//
//	{"field":"s.region","op":"in_query","query":"<queryId>","column":"<name>"}
//
// The semantic compiler does not know it: before compiling, the server runs
// the named query of the same document as the caller and replaces the
// condition with an ordinary typed in or not_in filter.

// Filter operators that take their values from another query.
const (
	OpInQuery    = "in_query"
	OpNotInQuery = "not_in_query"
	// OpCmpQuery compares the field with the single value another query
	// returns: {"field":..,"op":"cmp_query","cmp":"gt","query":..,"column":..}.
	OpCmpQuery = "cmp_query"
)

// CmpOps are the comparisons of a cmp_query filter.
var CmpOps = []string{"eq", "ne", "gt", "gte", "lt", "lte"}

// MaxFilterQueryDepth is how many queries deep a result may depend on
// another: a query that filters on another has depth 1, one whose inner query
// filters on a third has depth 2.
const MaxFilterQueryDepth = 2

// MaxFilterQueryValues is how many distinct, non-null values the result of the
// inner query may hold. More is an error, never a silent cut.
const MaxFilterQueryValues = 1000

// MaxFilterQueriesPerQuery bounds the filters of one stored query that take
// their values from another query.
const MaxFilterQueriesPerQuery = 5

// IsQueryFilterOp reports whether op takes its values from another query.
func IsQueryFilterOp(op string) bool {
	return op == OpInQuery || op == OpNotInQuery || op == OpCmpQuery
}

// QueryFilterRef is the stored shape of a filter on the result of another query.
type QueryFilterRef struct {
	Field  string `json:"field"`
	Op     string `json:"op"`
	Cmp    string `json:"cmp"`
	Query  string `json:"query"`
	Column string `json:"column"`
}

// StoredQueryFilterRefs returns the filters of a stored semantic query that
// take their values from another query, in order. Only the flat `filters` list
// is read; validateFilterQueries refuses the shape anywhere else.
func StoredQueryFilterRefs(stored json.RawMessage) []QueryFilterRef {
	var q struct {
		Filters []json.RawMessage `json:"filters"`
	}
	if json.Unmarshal(stored, &q) != nil {
		return nil
	}
	var out []QueryFilterRef
	for _, raw := range q.Filters {
		var f QueryFilterRef
		if json.Unmarshal(raw, &f) == nil && IsQueryFilterOp(f.Op) {
			out = append(out, f)
		}
	}
	return out
}

// validateFilterQueries checks the filters on the result of another query: a
// field, a query of the document that is an ordinary semantic query (never
// SQL, never a combination, never the query itself), a column that query
// returns, no cycle, at most MaxFilterQueryDepth levels, and no `values` or
// prompt next to it (the values come from the other query alone). The shape is
// only allowed in the flat `filters` list of a query.
func validateFilterQueries(d *documentDefinition) error {
	bad := func(id, format string, a ...any) error {
		return fmt.Errorf("%w: document query %s %s", ErrInvalid, id, fmt.Sprintf(format, a...))
	}
	byID := map[string]json.RawMessage{}
	for _, q := range d.Queries {
		byID[q.ID] = q.Query
	}
	// Reject the shape where it cannot be resolved, and collect the references.
	refs := map[string][]QueryFilterRef{}
	for _, q := range d.Queries {
		var w struct {
			Kind    string            `json:"kind"`
			Filters []json.RawMessage `json:"filters"`
			Where   json.RawMessage   `json:"where"`
		}
		if json.Unmarshal(q.Query, &w) != nil {
			continue
		}
		if _, isCombo := ParseCombination(q.Query); (w.Kind == "sql" || isCombo) && len(StoredQueryFilterRefs(q.Query)) > 0 {
			return bad(q.ID, "can only filter on another query when it is a semantic query")
		}
		if hasQueryFilterOp(w.Where, 0) {
			return bad(q.ID, "may filter on another query only in its filters, not in a filter group")
		}
		for _, raw := range w.Filters {
			var f struct {
				Op      string            `json:"op"`
				Values  json.RawMessage   `json:"values"`
				Prompt  string            `json:"prompt"`
				Filters []json.RawMessage `json:"filters"`
			}
			if json.Unmarshal(raw, &f) != nil {
				continue
			}
			if f.Op == "and" || f.Op == "or" {
				for _, k := range f.Filters {
					if hasQueryFilterOp(k, 0) {
						return bad(q.ID, "may filter on another query only in its filters, not in a filter group")
					}
				}
				continue
			}
			if IsQueryFilterOp(f.Op) && (len(f.Values) > 0 || f.Prompt != "") {
				return bad(q.ID, "takes the values of a filter on another query from that query only, not from values or a prompt")
			}
		}
		refs[q.ID] = StoredQueryFilterRefs(q.Query)
		if len(refs[q.ID]) > MaxFilterQueriesPerQuery {
			return bad(q.ID, "has at most %d filters on the result of another query", MaxFilterQueriesPerQuery)
		}
	}
	for _, q := range d.Queries {
		for _, f := range refs[q.ID] {
			if f.Field == "" || len(f.Field) > 200 {
				return bad(q.ID, "needs a field for its filter on another query")
			}
			inner, ok := byID[f.Query]
			if !ok {
				return bad(q.ID, "filters on a query the document does not have")
			}
			if f.Query == q.ID {
				return bad(q.ID, "cannot filter on its own result")
			}
			if _, isCombo := ParseCombination(inner); isCombo {
				return bad(q.ID, "filters on %s, a combined query; use an ordinary semantic query", f.Query)
			}
			cols, ok := semanticResultColumns(inner)
			if !ok {
				return bad(q.ID, "filters on %s, a SQL query; use a semantic query", f.Query)
			}
			if len(cols) == 0 {
				return bad(q.ID, "filters on %s, which selects no column", f.Query)
			}
			if f.Op == OpCmpQuery && !slices.Contains(CmpOps, f.Cmp) {
				return bad(q.ID, "compares with the result of %s using an operator that is none of %s", f.Query, strings.Join(CmpOps, ", "))
			}
			if f.Op != OpCmpQuery && f.Cmp != "" {
				return bad(q.ID, "takes cmp only for a comparison with the result of another query")
			}
			if f.Column != "" && !slices.ContainsFunc(cols, func(c resultColumn) bool { return c.name == f.Column }) {
				return bad(q.ID, "filters on a column that %s does not return", f.Query)
			}
		}
	}
	// Cycles and depth over the dependency graph.
	var depthOf func(id string, path []string) (int, error)
	depthOf = func(id string, path []string) (int, error) {
		if slices.Contains(path, id) {
			return 0, bad(path[0], "depends on its own result through %s", id)
		}
		path = append(slices.Clone(path), id)
		depth := 0
		for _, f := range refs[id] {
			dep, err := depthOf(f.Query, path)
			if err != nil {
				return 0, err
			}
			depth = max(depth, dep+1)
		}
		if depth > MaxFilterQueryDepth {
			return 0, bad(path[0], "filters on queries nested more than %d levels deep", MaxFilterQueryDepth)
		}
		return depth, nil
	}
	for _, q := range d.Queries {
		if len(refs[q.ID]) == 0 {
			continue
		}
		if _, err := depthOf(q.ID, nil); err != nil {
			return err
		}
	}
	return nil
}

// hasQueryFilterOp reports whether a filter node, or any member of a group,
// takes its values from another query. depth bounds the walk.
func hasQueryFilterOp(raw json.RawMessage, depth int) bool {
	if len(raw) == 0 || depth > maxPromptTreeDepth {
		return depth > maxPromptTreeDepth
	}
	var n struct {
		Op      string            `json:"op"`
		Filters []json.RawMessage `json:"filters"`
	}
	if json.Unmarshal(raw, &n) != nil {
		return false
	}
	if IsQueryFilterOp(n.Op) {
		return true
	}
	for _, k := range n.Filters {
		if hasQueryFilterOp(k, depth+1) {
			return true
		}
	}
	return false
}
