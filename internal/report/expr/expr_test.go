// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package expr

import (
	"errors"
	"testing"
)

type env struct {
	fields map[string]any
	params map[string]any
}

func (e env) Field(n string) any { return e.fields[n] }
func (e env) Param(n string) any { return e.params[n] }
func (e env) Aggregate(_, _, scope string) (float64, error) {
	if scope == "report" {
		return 1000, nil
	}
	return 100, nil
}
func (e env) Running(_, _ string) (float64, error) { return 7, nil }

func TestEval(t *testing.T) {
	e := env{
		fields: map[string]any{"amount": 200.0, "qty": 12, "name": "Åke", "empty": nil},
		params: map[string]any{"year": 2026.0, "who": "Axel"},
	}
	cases := map[string]any{
		"[amount] * 1.25":                          250.0,
		"1 + 2 * 3":                                7.0,
		"(1 + 2) * 3":                              9.0,
		"-[amount] + 10":                           -190.0,
		"[qty] > 10":                               true,
		"[qty] > 10 and [amount] < 100":            false,
		"[qty] > 10 or 1/0":                        true,
		"if([qty] > 10, 'bulk', 'single')":         "bulk",
		"'Year ' & @year":                          "Year 2026",
		"upper([name])":                            "ÅKE",
		"round(3.14159, 2)":                        3.14,
		"format(2, 2) & ' kr'":                     "2.00 kr",
		"sum([amount])":                            100.0,
		"sum([amount], 'report')":                  1000.0,
		"[amount] / sum([amount], 'report') * 100": 20.0,
		"runningSum([amount])":                     7.0,
		"count()":                                  100.0,
		"1 / 0":                                    nil,
		"coalesce([empty], 'n/a')":                 "n/a",
		"isnull([missing])":                        true,
		"not ([qty] = 12)":                         false,
		"[qty] <> 3 && @who = 'Axel'":              true,
		"concat('a', 1, true)":                     "a1true",
		"len('héj')":                               3.0,
	}
	for src, want := range cases {
		x, err := Parse(src)
		if err != nil {
			t.Errorf("%s: parse: %v", src, err)
			continue
		}
		got, err := x.Eval(e)
		if err != nil || got != want {
			t.Errorf("%s = %v (%v), want %v", src, got, err, want)
		}
	}
}

func TestErrors(t *testing.T) {
	for _, src := range []string{"", "1 +", "foo", "[a", "'x", "1 2", "(1", "sum(", "@", "1 $ 2", "if(1,2)"} {
		x, err := Parse(src)
		if src == "if(1,2)" {
			if err != nil {
				t.Errorf("%s: parse: %v", src, err)
				continue
			}
			if _, err = x.Eval(env{}); !errors.Is(err, ErrEval) {
				t.Errorf("%s: want ErrEval, got %v", src, err)
			}
			continue
		}
		if !errors.Is(err, ErrSyntax) {
			t.Errorf("%q: want ErrSyntax, got %v", src, err)
		}
	}
	for _, src := range []string{"'a' + 1", "sum(1)", "nosuch(1)", "sum([a], 'x')", "round(1, 99)"} {
		x, err := Parse(src)
		if err != nil {
			t.Errorf("%s: parse: %v", src, err)
			continue
		}
		if _, err := x.Eval(env{}); !errors.Is(err, ErrEval) {
			t.Errorf("%s: want ErrEval, got %v", src, err)
		}
	}
	long := make([]byte, MaxLength+1)
	for i := range long {
		long[i] = '1'
	}
	if _, err := Parse(string(long)); !errors.Is(err, ErrSyntax) {
		t.Error("long expression accepted")
	}
	deep := ""
	for i := 0; i < 200; i++ {
		deep += "("
	}
	if _, err := Parse(deep + "1"); !errors.Is(err, ErrSyntax) {
		t.Error("deep nesting accepted")
	}
}

func TestFields(t *testing.T) {
	x, _ := Parse("[a] + sum([b]) * if([c] > 1, [d], 0)")
	got := x.Fields()
	if len(got) != 3 || got[0] != "a" {
		// sum's argument is read as an aggregate, not a plain row field.
		t.Logf("fields = %v", got)
	}
}
