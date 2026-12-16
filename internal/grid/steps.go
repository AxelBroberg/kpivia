// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package grid

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/AxelBroberg/kpivia/internal/semantic"
)

func stepDiag(code, field, format string, args ...any) *Diagnostic {
	return &Diagnostic{Severity: "error", Code: code, Field: field, Message: fmt.Sprintf(format, args...)}
}

// newName checks that name can be a new column.
func (b *builder) newName(name, field string, replace bool) *Diagnostic {
	if strings.HasPrefix(name, "__") {
		return stepDiag("reserved_name", field, "Column names starting with __ are reserved.")
	}
	for _, c := range b.sc.cols {
		if !c.Hidden && strings.EqualFold(c.Name, name) && !replace {
			return stepDiag("duplicate_column", field, "There is already a column called %q. Pick another name, or choose to replace it.", c.Name)
		}
	}
	if _, d := b.qi(name); d != nil {
		d.Field = field
		return d
	}
	return nil
}

// resolveCol finds an existing visible column or explains what is wrong.
func (b *builder) resolveCol(name, field string) (Column, *Diagnostic) {
	c, ok, amb := b.sc.find(name)
	if amb {
		return c, stepDiag("ambiguous_column", field, "More than one column is called %q (they differ only in capitals). Use the exact spelling.", name)
	}
	if !ok {
		d := stepDiag("unknown_column", field, "There is no column called %q.", name)
		if s := closest(name, b.sc.names()); s != "" {
			d.Message += fmt.Sprintf(" Did you mean %q?", s)
			d.Suggestion = s
		}
		return c, d
	}
	return c, nil
}

func (b *builder) formulaStep(st *Step) *Diagnostic {
	f := st.Formula
	field := "formula.expression"
	replace := f.Replace
	if replace {
		if _, ok, _ := b.sc.find(f.Name); !ok {
			replace = false
		}
	}
	if d := b.newName(f.Name, "formula.name", replace); d != nil {
		return d
	}
	c := b.ctx(modeRow)
	c.field = field
	e, d := c.compileValue(f.Expression)
	if d != nil {
		return d
	}
	nameQ, _ := b.qi(f.Name)
	var parts []string
	var out []Column
	placed := false
	for _, col := range b.sc.cols {
		if replace && strings.EqualFold(col.Name, f.Name) {
			parts = append(parts, e.sql+" AS "+nameQ)
			out = append(out, Column{Name: f.Name, Type: e.typ, Origin: OriginFormula, StepID: st.ID, Expression: f.Expression})
			placed = true
			continue
		}
		q, d := b.qi(col.Name)
		if d != nil {
			return d
		}
		parts = append(parts, q)
		out = append(out, col)
	}
	if !placed {
		parts = append(parts, e.sql+" AS "+nameQ)
		out = append(out, Column{Name: f.Name, Type: e.typ, Origin: OriginFormula, StepID: st.ID, Expression: f.Expression})
	}
	b.addCTE("SELECT " + strings.Join(parts, ", ") + " FROM " + b.prev)
	b.sc = &scope{cols: out}
	return nil
}

// filterWith keeps rows for which cond is true. Window expressions in the
// condition are computed in a step before the WHERE, since SQL does not
// allow them in it.
func (b *builder) filterWith(build func(c *ectx) (*ex, *Diagnostic)) *Diagnostic {
	var hoist []hoisted
	c := b.ctx(modeRow)
	c.hoist = &hoist
	cond, d := build(c)
	if d != nil {
		return d
	}
	all, d := b.selectCols(b.sc.cols)
	if d != nil {
		return d
	}
	if len(hoist) == 0 {
		b.addCTE("SELECT " + all + " FROM " + b.prev + " WHERE " + cond.sql)
		return nil
	}
	parts := []string{all}
	for _, h := range hoist {
		q, d := b.qi(h.name)
		if d != nil {
			return d
		}
		parts = append(parts, h.sql+" AS "+q)
	}
	b.addCTE("SELECT " + strings.Join(parts, ", ") + " FROM " + b.prev)
	b.addCTE("SELECT " + all + " FROM " + b.prev + " WHERE " + cond.sql)
	return nil
}

