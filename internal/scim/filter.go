// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package scim

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode"
)

// Filter is a parsed SCIM filter expression (RFC 7644 section 3.4.2.2).
type Filter interface {
	// Match reports whether the resource (attribute names lower-cased, as
	// produced by lowerKeys) satisfies the filter.
	Match(resource map[string]any) bool
}

type (
	andFilter  struct{ l, r Filter }
	orFilter   struct{ l, r Filter }
	notFilter  struct{ f Filter }
	presFilter struct{ attr []string }
	cmpFilter  struct {
		attr  []string
		op    string
		value any // string, float64, bool or nil
	}
	// valueFilter is attr[filter]: some element of the multi-valued attr
	// satisfies filter.
	valueFilter struct {
		attr []string
		f    Filter
	}
)

// errFilter is a malformed filter; the HTTP layer reports it as invalidFilter.
var errFilter = errors.New("invalid filter")

// ParseFilter parses a SCIM filter.
func ParseFilter(s string) (Filter, error) {
	toks, err := lexFilter(s)
	if err != nil {
		return nil, err
	}
	p := &filterParser{toks: toks}
	f, err := p.or()
	if err != nil {
		return nil, err
	}
	if p.pos != len(p.toks) {
		return nil, fmt.Errorf("%w: unexpected %q", errFilter, p.toks[p.pos].text)
	}
	return f, nil
}

type tokKind int

const (
	tWord tokKind = iota // attribute path, operator or keyword
	tString
	tNumber
	tLParen
	tRParen
	tLBracket
	tRBracket
)

type token struct {
	kind tokKind
	text string
	num  float64
}

const maxFilterLen = 2048

func lexFilter(s string) ([]token, error) {
	if len(s) > maxFilterLen {
		return nil, fmt.Errorf("%w: too long", errFilter)
	}
	var out []token
	rs := []rune(s)
	for i := 0; i < len(rs); {
		r := rs[i]
		switch {
		case unicode.IsSpace(r):
			i++
		case r == '(':
			out, i = append(out, token{kind: tLParen, text: "("}), i+1
		case r == ')':
			out, i = append(out, token{kind: tRParen, text: ")"}), i+1
		case r == '[':
			out, i = append(out, token{kind: tLBracket, text: "["}), i+1
		case r == ']':
			out, i = append(out, token{kind: tRBracket, text: "]"}), i+1
		case r == '"':
			var sb strings.Builder
			i++
			closed := false
			for i < len(rs) {
				c := rs[i]
				i++
				if c == '\\' && i < len(rs) {
					switch rs[i] {
					case 'n':
						sb.WriteRune('\n')
					case 't':
						sb.WriteRune('\t')
					case 'r':
						sb.WriteRune('\r')
					default: // \" \\ \/ and anything else stands for itself
						sb.WriteRune(rs[i])
					}
					i++
					continue
				}
				if c == '"' {
					closed = true
					break
				}
				sb.WriteRune(c)
			}
			if !closed {
				return nil, fmt.Errorf("%w: unterminated string", errFilter)
			}
			out = append(out, token{kind: tString, text: sb.String()})
		default:
			start := i
			for i < len(rs) && !unicode.IsSpace(rs[i]) && !strings.ContainsRune("()[]\"", rs[i]) {
				i++
			}
			w := string(rs[start:i])
			if n, err := strconv.ParseFloat(w, 64); err == nil && (w[0] == '-' || (w[0] >= '0' && w[0] <= '9')) {
				out = append(out, token{kind: tNumber, text: w, num: n})
			} else {
				out = append(out, token{kind: tWord, text: w})
			}
		}
	}
	return out, nil
}

type filterParser struct {
	toks  []token
	pos   int
	depth int
}

func (p *filterParser) peek() (token, bool) {
	if p.pos >= len(p.toks) {
		return token{}, false
	}
	return p.toks[p.pos], true
}

func (p *filterParser) keyword(kw string) bool {
	t, ok := p.peek()
	if ok && t.kind == tWord && strings.EqualFold(t.text, kw) {
		p.pos++
		return true
	}
	return false
}

