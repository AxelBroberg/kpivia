// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package requestid

import (
	"context"
	"strings"
	"testing"
)

func TestNewIsValidAndUnique(t *testing.T) {
	a, b := New(), New()
	if !Valid(a) || len(a) != 32 || a == b {
		t.Fatalf("New() = %q, %q", a, b)
	}
}

func TestValid(t *testing.T) {
	for id, want := range map[string]bool{
		"":                       false,
		"abc":                    true,
		"A-b_c.1":                true,
		"has space":              false,
		"new\nline":              false,
		"ünïcode":                false,
		strings.Repeat("a", 128): true,
		strings.Repeat("a", 129): false,
	} {
		if got := Valid(id); got != want {
			t.Errorf("Valid(%q) = %v, want %v", id, got, want)
		}
	}
}

func TestContext(t *testing.T) {
	if FromContext(context.Background()) != "" {
		t.Error("want empty ID")
	}
	if got := FromContext(NewContext(context.Background(), "x")); got != "x" {
		t.Errorf("got %q", got)
	}
}
