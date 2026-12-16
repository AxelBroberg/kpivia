// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package grid

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/AxelBroberg/kpivia/internal/grid/formula"
	"github.com/AxelBroberg/kpivia/internal/semantic"
)

// Evaluation kinds of a compiled expression.
const (
	kindRow = iota
	kindAgg
	kindWin
)

type mode int

const (
	// modeRow compiles a formula evaluated for every row. Aggregates become
	// window functions: SUM(x) is the table total, SUM(x BY g) the group total.
	modeRow mode = iota
	// modeAgg compiles an aggregate of a group step. Bare columns must be
	// grouping columns.
	modeAgg
)

// ex is a compiled expression.
type ex struct {
	sql  string
	typ  semantic.DataType
	pred bool // sql is a predicate (comparison, AND, OR, NOT) rather than a value
	kind int
	lit  bool // a literal constant
	null bool // the NULL literal
	str  *string
	ival *int64 // integer literal value, for arguments that must be fixed
}

// hoisted is a window expression moved into a hidden column so a WHERE can use it.
type hoisted struct{ name, sql string }

// ectx carries what compiling one formula needs.
type ectx struct {
	d     semantic.Dialect
	sc    *scope
	mode  mode
	group map[string]bool // modeAgg: columns that are grouped by
	args  *[]any
	// from is the relation the step reads; qual, when set, qualifies column
	// references with it (correlated lookups).
	from, qual string
	// implicitBy partitions every aggregate by these columns (keepGroups).
	implicitBy []string
	// hoist, when set, collects window expressions as hidden columns; set
	// where windows are not allowed inline (WHERE).
	hoist *[]hoisted
	// noWindow rejects window expressions (aggregates of a group step).
	field string
}

func (c *ectx) param(v any) string {
	*c.args = append(*c.args, v)
	return semantic.ParamMarker(len(*c.args) - 1)
}

func (c *ectx) qi(name string) (string, *Diagnostic) {
	q, err := c.d.QuoteIdent(name)
	if err != nil {
		return "", &Diagnostic{Severity: "error", Code: "invalid_name", Message: fmt.Sprintf("The name %q cannot be used as a column in %s: %v", name, c.d.Name(), err), Field: c.field}
	}
	return q, nil
}

// compile compiles src and returns a value expression.
func (c *ectx) compile(src string) (*ex, *Diagnostic) {
	n, perr := formula.Parse(src)
	if perr != nil {
		d := fromParse(perr)
		d.Field = c.field
		return nil, d
	}
	e, d := c.node(n)
	if d != nil {
		d.Field = c.field
		return nil, d
	}
	return e, nil
}

// compileValue compiles src to a value (boolean results become boolean values).
func (c *ectx) compileValue(src string) (*ex, *Diagnostic) {
	e, d := c.compile(src)
	if d != nil {
		return nil, d
	}
	v, err := c.toValue(e)
	if err != nil {
		return nil, &Diagnostic{Severity: "error", Code: "unsupported", Message: err.Error(), Field: c.field}
	}
	return v, nil
}

// compilePred compiles src to a condition.
func (c *ectx) compilePred(src string) (*ex, *Diagnostic) {
	e, d := c.compile(src)
	if d != nil {
		return nil, d
	}
	p, d2 := c.toPred(e, formula.Pos{})
	if d2 != nil {
		d2.Field = c.field
		return nil, d2
	}
	return p, nil
}

func (c *ectx) boolValue(b bool) (string, error) {
	s := "0"
	if b {
		s = "1"
	}
	return c.d.Cast(s, semantic.TypeBoolean)
}

func (c *ectx) toValue(e *ex) (*ex, error) {
	if !e.pred {
		return e, nil
	}
	t, err := c.boolValue(true)
	if err != nil {
		return nil, err
	}
	f, err := c.boolValue(false)
	if err != nil {
		return nil, err
	}
	out := *e
	out.sql = "CASE WHEN " + e.sql + " THEN " + t + " WHEN NOT " + e.sql + " THEN " + f + " ELSE NULL END"
	out.pred = false
	return &out, nil
}

