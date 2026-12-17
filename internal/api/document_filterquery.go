// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package api

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"slices"
	"time"

	"github.com/AxelBroberg/kpivia/internal/content"
	"github.com/AxelBroberg/kpivia/internal/query"
	"github.com/AxelBroberg/kpivia/internal/schedule"
)

// Filters on the result of another query (ADR-0029). A stored semantic query
// may hold a filter {field, op: in_query | not_in_query, query, column}, or
// {field, op: cmp_query, cmp, query, column} that compares the field with the one value of another query. The
// semantic compiler does not know it: before compiling, the server runs the
// named stored query of the same document through the ordinary stored-query
// path as the caller (data source access, row and column policies, prompts and
// page filters apply to it as to any stored query), reads the values of one
// column and replaces the filter with a typed in or not_in filter. The query
// id, the column and the values only ever come from the stored definition.

// maxFilterQueryRuns bounds the inner queries one outer query may start,
// nested ones included.
const maxFilterQueryRuns = 20

// filterQueryFetch runs the inner stored query that the filter names, as the
// caller. path is the chain of queries from the outer one down to the inner.
type filterQueryFetch func(inner storedDocQuery, path []string) (*storedPart, error)

// resolveQueryFilters returns the stored semantic query with each of its
// in_query, not_in_query and cmp_query filters replaced by a typed filter. path is the
// chain of queries that led here (ending with the query itself). Nothing but
// the stored definition decides which query runs.
func resolveQueryFilters(raw json.RawMessage, definition json.RawMessage, path []string, fetch filterQueryFetch) (json.RawMessage, error) {
	refs := content.StoredQueryFilterRefs(raw)
	if len(refs) == 0 {
		return raw, nil
	}
	if len(refs) > content.MaxFilterQueriesPerQuery {
		return nil, clientError(http.StatusUnprocessableEntity, "The stored query has too many filters on the result of another query.")
	}
	var q map[string]json.RawMessage
	var list []json.RawMessage
	if json.Unmarshal(raw, &q) != nil || json.Unmarshal(q["filters"], &list) != nil {
		return nil, clientError(http.StatusUnprocessableEntity, "The stored query is not a semantic query.")
	}
	out := make([]json.RawMessage, 0, len(list))
	for _, f := range list {
		var ref content.QueryFilterRef
		if json.Unmarshal(f, &ref) != nil || !content.IsQueryFilterOp(ref.Op) {
			out = append(out, f)
			continue
		}
		replaced, err := resolveQueryFilter(ref, definition, path, fetch)
		if err != nil {
			return nil, err
		}
		out = append(out, replaced...)
	}
	var err error
	if q["filters"], err = json.Marshal(out); err != nil {
		return nil, err
	}
	return json.Marshal(q)
}

