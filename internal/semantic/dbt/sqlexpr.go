// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package dbt

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/AxelBroberg/kpivia/internal/semantic"
)

// sqlWords are words in dbt expressions that are not column references:
// keywords, literals and date parts.
var sqlWords = map[string]bool{}

func init() {
	for _, w := range strings.Fields(`and or not null is true false case when then else end in between
		like ilike as distinct cast interval exists any all some from extract current_date
		current_timestamp current_time localtimestamp nulls asc desc over partition by order
		year quarter month week day hour minute second millisecond microsecond epoch dow doy isodow`) {
		sqlWords[w] = true
	}
}

type tokKind int

const (
	tokIdent tokKind = iota
	tokString
	tokNumber
	tokPunct
	tokSpace
	tokTemplate
)

type token struct {
	kind tokKind
	text string
}

// tokenise splits a SQL expression into tokens. Templates ({{ ... }}) are
// one token. Comments and unterminated strings are errors.
func tokenise(s string) ([]token, error) {
	var out []token
	for i := 0; i < len(s); {
		c := s[i]
		switch {
		case c == ' ' || c == '\t' || c == '\n' || c == '\r':
			j := i
			for j < len(s) && (s[j] == ' ' || s[j] == '\t' || s[j] == '\n' || s[j] == '\r') {
				j++
			}
			out = append(out, token{tokSpace, s[i:j]})
			i = j
		case strings.HasPrefix(s[i:], "--") || strings.HasPrefix(s[i:], "/*"):
			return nil, errors.New("comments are not supported")
		case strings.HasPrefix(s[i:], "{{"):
			j := strings.Index(s[i:], "}}")
			if j < 0 {
				return nil, errors.New("unterminated {{")
			}
			out = append(out, token{tokTemplate, s[i : i+j+2]})
			i += j + 2
		case strings.HasPrefix(s[i:], "{%") || strings.HasPrefix(s[i:], "{#"):
			return nil, errors.New("jinja statements ({% %}) are not supported")
		case c == '\'':
			j := i + 1
			for {
				if j >= len(s) {
					return nil, errors.New("unterminated string")
				}
				if s[j] == '\'' {
					if j+1 < len(s) && s[j+1] == '\'' {
						j += 2
						continue
					}
					break
				}
				j++
			}
			out = append(out, token{tokString, s[i : j+1]})
			i = j + 1
		case c == '"' || c == '`':
			j := strings.IndexByte(s[i+1:], c)
			if j < 0 {
				return nil, errors.New("unterminated quoted identifier")
			}
			out = append(out, token{tokIdent, s[i+1 : i+1+j]})
			i += j + 2
		case isIdentStart(c):
			j := i
			for j < len(s) && isIdentPart(s[j]) {
				j++
			}
			out = append(out, token{tokIdent, s[i:j]})
			i = j
		case c >= '0' && c <= '9' || c == '.' && i+1 < len(s) && s[i+1] >= '0' && s[i+1] <= '9':
			j := i
			for j < len(s) && (s[j] >= '0' && s[j] <= '9' || s[j] == '.' || s[j] == 'e' || s[j] == 'E') {
				j++
			}
			out = append(out, token{tokNumber, s[i:j]})
			i = j
		default:
			// Two-character operators stay together.
			if i+1 < len(s) {
				switch s[i : i+2] {
				case "<=", ">=", "<>", "!=", "::", "||":
					out = append(out, token{tokPunct, s[i : i+2]})
					i += 2
					continue
				}
			}
			out = append(out, token{tokPunct, s[i : i+1]})
			i++
		}
	}
	return out, nil
}

func isIdentStart(c byte) bool { return c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }

func isIdentPart(c byte) bool { return isIdentStart(c) || c >= '0' && c <= '9' || c == '$' }

// plainColumn returns the column name if expr is a single identifier.
func plainColumn(expr string) (string, bool) {
	toks, err := tokenise(strings.TrimSpace(expr))
	if err != nil || len(toks) != 1 || toks[0].kind != tokIdent || sqlWords[strings.ToLower(toks[0].text)] {
		return "", false
	}
	return toks[0].text, true
}

