// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package numfmt

import "testing"

func TestFormat(t *testing.T) {
	cases := []struct {
		pattern, region string
		v               float64
		want, colour    string
	}{
		{"#,##0.00", "en-US", 1234567.891, "1,234,567.89", ""},
		{"#,##0.00", "de-DE", 1234567.891, "1.234.567,89", ""},
		{"#,##0.00", "sv-SE", 1234.5, "1 234,50", ""},
		{"0.0%", "en-US", 0.1234, "12.3%", ""},
		{"#,##0;[Red](#,##0)", "en-US", -1500, "(1,500)", "#c0392b"},
		{"#,##0;[Red](#,##0)", "en-US", 1500, "1,500", ""},
		{`0.0,,"M"`, "en-US", 2_500_000, "2.5M", ""},
		{`0 "kr"`, "sv-SE", 42, "42 kr", ""},
		{"#,##0;-#,##0;\"–\"", "en-US", 0, "–", ""},
		{"000", "en-US", 7, "007", ""},
		{"#.##", "en-US", 2.5, "2.5", ""},
		{"0.00", "en-US", -3.14159, "-3.14", ""},
	}
	for _, c := range cases {
		p, ok := Compile(c.pattern)
		if !ok {
			t.Fatalf("%q did not compile", c.pattern)
		}
		got := p.Format(c.v, c.region)
		if got.Text != c.want || got.Colour != c.colour {
			t.Errorf("%q %s %v = %q/%q, want %q/%q", c.pattern, c.region, c.v, got.Text, got.Colour, c.want, c.colour)
		}
	}
}

func TestCompileRejectsInvalid(t *testing.T) {
	for _, p := range []string{"", "[Pink]0", `0"`, "a;b;c;d", `"text"`} {
		if _, ok := Compile(p); ok {
			t.Errorf("%q should not compile", p)
		}
	}
}
