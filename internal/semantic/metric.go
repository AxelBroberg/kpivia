// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package semantic

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Derived metric expressions are a closed arithmetic language: references
// ${name}, decimal numbers, + - * / and parentheses. They are parsed, never
// passed through as SQL, so metrics need no raw SQL permission.

type exprNode interface{ isExpr() }

type numNode struct{ v float64 }
type refNode struct{ ref string }

// paramNode is a what-if parameter of the metric's model, ${param:name}.
type paramNode struct{ name string }
type negNode struct{ x exprNode }
type binNode struct {
	op   byte
	l, r exprNode
}

func (numNode) isExpr()   {}
func (refNode) isExpr()   {}
func (paramNode) isExpr() {}
func (negNode) isExpr()   {}
func (binNode) isExpr()   {}

const maxExprLen = 4096

// parseMetricExpr parses a derived metric expression.
func parseMetricExpr(s string) (exprNode, error) {
	if len(s) > maxExprLen {
		return nil, fmt.Errorf("expression is longer than %d bytes", maxExprLen)
	}
	p := &exprParser{s: s}
	n, err := p.sum(0)
	if err != nil {
		return nil, err
	}
	p.space()
	if p.i < len(p.s) {
		return nil, fmt.Errorf("unexpected %q at position %d", p.s[p.i:p.i+1], p.i+1)
	}
	return n, nil
}

type exprParser struct {
	s string
	i int
}

const maxExprDepth = 64

func (p *exprParser) space() {
	for p.i < len(p.s) && (p.s[p.i] == ' ' || p.s[p.i] == '\t' || p.s[p.i] == '\n' || p.s[p.i] == '\r') {
		p.i++
	}
}

func (p *exprParser) sum(depth int) (exprNode, error) {
	l, err := p.product(depth)
	if err != nil {
		return nil, err
	}
	for {
		p.space()
		if p.i >= len(p.s) || (p.s[p.i] != '+' && p.s[p.i] != '-') {
			return l, nil
		}
		op := p.s[p.i]
		p.i++
		r, err := p.product(depth)
		if err != nil {
			return nil, err
		}
		l = binNode{op: op, l: l, r: r}
	}
}

func (p *exprParser) product(depth int) (exprNode, error) {
	l, err := p.unary(depth)
	if err != nil {
		return nil, err
	}
	for {
		p.space()
		if p.i >= len(p.s) || (p.s[p.i] != '*' && p.s[p.i] != '/') {
			return l, nil
		}
		op := p.s[p.i]
		p.i++
		r, err := p.unary(depth)
		if err != nil {
			return nil, err
		}
		l = binNode{op: op, l: l, r: r}
	}
}

func (p *exprParser) unary(depth int) (exprNode, error) {
	if depth > maxExprDepth {
		return nil, errors.New("expression is nested too deeply")
	}
	p.space()
	if p.i >= len(p.s) {
		return nil, errors.New("unexpected end of expression")
	}
	switch c := p.s[p.i]; {
	case c == '-':
		p.i++
		x, err := p.unary(depth + 1)
		if err != nil {
			return nil, err
		}
		return negNode{x}, nil
	case c == '(':
		p.i++
		n, err := p.sum(depth + 1)
		if err != nil {
			return nil, err
		}
		p.space()
		if p.i >= len(p.s) || p.s[p.i] != ')' {
			return nil, errors.New("missing )")
		}
		p.i++
		return n, nil
	case c == '$':
		if !strings.HasPrefix(p.s[p.i:], "${") {
			return nil, fmt.Errorf("expected ${ at position %d", p.i+1)
		}
		end := strings.IndexByte(p.s[p.i:], '}')
		if end < 0 {
			return nil, errors.New("unterminated ${ reference")
		}
		ref := strings.TrimSpace(p.s[p.i+2 : p.i+end])
		p.i += end + 1
		if ref == "" {
			return nil, errors.New("empty ${} reference")
		}
		if name, ok := strings.CutPrefix(ref, "param:"); ok {
			name = strings.TrimSpace(name)
			if name == "" {
				return nil, errors.New("empty ${param:} reference")
			}
			return paramNode{name}, nil
		}
		return refNode{ref}, nil
	case c >= '0' && c <= '9' || c == '.':
		start := p.i
		for p.i < len(p.s) && (p.s[p.i] >= '0' && p.s[p.i] <= '9' || p.s[p.i] == '.') {
			p.i++
		}
		v, err := strconv.ParseFloat(p.s[start:p.i], 64)
		if err != nil || math.IsInf(v, 0) {
			return nil, fmt.Errorf("invalid number %q", p.s[start:p.i])
		}
		return numNode{v}, nil
	default:
		return nil, fmt.Errorf("unexpected %q at position %d; use ${name}, numbers, + - * / and parentheses", string(c), p.i+1)
	}
}

// exprRefs lists the references in n, in order.
func exprRefs(n exprNode) []string {
	switch x := n.(type) {
	case refNode:
		return []string{x.ref}
	case negNode:
		return exprRefs(x.x)
	case binNode:
		return append(exprRefs(x.l), exprRefs(x.r)...)
	}
	return nil
}

// exprParams lists the parameter names in n, in order.
func exprParams(n exprNode) []string {
	switch x := n.(type) {
	case paramNode:
		return []string{x.name}
	case negNode:
		return exprParams(x.x)
	case binNode:
		return append(exprParams(x.l), exprParams(x.r)...)
	}
	return nil
}

// renderExpr renders n as SQL; ref renders a reference and param a what-if
// parameter (as a bound value).
func renderExpr(n exprNode, d Dialect, ref, param func(string) (string, error)) (string, error) {
	switch x := n.(type) {
	case numNode:
		return strconv.FormatFloat(x.v, 'f', -1, 64), nil
	case refNode:
		return ref(x.ref)
	case paramNode:
		return param(x.name)
	case negNode:
		s, err := renderExpr(x.x, d, ref, param)
		return "(-" + s + ")", err
	case binNode:
		l, err := renderExpr(x.l, d, ref, param)
		if err != nil {
			return "", err
		}
		r, err := renderExpr(x.r, d, ref, param)
		if err != nil {
			return "", err
		}
		if x.op == '/' {
			return d.SafeDivide(l, r), nil
		}
		return "(" + l + " " + string(x.op) + " " + r + ")", nil
	}
	return "", errors.New("semantic: unknown expression node")
}

// metricDeps lists the measure or metric references a metric uses, as
// written (local or "model.name").
func metricDeps(x *Metric) ([]string, error) {
	switch x.Type {
	case MetricRatio:
		return []string{x.Numerator, x.Denominator}, nil
	case MetricDerived:
		n, err := parseMetricExpr(x.Expr)
		if err != nil {
			return nil, err
		}
		return exprRefs(n), nil
	case MetricCumulative, MetricPeriodOverPeriod:
		return []string{x.Measure}, nil
	}
	return nil, fmt.Errorf("unknown metric type %q", x.Type)
}

// cumulativeAggs are the aggregations a running total can be built from.
func cumulativeAgg(f AggFunc) (AggFunc, bool) {
	switch f {
	case AggSum, AggCount:
		return AggSum, true
	case AggMin:
		return AggMin, true
	case AggMax:
		return AggMax, true
	}
	return "", false
}
