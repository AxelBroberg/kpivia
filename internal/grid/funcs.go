// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package grid

import (
	"fmt"
	"slices"
	"strings"

	"github.com/AxelBroberg/kpivia/internal/grid/formula"
	"github.com/AxelBroberg/kpivia/internal/semantic"
)

// ArgDef documents one function argument. Type is "number", "text", "date",
// "bool", "condition" (a true/false test) or "any".
type ArgDef struct {
	Name        string
	Type        string
	Optional    bool
	Variadic    bool
	Description string
}

// Example is a documented use of a function.
type Example struct{ Formula, Description string }

// FuncDef is one function of the library. The metadata is served to the UI
// for autocomplete and help (GET /api/v1/grid/functions).
type FuncDef struct {
	Name      string
	Category  string // math, statistics, text, date, logical, aggregate
	Kind      string // "row" or "aggregate"
	Summary   string
	Signature string
	Args      []ArgDef
	Returns   string
	Examples  []Example
	Aliases   []string
	Fallback  string

	row func(c *ectx, call *formula.Call, a []*ex) (*ex, *Diagnostic)
	agg func(c *ectx, a []*ex) (aggSQL string, typ semantic.DataType, windowable bool, err error)
	// win builds a window function. over holds the PARTITION BY and ORDER BY
	// text; needOrder says the function is meaningless without ORDER BY.
	win       func(c *ectx, a []*ex, o winOver) (sql string, typ semantic.DataType, err error)
	needOrder bool
}

// LibraryVersion changes whenever the function set does.
const LibraryVersion = "2"

var (
	library  []*FuncDef
	byName   = map[string]*FuncDef{}
	allNames []string
)

func register(f *FuncDef) {
	library = append(library, f)
	for _, n := range append([]string{f.Name}, f.Aliases...) {
		if _, dup := byName[n]; dup {
			panic("grid: duplicate function " + n)
		}
		byName[n] = f
		allNames = append(allNames, n)
	}
}

// Functions returns the documented function library, sorted by category and name.
func Functions() []*FuncDef {
	out := slices.Clone(library)
	slices.SortFunc(out, func(a, b *FuncDef) int {
		if c := strings.Compare(a.Category, b.Category); c != 0 {
			return c
		}
		return strings.Compare(a.Name, b.Name)
	})
	return out
}

func (f *FuncDef) arity() (lo, hi int) {
	for _, a := range f.Args {
		switch {
		case a.Variadic:
			hi = 1 << 20
			if !a.Optional {
				lo++
			}
		case a.Optional:
			hi++
		default:
			lo++
			hi++
		}
	}
	return lo, hi
}

func (f *FuncDef) argDef(i int) ArgDef {
	if i < len(f.Args) {
		return f.Args[i]
	}
	return f.Args[len(f.Args)-1] // variadic tail
}