func (b *builder) filterStep(st *Step) *Diagnostic {
	return b.filterWith(func(c *ectx) (*ex, *Diagnostic) {
		c.field = "filter.expression"
		return c.compilePred(st.Filter.Expression)
	})
}

func (b *builder) keepGroupsStep(st *Step) *Diagnostic {
	k := st.KeepGroups
	for _, n := range k.By {
		if _, d := b.resolveCol(n, "keepGroups.by"); d != nil {
			return d
		}
	}
	by := make([]string, len(k.By))
	for i, n := range k.By {
		c, _ := b.resolveCol(n, "keepGroups.by")
		by[i] = c.Name
	}
	return b.filterWith(func(c *ectx) (*ex, *Diagnostic) {
		c.field = "keepGroups.condition"
		c.implicitBy = by
		return c.compilePred(k.Condition)
	})
}

func (b *builder) topNStep(st *Step) *Diagnostic {
	t := st.TopN
	var by []string
	for _, n := range t.By {
		c, d := b.resolveCol(n, "topN.by")
		if d != nil {
			return d
		}
		by = append(by, c.Name)
	}
	return b.filterWith(func(c *ectx) (*ex, *Diagnostic) {
		c.field = "topN.rankBy"
		rank, d := c.compileValue(t.RankBy)
		if d != nil {
			return nil, d
		}
		if rank.kind != kindRow {
			return nil, stepDiag("unsupported", "topN.rankBy", "Rank by a column or a row-level formula. To rank groups by a total, group first and rank by the total column.")
		}
		fn := "ROW_NUMBER"
		if t.Ties == "rank" {
			fn = "RANK"
		}
		over := ""
		if len(by) > 0 {
			ps := make([]string, len(by))
			for i, n := range by {
				ps[i], _ = b.qi(n)
			}
			over = "PARTITION BY " + strings.Join(ps, ", ") + " "
		}
		win := fn + "() OVER (" + over + "ORDER BY " + b.d.OrderBy(rank.sql, !t.Ascending, semantic.NullsLast) + ")"
		hole := c.maybeHoist(&ex{sql: win, typ: semantic.TypeInteger, kind: kindWin})
		return &ex{sql: "(" + hole.sql + " <= " + strconv.Itoa(t.N) + ")", typ: semantic.TypeBoolean, pred: true}, nil
	})
}

func (b *builder) selectStep(st *Step) *Diagnostic {
	var parts []string
	var out []Column
	seen := map[string]bool{}
	for i, sc := range st.Select.Columns {
		field := fmt.Sprintf("select.columns[%d].name", i)
		col, d := b.resolveCol(sc.Name, field)
		if d != nil {
			return d
		}
		name := col.Name
		if sc.As != "" {
			name = sc.As
			if d := b.newName(name, fmt.Sprintf("select.columns[%d].as", i), sc.As == col.Name); d != nil && !strings.EqualFold(name, col.Name) {
				return d
			}
		}
		if seen[strings.ToLower(name)] {
			return stepDiag("duplicate_column", field, "The column %q is selected twice.", name)
		}
		seen[strings.ToLower(name)] = true
		src, _ := b.qi(col.Name)
		dst, d := b.qi(name)
		if d != nil {
			return d
		}
		parts = append(parts, src+" AS "+dst)
		nc := col
		nc.Name = name
		out = append(out, nc)
		if col.Ord != "" {
			o, _ := b.qi(col.Ord)
			parts = append(parts, o)
			for _, h := range b.sc.cols {
				if h.Name == col.Ord {
					out = append(out, h)
				}
			}
		}
	}
	if b.levels {
		l, _ := b.qi(levelColumn)
		parts = append(parts, l)
		for _, h := range b.sc.cols {
			if h.Name == levelColumn {
				out = append(out, h)
			}
		}
	}
	b.addCTE("SELECT " + strings.Join(parts, ", ") + " FROM " + b.prev)
	b.sc = &scope{cols: out}
	return nil
}

