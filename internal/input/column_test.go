// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package input

import (
	"errors"
	"strings"
	"testing"
)

func f(v float64) *float64 { return &v }
func i(v int) *int         { return &v }

func TestValidateColumns(t *testing.T) {
	good := []Column{
		{Name: "amount", Type: TypeNumber, Min: f(0), Max: f(10)},
		{Name: "status", Type: TypeEnum, Options: []string{"open", "closed"}},
		{Name: "note", Type: TypeText, MaxLength: i(20), Pattern: `[a-z ]+`},
	}
	if err := ValidateColumns(good); err != nil {
		t.Fatal(err)
	}
	bad := map[string][]Column{
		"none":            nil,
		"bad name":        {{Name: "Amount", Type: TypeText}},
		"duplicate":       {{Name: "a", Type: TypeText}, {Name: "a", Type: TypeText}},
		"unknown type":    {{Name: "a", Type: "blob"}},
		"min on text":     {{Name: "a", Type: TypeText, Min: f(1)}},
		"min above max":   {{Name: "a", Type: TypeNumber, Min: f(2), Max: f(1)}},
		"options on text": {{Name: "a", Type: TypeText, Options: []string{"x"}}},
		"empty enum":      {{Name: "a", Type: TypeEnum}},
		"dup option":      {{Name: "a", Type: TypeEnum, Options: []string{"x", "x"}}},
		"bad pattern":     {{Name: "a", Type: TypeText, Pattern: `(`}},
		"length order":    {{Name: "a", Type: TypeText, MinLength: i(5), MaxLength: i(2)}},
	}
	for name, cols := range bad {
		if err := ValidateColumns(cols); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: got %v, want ErrInvalid", name, err)
		}
	}
}

func TestNormalise(t *testing.T) {
	cols := []Column{
		{Name: "qty", Type: TypeInteger, Required: true, Min: f(1), Max: f(100)},
		{Name: "price", Type: TypeNumber},
		{Name: "day", Type: TypeDate},
		{Name: "at", Type: TypeTimestamp},
		{Name: "ok", Type: TypeBoolean},
		{Name: "kind", Type: TypeEnum, Options: []string{"a", "b"}},
		{Name: "code", Type: TypeText, Pattern: `[A-Z]{3}[0-9]+`, MaxLength: i(6)},
	}
	out, err := Normalise(cols, map[string]any{
		"qty": float64(3), "price": 1.5, "day": "2026-02-03", "at": "2026-02-03T10:00:00+02:00",
		"ok": true, "kind": "a", "code": "ABC12",
	}, false)
	if err != nil {
		t.Fatal(err)
	}
	if out["qty"] != int64(3) || out["at"] != "2026-02-03T08:00:00Z" {
		t.Errorf("not canonical: %v", out)
	}
	cases := map[string]map[string]any{
		"missing required": {"price": 1.0},
		"unknown column":   {"qty": 1.0, "nope": 1},
		"fraction":         {"qty": 1.5},
		"below min":        {"qty": 0.0},
		"above max":        {"qty": 101.0},
		"string number":    {"qty": "3"},
		"bad date":         {"qty": 1.0, "day": "03/02/2026"},
		"bad timestamp":    {"qty": 1.0, "at": "yesterday"},
		"bad enum":         {"qty": 1.0, "kind": "c"},
		"pattern":          {"qty": 1.0, "code": "abc1"},
		"too long":         {"qty": 1.0, "code": "ABC12345"},
		"null required":    {"qty": nil},
		"huge integer":     {"qty": float64(1 << 60)},
		"nul byte":         {"qty": 1.0, "code": "A\x00"},
	}
	for name, vals := range cases {
		if _, err := Normalise(cols, vals, false); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: got %v, want ErrInvalid", name, err)
		}
	}
	if _, err := Normalise(cols, map[string]any{"price": 2.0}, true); err != nil {
		t.Errorf("partial: %v", err)
	}
	big := []Column{{Name: "t", Type: TypeText}}
	if _, err := Normalise(big, map[string]any{"t": strings.Repeat("x", MaxTextLen+1)}, false); !errors.Is(err, ErrInvalid) {
		t.Errorf("long text: %v", err)
	}
}