func (c *ectx) call(n *formula.Call) (*ex, *Diagnostic) {
	f, ok := byName[n.Name]
	if !ok {
		d := errAt(n.P, "unknown_function", "There is no function called %s.", n.Name)
		if s := closest(n.Name, allNames); s != "" {
			d.Message += fmt.Sprintf(" Did you mean %s?", s)
			d.Suggestion = s
		}
		d.End = d.Start + len(n.Name)
		return nil, d
	}
	isAgg := f.agg != nil
	isWin := f.win != nil
	if !isAgg && !isWin && (n.HasBy || len(n.OrderBy) > 0) {
		return nil, errAt(n.P, "by_not_allowed", "%s works on one row at a time, so BY and ORDER BY do not apply. They are for aggregates such as SUM(x BY region).", f.Name)
	}
	if len(n.OrderBy) > 0 && !isWin {
		return nil, errAt(n.P, "order_not_allowed", "%s does not take ORDER BY.", f.Name)
	}
	if isWin && c.mode == modeAgg {
		return nil, errAt(n.P, "window_in_group", "%s keeps every row, so it cannot be used inside a group step's aggregates. Use it in a formula step, before or after the group.", f.Name)
	}
	if isWin && f.needOrder && len(n.OrderBy) == 0 {
		return nil, errAt(n.P, "order_needed", "%s needs an order, for example %s ORDER BY month.", f.Name, strings.TrimSuffix(f.Signature, ")")+" ORDER BY ...)")
	}
	lo, hi := f.arity()
	if len(n.Args) < lo || len(n.Args) > hi {
		want := fmt.Sprintf("%d", lo)
		if hi != lo {
			if hi >= 1<<20 {
				want = fmt.Sprintf("at least %d", lo)
			} else {
				want = fmt.Sprintf("%d to %d", lo, hi)
			}
		}
		return nil, errAt(n.P, "wrong_arg_count", "%s needs %s argument(s) but got %d. Usage: %s", f.Name, want, len(n.Args), f.Signature)
	}

	// Arguments of an aggregate are evaluated per row, whatever the outer mode.
	argc := c
	if isAgg || isWin {
		cp := *c
		cp.mode = modeRow
		cp.hoist = nil
		cp.implicitBy = nil
		argc = &cp
	}
	args := make([]*ex, len(n.Args))
	for i, an := range n.Args {
		e, d := argc.node(an)
		if d != nil {
			return nil, d
		}
		if (isAgg || isWin) && e.kind != kindRow {
			return nil, errAt(an.Span(), "nested_aggregate", "An aggregate cannot be used inside another aggregate (%s).", f.Name)
		}
		def := f.argDef(i)
		switch def.Type {
		case "condition":
			e, d = c.toPred(e, an.Span())
			if d != nil {
				return nil, d
			}
		default:
			if e.pred {
				v, err := c.toValue(e)
				if err != nil {
					return nil, errAt(an.Span(), "unsupported", "%v", err)
				}
				e = v
			}
			if d := checkArgType(f, def, e, an.Span()); d != nil {
				return nil, d
			}
		}
		args[i] = e
	}

	if isWin {
		return c.window(f, n, args, argc)
	}
	if !isAgg {
		out, d := f.row(c, n, args)
		if d != nil {
			if d.Start == 0 && d.End == 0 {
				d.Start, d.End = n.P.Start, n.P.End
			}
			return nil, d
		}
		for _, a := range args {
			out.kind = maxKind(out.kind, a.kind)
		}
		return out, nil
	}
	return c.aggregate(f, n, args)
}

func checkArgType(f *FuncDef, def ArgDef, e *ex, p formula.Pos) *Diagnostic {
	ok := true
	switch def.Type {
	case "number":
		ok = isNum(e.typ) || e.typ == semantic.TypeUnknown
	case "text":
		ok = e.typ == semantic.TypeString || e.typ == semantic.TypeUnknown
	case "date":
		ok = e.typ.Temporal() || e.typ == semantic.TypeUnknown
	case "bool":
		ok = e.typ == semantic.TypeBoolean || e.typ == semantic.TypeUnknown
	}
	if ok {
		return nil
	}
	want := map[string]string{"number": "a number", "text": "text", "date": "a date", "bool": "true/false"}[def.Type]
	return errAt(p, "type_mismatch", "%s: %q needs %s, but this is %s.", f.Name, def.Name, want, typeName(e.typ))
}

