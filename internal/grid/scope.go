// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package grid

import (
	"strings"

	"github.com/AxelBroberg/kpivia/internal/semantic"
)

// Column origins reported in results.
const (
	OriginBase      = "base"
	OriginFormula   = "formula"
	OriginGroup     = "group"
	OriginAggregate = "aggregate"
	OriginBucket    = "bucket"
)

// Column describes one column a step produced.
type Column struct {
	Name       string
	Type       semantic.DataType
	Origin     string
	StepID     string
	Expression string
	IsGroup    bool
	// Hidden columns are internal (ordering keys, row levels); they are
	// carried between steps but never returned.
	Hidden bool
	// Ord names the hidden integer column that orders this column's values
	// (bucket bands sort by band, not by label text). Empty when none.
	Ord string
}

// scope is the set of columns visible to a step, in order.
type scope struct{ cols []Column }

func (s *scope) visible() []Column {
	var out []Column
	for _, c := range s.cols {
		if !c.Hidden {
			out = append(out, c)
		}
	}
	return out
}

// find resolves a column name: exact match first, then a unique
// case-insensitive match (formulas are forgiving about case, like Excel).
func (s *scope) find(name string) (Column, bool, bool) {
	for _, c := range s.cols {
		if c.Name == name && !c.Hidden {
			return c, true, false
		}
	}
	var hit Column
	n := 0
	for _, c := range s.cols {
		if !c.Hidden && strings.EqualFold(c.Name, name) {
			hit = c
			n++
		}
	}
	return hit, n == 1, n > 1
}

func (s *scope) names() []string {
	var out []string
	for _, c := range s.visible() {
		out = append(out, c.Name)
	}
	return out
}
