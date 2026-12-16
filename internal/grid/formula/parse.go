// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package formula

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Limits that keep parsing cheap on hostile input.
const (
	MaxDepth = 64
	MaxNodes = 4096
)

// Error is a parse error with a position and, where one can be guessed, a fix.
type Error struct {
	Code       string
	Msg        string
	P          Pos
	Suggestion string
}

func (e *Error) Error() string { return e.Msg }

type tokKind int

const (
	tEOF tokKind = iota
	tNum
	tStr
	tIdent // bare name or keyword
	tBrack // [quoted name]
	tOp    // operators and punctuation
)

type token struct {
	kind tokKind
	text string // decoded text for strings and bracket names; raw otherwise
	p    Pos
}

type lexer struct {
	src  string
	i    int // byte index
	u16  int // UTF-16 offset of i
	toks []token
}

func (l *lexer) adv() rune {
	r, n := utf8.DecodeRuneInString(l.src[l.i:])
	l.i += n
	if r >= 0x10000 {
		l.u16 += 2
	} else {
		l.u16++
	}
	return r
}

func (l *lexer) peek() rune {
	if l.i >= len(l.src) {
		return 0
	}
	r, _ := utf8.DecodeRuneInString(l.src[l.i:])
	return r
}

func isIdentStart(r rune) bool { return r == '_' || unicode.IsLetter(r) }
func isIdentPart(r rune) bool {
	return r == '_' || r == '.' || unicode.IsLetter(r) || unicode.IsDigit(r)
}

func lex(src string) ([]token, *Error) {
	if !utf8.ValidString(src) {
		return nil, &Error{Code: "invalid_text", Msg: "The formula is not valid text."}
	}
	l := &lexer{src: src}
	for {
		for l.i < len(src) && unicode.IsSpace(l.peek()) {
			l.adv()
		}
		if l.i >= len(src) {
			l.toks = append(l.toks, token{kind: tEOF, p: Pos{l.u16, l.u16}})
			return l.toks, nil
		}
		start, startU := l.i, l.u16
		r := l.peek()
		switch {
		case r >= '0' && r <= '9' || r == '.' && l.i+1 < len(src) && src[l.i+1] >= '0' && src[l.i+1] <= '9':
			for l.peek() >= '0' && l.peek() <= '9' {
				l.adv()
			}
			if l.peek() == '.' {
				l.adv()
				for l.peek() >= '0' && l.peek() <= '9' {
					l.adv()
				}
			}
			if c := l.peek(); c == 'e' || c == 'E' {
				save, saveU := l.i, l.u16
				l.adv()
				if c := l.peek(); c == '+' || c == '-' {
					l.adv()
				}
				if c := l.peek(); c >= '0' && c <= '9' {
					for l.peek() >= '0' && l.peek() <= '9' {
						l.adv()
					}
				} else {
					l.i, l.u16 = save, saveU
				}
			}
			l.toks = append(l.toks, token{tNum, src[start:l.i], Pos{startU, l.u16}})
		case r == '"':
			l.adv()
			var sb strings.Builder
			closed := false
			for l.i < len(src) {
				c := l.adv()
				if c == '"' {
					if l.peek() == '"' {
						l.adv()
						sb.WriteRune('"')
						continue
					}
					closed = true
					break
				}
				sb.WriteRune(c)
			}
			if !closed {
				return nil, &Error{Code: "unterminated_text", Msg: "This text is missing its closing quote (\").", P: Pos{startU, l.u16}, Suggestion: src + `"`}
			}
			l.toks = append(l.toks, token{tStr, sb.String(), Pos{startU, l.u16}})
		case r == '[':
			l.adv()
			var sb strings.Builder
			closed := false
			for l.i < len(src) {
				c := l.adv()
				if c == ']' {
					if l.peek() == ']' {
						l.adv()
						sb.WriteRune(']')
						continue
					}
					closed = true
					break
				}
				sb.WriteRune(c)
			}
			if !closed {
				return nil, &Error{Code: "unterminated_name", Msg: "This column name is missing its closing bracket (]).", P: Pos{startU, l.u16}, Suggestion: src + "]"}
			}
			if strings.TrimSpace(sb.String()) == "" {
				return nil, &Error{Code: "empty_name", Msg: "A column name in brackets cannot be empty.", P: Pos{startU, l.u16}}
			}
			l.toks = append(l.toks, token{tBrack, sb.String(), Pos{startU, l.u16}})
		case isIdentStart(r):
			for isIdentPart(l.peek()) {
				l.adv()
			}
			l.toks = append(l.toks, token{tIdent, src[start:l.i], Pos{startU, l.u16}})
		default:
			l.adv()
			text := string(r)
			if n := l.peek(); (r == '<' && (n == '=' || n == '>')) || (r == '>' && n == '=') {
				l.adv()
				text += string(n)
			} else if r == '=' && n == '=' {
				l.adv() // == is accepted as =
				text = "="
			} else if r == '!' && n == '=' {
				l.adv()
				text = "<>"
			}
			if !strings.Contains("+-*/^&=<>(),%", string(text[0])) && text != "<>" {
				return nil, &Error{Code: "unexpected_character", Msg: fmt.Sprintf("Unexpected character %q.", string(r)), P: Pos{startU, l.u16}}
			}
			l.toks = append(l.toks, token{tOp, text, Pos{startU, l.u16}})
		}
	}
}