// convertExpr rewrites a dbt SQL expression into a Kpivia expression, where
// columns are written ${column} so that the compiler can qualify them.
// Words that are keywords, function names or type names stay as they are.
func convertExpr(expr string) (string, error) {
	toks, err := tokenise(strings.TrimSpace(expr))
	if err != nil {
		return "", err
	}
	var b strings.Builder
	prev := "" // previous non-space token, lower case
	for i, t := range toks {
		switch t.kind {
		case tokTemplate:
			return "", errors.New("jinja templates ({{ }}) are not supported in expressions")
		case tokIdent:
			lw := strings.ToLower(t.text)
			next := nextNonSpace(toks, i)
			switch {
			case next == ".":
				return "", fmt.Errorf("qualified reference %q is not supported", t.text+".")
			case next == "(" || sqlWords[lw] || prev == "as" || prev == "::":
				b.WriteString(t.text)
			default:
				if err := semantic.CheckIdent(t.text, 0); err != nil {
					return "", fmt.Errorf("column %q: %w", t.text, err)
				}
				b.WriteString("${" + t.text + "}")
			}
			prev = lw
		case tokSpace:
			b.WriteString(" ")
		default:
			b.WriteString(t.text)
			prev = t.text
		}
	}
	return b.String(), nil
}

func nextNonSpace(toks []token, i int) string {
	for j := i + 1; j < len(toks); j++ {
		if toks[j].kind != tokSpace {
			return toks[j].text
		}
	}
	return ""
}

// whereCond is one condition of a metric filter.
type whereCond struct {
	Entity    string // empty for metric_time
	Dimension string
	Op        semantic.FilterOp
	Values    []any
}

// parseWhere parses a MetricFlow where filter into ANDed conditions. Only
// comparisons of a {{ Dimension('entity__name') }} with literals are
// supported; anything else is an error so that the metric is skipped rather
// than imported with a different meaning.
func parseWhere(s string) ([]whereCond, error) {
	all, err := tokenise(strings.TrimSpace(s))
	if err != nil {
		return nil, err
	}
	var toks []token
	for _, t := range all {
		if t.kind != tokSpace {
			toks = append(toks, t)
		}
	}
	p := &whereParser{toks: toks}
	var out []whereCond
	for {
		c, err := p.cond()
		if err != nil {
			return nil, err
		}
		out = append(out, c)
		if p.done() {
			return out, nil
		}
		if !p.word("and") {
			return nil, fmt.Errorf("unsupported filter: expected AND before %q", p.peek())
		}
	}
}

type whereParser struct {
	toks []token
	i    int
}

func (p *whereParser) done() bool { return p.i >= len(p.toks) }

func (p *whereParser) peek() string {
	if p.done() {
		return ""
	}
	return p.toks[p.i].text
}

func (p *whereParser) word(w string) bool {
	if !p.done() && p.toks[p.i].kind == tokIdent && strings.EqualFold(p.toks[p.i].text, w) {
		p.i++
		return true
	}
	return false
}

func (p *whereParser) punct(s string) bool {
	if !p.done() && p.toks[p.i].kind == tokPunct && p.toks[p.i].text == s {
		p.i++
		return true
	}
	return false
}

func (p *whereParser) cond() (whereCond, error) {
	if p.done() || p.toks[p.i].kind != tokTemplate {
		return whereCond{}, fmt.Errorf("unsupported filter: expected {{ Dimension(...) }} at %q", p.peek())
	}
	c, err := templateRef(p.toks[p.i].text)
	if err != nil {
		return whereCond{}, err
	}
	p.i++
	switch {
	case p.word("is"):
		c.Op = semantic.OpIsNull
		if p.word("not") {
			c.Op = semantic.OpNotNull
		}
		if !p.word("null") {
			return whereCond{}, errors.New("unsupported filter: expected NULL after IS")
		}
		return c, nil
	case p.word("not"):
		if !p.word("in") {
			return whereCond{}, errors.New("unsupported filter: expected IN after NOT")
		}
		c.Op = semantic.OpNotIn
		c.Values, err = p.list()
		return c, err
	case p.word("in"):
		c.Op = semantic.OpIn
		c.Values, err = p.list()
		return c, err
	case p.word("between"):
		lo, err := p.literal()
		if err != nil {
			return whereCond{}, err
		}
		if !p.word("and") {
			return whereCond{}, errors.New("unsupported filter: expected AND in BETWEEN")
		}
		hi, err := p.literal()
		if err != nil {
			return whereCond{}, err
		}
		c.Op, c.Values = semantic.OpBetween, []any{lo, hi}
		return c, nil
	case p.word("like"):
		v, err := p.literal()
		if err != nil {
			return whereCond{}, err
		}
		s, ok := v.(string)
		if !ok {
			return whereCond{}, errors.New("unsupported filter: LIKE needs a string")
		}
		return likeCond(c, s)
	}
	ops := map[string]semantic.FilterOp{"=": semantic.OpEq, "!=": semantic.OpNeq, "<>": semantic.OpNeq, ">": semantic.OpGt, ">=": semantic.OpGte, "<": semantic.OpLt, "<=": semantic.OpLte}
	for sym, op := range ops {
		if p.punct(sym) {
			v, err := p.literal()
			if err != nil {
				return whereCond{}, err
			}
			c.Op, c.Values = op, []any{v}
			return c, nil
		}
	}
	return whereCond{}, fmt.Errorf("unsupported filter operator %q", p.peek())
}