func (p *filterParser) or() (Filter, error) {
	l, err := p.and()
	if err != nil {
		return nil, err
	}
	for p.keyword("or") {
		r, err := p.and()
		if err != nil {
			return nil, err
		}
		l = orFilter{l, r}
	}
	return l, nil
}

func (p *filterParser) and() (Filter, error) {
	l, err := p.unary()
	if err != nil {
		return nil, err
	}
	for p.keyword("and") {
		r, err := p.unary()
		if err != nil {
			return nil, err
		}
		l = andFilter{l, r}
	}
	return l, nil
}

const maxFilterDepth = 16

func (p *filterParser) unary() (Filter, error) {
	if p.depth++; p.depth > maxFilterDepth {
		return nil, fmt.Errorf("%w: too deeply nested", errFilter)
	}
	defer func() { p.depth-- }()
	if p.keyword("not") {
		if t, ok := p.peek(); !ok || t.kind != tLParen {
			return nil, fmt.Errorf("%w: expected ( after not", errFilter)
		}
		f, err := p.group()
		if err != nil {
			return nil, err
		}
		return notFilter{f}, nil
	}
	if t, ok := p.peek(); ok && t.kind == tLParen {
		return p.group()
	}
	return p.attrExpr()
}

func (p *filterParser) group() (Filter, error) {
	p.pos++ // (
	f, err := p.or()
	if err != nil {
		return nil, err
	}
	if t, ok := p.peek(); !ok || t.kind != tRParen {
		return nil, fmt.Errorf("%w: missing )", errFilter)
	}
	p.pos++
	return f, nil
}

func (p *filterParser) attrExpr() (Filter, error) {
	t, ok := p.peek()
	if !ok || t.kind != tWord {
		return nil, fmt.Errorf("%w: expected an attribute", errFilter)
	}
	p.pos++
	attr := splitAttr(t.text)
	if len(attr) == 0 {
		return nil, fmt.Errorf("%w: bad attribute %q", errFilter, t.text)
	}
	if nt, ok := p.peek(); ok && nt.kind == tLBracket {
		p.pos++
		f, err := p.or()
		if err != nil {
			return nil, err
		}
		if c, ok := p.peek(); !ok || c.kind != tRBracket {
			return nil, fmt.Errorf("%w: missing ]", errFilter)
		}
		p.pos++
		return valueFilter{attr: attr, f: f}, nil
	}
	ot, ok := p.peek()
	if !ok || ot.kind != tWord {
		return nil, fmt.Errorf("%w: expected an operator after %q", errFilter, t.text)
	}
	p.pos++
	op := strings.ToLower(ot.text)
	if op == "pr" {
		return presFilter{attr: attr}, nil
	}
	switch op {
	case "eq", "ne", "co", "sw", "ew", "gt", "ge", "lt", "le":
	default:
		return nil, fmt.Errorf("%w: unknown operator %q", errFilter, ot.text)
	}
	vt, ok := p.peek()
	if !ok {
		return nil, fmt.Errorf("%w: missing value", errFilter)
	}
	p.pos++
	var val any
	switch vt.kind {
	case tString:
		val = vt.text
	case tNumber:
		val = vt.num
	case tWord:
		switch strings.ToLower(vt.text) {
		case "true":
			val = true
		case "false":
			val = false
		case "null":
			val = nil
		default:
			return nil, fmt.Errorf("%w: bad value %q", errFilter, vt.text)
		}
	default:
		return nil, fmt.Errorf("%w: bad value", errFilter)
	}
	return cmpFilter{attr: attr, op: op, value: val}, nil
}

// splitAttr lower-cases an attribute path and splits it at dots. A leading
// schema URN (urn:...:User:) is dropped, since its dots are not separators.
func splitAttr(s string) []string {
	s = strings.ToLower(s)
	if strings.HasPrefix(s, "urn:") {
		i := strings.LastIndex(s, ":")
		s = s[i+1:]
	}
	if s == "" {
		return nil
	}
	parts := strings.Split(s, ".")
	for _, p := range parts {
		if p == "" {
			return nil
		}
	}
	return parts
}

