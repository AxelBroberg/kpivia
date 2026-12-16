// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Package expr is the small, side-effect-free formula language of paginated
// reports (ADR-0028). It evaluates over the current row, report parameters
// and group or report aggregates; it cannot reach the file system, the
// network or the database, and its work is bounded by the expression size.
//
//	[amount] * 1.25                      a field of the current row
//	@year                                a report parameter
//	if([qty] > 10, 'bulk', 'single')     conditional
//	sum([amount])                        aggregate over the current group
//	sum([amount], 'report')              aggregate over the whole report
//	runningSum([amount])                 running total within the group
//	runningSum([amount], 'report')       running total over the report
//	format([amount], 2) & ' kr'          text, with & to join
package expr

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode"
)

// Limits on a single expression.
const (
	MaxLength = 2000
	MaxDepth  = 40
)

// ErrSyntax is returned for expressions that do not parse.
var ErrSyntax = errors.New("expr: syntax error")

// ErrEval is returned when an expression cannot be evaluated.
var ErrEval = errors.New("expr: cannot evaluate")

// Env gives an expression its data. Missing fields and parameters are nil.
type Env interface {
	Field(name string) any
	Param(name string) any
	// Aggregate is sum, count, avg, min or max of field over the group or,
	// when scope is "report", the whole report.
	Aggregate(fn, field, scope string) (float64, error)
	// Running is the running total of field up to the current row, within
	// the group or, when scope is "report", the whole report.
	Running(field, scope string) (float64, error)
}

// Expr is a parsed expression.
type Expr struct{ root node }

// Fields returns the field names an expression reads, for validation.
func (e *Expr) Fields() []string {
	var out []string
	var walk func(n node)
	walk = func(n node) {
		switch x := n.(type) {
		case fieldNode:
			out = append(out, string(x))
		case *callNode:
			for _, a := range x.args {
				walk(a)
			}
		case *binNode:
			walk(x.l)
			walk(x.r)
		case *unNode:
			walk(x.x)
		}
	}
	walk(e.root)
	return out
}

type node interface{}

type (
	numNode   float64
	strNode   string
	boolNode  bool
	nullNode  struct{}
	fieldNode string
	paramNode string
	unNode    struct {
		op string
		x  node
	}
	binNode struct {
		op   string
		l, r node
	}
	callNode struct {
		name string
		args []node
	}
)

// Parse parses an expression.
func Parse(src string) (*Expr, error) {
	if len(src) > MaxLength {
		return nil, fmt.Errorf("%w: longer than %d characters", ErrSyntax, MaxLength)
	}
	toks, err := lex(src)
	if err != nil {
		return nil, err
	}
	p := &parser{toks: toks}
	n, err := p.or(0)
	if err != nil {
		return nil, err
	}
	if p.pos != len(p.toks) {
		return nil, fmt.Errorf("%w: unexpected %q", ErrSyntax, p.toks[p.pos].text)
	}
	return &Expr{root: n}, nil
}

type token struct {
	kind string // num str ident field param op
	text string
}

