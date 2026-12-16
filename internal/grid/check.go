// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package grid

import (
	"slices"
	"strings"
	"unicode/utf16"

	"github.com/AxelBroberg/kpivia/internal/grid/formula"
	"github.com/AxelBroberg/kpivia/internal/semantic"
)

// CheckInput describes one formula to check.
type CheckInput struct {
	Expression string
	// Columns are the columns in scope where the formula is used.
	Columns []Column
	// Context is "row" (default), "aggregate" (a group-step aggregate) or
	// "condition" (a true/false test).
	Context string
	// Cursor is the caret offset in UTF-16 units; negative means none.
	Cursor int
}

// Completion is one autocomplete suggestion.
type Completion struct {
	Label  string
	Kind   string // "function", "column" or "keyword"
	Detail string
	Insert string
}

// CheckResult is the outcome of checking a formula.
type CheckResult struct {
	Valid       bool
	Type        semantic.DataType
	Kind        string // "row", "aggregate" or "window"
	Diagnostics []Diagnostic
	References  []string
	Explanation string
	Completions []Completion
}

// maxCompletions bounds the suggestion list.
const maxCompletions = 20

// Check parses and type-checks a formula against a set of columns without
// running anything. d only decides how SQL would be written; its name does
// not change what is valid except for dialect-specific functions.
func Check(d semantic.Dialect, in CheckInput) CheckResult {
	var out CheckResult
	if in.Cursor >= 0 && in.Cursor <= len(utf16.Encode([]rune(in.Expression))) {
		out.Completions = complete(in)
	}
	sc := &scope{cols: in.Columns}
	var args []any
	c := &ectx{d: d, sc: sc, mode: modeRow, args: &args, field: "expression"}
	if in.Context == "aggregate" {
		c.mode = modeAgg
		c.group = map[string]bool{}
	}

	node, perr := formula.Parse(in.Expression)
	if perr != nil {
		dg := fromParse(perr)
		dg.Field = "expression"
		out.Diagnostics = []Diagnostic{*dg}
		return out
	}
	out.References = references(node, sc)

	e, dg := c.node(node)
	if dg == nil && in.Context == "condition" {
		e, dg = c.toPred(e, node.Span())
	}
	if dg != nil {
		dg.Field = "expression"
		out.Diagnostics = []Diagnostic{*dg}
		return out
	}
	out.Valid = true
	out.Type = e.typ
	if e.pred {
		out.Type = semantic.TypeBoolean
	}
	out.Kind = [...]string{"row", "aggregate", "window"}[e.kind]
	out.Explanation = explain(node)
	return out
}

func references(n formula.Node, sc *scope) []string {
	var out []string
	var walk func(formula.Node)
	add := func(name string) {
		if col, ok, _ := sc.find(name); ok {
			name = col.Name
		}
		if !slices.Contains(out, name) {
			out = append(out, name)
		}
	}
	walk = func(n formula.Node) {
		switch n := n.(type) {
		case *formula.Ref:
			add(n.Name)
		case *formula.Unary:
			walk(n.X)
		case *formula.Binary:
			walk(n.X)
			walk(n.Y)
		case *formula.Call:
			for _, a := range n.Args {
				walk(a)
			}
			for _, a := range n.By {
				walk(a)
			}
			for _, o := range n.OrderBy {
				walk(o.X)
			}
		}
	}
	walk(n)
	return out
}

// explain describes the formula's top-level function in a sentence.
func explain(n formula.Node) string {
	c, ok := n.(*formula.Call)
	if !ok {
		return ""
	}
	f := byName[c.Name]
	if f == nil {
		return ""
	}
	s := strings.TrimSuffix(f.Summary, ".")
	if f.agg != nil {
		if len(c.By) > 0 {
			var names []string
			for _, b := range c.By {
				if r, ok := b.(*formula.Ref); ok {
					names = append(names, r.Name)
				}
			}
			if len(names) > 0 {
				s += ", computed per " + strings.Join(names, " and ")
			}
		} else {
			s += ", computed over all rows"
		}
	}
	return s + "."
}

// complete suggests functions and columns for the word before the caret.
func complete(in CheckInput) []Completion {
	units := utf16.Encode([]rune(in.Expression))
	end := in.Cursor
	start := end
	isWord := func(u uint16) bool {
		r := rune(u)
		return r == '_' || r == '.' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r > 127
	}
	for start > 0 && isWord(units[start-1]) {
		start--
	}
	prefix := strings.ToLower(string(utf16.Decode(units[start:end])))
	var out []Completion
	match := func(name string) bool { return strings.HasPrefix(strings.ToLower(name), prefix) }
	for _, col := range in.Columns {
		if col.Hidden || !match(col.Name) {
			continue
		}
		out = append(out, Completion{Label: col.Name, Kind: "column", Detail: string(col.Type), Insert: quoteRef(col.Name)})
	}
	if prefix != "" {
		for _, f := range Functions() {
			names := append([]string{f.Name}, f.Aliases...)
			for _, n := range names {
				if match(n) {
					out = append(out, Completion{Label: n, Kind: "function", Detail: f.Signature, Insert: n + "("})
					break
				}
			}
		}
	}
	if len(out) > maxCompletions {
		out = out[:maxCompletions]
	}
	return out
}
