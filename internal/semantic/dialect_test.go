// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package semantic_test

import (
	"errors"
	"testing"

	"github.com/AxelBroberg/kpivia/internal/semantic"
)

func TestEscapeLike(t *testing.T) {
	cases := map[string]string{
		"plain":   "plain",
		"50%":     `50\%`,
		"a_b":     `a\_b`,
		`c:\dir`:  `c:\\dir`,
		`%_\`:     `\%\_\\`,
		"[a]":     `\[a]`,
		"ünïcødé": "ünïcødé",
	}
	for in, want := range cases {
		if got := semantic.EscapeLike(in); got != want {
			t.Errorf("EscapeLike(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCheckIdent(t *testing.T) {
	for _, bad := range []string{"", "a\x00", "a\tb", "\xff", "abcdef"} {
		if err := semantic.CheckIdent(bad, 5); !errors.Is(err, semantic.ErrInvalidIdentifier) {
			t.Errorf("CheckIdent(%q) = %v", bad, err)
		}
	}
	for _, ok := range []string{"a", `a"b`, "日本", "abcde"} {
		if err := semantic.CheckIdent(ok, 6); err != nil {
			t.Errorf("CheckIdent(%q) = %v", ok, err)
		}
	}
}

func TestEnums(t *testing.T) {
	if !semantic.GrainDay.Finer(semantic.GrainMonth) || semantic.GrainYear.Finer(semantic.GrainWeek) {
		t.Error("Finer is wrong")
	}
	if semantic.TimeGrain("fortnight").Valid() || !semantic.GrainQuarter.Valid() {
		t.Error("TimeGrain.Valid is wrong")
	}
	if !semantic.TypeDecimal.Numeric() || semantic.TypeDate.Numeric() || !semantic.TypeTimestampTZ.Temporal() {
		t.Error("DataType predicates are wrong")
	}
	if semantic.DataType("blob").Valid() || !semantic.AggMedian.Valid() || semantic.AggFunc("x").Valid() {
		t.Error("Valid is wrong")
	}
	if !semantic.AggSum.Additive() || semantic.AggCountDistinct.Additive() {
		t.Error("Additive is wrong")
	}
}
