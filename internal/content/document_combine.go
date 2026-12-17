// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package content

import (
	"encoding/json"
	"fmt"
	"slices"
)

// KindCombine is the kind of a stored document query that combines the
// results of two other stored semantic queries of the document with a set
// operation (ADR-0029, "Combined queries"). It stores no SQL: at run time the
// server runs each operand as the caller and combines the rows in memory.
const KindCombine = "combine"

// MaxCombineDepth is how deep combinations may nest: a combination of two
// ordinary queries has depth 1, a combination of combinations depth 2.
const MaxCombineDepth = 2

// CombineOps are the set operations of a combined query.
var CombineOps = []string{"union", "union_all", "intersect", "except"}

// Combination is the stored shape of a combined query:
// {"kind":"combine","op":"union","left":"<queryId>","right":"<queryId>"}.
type Combination struct {
	Op    string `json:"op"`
	Left  string `json:"left"`
	Right string `json:"right"`
}

// ParseCombination reads a stored query as a combination; ok is false when
// it is any other kind of query.
func ParseCombination(query json.RawMessage) (c Combination, ok bool) {
	var q struct {
		Kind string `json:"kind"`
		Combination
	}
	if json.Unmarshal(query, &q) != nil || q.Kind != KindCombine {
		return Combination{}, false
	}
	return q.Combination, true
}

// resultColumn is one column a stored query returns, derived from its
// definition: the result column name and whether it is a dimension or a
// measure (the engine returns dimensions first, then measures).
type resultColumn struct {
	name string
	kind string
}

// semanticResultColumns derives the columns of a stored semantic query from
// its definition; ok is false for a SQL query.
func semanticResultColumns(query json.RawMessage) (cols []resultColumn, ok bool) {
	var q struct {
		Kind       string          `json:"kind"`
		SQL        json.RawMessage `json:"sql"`
		Measures   []string        `json:"measures"`
		Dimensions []struct {
			Field string `json:"field"`
			Grain string `json:"grain"`
		} `json:"dimensions"`
	}
	if json.Unmarshal(query, &q) != nil || q.Kind == "sql" || len(q.SQL) > 0 {
		return nil, false
	}
	for _, d := range q.Dimensions {
		name := d.Field
		if d.Grain != "" {
			name += "__" + d.Grain
		}
		cols = append(cols, resultColumn{name, "dimension"})
	}
	for _, m := range q.Measures {
		cols = append(cols, resultColumn{m, "measure"})
	}
	return cols, true
}

// validateCombinations checks the combined queries of a document: a known
// operation, two operands that exist, are semantic queries (never SQL), do not
// lead back to the combination (no cycles), nest at most MaxCombineDepth
// levels, and select the same columns (names and dimension or measure kind,
// in the same order). The operands may sit on different data sources: the
// caller's policies apply to each when they run, not here.
func validateCombinations(d *documentDefinition) error {
	bad := func(id, format string, a ...any) error {
		return fmt.Errorf("%w: document combined query %s %s", ErrInvalid, id, fmt.Sprintf(format, a...))
	}
	byID := map[string]json.RawMessage{}
	for _, q := range d.Queries {
		byID[q.ID] = q.Query
	}
	var found bool
	for _, q := range d.Queries {
		if _, ok := ParseCombination(q.Query); ok {
			found = true
		}
	}
	if !found {
		return nil
	}
	// resolve returns the columns and depth of a query, checking it on the way.
	var resolve func(id string, path []string) ([]resultColumn, int, error)
	resolve = func(id string, path []string) ([]resultColumn, int, error) {
		raw := byID[id]
		c, isCombo := ParseCombination(raw)
		if !isCombo {
			cols, ok := semanticResultColumns(raw)
			if !ok {
				return nil, 0, bad(path[0], "takes semantic queries; %s is a SQL query", id)
			}
			if len(cols) == 0 {
				return nil, 0, bad(path[0], "needs operands that select at least one column; %s has none", id)
			}
			return cols, 0, nil
		}
		if slices.Contains(path, id) {
			return nil, 0, bad(path[0], "refers back to itself through %s", id)
		}
		path = append(slices.Clone(path), id)
		if !slices.Contains(CombineOps, c.Op) {
			return nil, 0, bad(id, "needs an op of union, union_all, intersect or except")
		}
		var shapes [2][]resultColumn
		depth := 0
		for i, ref := range []string{c.Left, c.Right} {
			if _, ok := byID[ref]; !ok {
				return nil, 0, bad(id, "refers to an unknown query")
			}
			cols, dep, err := resolve(ref, path)
			if err != nil {
				return nil, 0, err
			}
			shapes[i], depth = cols, max(depth, dep)
		}
		depth++
		if depth > MaxCombineDepth {
			return nil, 0, bad(id, "nests combined queries more than %d levels deep", MaxCombineDepth)
		}
		if !slices.Equal(shapes[0], shapes[1]) {
			return nil, 0, bad(id, "needs operands with the same columns (names, dimension or measure, and order)")
		}
		return shapes[0], depth, nil
	}
	for _, q := range d.Queries {
		if _, ok := ParseCombination(q.Query); !ok {
			continue
		}
		if _, _, err := resolve(q.ID, nil); err != nil {
			return err
		}
	}
	return nil
}
