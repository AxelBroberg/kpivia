// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package grid

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/AxelBroberg/kpivia/internal/semantic"
)

// Options tunes compilation.
type Options struct {
	// MaxPage caps Query.Limit. Zero means DefaultMaxPage.
	MaxPage int64
	// PivotKeys holds the column keys of pivot steps, by step id. A pivot
	// step without keys makes Compile return *NeedPivotKeys: run its query,
	// then compile again with the keys.
	PivotKeys map[string]PivotKeys
	// SampleRows, when positive, runs every step on at most that many rows of
	// the base (a quick preview, #151). Aggregates are then approximate; the
	// Result says so. Dialects that cannot limit a subquery without an ORDER
	// BY run the exact query instead.
	SampleRows int64
}

// Page sizes.
const (
	DefaultPage    = 1000
	DefaultMaxPage = 100000
)

// levelColumn is the hidden column that tells subtotal rows from data rows.
const levelColumn = "__level"

// Result is a compiled analysis.
type Result struct {
	// SQL returns one page of rows: the visible columns, in order, then (when
	// LevelIndex >= 0) the level column.
	SQL string
	// CountSQL counts the rows before paging. It takes the same Args.
	CountSQL string
	// Args are the bound values, in placeholder order.
	Args []any
	// Columns describes the visible columns.
	Columns []Column
	// LevelIndex is the position of the level column in SQL's select list,
	// or -1. A level equal to the number of grouping columns is a data row,
	// 0 is the grand total, anything between is a subtotal.
	LevelIndex int
	// GroupLevels is the number of grouping columns the levels refer to.
	GroupLevels int
	// Pivot maps the columns of a pivoted result to values and keys, when the
	// last shaping step is a pivot.
	Pivot *PivotInfo
	// Sampled is true when the steps ran on a sample of the base rows, so
	// that the numbers are approximate.
	Sampled bool
}

type builder struct {
	d      semantic.Dialect
	args   []any
	ctes   []string
	prev   string
	sc     *scope
	nextID int
	// levels is set by the last group step when it emits subtotal rows.
	levels      bool
	groupLevels int
	baseArgs    []any
	pivot       *PivotInfo
}

func (b *builder) ctx(m mode) *ectx {
	return &ectx{d: b.d, sc: b.sc, mode: m, args: &b.args, from: b.prev}
}

func (b *builder) qi(name string) (string, *Diagnostic) {
	q, err := b.d.QuoteIdent(name)
	if err != nil {
		return "", &Diagnostic{Severity: "error", Code: "invalid_name", Message: fmt.Sprintf("The name %q cannot be used as a column in %s: %v", name, b.d.Name(), err)}
	}
	return q, nil
}

func (b *builder) addCTE(body string) string {
	b.nextID++
	name := "kpv_" + strconv.Itoa(b.nextID)
	b.ctes = append(b.ctes, name+" AS ("+body+")")
	b.prev = name
	return name
}

// selectCols lists the quoted names of cols.
func (b *builder) selectCols(cols []Column) (string, *Diagnostic) {
	parts := make([]string, len(cols))
	for i, c := range cols {
		q, d := b.qi(c.Name)
		if d != nil {
			return "", d
		}
		parts[i] = q
	}
	return strings.Join(parts, ", "), nil
}

// Compile compiles q over a compiled semantic base query. The base carries
// the caller's row and column policies already, and steps only wrap it, so a
// step can never read what the base withheld.
//
// The base is expected to be complete: compile it with a row cap large
// enough for analysis, and report truncation to the user, because aggregates
// over a silently truncated base would be wrong.
func Compile(base *semantic.Compiled, d semantic.Dialect, q *Query, opts Options) (*Result, error) {
	if err := q.Validate(); err != nil {
		return nil, err
	}
	if base == nil || len(base.Columns) == 0 {
		return nil, errors.New("grid: the base query returns no columns")
	}
	if d.Name() == "mssql" && strings.HasPrefix(strings.ToUpper(strings.TrimSpace(base.SQL)), "WITH") {
		return nil, semantic.Unsupported("mssql", "steps over a base query that uses WITH (SQL Server forbids nested WITH)")
	}
	b := &builder{d: d, sc: &scope{}, baseArgs: base.Args}
	for _, oc := range base.Columns {
		b.sc.cols = append(b.sc.cols, Column{Name: oc.Name, Type: oc.Type, Origin: OriginBase, IsGroup: oc.Kind == "dimension"})
	}
	baseSQL := strings.TrimRight(strings.TrimSpace(base.SQL), "; \n\t")
	b.ctes = append(b.ctes, "kpv_base AS ("+baseSQL+")")
	b.prev = "kpv_base"
	sampled := false
	if opts.SampleRows > 0 && !b.d.Capabilities().LimitRequiresOrderBy {
		// A sample is taken after the base, so policies were applied first.
		n := strconv.FormatInt(opts.SampleRows, 10)
		if b.d.Name() == "duckdb" {
			b.ctes = append(b.ctes, "kpv_sample AS (SELECT * FROM kpv_base USING SAMPLE reservoir("+n+" ROWS) REPEATABLE (42))")
		} else {
			b.ctes = append(b.ctes, "kpv_sample AS (SELECT * FROM kpv_base "+b.d.LimitOffset(opts.SampleRows, 0)+")")
		}
		b.prev = "kpv_sample"
		sampled = true
	}

	lastGroup := -1
	for i, st := range q.Steps {
		if !st.Disabled && st.Op == OpGroup {
			lastGroup = i
		}
	}
	if q.Totals && lastGroup < 0 {
		return nil, &StepError{StepID: "", Diag: &Diagnostic{Severity: "error", Code: "totals_need_group", Message: "Totals need a group step: there is nothing to total otherwise."}}
	}
	for i := range q.Steps {
		st := &q.Steps[i]
		if st.Disabled {
			continue
		}
		var diag *Diagnostic
		switch st.Op {
		case OpFormula:
			diag = b.formulaStep(st)
		case OpFilter:
			diag = b.filterStep(st)
		case OpGroup:
			diag = b.groupStep(st, q.Totals && i == lastGroup)
		case OpBucket:
			diag = b.bucketStep(st, i)
		case OpKeepGroups:
			diag = b.keepGroupsStep(st)
		case OpTopN:
			diag = b.topNStep(st)
		case OpSelect:
			diag = b.selectStep(st)
		case OpPivot:
			var need *NeedPivotKeys
			diag, need = b.pivotStep(st, opts)
			if need != nil {
				return nil, need
			}
		}
		if st.Op == OpGroup || st.Op == OpSelect {
			b.pivot = nil
		}
		if diag != nil {
			return nil, &StepError{StepID: st.ID, Diag: diag}
		}
	}
	res, err := b.finish(q, base, opts)
	if res != nil {
		res.Sampled = sampled
	}
	return res, err
}

