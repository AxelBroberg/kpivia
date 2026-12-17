// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Package formula parses Excel-style formulas into a typed syntax tree. It
// never builds SQL text from user input; compilation to SQL happens in
// package grid from the tree, with values as bound parameters.
package formula

// Pos is a half-open range of UTF-16 code units in the formula text, which is
// what editors (CodeMirror, Monaco) use for markers.
type Pos struct{ Start, End int }

// Node is an expression tree node.
type Node interface{ Span() Pos }

// LitKind is the kind of a literal.
type LitKind int

// Literal kinds.
const (
	LitNumber LitKind = iota
	LitString
	LitBool
	LitNull
)

// Lit is a constant. Number holds the decimal text exactly as written
// (so large and precise numbers are not rounded by the parser).
type Lit struct {
	P      Pos
	Kind   LitKind
	Number string
	Str    string
	Bool   bool
}

// Ref is a column reference, bare or in brackets.
type Ref struct {
	P    Pos
	Name string
}

// Unary is -x, +x, NOT x or x% (Op "%").
type Unary struct {
	P  Pos
	Op string
	X  Node
}

// Binary is x op y. Op is one of + - * / ^ & = <> < <= > >= AND OR.
type Binary struct {
	P    Pos
	Op   string
	X, Y Node
}

// Call is a function call. By and OrderBy carry the optional group and window
// clauses: SUM(x BY a, b), RUNNING_SUM(x ORDER BY d DESC BY a).
type Call struct {
	P       Pos
	Name    string // upper-case
	Args    []Node
	By      []Node
	OrderBy []Order
	HasBy   bool
}

// Order is one ORDER BY term.
type Order struct {
	X    Node
	Desc bool
}

// Span returns the position of the node.
func (n *Lit) Span() Pos { return n.P }

// Span returns the position of the node.
func (n *Ref) Span() Pos { return n.P }

// Span returns the position of the node.
func (n *Unary) Span() Pos { return n.P }

// Span returns the position of the node.
func (n *Binary) Span() Pos { return n.P }

// Span returns the position of the node.
func (n *Call) Span() Pos { return n.P }

// Walk calls f for n and every node below it, parents first.
func Walk(n Node, f func(Node)) {
	if n == nil {
		return
	}
	f(n)
	switch x := n.(type) {
	case *Unary:
		Walk(x.X, f)
	case *Binary:
		Walk(x.X, f)
		Walk(x.Y, f)
	case *Call:
		for _, a := range x.Args {
			Walk(a, f)
		}
		for _, b := range x.By {
			Walk(b, f)
		}
		for _, o := range x.OrderBy {
			Walk(o.X, f)
		}
	}
}
