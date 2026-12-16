// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package formula

import (
	"fmt"
	"strings"
	"testing"
)

// show renders a tree fully parenthesised, to assert precedence.
func show(n Node) string {
	switch n := n.(type) {
	case *Lit:
		switch n.Kind {
		case LitNumber:
			return n.Number
		case LitString:
			return fmt.Sprintf("%q", n.Str)
		case LitBool:
			return fmt.Sprint(n.Bool)
		}
		return "null"
	case *Ref:
		return "$" + n.Name
	case *Unary:
		return "(" + n.Op + " " + show(n.X) + ")"
	case *Binary:
		return "(" + show(n.X) + " " + n.Op + " " + show(n.Y) + ")"
	case *Call:
		var a []string
		for _, x := range n.Args {
			a = append(a, show(x))
		}
		s := n.Name + "(" + strings.Join(a, ", ")
		if len(n.By) > 0 {
			var b []string
			for _, x := range n.By {
				b = append(b, show(x))
			}
			s += " BY " + strings.Join(b, ", ")
		}
		if len(n.OrderBy) > 0 {
			var b []string
			for _, o := range n.OrderBy {
				d := show(o.X)
				if o.Desc {
					d += " desc"
				}
				b = append(b, d)
			}
			s += " ORDER " + strings.Join(b, ", ")
		}
		return s + ")"
	}
	return "?"
}

func TestParse(t *testing.T) {
	tests := []struct{ in, want string }{
		{"1+2*3", "(1 + (2 * 3))"},
		{"2^3^2", "(2 ^ (3 ^ 2))"},
		{"-2^2", "(- (2 ^ 2))"},
		{"a - b - c", "(($a - $b) - $c)"},
		{"a = 1 AND b > 2 OR c", "((($a = 1) AND ($b > 2)) OR $c)"},
		{"NOT a = 1", "(NOT ($a = 1))"},
		{"5% * x", "((% 5) * $x)"},
		{`"say ""hi""" & x`, `("say \"hi\"" & $x)`},
		{"[Net revenue] / 2", "($Net revenue / 2)"},
		{"revenue / SUM(revenue BY region, year)", "($revenue / SUM($revenue BY $region, $year))"},
		{"RUNNING_SUM(revenue ORDER BY month DESC BY region)", "RUNNING_SUM($revenue BY $region ORDER $month desc)"},
		{"IF(a >= 1, \"x\", NULL)", `IF(($a >= 1), "x", null)`},
		{"COUNT()", "COUNT()"},
		{"a != b", "($a <> $b)"},
		{"1e3 + .5", "(1e3 + .5)"},
		{"orders.region = TRUE", "($orders.region = true)"},
		{"sum(x)", "SUM($x)"},
	}
	for _, tc := range tests {
		n, err := Parse(tc.in)
		if err != nil {
			t.Errorf("Parse(%q): %v", tc.in, err)
			continue
		}
		if got := show(n); got != tc.want {
			t.Errorf("Parse(%q) = %s, want %s", tc.in, got, tc.want)
		}
	}
}

func TestParseErrors(t *testing.T) {
	tests := []struct {
		in, code string
		start    int
	}{
		{"", "empty_formula", 0},
		{"   ", "empty_formula", 3},
		{"1 +", "unexpected_end", 3},
		{"(1 + 2", "missing_paren", 0},
		{"SUM(x", "missing_paren", 3},
		{`"abc`, "unterminated_text", 0},
		{"[abc", "unterminated_name", 0},
		{"[]", "empty_name", 0},
		{"1 2", "unexpected_token", 2},
		{"SUM(x y)", "unexpected_token", 6},
		{"a # b", "unexpected_character", 2},
		{"AND x", "unexpected_keyword", 0},
		{"SUM(x ORDER month)", "expected_by", 12},
		{strings.Repeat("(", 100) + "1" + strings.Repeat(")", 100), "too_deep", 64},
	}
	for _, tc := range tests {
		_, err := Parse(tc.in)
		if err == nil {
			t.Errorf("Parse(%q): want error %s", tc.in, tc.code)
			continue
		}
		if err.Code != tc.code || err.P.Start != tc.start {
			t.Errorf("Parse(%q) = %s at %d (%s), want %s at %d", tc.in, err.Code, err.P.Start, err.Msg, tc.code, tc.start)
		}
	}
}

func TestPositionsAreUTF16(t *testing.T) {
	n, err := Parse(`"😀" & x`) // the emoji is 2 UTF-16 units
	if err != nil {
		t.Fatal(err)
	}
	b := n.(*Binary)
	if got := b.Y.Span(); got.Start != 7 || got.End != 8 {
		t.Fatalf("x span = %+v, want 7..8", got)
	}
}

func FuzzParse(f *testing.F) {
	for _, s := range []string{"SUM(x BY a)", `IF(a="b", 1, 2)`, "[a b] + 1%", "((((", "RANK(x ORDER BY y DESC BY z)", "\xff"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		n, err := Parse(s)
		if (n == nil) == (err == nil) {
			t.Fatalf("exactly one of node and error must be set for %q", s)
		}
	})
}