func resolveQueryFilter(ref content.QueryFilterRef, definition json.RawMessage, path []string, fetch filterQueryFetch) ([]json.RawMessage, error) {
	if ref.Field == "" {
		return nil, clientError(http.StatusUnprocessableEntity, "A filter on the result of another query has no field.")
	}
	inner := findStoredQuery(definition, ref.Query)
	if inner == nil {
		return nil, clientError(http.StatusUnprocessableEntity, "A filter refers to a query the document does not have.")
	}
	if slices.Contains(path, ref.Query) {
		return nil, clientError(http.StatusUnprocessableEntity, "A query cannot filter on its own result.")
	}
	if len(path) > content.MaxFilterQueryDepth {
		return nil, clientError(http.StatusUnprocessableEntity, "Filters on the result of another query are nested too deeply.")
	}
	if _, combined := content.ParseCombination(inner.Query); combined {
		return nil, clientError(http.StatusUnprocessableEntity, "A filter on the result of another query takes an ordinary semantic query, not a combined one.")
	}
	if _, isSQL := storedSQL(*inner); isSQL {
		return nil, clientError(http.StatusUnprocessableEntity, "A filter on the result of another query takes a semantic query, not SQL.")
	}
	part, err := fetch(*inner, append(slices.Clone(path), ref.Query))
	if err != nil {
		return nil, err
	}
	if part.truncated {
		return nil, clientError(http.StatusUnprocessableEntity, fmt.Sprintf("The query the filter on %q uses returns too many rows; narrow it first.", ref.Field))
	}
	col := 0
	if ref.Column != "" {
		col = slices.IndexFunc(part.columns, func(c query.Column) bool { return c.Name == ref.Column })
		if col < 0 {
			return nil, clientError(http.StatusUnprocessableEntity, "A filter uses a column the other query does not return.")
		}
	}
	if col >= len(part.columns) || col >= len(part.data) {
		return nil, clientError(http.StatusUnprocessableEntity, "The query a filter uses returns no column.")
	}
	if ref.Op == content.OpCmpQuery {
		return resolveScalarFilter(ref, part.columns[col], part.data[col])
	}
	vals, err := filterValuesFromColumn(part.columns[col], part.data[col], ref.Field)
	if err != nil {
		return nil, err
	}
	if len(vals) == 0 {
		if ref.Op == content.OpNotInQuery {
			// Nothing to exclude.
			return nil, nil
		}
		// Nothing can match. The compiler takes no empty list, so this is a
		// condition that is never true, whatever the type of the field.
		return neverTrue(ref.Field)
	}
	op := "in"
	if ref.Op == content.OpNotInQuery {
		op = "not_in"
	}
	return conditions(struct {
		Field  string            `json:"field"`
		Op     string            `json:"op"`
		Values []json.RawMessage `json:"values"`
	}{ref.Field, op, vals})
}

// neverTrue is a pair of conditions on the field that no row satisfies.
func neverTrue(field string) ([]json.RawMessage, error) {
	return conditions(
		map[string]any{"field": field, "op": "is_null"},
		map[string]any{"field": field, "op": "not_null"},
	)
}

// cmpOps maps the stored comparison of a scalar subquery to the operator of
// the semantic compiler.
var cmpOps = map[string]string{"eq": "eq", "ne": "neq", "gt": "gt", "gte": "gte", "lt": "lt", "lte": "lte"}

// resolveScalarFilter turns a cmp_query filter and the inner result column
// into an ordinary typed comparison with the single value of that column. No
// row, or a NULL, matches nothing; more than one row is an error, never a
// silent pick. Ordering comparisons need a number or date value.
func resolveScalarFilter(ref content.QueryFilterRef, col query.Column, cells []any) ([]json.RawMessage, error) {
	op, ok := cmpOps[ref.Cmp]
	if !ok {
		return nil, clientError(http.StatusUnprocessableEntity, "A comparison with the result of a query has no valid operator.")
	}
	switch len(cells) {
	case 0:
		return neverTrue(ref.Field)
	case 1:
	default:
		return nil, clientError(http.StatusUnprocessableEntity, "The query for a comparison returned more than one row.")
	}
	if op != "eq" && op != "neq" {
		switch col.Type {
		case "integer", "decimal", "float", "date", "timestamp", "time":
		default:
			return nil, clientError(http.StatusUnprocessableEntity, fmt.Sprintf("The column %q of type %s cannot be compared with %s; use a number or a date.", col.Name, col.Type, ref.Cmp))
		}
	}
	v, skip, err := filterCell(col, cells[0], ref.Field)
	if err != nil {
		return nil, err
	}
	if skip {
		// A NULL is equal to nothing and ordered against nothing.
		return neverTrue(ref.Field)
	}
	return conditions(struct {
		Field  string            `json:"field"`
		Op     string            `json:"op"`
		Values []json.RawMessage `json:"values"`
	}{ref.Field, op, []json.RawMessage{v}})
}

func conditions(cs ...any) ([]json.RawMessage, error) {
	out := make([]json.RawMessage, len(cs))
	for i, c := range cs {
		b, err := json.Marshal(c)
		if err != nil {
			return nil, err
		}
		out[i] = b
	}
	return out, nil
}