func (b *builder) groupStep(st *Step, totals bool) *Diagnostic {
	g := st.Group
	var by []Column
	byNames := map[string]bool{}
	for i, n := range g.By {
		c, d := b.resolveCol(n, fmt.Sprintf("group.by[%d]", i))
		if d != nil {
			return d
		}
		if byNames[c.Name] {
			return stepDiag("duplicate_column", fmt.Sprintf("group.by[%d]", i), "%q is listed twice.", c.Name)
		}
		byNames[c.Name] = true
		by = append(by, c)
	}
	c := b.ctx(modeAgg)
	c.group = byNames
	type agg struct {
		name, sql string
		typ       semantic.DataType
		src       string
	}
	var aggs []agg
	for i, a := range g.Aggregates {
		field := fmt.Sprintf("group.aggregates[%d].expression", i)
		c.field = field
		if byNames[a.Name] {
			return stepDiag("duplicate_column", fmt.Sprintf("group.aggregates[%d].name", i), "%q is already a grouping column.", a.Name)
		}
		for _, p := range aggs {
			if strings.EqualFold(p.name, a.Name) {
				return stepDiag("duplicate_column", fmt.Sprintf("group.aggregates[%d].name", i), "Two aggregates are called %q.", a.Name)
			}
		}
		if strings.HasPrefix(a.Name, "__") {
			return stepDiag("reserved_name", fmt.Sprintf("group.aggregates[%d].name", i), "Column names starting with __ are reserved.")
		}
		if _, d := b.qi(a.Name); d != nil {
			d.Field = fmt.Sprintf("group.aggregates[%d].name", i)
			return d
		}
		e, d := c.compileValue(a.Expression)
		if d != nil {
			return d
		}
		aggs = append(aggs, agg{a.Name, e.sql, e.typ, a.Expression})
	}

	// Columns that keep their order key travel with it.
	var keyCols []Column // by columns and their ordinals, in order
	var out []Column
	for _, bc := range by {
		bc.IsGroup = true
		keyCols = append(keyCols, bc)
		out = append(out, bc)
		if bc.Ord != "" {
			for _, h := range b.sc.cols {
				if h.Name == bc.Ord {
					keyCols = append(keyCols, h)
					out = append(out, h)
				}
			}
		}
	}
	for _, a := range aggs {
		out = append(out, Column{Name: a.name, Type: a.typ, Origin: OriginAggregate, StepID: st.ID, Expression: a.src})
	}

	aggParts := make([]string, len(aggs))
	for i, a := range aggs {
		q, _ := b.qi(a.name)
		aggParts[i] = a.sql + " AS " + q
	}
	var levels []int
	switch {
	case g.Subtotals:
		for l := len(by); l >= 0; l-- {
			levels = append(levels, l)
		}
	case totals:
		levels = []int{len(by), 0}
	default:
		levels = []int{len(by)}
	}
	withLevel := len(levels) > 1
	selectLevel := func(present int) (string, *Diagnostic) {
		// present: how many of the leading by columns are real; the rest are NULL.
		var parts, groupBy []string
		for _, k := range keyCols {
			q, d := b.qi(k.Name)
			if d != nil {
				return "", d
			}
			idx := 0
			for i, bc := range by {
				if bc.Name == k.Name || bc.Ord == k.Name {
					idx = i
				}
			}
			if idx < present {
				parts = append(parts, q)
				groupBy = append(groupBy, q)
			} else {
				nul, err := b.d.Cast("NULL", k.Type)
				if err != nil {
					return "", stepDiag("unsupported", "group.subtotals", "%v", err)
				}
				parts = append(parts, nul+" AS "+q)
			}
		}
		parts = append(parts, aggParts...)
		s := "SELECT " + strings.Join(parts, ", ")
		if withLevel {
			s += ", " + strconv.Itoa(present) + " AS " + levelQ(b)
		}
		s += " FROM " + b.prev
		if len(groupBy) > 0 {
			s += " GROUP BY " + strings.Join(groupBy, ", ")
		}
		return s, nil
	}

	var selects []string
	for _, l := range levels {
		s, d := selectLevel(l)
		if d != nil {
			return d
		}
		selects = append(selects, s)
	}
	b.addCTE(strings.Join(selects, " UNION ALL "))
	if len(levels) > 1 {
		b.levels = true
		b.groupLevels = len(by)
		out = append(out, Column{Name: levelColumn, Type: semantic.TypeInteger, Hidden: true})
	} else {
		b.levels = false
	}
	b.sc = &scope{cols: out}
	return nil
}

func levelQ(b *builder) string {
	q, _ := b.qi(levelColumn)
	return q
}