func (b *builder) finish(q *Query, base *semantic.Compiled, opts Options) (*Result, error) {
	vis := b.sc.visible()
	cols, diag := b.selectCols(vis)
	if diag != nil {
		return nil, diag
	}
	sel := cols
	levelIdx := -1
	if b.levels {
		lq, _ := b.qi(levelColumn)
		sel += ", " + lq
		levelIdx = len(vis)
	}

	// Order: user sort first, then every visible column, so paging is stable.
	var terms []string
	used := map[string]bool{}
	add := func(c Column, desc bool) *Diagnostic {
		if used[c.Name] {
			return nil
		}
		used[c.Name] = true
		if c.Ord != "" {
			oq, d := b.qi(c.Ord)
			if d != nil {
				return d
			}
			terms = append(terms, b.d.OrderBy(oq, desc, semantic.NullsLast))
		}
		cq, d := b.qi(c.Name)
		if d != nil {
			return d
		}
		terms = append(terms, b.d.OrderBy(cq, desc, semantic.NullsLast))
		return nil
	}
	for _, s := range q.Sort {
		c, ok, _ := b.sc.find(s.Column)
		if !ok {
			d := &Diagnostic{Severity: "error", Code: "unknown_column", Message: fmt.Sprintf("Cannot sort by %q: there is no such column.", s.Column), Field: "sort"}
			if sg := closest(s.Column, b.sc.names()); sg != "" {
				d.Message += fmt.Sprintf(" Did you mean %q?", sg)
			}
			return nil, d
		}
		if d := add(c, s.Desc); d != nil {
			return nil, d
		}
	}
	for _, c := range vis {
		if d := add(c, false); d != nil {
			return nil, d
		}
	}

	maxPage := opts.MaxPage
	if maxPage <= 0 {
		maxPage = DefaultMaxPage
	}
	limit := q.Limit
	if limit <= 0 {
		limit = DefaultPage
	}
	limit = min(limit, maxPage)

	with := "WITH " + strings.Join(b.ctes, ", ")
	body := with + " SELECT " + sel + " FROM " + b.prev + " ORDER BY " + strings.Join(terms, ", ") + " " + b.d.LimitOffset(limit, q.Offset)
	count := with + " SELECT COUNT(*) FROM " + b.prev

	sql, args, err := bindOffset(b.d, body, b.args, base.Args)
	if err != nil {
		return nil, err
	}
	csql, cargs, err := bindOffset(b.d, count, b.args, base.Args)
	if err != nil {
		return nil, err
	}
	if m := b.d.Capabilities().MaxParameters; m > 0 && len(args) > m {
		return nil, fmt.Errorf("grid: the analysis needs %d parameters; %s allows %d. Use fewer or shorter value lists", len(args), b.d.Name(), m)
	}
	_ = cargs
	return &Result{SQL: sql, CountSQL: csql, Args: args, Columns: vis, LevelIndex: levelIdx, GroupLevels: b.groupLevels, Pivot: b.pivot}, nil
}

// bindOffset replaces parameter markers with placeholders numbered after the
// base query's own, and returns the base args followed by ours in textual
// order. The base SQL, which comes first in the statement, holds no markers.
func bindOffset(d semantic.Dialect, sql string, mine []any, baseArgs []any) (string, []any, error) {
	const m = "\x00"
	var b strings.Builder
	out := append([]any(nil), baseArgs...)
	for {
		i := strings.Index(sql, m)
		if i < 0 {
			b.WriteString(sql)
			return b.String(), out, nil
		}
		j := strings.Index(sql[i+1:], m)
		if j < 0 {
			return "", nil, errors.New("grid: unterminated parameter marker")
		}
		n, err := strconv.Atoi(sql[i+1 : i+1+j])
		if err != nil || n < 0 || n >= len(mine) {
			return "", nil, errors.New("grid: bad parameter marker")
		}
		b.WriteString(sql[:i])
		out = append(out, mine[n])
		b.WriteString(d.Placeholder(len(out)))
		sql = sql[i+1+j+1:]
	}
}