func (c *ectx) toPred(e *ex, p formula.Pos) (*ex, *Diagnostic) {
	if e.pred {
		return e, nil
	}
	if e.typ != semantic.TypeBoolean && e.typ != semantic.TypeUnknown {
		return nil, errAt(p, "type_mismatch", "A true/false condition is expected here, but this is %s.", typeName(e.typ))
	}
	t, err := c.boolValue(true)
	if err != nil {
		return nil, &Diagnostic{Severity: "error", Code: "unsupported", Message: err.Error()}
	}
	out := *e
	out.sql = "(" + e.sql + " = " + t + ")"
	out.pred = true
	return &out, nil
}

func typeName(t semantic.DataType) string {
	switch t {
	case semantic.TypeString:
		return "text"
	case semantic.TypeInteger, semantic.TypeDecimal, semantic.TypeFloat:
		return "a number"
	case semantic.TypeBoolean:
		return "true/false"
	case semantic.TypeDate, semantic.TypeTimestamp, semantic.TypeTimestampTZ:
		return "a date"
	case semantic.TypeUnknown:
		return "an unknown type"
	}
	return string(t)
}

func isNum(t semantic.DataType) bool { return t.Numeric() }

func numResult(a, b semantic.DataType) semantic.DataType {
	switch {
	case a == semantic.TypeFloat || b == semantic.TypeFloat:
		return semantic.TypeFloat
	case a == semantic.TypeDecimal || b == semantic.TypeDecimal:
		return semantic.TypeDecimal
	case a == semantic.TypeInteger && b == semantic.TypeInteger:
		return semantic.TypeInteger
	}
	return semantic.TypeDecimal
}

func maxKind(a, b int) int { return max(a, b) }

func (c *ectx) node(n formula.Node) (*ex, *Diagnostic) {
	switch n := n.(type) {
	case *formula.Lit:
		return c.lit(n)
	case *formula.Ref:
		return c.ref(n)
	case *formula.Unary:
		return c.unary(n)
	case *formula.Binary:
		return c.binary(n)
	case *formula.Call:
		return c.call(n)
	}
	return nil, &Diagnostic{Severity: "error", Code: "internal", Message: "unsupported formula node"}
}

func (c *ectx) lit(n *formula.Lit) (*ex, *Diagnostic) {
	switch n.Kind {
	case formula.LitNumber:
		f, err := strconv.ParseFloat(n.Number, 64)
		if err != nil || math.IsInf(f, 0) || math.IsNaN(f) {
			return nil, errAt(n.P, "bad_number", "%q is not a number this engine can use.", n.Number)
		}
		typ := semantic.TypeDecimal
		if !strings.ContainsAny(n.Number, ".eE") {
			typ = semantic.TypeInteger
		}
		// Numbers are checked by ParseFloat and contain only digits, '.', 'e',
		// 'E', '+' and '-', so they are safe to write into the statement.
		text := n.Number
		if strings.HasPrefix(text, ".") {
			text = "0" + text
		}
		if strings.ContainsAny(n.Number, "eE") {
			text = strconv.FormatFloat(f, 'f', -1, 64)
			typ = semantic.TypeDecimal
		}
		out := &ex{sql: text, typ: typ, lit: true}
		if typ == semantic.TypeInteger {
			if v, err := strconv.ParseInt(text, 10, 64); err == nil {
				out.ival = &v
			}
		}
		return out, nil
	case formula.LitString:
		s := n.Str
		cast, err := c.d.Cast(c.param(s), semantic.TypeString)
		if err != nil {
			return nil, errAt(n.P, "unsupported", "%v", err)
		}
		return &ex{sql: cast, typ: semantic.TypeString, lit: true, str: &s}, nil
	case formula.LitBool:
		if n.Bool {
			return &ex{sql: "(1 = 1)", typ: semantic.TypeBoolean, pred: true, lit: true}, nil
		}
		return &ex{sql: "(1 = 0)", typ: semantic.TypeBoolean, pred: true, lit: true}, nil
	}
	return &ex{sql: "NULL", typ: semantic.TypeUnknown, lit: true, null: true}, nil
}