func (c *ectx) aggregate(f *FuncDef, n *formula.Call, args []*ex) (*ex, *Diagnostic) {
	sql, typ, windowable, err := f.agg(c, args)
	if err != nil {
		return nil, errAt(n.P, "unsupported", "%s: %v", f.Name, err)
	}
	if c.mode == modeAgg {
		if n.HasBy {
			return nil, errAt(n.P, "by_in_group", "BY is for row-level formulas. A group step already groups by its own columns.")
		}
		return &ex{sql: sql, typ: typ, kind: kindAgg}, nil
	}
	if !windowable {
		return nil, errAt(n.P, "aggregate_needs_group", "%s cannot be computed beside individual rows. Use it in a group step.", f.Name)
	}
	var parts []string
	switch {
	case n.HasBy && len(c.implicitBy) > 0:
		return nil, errAt(n.P, "by_in_group", "This condition already works per group; remove BY.")
	case n.HasBy:
		for _, bn := range n.By {
			b, d := c.node(bn)
			if d != nil {
				return nil, d
			}
			if b.kind != kindRow {
				return nil, errAt(bn.Span(), "nested_aggregate", "BY needs columns or row-level formulas, not aggregates.")
			}
			v, err := c.toValue(b)
			if err != nil {
				return nil, errAt(bn.Span(), "unsupported", "%v", err)
			}
			parts = append(parts, v.sql)
		}
	default:
		for _, name := range c.implicitBy {
			q, d := c.qi(name)
			if d != nil {
				return nil, d
			}
			parts = append(parts, q)
		}
	}
	over := "OVER ()"
	if len(parts) > 0 {
		over = "OVER (PARTITION BY " + strings.Join(parts, ", ") + ")"
	}
	e := &ex{sql: sql + " " + over, typ: typ, kind: kindWin}
	return c.maybeHoist(e), nil
}

// maybeHoist moves a window expression into a hidden column when windows are
// not allowed inline (WHERE).
func (c *ectx) maybeHoist(e *ex) *ex {
	if c.hoist == nil || e.kind != kindWin {
		return e
	}
	name := fmt.Sprintf("__w%d", len(*c.hoist)+1)
	*c.hoist = append(*c.hoist, hoisted{name: name, sql: e.sql})
	q, _ := c.d.QuoteIdent(name)
	return &ex{sql: q, typ: e.typ, kind: kindRow}
}

// winOver is the compiled OVER clause of a window function.
type winOver struct {
	partition []string // value expressions
	order     []string // ORDER BY terms with direction and NULL placement
}

func (o winOver) clause(frame string) string {
	var parts []string
	if len(o.partition) > 0 {
		parts = append(parts, "PARTITION BY "+strings.Join(o.partition, ", "))
	}
	if len(o.order) > 0 {
		parts = append(parts, "ORDER BY "+strings.Join(o.order, ", "))
		if frame != "" {
			parts = append(parts, frame)
		}
	}
	return "OVER (" + strings.Join(parts, " ") + ")"
}

func (c *ectx) window(f *FuncDef, n *formula.Call, args []*ex, argc *ectx) (*ex, *Diagnostic) {
	var o winOver
	for _, bn := range n.By {
		b, d := argc.node(bn)
		if d != nil {
			return nil, d
		}
		if b.kind != kindRow {
			return nil, errAt(bn.Span(), "nested_aggregate", "BY needs columns or row-level formulas, not aggregates.")
		}
		v, err := c.toValue(b)
		if err != nil {
			return nil, errAt(bn.Span(), "unsupported", "%v", err)
		}
		o.partition = append(o.partition, v.sql)
	}
	for _, name := range c.implicitBy {
		if len(n.By) == 0 {
			q, d := c.qi(name)
			if d != nil {
				return nil, d
			}
			o.partition = append(o.partition, q)
		}
	}
	for _, ob := range n.OrderBy {
		x, d := argc.node(ob.X)
		if d != nil {
			return nil, d
		}
		if x.kind != kindRow {
			return nil, errAt(ob.X.Span(), "nested_aggregate", "ORDER BY needs columns or row-level formulas, not aggregates.")
		}
		v, err := c.toValue(x)
		if err != nil {
			return nil, errAt(ob.X.Span(), "unsupported", "%v", err)
		}
		o.order = append(o.order, c.d.OrderBy(v.sql, ob.Desc, semantic.NullsLast))
	}
	if !c.d.Capabilities().WindowFunctions {
		return nil, errAt(n.P, "unsupported", "%s needs window functions, which %s does not have.", f.Name, c.d.Name())
	}
	sql, typ, err := f.win(c, args, o)
	if err != nil {
		return nil, errAt(n.P, "unsupported", "%s: %v", f.Name, err)
	}
	return c.maybeHoist(&ex{sql: sql, typ: typ, kind: kindWin}), nil
}
