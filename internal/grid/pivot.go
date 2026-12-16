// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package grid

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/AxelBroberg/kpivia/internal/semantic"
)

// PivotKeys are the distinct column keys of a pivot, one slice per key with
// one value per pivot column dimension, in display order.
type PivotKeys struct {
	Keys [][]any
	// Truncated counts keys left out because there were more than MaxColumns.
	Truncated int
}

// NeedPivotKeys is returned by Compile when a pivot step needs its column
// keys. Run SQL with Args, put the rows (one slice of Dims values each) in
// Options.PivotKeys[StepID] and compile again.
type NeedPivotKeys struct {
	StepID string
	SQL    string
	Args   []any
	// Limit is how many rows to keep; the query asks for one more, so the
	// caller can tell that keys were left out.
	Limit int
	Dims  []Column
}

func (e *NeedPivotKeys) Error() string {
	return "grid: pivot step " + e.StepID + " needs its column keys"
}

// PivotInfo maps the columns of a pivoted result to values and keys.
type PivotInfo struct {
	RowColumns       []string
	Cells            []PivotCell
	TruncatedColumns int
}

// PivotCell describes one value column of a pivoted result.
type PivotCell struct {
	Column string
	Value  string
	Key    []any // empty for total columns
	Total  bool
}

func (b *builder) pivotStep(st *Step, opts Options) (*Diagnostic, *NeedPivotKeys) {
	pv := st.Pivot
	fail := func(d *Diagnostic) (*Diagnostic, *NeedPivotKeys) { return d, nil }
	if !b.d.Capabilities().WindowFunctions {
		return fail(stepDiag("unsupported", "pivot", "%s has no window functions, which pivots need.", b.d.Name()))
	}
	if pv.Totals.Columns && len(pv.Rows) == 0 {
		return fail(stepDiag("invalid_totals", "pivot.totals.columns", "Column totals need at least one row column."))
	}

	var rows, cols []Column
	names := map[string]bool{}
	for i, n := range pv.Rows {
		c, d := b.resolveCol(n, fmt.Sprintf("pivot.rows[%d]", i))
		if d != nil {
			return fail(d)
		}
		rows, names[c.Name] = append(rows, c), true
	}
	for i, n := range pv.Columns {
		c, d := b.resolveCol(n, fmt.Sprintf("pivot.columns[%d]", i))
		if d != nil {
			return fail(d)
		}
		if names[c.Name] {
			return fail(stepDiag("duplicate_column", fmt.Sprintf("pivot.columns[%d]", i), "%q is already a row column.", c.Name))
		}
		cols, names[c.Name] = append(cols, c), true
	}

	// Values are aggregates over the (row, column) groups.
	ec := b.ctx(modeAgg)
	ec.group = names
	type value struct {
		name, sql, src string
		typ            semantic.DataType
		showAs         PivotShowAs
	}
	var vals []value
	for i, v := range pv.Values {
		field := fmt.Sprintf("pivot.values[%d]", i)
		if names[v.Name] || strings.HasPrefix(v.Name, "__") {
			return fail(stepDiag("duplicate_column", field+".name", "%q cannot be used as a value name.", v.Name))
		}
		ec.field = field + ".expression"
		e, d := ec.compileValue(v.Expression)
		if d != nil {
			return fail(d)
		}
		if e.kind != kindAgg {
			return fail(stepDiag("type_mismatch", ec.field, "A pivot value must be an aggregate such as SUM(revenue)."))
		}
		sa := v.ShowAs
		if sa == "" {
			sa = ShowNormal
		}
		typ := e.typ
		if sa != ShowNormal && sa != ShowDiffPrevious {
			typ = semantic.TypeFloat
		}
		vals = append(vals, value{v.Name, e.sql, v.Expression, typ, sa})
	}

	maxCols := pv.MaxColumns
	if maxCols == 0 {
		maxCols = DefaultPivotColumns
	}
	keys, ok := opts.PivotKeys[st.ID]
	if !ok {
		return nil, b.discoverKeys(st, cols, vals[0].sql, maxCols)
	}
	if len(keys.Keys) > maxCols {
		keys.Keys, keys.Truncated = keys.Keys[:maxCols], keys.Truncated+len(keys.Keys)-maxCols
	}
	if len(keys.Keys) == 0 && len(cols) > 0 {
		// An empty source still gets a result, with only the total column.
		keys.Keys = nil
	}

	q := func(name string) string { s, _ := b.qi(name); return s }
	// Which levels the statement needs: 0 detail, 1 row totals (columns
	// rolled up), 2 column totals (rows rolled up), 3 grand total.
	needTotals := false
	for _, v := range vals {
		if v.showAs != ShowNormal && v.showAs != ShowDiffPrevious {
			needTotals = true
		}
	}
	levels := []int{0}
	if needTotals || pv.Totals.Rows {
		levels = append(levels, 1)
	}
	if len(rows) > 0 && (needTotals || pv.Totals.Columns) {
		levels = append(levels, 2)
	}
	if needTotals || pv.Totals.Grand {
		levels = append(levels, 3)
	}

	// Stage 1: aggregate at each level.
	var rowKeys []Column // row columns and their order keys
	for _, r := range rows {
		rowKeys = append(rowKeys, r)
		if r.Ord != "" {
			for _, h := range b.sc.cols {
				if h.Name == r.Ord {
					rowKeys = append(rowKeys, h)
				}
			}
		}
	}
	level := func(k int) (string, *Diagnostic) {
		var parts, groupBy []string
		emit := func(c Column, isReal bool) *Diagnostic {
			if isReal {
				parts = append(parts, q(c.Name))
				groupBy = append(groupBy, q(c.Name))
				return nil
			}
			nul, err := b.d.Cast("NULL", c.Type)
			if err != nil {
				return stepDiag("unsupported", "pivot", "%v", err)
			}
			parts = append(parts, nul+" AS "+q(c.Name))
			return nil
		}
		for _, r := range rowKeys {
			if d := emit(r, k == 0 || k == 1); d != nil {
				return "", d
			}
		}
		for _, c := range cols {
			if d := emit(c, k == 0 || k == 2); d != nil {
				return "", d
			}
		}
		for i, v := range vals {
			parts = append(parts, v.sql+" AS "+q("__v"+strconv.Itoa(i)))
		}
		parts = append(parts, strconv.Itoa(k)+" AS "+q("__kind"))
		s := "SELECT " + strings.Join(parts, ", ") + " FROM " + b.prev
		if len(groupBy) > 0 {
			s += " GROUP BY " + strings.Join(groupBy, ", ")
		}
		return s, nil
	}
	var selects []string
	for _, k := range levels {
		s, d := level(k)
		if d != nil {
			return fail(d)
		}
		selects = append(selects, s)
	}
	b.addCTE(strings.Join(selects, " UNION ALL "))

	// Stage 2: the displayed number of each value, per row of stage 1.
	var dimNames []string
	for _, r := range rowKeys {
		dimNames = append(dimNames, q(r.Name))
	}
	for _, c := range cols {
		dimNames = append(dimNames, q(c.Name))
	}
	part := func(cs []Column) string {
		if len(cs) == 0 {
			return "OVER ()"
		}
		ps := make([]string, len(cs))
		for i, c := range cs {
			ps[i] = q(c.Name)
		}
		return "OVER (PARTITION BY " + strings.Join(ps, ", ") + ")"
	}
	rowPart, colPart := part(rows), part(cols)
	kind := q("__kind")
	sel2 := append([]string(nil), dimNames...)
	for i, v := range vals {
		vq := q("__v" + strconv.Itoa(i))
		pick := func(k int, over string) string {
			return "MAX(CASE WHEN " + kind + " = " + strconv.Itoa(k) + " THEN " + vq + " END) " + over
		}
		var d string
		switch v.showAs {
		case ShowPercentOfRow:
			d = b.d.SafeDivide(vq, "CASE WHEN "+kind+" = 0 THEN "+pick(1, rowPart)+" WHEN "+kind+" = 2 THEN "+pick(3, "OVER ()")+" ELSE "+vq+" END")
		case ShowPercentOfColumn:
			d = b.d.SafeDivide(vq, "CASE WHEN "+kind+" = 0 THEN "+pick(2, colPart)+" WHEN "+kind+" = 1 THEN "+pick(3, "OVER ()")+" ELSE "+vq+" END")
		case ShowPercentOfTotal:
			d = b.d.SafeDivide(vq, pick(3, "OVER ()"))
		default:
			d = vq
		}
		sel2 = append(sel2, d+" AS "+q("__d"+strconv.Itoa(i)))
	}
	sel2 = append(sel2, kind)
	b.addCTE("SELECT " + strings.Join(sel2, ", ") + " FROM " + b.prev)

	// Stage 3: one row per row key, one column per column key and value.
	keyCond := func(key []any) (string, *Diagnostic) {
		var cs []string
		c := &ectx{d: b.d, args: &b.args}
		for j, col := range cols {
			if key[j] == nil {
				cs = append(cs, q(col.Name)+" IS NULL")
				continue
			}
			lit, d := b.valueSQL(c, col, key[j], j)
			if d != nil {
				return "", d
			}
			cs = append(cs, q(col.Name)+" = "+lit)
		}
		if len(cs) == 0 {
			return "1 = 1", nil
		}
		return strings.Join(cs, " AND "), nil
	}
	info := &PivotInfo{TruncatedColumns: keys.Truncated}
	for _, r := range rows {
		info.RowColumns = append(info.RowColumns, r.Name)
	}
	var out []Column
	var sel3 []string
	for _, r := range rowKeys {
		sel3 = append(sel3, q(r.Name))
		nc := r
		if !r.Hidden {
			nc.IsGroup = true
		}
		out = append(out, nc)
	}
	used := map[string]bool{}
	for _, r := range rowKeys {
		used[strings.ToLower(r.Name)] = true
	}
	unique := func(name string) string {
		name = clip(name, 50)
		base, n := name, 2
		for used[strings.ToLower(name)] {
			name = base + " " + strconv.Itoa(n)
			n++
		}
		used[strings.ToLower(name)] = true
		return name
	}
	multi := len(vals) > 1
	cellName := func(label, value string, total bool) string {
		switch {
		case total && multi:
			return unique("Total · " + value)
		case total:
			return unique("Total")
		case multi:
			return unique(label + " · " + value)
		}
		return unique(label)
	}
	// Cell expressions are built per value first, so differences can refer
	// to the neighbouring key's expression.
	for i, v := range vals {
		dq := q("__d" + strconv.Itoa(i))
		var prev string
		for ki, key := range keys.Keys {
			cond, d := keyCond(key)
			if d != nil {
				return fail(d)
			}
			cell := "MAX(CASE WHEN " + kind + " IN (0, 2) AND " + cond + " THEN " + dq + " END)"
			expr := cell
			if v.showAs == ShowDiffPrevious {
				expr = "NULL"
				if ki > 0 {
					expr = "(" + cell + " - " + prev + ")"
				}
				prev = cell
			}
			if v.showAs == ShowDiffPrevious && ki == 0 {
				c, err := b.d.Cast("NULL", v.typ)
				if err != nil {
					return fail(stepDiag("unsupported", "pivot", "%v", err))
				}
				expr = c
			}
			name := cellName(keyLabel(key, cols), v.name, false)
			sel3 = append(sel3, expr+" AS "+q(name))
			out = append(out, Column{Name: name, Type: v.typ, Origin: OriginAggregate, StepID: st.ID, Expression: v.src})
			info.Cells = append(info.Cells, PivotCell{Column: name, Value: v.name, Key: key})
		}
		if pv.Totals.Rows {
			name := cellName("", v.name, true)
			sel3 = append(sel3, "MAX(CASE WHEN "+kind+" IN (1, 3) THEN "+dq+" END) AS "+q(name))
			out = append(out, Column{Name: name, Type: v.typ, Origin: OriginAggregate, StepID: st.ID, Expression: v.src})
			info.Cells = append(info.Cells, PivotCell{Column: name, Value: v.name, Total: true})
		}
	}
	rk := "CASE WHEN " + kind + " IN (0, 1) THEN 1 ELSE 0 END"
	sel3 = append(sel3, rk+" AS "+q(levelColumn))
	show := []string{"0"}
	if pv.Totals.Rows {
		show = append(show, "1")
	}
	if pv.Totals.Columns {
		show = append(show, "2")
	}
	if pv.Totals.Rows && pv.Totals.Columns && pv.Totals.Grand {
		show = append(show, "3")
	}
	groupBy := append(append([]string(nil), func() []string {
		var g []string
		for _, r := range rowKeys {
			g = append(g, q(r.Name))
		}
		return g
	}()...), rk)
	b.addCTE("SELECT " + strings.Join(sel3, ", ") + " FROM " + b.prev + " WHERE " + kind + " IN (" + strings.Join(show, ", ") + ") GROUP BY " + strings.Join(groupBy, ", "))
	out = append(out, Column{Name: levelColumn, Type: semantic.TypeInteger, Hidden: true})
	b.sc = &scope{cols: out}
	b.levels, b.groupLevels = true, 1
	b.pivot = info
	return nil, nil
}