func (c *ectx) ref(n *formula.Ref) (*ex, *Diagnostic) {
	col, ok, ambiguous := c.sc.find(n.Name)
	if ambiguous {
		return nil, errAt(n.P, "ambiguous_column", "More than one column is called %q (they differ only in capitals). Use the exact spelling.", n.Name)
	}
	if !ok {
		d := errAt(n.P, "unknown_column", "There is no column called %q.", n.Name)
		if s := closest(n.Name, c.sc.names()); s != "" {
			d.Message += fmt.Sprintf(" Did you mean %q?", s)
			d.Suggestion = quoteRef(s)
		} else if len(c.sc.names()) > 0 {
			d.Message += " Available columns: " + strings.Join(limitList(c.sc.names(), 8), ", ") + "."
		}
		return nil, d
	}
	if c.mode == modeAgg && !c.group[col.Name] {
		return nil, errAt(n.P, "column_outside_aggregate", "%q is neither a grouping column nor inside an aggregate. Use something like SUM(%s) or add it to the group.", col.Name, quoteRef(col.Name))
	}
	q, d := c.qi(col.Name)
	if d != nil {
		d.Start, d.End = n.P.Start, n.P.End
		return nil, d
	}
	if c.qual != "" {
		q = c.qual + "." + q
	}
	e := &ex{sql: q, typ: col.Type}
	if col.Type == semantic.TypeBoolean {
		e.typ = semantic.TypeBoolean
	}
	return e, nil
}

func quoteRef(name string) string {
	for _, r := range name {
		ok := r == '_' || r == '.' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r > 127
		if !ok {
			return "[" + strings.ReplaceAll(name, "]", "]]") + "]"
		}
	}
	return name
}

func limitList(s []string, n int) []string {
	if len(s) <= n {
		return s
	}
	return append(append([]string(nil), s[:n]...), "…")
}

func (c *ectx) unary(n *formula.Unary) (*ex, *Diagnostic) {
	x, d := c.node(n.X)
	if d != nil {
		return nil, d
	}
	switch n.Op {
	case "NOT":
		p, d := c.toPred(x, n.X.Span())
		if d != nil {
			return nil, d
		}
		return &ex{sql: "(NOT " + p.sql + ")", typ: semantic.TypeBoolean, pred: true, kind: p.kind}, nil
	case "-", "+":
		if !isNum(x.typ) && x.typ != semantic.TypeUnknown {
			return nil, errAt(n.P, "type_mismatch", "%q needs a number, but this is %s.", n.Op, typeName(x.typ))
		}
		if n.Op == "+" {
			return x, nil
		}
		neg := &ex{sql: "(-" + x.sql + ")", typ: x.typ, kind: x.kind}
		if x.ival != nil {
			v := -*x.ival
			neg.ival, neg.lit = &v, true
		}
		return neg, nil
	case "%":
		if !isNum(x.typ) && x.typ != semantic.TypeUnknown {
			return nil, errAt(n.P, "type_mismatch", "%% needs a number, but this is %s.", typeName(x.typ))
		}
		return &ex{sql: "(" + c.d.SafeDivide(x.sql, "100") + ")", typ: semantic.TypeFloat, kind: x.kind}, nil
	}
	return nil, errAt(n.P, "internal", "unknown operator %q", n.Op)
}

func (c *ectx) binary(n *formula.Binary) (*ex, *Diagnostic) {
	x, d := c.node(n.X)
	if d != nil {
		return nil, d
	}
	y, d := c.node(n.Y)
	if d != nil {
		return nil, d
	}
	kind := maxKind(x.kind, y.kind)
	switch n.Op {
	case "AND", "OR":
		px, d := c.toPred(x, n.X.Span())
		if d != nil {
			return nil, d
		}
		py, d := c.toPred(y, n.Y.Span())
		if d != nil {
			return nil, d
		}
		return &ex{sql: "(" + px.sql + " " + n.Op + " " + py.sql + ")", typ: semantic.TypeBoolean, pred: true, kind: kind}, nil
	case "&":
		xs, err := c.asText(x)
		if err != nil {
			return nil, errAt(n.P, "unsupported", "%v", err)
		}
		ys, err := c.asText(y)
		if err != nil {
			return nil, errAt(n.P, "unsupported", "%v", err)
		}
		return &ex{sql: c.concat(xs, ys), typ: semantic.TypeString, kind: kind}, nil
	case "=", "<>", "<", "<=", ">", ">=":
		return c.compare(n, x, y, kind)
	}
	// Arithmetic.
	for _, side := range []struct {
		e *ex
		p formula.Pos
	}{{x, n.X.Span()}, {y, n.Y.Span()}} {
		if !isNum(side.e.typ) && side.e.typ != semantic.TypeUnknown {
			return nil, errAt(side.p, "type_mismatch", "%q needs numbers, but this is %s.", n.Op, typeName(side.e.typ))
		}
	}
	switch n.Op {
	case "/":
		return &ex{sql: c.d.SafeDivide(x.sql, y.sql), typ: semantic.TypeFloat, kind: kind}, nil
	case "^":
		return &ex{sql: "POWER(" + x.sql + ", " + y.sql + ")", typ: semantic.TypeFloat, kind: kind}, nil
	}
	return &ex{sql: "(" + x.sql + " " + n.Op + " " + y.sql + ")", typ: numResult(x.typ, y.typ), kind: kind}, nil
}