func lex(s string) ([]token, error) {
	var out []token
	r := []rune(s)
	for i := 0; i < len(r); {
		c := r[i]
		switch {
		case unicode.IsSpace(c):
			i++
		case unicode.IsDigit(c) || (c == '.' && i+1 < len(r) && unicode.IsDigit(r[i+1])):
			j := i
			for j < len(r) && (unicode.IsDigit(r[j]) || r[j] == '.') {
				j++
			}
			out = append(out, token{"num", string(r[i:j])})
			i = j
		case c == '\'' || c == '"':
			j := i + 1
			var b strings.Builder
			for ; j < len(r) && r[j] != c; j++ {
				b.WriteRune(r[j])
			}
			if j >= len(r) {
				return nil, fmt.Errorf("%w: unterminated text", ErrSyntax)
			}
			out = append(out, token{"str", b.String()})
			i = j + 1
		case c == '[':
			j := i + 1
			for j < len(r) && r[j] != ']' {
				j++
			}
			if j >= len(r) || j == i+1 {
				return nil, fmt.Errorf("%w: bad field reference", ErrSyntax)
			}
			out = append(out, token{"field", string(r[i+1 : j])})
			i = j + 1
		case c == '@':
			j := i + 1
			for j < len(r) && (unicode.IsLetter(r[j]) || unicode.IsDigit(r[j]) || r[j] == '_') {
				j++
			}
			if j == i+1 {
				return nil, fmt.Errorf("%w: bad parameter reference", ErrSyntax)
			}
			out = append(out, token{"param", string(r[i+1 : j])})
			i = j
		case unicode.IsLetter(c) || c == '_':
			j := i
			for j < len(r) && (unicode.IsLetter(r[j]) || unicode.IsDigit(r[j]) || r[j] == '_') {
				j++
			}
			out = append(out, token{"ident", string(r[i:j])})
			i = j
		default:
			two := ""
			if i+1 < len(r) {
				two = string(r[i : i+2])
			}
			switch two {
			case "<=", ">=", "<>", "!=", "&&", "||":
				out = append(out, token{"op", two})
				i += 2
				continue
			}
			if strings.ContainsRune("+-*/%&=<>(),!", c) {
				out = append(out, token{"op", string(c)})
				i++
				continue
			}
			return nil, fmt.Errorf("%w: unexpected %q", ErrSyntax, string(c))
		}
	}
	return out, nil
}

type parser struct {
	toks []token
	pos  int
}

func (p *parser) peek() *token {
	if p.pos < len(p.toks) {
		return &p.toks[p.pos]
	}
	return nil
}

func (p *parser) isOp(ops ...string) (string, bool) {
	t := p.peek()
	if t == nil {
		return "", false
	}
	for _, o := range ops {
		if (t.kind == "op" || t.kind == "ident") && t.text == o {
			return o, true
		}
	}
	return "", false
}

func (p *parser) binary(depth int, next func(int) (node, error), ops ...string) (node, error) {
	l, err := next(depth)
	if err != nil {
		return nil, err
	}
	for {
		op, ok := p.isOp(ops...)
		if !ok {
			return l, nil
		}
		p.pos++
		r, err := next(depth)
		if err != nil {
			return nil, err
		}
		switch op {
		case "&&":
			op = "and"
		case "||":
			op = "or"
		case "!=":
			op = "<>"
		}
		l = &binNode{op, l, r}
	}
}

func (p *parser) or(d int) (node, error)  { return p.binary(d, p.and, "or", "||") }
func (p *parser) and(d int) (node, error) { return p.binary(d, p.cmp, "and", "&&") }
func (p *parser) cmp(d int) (node, error) {
	return p.binary(d, p.add, "=", "<>", "!=", "<=", ">=", "<", ">")
}
func (p *parser) add(d int) (node, error) { return p.binary(d, p.mul, "+", "-", "&") }
func (p *parser) mul(d int) (node, error) { return p.binary(d, p.unary, "*", "/", "%") }

func (p *parser) unary(d int) (node, error) {
	if d > MaxDepth {
		return nil, fmt.Errorf("%w: nested too deeply", ErrSyntax)
	}
	if op, ok := p.isOp("-", "not", "!"); ok {
		p.pos++
		x, err := p.unary(d + 1)
		if err != nil {
			return nil, err
		}
		if op == "!" {
			op = "not"
		}
		return &unNode{op, x}, nil
	}
	return p.primary(d)
}