// discoverKeys builds the statement that lists the distinct column keys.
func (b *builder) discoverKeys(st *Step, cols []Column, firstValue string, maxCols int) *NeedPivotKeys {
	q := func(name string) string { s, _ := b.qi(name); return s }
	var sel, order []string
	for _, c := range cols {
		sel = append(sel, q(c.Name))
	}
	if st.Pivot.ColumnSort == "valueDesc" {
		order = append(order, b.d.OrderBy(firstValue, true, semantic.NullsLast))
	}
	for _, c := range cols {
		if c.Ord != "" {
			order = append(order, b.d.OrderBy("MIN("+q(c.Ord)+")", false, semantic.NullsLast))
		}
		order = append(order, b.d.OrderBy(q(c.Name), false, semantic.NullsLast))
	}
	body := "WITH " + strings.Join(b.ctes, ", ") + " SELECT " + strings.Join(sel, ", ") + " FROM " + b.prev +
		" GROUP BY " + strings.Join(sel, ", ") + " ORDER BY " + strings.Join(order, ", ") + " " + b.d.LimitOffset(int64(maxCols)+1, 0)
	sql, args, err := bindOffset(b.d, body, b.args, b.baseArgs)
	if err != nil {
		return &NeedPivotKeys{StepID: st.ID}
	}
	return &NeedPivotKeys{StepID: st.ID, SQL: sql, Args: args, Limit: maxCols, Dims: cols}
}

func clip(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}

func keyLabel(key []any, cols []Column) string {
	parts := make([]string, len(key))
	for i, v := range key {
		switch x := v.(type) {
		case nil:
			parts[i] = "(blank)"
		case string:
			parts[i] = x
		case time.Time:
			if cols[i].Type == semantic.TypeDate {
				parts[i] = x.Format("2006-01-02")
			} else {
				parts[i] = x.UTC().Format(time.RFC3339)
			}
		case float64:
			parts[i] = strconv.FormatFloat(x, 'f', -1, 64)
		default:
			parts[i] = fmt.Sprint(x)
		}
	}
	return strings.Join(parts, " / ")
}