type parser struct {
	toks  []token
	i     int
	depth int
	nodes int
}

// Parse parses src. The result is never nil without an error.
func Parse(src string) (Node, *Error) {
	toks, err := lex(src)
	if err != nil {
		return nil, err
	}
	p := &parser{toks: toks}
	if p.cur().kind == tEOF {
		return nil, &Error{Code: "empty_formula", Msg: "The formula is empty.", P: p.cur().p}
	}
	n, err := p.expr(0)
	if err != nil {
		return nil, err
	}
	if t := p.cur(); t.kind != tEOF {
		return nil, &Error{Code: "unexpected_token", Msg: fmt.Sprintf("Unexpected %s after the end of the formula; expected an operator such as + or AND.", describe(t)), P: t.p}
	}
	return n, nil
}

func describe(t token) string {
	switch t.kind {
	case tEOF:
		return "end of formula"
	case tStr:
		return "text " + strconv.Quote(t.text)
	case tBrack:
		return "[" + t.text + "]"
	}
	return strconv.Quote(t.text)
}

func (p *parser) cur() token { return p.toks[p.i] }
func (p *parser) next() token {
	t := p.toks[p.i]
	if t.kind != tEOF {
		p.i++
	}
	return t
}

func (p *parser) isOp(s string) bool { t := p.cur(); return t.kind == tOp && t.text == s }
func (p *parser) isKw(s string) bool {
	t := p.cur()
	return t.kind == tIdent && strings.EqualFold(t.text, s)
}

func (p *parser) enter(t token) *Error {
	p.nodes++
	if p.nodes > MaxNodes {
		return &Error{Code: "too_complex", Msg: fmt.Sprintf("The formula is too large (more than %d parts).", MaxNodes), P: t.p}
	}
	return nil
}

// Binding powers, lowest first. Comparison binds tighter than AND/OR and
// looser than & and arithmetic, as in Excel.
func infix(t token) (op string, lbp, rbp int, ok bool) {
	switch {
	case t.kind == tIdent && strings.EqualFold(t.text, "OR"):
		return "OR", 1, 2, true
	case t.kind == tIdent && strings.EqualFold(t.text, "AND"):
		return "AND", 3, 4, true
	case t.kind == tOp:
		switch t.text {
		case "=", "<>", "<", "<=", ">", ">=":
			return t.text, 5, 6, true
		case "&":
			return "&", 7, 8, true
		case "+", "-":
			return t.text, 9, 10, true
		case "*", "/":
			return t.text, 11, 12, true
		case "^":
			return "^", 14, 13, true // right associative
		}
	}
	return "", 0, 0, false
}

func (p *parser) expr(minBP int) (Node, *Error) {
	p.depth++
	defer func() { p.depth-- }()
	if p.depth > MaxDepth {
		return nil, &Error{Code: "too_deep", Msg: fmt.Sprintf("The formula is nested more than %d levels deep.", MaxDepth), P: p.cur().p}
	}
	left, err := p.prefix()
	if err != nil {
		return nil, err
	}
	for {
		if p.isOp("%") {
			t := p.next()
			left = &Unary{P: Pos{left.Span().Start, t.p.End}, Op: "%", X: left}
			continue
		}
		op, lbp, rbp, ok := infix(p.cur())
		if !ok || lbp < minBP {
			return left, nil
		}
		if err := p.enter(p.cur()); err != nil {
			return nil, err
		}
		p.next()
		right, err := p.expr(rbp)
		if err != nil {
			return nil, err
		}
		left = &Binary{P: Pos{left.Span().Start, right.Span().End}, Op: op, X: left, Y: right}
	}
}