func (p *parser) primary(d int) (node, error) {
	t := p.peek()
	if t == nil {
		return nil, fmt.Errorf("%w: unexpected end", ErrSyntax)
	}
	p.pos++
	switch t.kind {
	case "num":
		f, err := strconv.ParseFloat(t.text, 64)
		if err != nil {
			return nil, fmt.Errorf("%w: bad number %q", ErrSyntax, t.text)
		}
		return numNode(f), nil
	case "str":
		return strNode(t.text), nil
	case "field":
		return fieldNode(t.text), nil
	case "param":
		return paramNode(t.text), nil
	case "op":
		if t.text == "(" {
			n, err := p.or(d + 1)
			if err != nil {
				return nil, err
			}
			if op, ok := p.isOp(")"); !ok || op != ")" {
				return nil, fmt.Errorf("%w: missing )", ErrSyntax)
			}
			p.pos++
			return n, nil
		}
	case "ident":
		switch strings.ToLower(t.text) {
		case "true":
			return boolNode(true), nil
		case "false":
			return boolNode(false), nil
		case "null":
			return nullNode{}, nil
		}
		if _, ok := p.isOp("("); !ok {
			return nil, fmt.Errorf("%w: %q is not a function call", ErrSyntax, t.text)
		}
		p.pos++
		c := &callNode{name: strings.ToLower(t.text)}
		if _, ok := p.isOp(")"); ok {
			p.pos++
			return c, nil
		}
		for {
			a, err := p.or(d + 1)
			if err != nil {
				return nil, err
			}
			c.args = append(c.args, a)
			if _, ok := p.isOp(","); ok {
				p.pos++
				continue
			}
			if _, ok := p.isOp(")"); ok {
				p.pos++
				return c, nil
			}
			return nil, fmt.Errorf("%w: expected , or )", ErrSyntax)
		}
	}
	return nil, fmt.Errorf("%w: unexpected %q", ErrSyntax, t.text)
}

// Eval evaluates the expression. The result is a float64, string, bool or nil.
func (e *Expr) Eval(env Env) (any, error) { return eval(e.root, env) }

func evalErr(format string, a ...any) error {
	return fmt.Errorf("%w: %s", ErrEval, fmt.Sprintf(format, a...))
}

func eval(n node, env Env) (any, error) {
	switch x := n.(type) {
	case numNode:
		return float64(x), nil
	case strNode:
		return string(x), nil
	case boolNode:
		return bool(x), nil
	case nullNode:
		return nil, nil
	case fieldNode:
		return normalise(env.Field(string(x))), nil
	case paramNode:
		return normalise(env.Param(string(x))), nil
	case *unNode:
		v, err := eval(x.x, env)
		if err != nil {
			return nil, err
		}
		if x.op == "not" {
			return !Truthy(v), nil
		}
		f, ok := number(v)
		if !ok {
			return nil, evalErr("cannot negate a non-number")
		}
		return -f, nil
	case *binNode:
		return evalBin(x, env)
	case *callNode:
		return call(x, env)
	}
	return nil, evalErr("unknown node")
}

func normalise(v any) any {
	switch x := v.(type) {
	case int:
		return float64(x)
	case int32:
		return float64(x)
	case int64:
		return float64(x)
	case float32:
		return float64(x)
	}
	return v
}

// Truthy is the truth value used by if, and, or and not.
func Truthy(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case float64:
		return x != 0
	case string:
		return x != ""
	}
	return true
}

func number(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case bool:
		if x {
			return 1, true
		}
		return 0, true
	case nil:
		return 0, true
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(x), 64)
		return f, err == nil
	}
	return 0, false
}

// Text renders a value as text, as the & operator and format do.
func Text(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case float64:
		if x == math.Trunc(x) && math.Abs(x) < 1e15 {
			return strconv.FormatFloat(x, 'f', 0, 64)
		}
		return strconv.FormatFloat(x, 'f', -1, 64)
	}
	return fmt.Sprint(v)
}

func evalBin(x *binNode, env Env) (any, error) {
	l, err := eval(x.l, env)
	if err != nil {
		return nil, err
	}
	if x.op == "and" && !Truthy(l) {
		return false, nil
	}
	if x.op == "or" && Truthy(l) {
		return true, nil
	}
	r, err := eval(x.r, env)
	if err != nil {
		return nil, err
	}
	switch x.op {
	case "and", "or":
		return Truthy(r), nil
	case "&":
		return Text(l) + Text(r), nil
	case "=", "<>", "<", "<=", ">", ">=":
		c := compare(l, r)
		switch x.op {
		case "=":
			return c == 0, nil
		case "<>":
			return c != 0, nil
		case "<":
			return c < 0, nil
		case "<=":
			return c <= 0, nil
		case ">":
			return c > 0, nil
		}
		return c >= 0, nil
	}
	a, ok1 := number(l)
	b, ok2 := number(r)
	if !ok1 || !ok2 {
		return nil, evalErr("%q needs numbers", x.op)
	}
	switch x.op {
	case "+":
		return a + b, nil
	case "-":
		return a - b, nil
	case "*":
		return a * b, nil
	case "/":
		if b == 0 {
			return nil, nil // division by zero is empty, not an error
		}
		return a / b, nil
	case "%":
		if b == 0 {
			return nil, nil
		}
		return math.Mod(a, b), nil
	}
	return nil, evalErr("unknown operator")
}

