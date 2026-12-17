// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package grid

import (
	"strings"

	"github.com/AxelBroberg/kpivia/internal/grid/formula"
)

// CostWarning tells the user that a step is expensive on large data before
// they wait for it. It is advice, never an error.
type CostWarning struct {
	StepID  string
	Code    string
	Message string
}

// expensiveFuncs are functions that need a sort or a second pass over the
// whole input however the engine plans them.
var expensiveFuncs = map[string]string{
	"MEDIAN":  "needs every value in memory and a sort",
	"XLOOKUP": "joins the data with itself",
	"COUNTD":  "keeps every distinct value",
	"NTILE":   "sorts every row",
}

// CostWarnings inspects q and returns the steps that are likely to be slow on
// a large base: window functions without BY (one partition holding every row),
// sorts over the whole result, and the functions in expensiveFuncs. It only
// reads the formulas; nothing is compiled or run.
func CostWarnings(q *Query) []CostWarning {
	var out []CostWarning
	for i := range q.Steps {
		st := &q.Steps[i]
		if st.Disabled {
			continue
		}
		var exprs []string
		switch st.Op {
		case OpFormula:
			exprs = append(exprs, st.Formula.Expression)
		case OpFilter:
			exprs = append(exprs, st.Filter.Expression)
		case OpKeepGroups:
			exprs = append(exprs, st.KeepGroups.Condition)
		case OpGroup:
			for _, a := range st.Group.Aggregates {
				exprs = append(exprs, a.Expression)
			}
		case OpTopN:
			if len(st.TopN.By) == 0 {
				out = append(out, CostWarning{StepID: st.ID, Code: "sorts_everything", Message: "Top/bottom N without a grouping column sorts every row. Group first, or filter the rows down, to make it faster."})
			}
		}
		for _, e := range exprs {
			node, err := formula.Parse(e)
			if err != nil {
				continue
			}
			formula.Walk(node, func(n formula.Node) {
				c, ok := n.(*formula.Call)
				if !ok {
					return
				}
				name := strings.ToUpper(c.Name)
				if why, ok := expensiveFuncs[name]; ok {
					out = append(out, CostWarning{StepID: st.ID, Code: "expensive_function", Message: name + " " + why + "; on millions of rows consider an extract or a narrower filter first."})
				}
				if f := byName[name]; f != nil && f.Kind == "window" && len(c.By) == 0 {
					out = append(out, CostWarning{StepID: st.ID, Code: "single_partition", Message: name + " without BY treats every row as one partition and sorts them all. Add BY with a grouping column if you can."})
				}
			})
		}
	}
	return out
}