func (c *ectx) asText(e *ex) (string, error) {
	v, err := c.toValue(e)
	if err != nil {
		return "", err
	}
	s := v.sql
	if v.typ != semantic.TypeString {
		s, err = c.d.Cast(s, semantic.TypeString)
		if err != nil {
			return "", err
		}
	}
	return "COALESCE(" + s + ", " + stringConst(c) + ")", nil
}

// stringConst is a bound empty string.
func stringConst(c *ectx) string {
	s, _ := c.d.Cast(c.param(""), semantic.TypeString)
	return s
}

func (c *ectx) concat(a, b string) string {
	switch c.d.Name() {
	case "postgres", "redshift", "duckdb", "sqlite", "snowflake", "trino":
		return "(" + a + " || " + b + ")"
	}
	return "CONCAT(" + a + ", " + b + ")"
}

func comparableTypes(a, b semantic.DataType) bool {
	switch {
	case a == semantic.TypeUnknown || b == semantic.TypeUnknown:
		return true
	case isNum(a) && isNum(b):
		return true
	case a.Temporal() && b.Temporal():
		return true
	}
	return a == b
}

func (c *ectx) compare(n *formula.Binary, x, y *ex, kind int) (*ex, *Diagnostic) {
	// A text literal next to a date column is read as a date.
	if x.typ.Temporal() && y.str != nil {
		cast, d := c.dateLiteral(*y.str, x.typ, n.Y.Span())
		if d != nil {
			return nil, d
		}
		y = &ex{sql: cast, typ: x.typ, lit: true}
	} else if y.typ.Temporal() && x.str != nil {
		cast, d := c.dateLiteral(*x.str, y.typ, n.X.Span())
		if d != nil {
			return nil, d
		}
		x = &ex{sql: cast, typ: y.typ, lit: true}
	}
	if !comparableTypes(x.typ, y.typ) {
		return nil, errAt(n.P, "type_mismatch", "Cannot compare %s with %s using %q.", typeName(x.typ), typeName(y.typ), n.Op)
	}
	xv, err := c.toValue(x)
	if err != nil {
		return nil, errAt(n.P, "unsupported", "%v", err)
	}
	yv, err := c.toValue(y)
	if err != nil {
		return nil, errAt(n.P, "unsupported", "%v", err)
	}
	return &ex{sql: "(" + xv.sql + " " + n.Op + " " + yv.sql + ")", typ: semantic.TypeBoolean, pred: true, kind: kind}, nil
}

// dateLiteral turns a text constant into a bound date or timestamp.
func (c *ectx) dateLiteral(s string, t semantic.DataType, p formula.Pos) (string, *Diagnostic) {
	var param any
	target := t
	if t == semantic.TypeDate {
		tm, err := time.Parse("2006-01-02", s)
		if err != nil {
			return "", errAt(p, "bad_date", "%q is not a date; write dates as YYYY-MM-DD.", s)
		}
		param = tm
	} else {
		tm, err := time.Parse(time.RFC3339, s)
		if err != nil {
			tm, err = time.Parse("2006-01-02", s)
			if err != nil {
				tm2, err2 := time.Parse("2006-01-02 15:04:05", s)
				if err2 != nil {
					return "", errAt(p, "bad_date", "%q is not a date and time; write YYYY-MM-DD or YYYY-MM-DDThh:mm:ssZ.", s)
				}
				tm = tm2
			}
		}
		param = tm.UTC()
	}
	cast, err := c.d.Cast(c.param(param), target)
	if err != nil {
		return "", errAt(p, "unsupported", "%v", err)
	}
	return cast, nil
}