// resolve returns the values at path in resource, descending into
// multi-valued attributes.
func resolve(v any, path []string) []any {
	if len(path) == 0 {
		if arr, ok := v.([]any); ok {
			return arr
		}
		return []any{v}
	}
	switch x := v.(type) {
	case map[string]any:
		child, ok := x[path[0]]
		if !ok {
			return nil
		}
		return resolve(child, path[1:])
	case []any:
		var out []any
		for _, e := range x {
			out = append(out, resolve(e, path)...)
		}
		return out
	}
	return nil
}

func (f andFilter) Match(r map[string]any) bool { return f.l.Match(r) && f.r.Match(r) }
func (f orFilter) Match(r map[string]any) bool  { return f.l.Match(r) || f.r.Match(r) }
func (f notFilter) Match(r map[string]any) bool { return !f.f.Match(r) }

func (f presFilter) Match(r map[string]any) bool {
	for _, v := range resolve(r, f.attr) {
		switch x := v.(type) {
		case nil:
		case string:
			if x != "" {
				return true
			}
		default:
			return true
		}
	}
	return false
}

func (f valueFilter) Match(r map[string]any) bool {
	for _, v := range resolve(r, f.attr) {
		if m, ok := v.(map[string]any); ok && f.f.Match(m) {
			return true
		}
	}
	return false
}

// caseExactAttrs compare exactly; every other string attribute is
// case-insensitive (RFC 7643 caseExact=false).
var caseExactAttrs = map[string]bool{"id": true, "externalid": true, "value": true, "$ref": true}

func (f cmpFilter) Match(r map[string]any) bool {
	exact := caseExactAttrs[f.attr[len(f.attr)-1]]
	vals := resolve(r, f.attr)
	if f.op == "ne" {
		// ne holds when no value equals the operand.
		for _, v := range vals {
			if compare("eq", v, f.value, exact) {
				return false
			}
		}
		return true
	}
	for _, v := range vals {
		if compare(f.op, v, f.value, exact) {
			return true
		}
	}
	return false
}

func compare(op string, have, want any, exact bool) bool {
	switch w := want.(type) {
	case nil:
		return op == "eq" && have == nil
	case bool:
		h, ok := have.(bool)
		return ok && op == "eq" && h == w
	case float64:
		h, ok := have.(float64)
		if !ok {
			return false
		}
		switch op {
		case "eq":
			return h == w
		case "gt":
			return h > w
		case "ge":
			return h >= w
		case "lt":
			return h < w
		case "le":
			return h <= w
		}
		return false
	case string:
		h, ok := have.(string)
		if !ok {
			return false
		}
		if !exact {
			h, w = strings.ToLower(h), strings.ToLower(w)
		}
		switch op {
		case "eq":
			return h == w
		case "co":
			return strings.Contains(h, w)
		case "sw":
			return strings.HasPrefix(h, w)
		case "ew":
			return strings.HasSuffix(h, w)
		case "gt":
			return h > w
		case "ge":
			return h >= w
		case "lt":
			return h < w
		case "le":
			return h <= w
		}
	}
	return false
}

// simpleEq returns the attribute (lower-cased) and operand of a filter that
// is a single "attr eq "string"" comparison, which the store can answer
// without loading every resource.
func simpleEq(f Filter) (attr, value string, ok bool) {
	c, isCmp := f.(cmpFilter)
	if !isCmp || c.op != "eq" || len(c.attr) != 1 {
		return "", "", false
	}
	s, isStr := c.value.(string)
	return c.attr[0], s, isStr
}

// lowerKeys returns v with every object key lower-cased, recursively, so
// that attribute names match case-insensitively (RFC 7643 section 2.1).
func lowerKeys(v any) any {
	switch x := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, e := range x {
			out[strings.ToLower(k)] = lowerKeys(e)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = lowerKeys(e)
		}
		return out
	}
	return v
}