func compare(a, b any) int {
	fa, oka := a.(float64)
	fb, okb := b.(float64)
	if oka && okb {
		switch {
		case fa < fb:
			return -1
		case fa > fb:
			return 1
		}
		return 0
	}
	return strings.Compare(Text(a), Text(b))
}

func call(c *callNode, env Env) (any, error) {
	// if is lazy so only the chosen branch runs.
	if c.name == "if" {
		if len(c.args) != 3 {
			return nil, evalErr("if needs 3 arguments")
		}
		cond, err := eval(c.args[0], env)
		if err != nil {
			return nil, err
		}
		if Truthy(cond) {
			return eval(c.args[1], env)
		}
		return eval(c.args[2], env)
	}
	switch c.name {
	case "sum", "count", "avg", "min", "max", "runningsum":
		return aggregate(c, env)
	}
	args := make([]any, len(c.args))
	for i, a := range c.args {
		v, err := eval(a, env)
		if err != nil {
			return nil, err
		}
		args[i] = v
	}
	need := func(n int) error {
		if len(args) != n {
			return evalErr("%s needs %d argument(s)", c.name, n)
		}
		return nil
	}
	num := func(i int) (float64, error) {
		f, ok := number(args[i])
		if !ok {
			return 0, evalErr("%s needs a number", c.name)
		}
		return f, nil
	}
	switch c.name {
	case "round", "format":
		if len(args) < 1 || len(args) > 2 {
			return nil, evalErr("%s needs 1 or 2 arguments", c.name)
		}
		f, err := num(0)
		if err != nil {
			return nil, err
		}
		d := 0.0
		if len(args) == 2 {
			if d, err = num(1); err != nil {
				return nil, err
			}
		}
		if d < 0 || d > 10 {
			return nil, evalErr("decimals must be 0 to 10")
		}
		if c.name == "format" {
			return strconv.FormatFloat(f, 'f', int(d), 64), nil
		}
		p := math.Pow(10, d)
		return math.Round(f*p) / p, nil
	case "abs":
		if err := need(1); err != nil {
			return nil, err
		}
		f, err := num(0)
		return math.Abs(f), err
	case "upper":
		if err := need(1); err != nil {
			return nil, err
		}
		return strings.ToUpper(Text(args[0])), nil
	case "lower":
		if err := need(1); err != nil {
			return nil, err
		}
		return strings.ToLower(Text(args[0])), nil
	case "trim":
		if err := need(1); err != nil {
			return nil, err
		}
		return strings.TrimSpace(Text(args[0])), nil
	case "len":
		if err := need(1); err != nil {
			return nil, err
		}
		return float64(len([]rune(Text(args[0])))), nil
	case "concat":
		var b strings.Builder
		for _, a := range args {
			b.WriteString(Text(a))
		}
		return b.String(), nil
	case "coalesce":
		for _, a := range args {
			if a != nil && a != "" {
				return a, nil
			}
		}
		return nil, nil
	case "isnull":
		if err := need(1); err != nil {
			return nil, err
		}
		return args[0] == nil, nil
	}
	return nil, evalErr("unknown function %q", c.name)
}

func aggregate(c *callNode, env Env) (any, error) {
	scope := ""
	if c.name == "count" && len(c.args) == 0 {
		return env.Aggregate("count", "", scope)
	}
	if len(c.args) < 1 || len(c.args) > 2 {
		return nil, evalErr("%s needs a field and an optional scope", c.name)
	}
	f, ok := c.args[0].(fieldNode)
	if !ok {
		return nil, evalErr("%s needs a [field]", c.name)
	}
	if len(c.args) == 2 {
		s, ok := c.args[1].(strNode)
		if !ok || (s != "report" && s != "group") {
			return nil, evalErr("scope must be 'group' or 'report'")
		}
		scope = string(s)
	}
	if c.name == "runningsum" {
		return env.Running(string(f), scope)
	}
	return env.Aggregate(c.name, string(f), scope)
}