// filterValuesFromColumn turns the cells of a result column into the typed
// values of an in or not_in filter: NULLs are dropped (so NOT IN is safe),
// duplicates removed in order of first appearance, and more than
// content.MaxFilterQueryValues distinct values refused. Values stay plain
// typed JSON values; they are bound as parameters when the query compiles.
func filterValuesFromColumn(col query.Column, cells []any, field string) ([]json.RawMessage, error) {
	seen := map[string]bool{}
	var out []json.RawMessage
	for _, cell := range cells {
		b, skip, err := filterCell(col, cell, field)
		if err != nil {
			return nil, err
		}
		if skip || seen[string(b)] {
			continue
		}
		if len(out) >= content.MaxFilterQueryValues {
			return nil, clientError(http.StatusUnprocessableEntity, fmt.Sprintf("The query the filter on %q uses returns more than %d distinct values; narrow it first.", field, content.MaxFilterQueryValues))
		}
		seen[string(b)] = true
		out = append(out, b)
	}
	return out, nil
}

// filterCell turns one cell of a result column into a typed JSON filter
// value. skip is true for NULL. Json, binary and unknown column types and
// values that are not numbers where a number is expected are refused (422).
func filterCell(col query.Column, cell any, field string) (b json.RawMessage, skip bool, err error) {
	switch col.Type {
	case "string", "integer", "decimal", "float", "boolean", "date", "timestamp", "time":
	default:
		return nil, false, clientError(http.StatusUnprocessableEntity, fmt.Sprintf("The column %q of type %s cannot be used to filter %q.", col.Name, col.Type, field))
	}
	numeric := col.Type == "integer" || col.Type == "decimal" || col.Type == "float"
	switch v := cell.(type) {
	case nil:
		return nil, true, nil
	case string:
		if numeric {
			// Large integers and decimals travel as text; "NaN" and the like are no value.
			if !json.Valid([]byte(v)) || len(v) == 0 || (v[0] != '-' && (v[0] < '0' || v[0] > '9')) {
				return nil, false, clientError(http.StatusUnprocessableEntity, fmt.Sprintf("The column %q has a value that is not a number.", col.Name))
			}
			return json.RawMessage(v), false, nil
		}
		b, _ = json.Marshal(v)
	case bool:
		b, _ = json.Marshal(v)
	case int64:
		b, _ = json.Marshal(v)
	case float64:
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return nil, false, clientError(http.StatusUnprocessableEntity, fmt.Sprintf("The column %q has a value that is not a number.", col.Name))
		}
		b, _ = json.Marshal(v)
	case time.Time:
		b, _ = json.Marshal(v.UTC().Format(time.RFC3339Nano))
	default:
		return nil, false, clientError(http.StatusUnprocessableEntity, fmt.Sprintf("The column %q has values that cannot be used to filter %q.", col.Name, field))
	}
	return b, false, nil
}

// filterQueryState is what a run of one outer stored query shares with the
// inner queries its filters start: the chain of queries (to refuse cycles and
// depth) and a budget of inner runs.
type filterQueryState struct {
	path []string
	runs *int
}

// innerFilterRunner returns the fetch that runs inner queries of the document
// as the caller: the same prompt answers and page filters, no drill (a drill
// names the outer query's hierarchy), one result read in full.
func (s *Server) innerFilterRunner(ctx context.Context, item content.Item, given []promptAnswer, page []pageCondition, st filterQueryState) filterQueryFetch {
	return func(inner storedDocQuery, path []string) (*storedPart, error) {
		if *st.runs >= maxFilterQueryRuns {
			return nil, clientError(http.StatusUnprocessableEntity, "The query starts too many queries through its filters.")
		}
		*st.runs++
		r, err := s.storedQueryRequestAt(ctx, item, inner, given, page, nil, filterQueryState{path: path, runs: st.runs})
		if err != nil {
			return nil, err
		}
		x, err := s.deps.Queries.Run(ctx, s.principal(ctx), r)
		if err != nil {
			return nil, queryError(err)
		}
		cached, qid, started := x.Cached, x.ID, time.Now()
		tbl, err := schedule.CollectTable(ctx, x)
		if err != nil {
			return nil, queryError(err)
		}
		return &storedPart{columns: tbl.Columns, data: tbl.Data, truncated: tbl.Truncated, cached: cached, duration: time.Since(started), id: qid}, nil
	}
}