func (p *parser) prefix() (Node, *Error) {
	t := p.cur()
	if err := p.enter(t); err != nil {
		return nil, err
	}
	switch {
	case t.kind == tNum:
		p.next()
		return &Lit{P: t.p, Kind: LitNumber, Number: t.text}, nil
	case t.kind == tStr:
		p.next()
		return &Lit{P: t.p, Kind: LitString, Str: t.text}, nil
	case t.kind == tBrack:
		p.next()
		return &Ref{P: t.p, Name: t.text}, nil
	case t.kind == tOp && (t.text == "-" || t.text == "+"):
		p.next()
		x, err := p.expr(11) // tighter than * and /, looser than ^
		if err != nil {
			return nil, err
		}
		return &Unary{P: Pos{t.p.Start, x.Span().End}, Op: t.text, X: x}, nil
	case t.kind == tOp && t.text == "(":
		p.next()
		x, err := p.expr(0)
		if err != nil {
			return nil, err
		}
		if !p.isOp(")") {
			return nil, &Error{Code: "missing_paren", Msg: "A ( is missing its closing ).", P: t.p}
		}
		p.next()
		return x, nil
	case t.kind == tIdent:
		return p.identOrCall()
	case t.kind == tEOF:
		return nil, &Error{Code: "unexpected_end", Msg: "The formula ends too early; a value or column is expected here.", P: t.p}
	}
	return nil, &Error{Code: "unexpected_token", Msg: fmt.Sprintf("Unexpected %s; a value, column or function is expected here.", describe(t)), P: t.p}
}

func (p *parser) identOrCall() (Node, *Error) {
	t := p.next()
	upper := strings.ToUpper(t.text)
	if p.isOp("(") {
		return p.call(t, upper)
	}
	switch upper {
	case "TRUE":
		return &Lit{P: t.p, Kind: LitBool, Bool: true}, nil
	case "FALSE":
		return &Lit{P: t.p, Kind: LitBool, Bool: false}, nil
	case "NULL":
		return &Lit{P: t.p, Kind: LitNull}, nil
	case "AND", "OR", "NOT", "BY", "ORDER":
		if upper == "NOT" {
			x, err := p.expr(5) // NOT binds looser than comparison
			if err != nil {
				return nil, err
			}
			return &Unary{P: Pos{t.p.Start, x.Span().End}, Op: "NOT", X: x}, nil
		}
		return nil, &Error{Code: "unexpected_keyword", Msg: fmt.Sprintf("%s is not expected here; put a value or column before it.", upper), P: t.p}
	}
	return &Ref{P: t.p, Name: t.text}, nil
}

func (p *parser) call(name token, upper string) (Node, *Error) {
	open := p.next() // (
	c := &Call{Name: upper}
	if p.isOp(")") {
		end := p.next()
		c.P = Pos{name.p.Start, end.p.End}
		return c, nil
	}
	for !p.isKw("BY") && !p.isKw("ORDER") {
		a, err := p.expr(0)
		if err != nil {
			return nil, err
		}
		c.Args = append(c.Args, a)
		if p.isOp(",") {
			p.next()
			continue
		}
		break
	}
	// Optional ORDER BY and BY clauses, in either order.
	for p.isKw("ORDER") || p.isKw("BY") {
		if p.isKw("ORDER") {
			p.next()
			if !p.isKw("BY") {
				return nil, &Error{Code: "expected_by", Msg: "ORDER must be followed by BY, as in ORDER BY month.", P: p.cur().p, Suggestion: "ORDER BY"}
			}
			p.next()
			for {
				x, err := p.expr(0)
				if err != nil {
					return nil, err
				}
				o := Order{X: x}
				if p.isKw("DESC") {
					p.next()
					o.Desc = true
				} else if p.isKw("ASC") {
					p.next()
				}
				c.OrderBy = append(c.OrderBy, o)
				if !p.isOp(",") {
					break
				}
				p.next()
			}
			continue
		}
		p.next() // BY
		c.HasBy = true
		for {
			x, err := p.expr(0)
			if err != nil {
				return nil, err
			}
			c.By = append(c.By, x)
			if !p.isOp(",") {
				break
			}
			p.next()
		}
	}
	if !p.isOp(")") {
		t := p.cur()
		if t.kind == tEOF {
			return nil, &Error{Code: "missing_paren", Msg: fmt.Sprintf("The ( after %s is missing its closing ).", name.text), P: open.p}
		}
		return nil, &Error{Code: "unexpected_token", Msg: fmt.Sprintf("Unexpected %s in the arguments of %s; expected , or ).", describe(t), name.text), P: t.p}
	}
	end := p.next()
	c.P = Pos{name.p.Start, end.p.End}
	return c, nil
}