func likeCond(c whereCond, pat string) (whereCond, error) {
	inner := strings.TrimSuffix(pat, "%")
	switch {
	case strings.ContainsAny(strings.TrimPrefix(inner, "%"), "%_\\"):
		return whereCond{}, fmt.Errorf("unsupported LIKE pattern %q", pat)
	case strings.HasPrefix(pat, "%") && strings.HasSuffix(pat, "%") && len(pat) >= 2:
		c.Op, c.Values = semantic.OpContains, []any{pat[1 : len(pat)-1]}
	case strings.HasSuffix(pat, "%") && !strings.HasPrefix(pat, "%"):
		c.Op, c.Values = semantic.OpStartsWith, []any{inner}
	case !strings.Contains(pat, "%"):
		c.Op, c.Values = semantic.OpEq, []any{pat}
	default:
		return whereCond{}, fmt.Errorf("unsupported LIKE pattern %q", pat)
	}
	return c, nil
}

func (p *whereParser) list() ([]any, error) {
	if !p.punct("(") {
		return nil, errors.New("unsupported filter: expected ( after IN")
	}
	var out []any
	for {
		v, err := p.literal()
		if err != nil {
			return nil, err
		}
		out = append(out, v)
		if p.punct(")") {
			return out, nil
		}
		if !p.punct(",") {
			return nil, errors.New("unsupported filter: expected , or ) in IN list")
		}
	}
}

func (p *whereParser) literal() (any, error) {
	neg := p.punct("-")
	if p.done() {
		return nil, errors.New("unsupported filter: expected a value")
	}
	t := p.toks[p.i]
	p.i++
	switch {
	case t.kind == tokNumber:
		s := t.text
		if neg {
			s = "-" + s
		}
		if n, err := strconv.ParseInt(s, 10, 64); err == nil {
			return n, nil
		}
		f, err := strconv.ParseFloat(s, 64)
		if err != nil {
			return nil, fmt.Errorf("invalid number %q", s)
		}
		return f, nil
	case neg:
		return nil, errors.New("unsupported filter: expected a number after -")
	case t.kind == tokString:
		return strings.ReplaceAll(t.text[1:len(t.text)-1], "''", "'"), nil
	case t.kind == tokIdent && strings.EqualFold(t.text, "true"):
		return true, nil
	case t.kind == tokIdent && strings.EqualFold(t.text, "false"):
		return false, nil
	}
	return nil, fmt.Errorf("unsupported filter value %q (only literals are supported)", t.text)
}

// templateRef parses {{ Dimension('entity__name') }} or
// {{ TimeDimension('entity__name') }} (without a grain).
func templateRef(tmpl string) (whereCond, error) {
	s := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(tmpl, "{{"), "}}"))
	fn, rest, ok := strings.Cut(s, "(")
	fn = strings.TrimSpace(fn)
	if !ok || !strings.HasSuffix(rest, ")") || (fn != "Dimension" && fn != "TimeDimension") {
		return whereCond{}, fmt.Errorf("unsupported filter reference %s", tmpl)
	}
	args := strings.Split(rest[:len(rest)-1], ",")
	if len(args) > 1 {
		return whereCond{}, fmt.Errorf("unsupported filter reference %s: grains and entity paths are not supported", tmpl)
	}
	name := strings.Trim(strings.TrimSpace(args[0]), `'"`)
	if name == "metric_time" {
		return whereCond{Dimension: name}, nil
	}
	parts := strings.Split(name, "__")
	switch len(parts) {
	case 2:
		return whereCond{Entity: parts[0], Dimension: parts[1]}, nil
	case 1:
		return whereCond{}, fmt.Errorf("unsupported filter reference %s: the dimension needs an entity prefix", tmpl)
	default:
		return whereCond{}, fmt.Errorf("unsupported filter reference %s: multi-hop joins are not supported", tmpl)
	}
}
