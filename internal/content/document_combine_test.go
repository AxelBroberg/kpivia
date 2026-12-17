// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package content

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

// combineDoc builds a document with the given queries (id, name, query JSON).
func combineDoc(queries ...[2]string) string {
	var qs []string
	for _, q := range queries {
		qs = append(qs, fmt.Sprintf(`{"id":%q,"name":%q,"query":%s}`, q[0], q[0], q[1]))
	}
	return `{"schemaVersion":1,"queries":[` + strings.Join(qs, ",") + `],"reports":[]}`
}

const (
	qSales  = `{"kind":"semantic","dimensions":[{"field":"s.region"},{"field":"s.day","grain":"month"}],"measures":["s.total"]}`
	qBudget = `{"dimensions":[{"field":"s.region"},{"field":"s.day","grain":"month"}],"measures":["s.total"],"filters":[{"field":"s.year","op":"eq","values":[2025]}]}`
	qOther  = `{"kind":"semantic","dimensions":[{"field":"s.country"}],"measures":["s.total"]}`
	qSQL    = `{"kind":"sql","dataSourceId":"d","sql":"select 1"}`
)

func combo(op, l, r string) string {
	return fmt.Sprintf(`{"kind":"combine","op":%q,"left":%q,"right":%q}`, op, l, r)
}

func TestValidateCombinations(t *testing.T) {
	a, b, o := [2]string{"a", qSales}, [2]string{"b", qBudget}, [2]string{"o", qOther}
	ok := map[string]string{
		"each op":          combineDoc(a, b, [2]string{"c", combo("union", "a", "b")}, [2]string{"d", combo("except", "a", "b")}, [2]string{"e", combo("intersect", "b", "a")}, [2]string{"f", combo("union_all", "a", "a")}),
		"depth two":        combineDoc(a, b, [2]string{"c", combo("union", "a", "b")}, [2]string{"d", combo("except", "c", "a")}),
		"combo of combos":  combineDoc(a, b, [2]string{"c", combo("union", "a", "b")}, [2]string{"d", combo("union", "a", "b")}, [2]string{"e", combo("intersect", "c", "d")}),
		"declared before":  combineDoc([2]string{"c", combo("union", "a", "b")}, a, b),
		"no combinations":  combineDoc(a, o),
		"sql elsewhere ok": combineDoc(a, b, [2]string{"s", qSQL}, [2]string{"c", combo("union", "a", "b")}),
	}
	for name, doc := range ok {
		if err := ValidateDocument([]byte(doc)); err != nil {
			t.Errorf("%s: rejected: %v", name, err)
		}
	}
	// Column names are the fields as written, so operands need the same ones.
	bad := map[string]string{
		"missing operand":   combineDoc(a, [2]string{"c", combo("union", "a", "zz")}),
		"missing left":      combineDoc(b, [2]string{"c", combo("union", "zz", "b")}),
		"no operands":       combineDoc(a, [2]string{"c", `{"kind":"combine","op":"union"}`}),
		"sql operand":       combineDoc(a, [2]string{"s", qSQL}, [2]string{"c", combo("union", "a", "s")}),
		"sql left":          combineDoc(a, [2]string{"s", qSQL}, [2]string{"c", combo("union", "s", "a")}),
		"sql by statement":  combineDoc(a, [2]string{"s", `{"sql":"select 1"}`}, [2]string{"c", combo("union", "a", "s")}),
		"unknown op":        combineDoc(a, b, [2]string{"c", combo("minus", "a", "b")}),
		"no op":             combineDoc(a, b, [2]string{"c", combo("", "a", "b")}),
		"column names":      combineDoc(a, o, [2]string{"c", combo("union", "a", "o")}),
		"column count":      combineDoc(a, [2]string{"p", `{"dimensions":[{"field":"s.region"}],"measures":["s.total"]}`}, [2]string{"c", combo("union", "a", "p")}),
		"grain differs":     combineDoc(a, [2]string{"p", `{"dimensions":[{"field":"s.region"},{"field":"s.day","grain":"year"}],"measures":["s.total"]}`}, [2]string{"c", combo("union", "a", "p")}),
		"kind differs":      combineDoc([2]string{"p", `{"dimensions":[{"field":"s.region"}],"measures":["s.total"]}`}, [2]string{"q", `{"dimensions":[{"field":"s.region"},{"field":"s.total"}]}`}, [2]string{"c", combo("union", "p", "q")}),
		"order differs":     combineDoc([2]string{"p", `{"dimensions":[{"field":"s.a"},{"field":"s.b"}]}`}, [2]string{"q", `{"dimensions":[{"field":"s.b"},{"field":"s.a"}]}`}, [2]string{"c", combo("union", "p", "q")}),
		"empty operand":     combineDoc(a, [2]string{"e", `{"kind":"semantic"}`}, [2]string{"c", combo("union", "e", "e")}),
		"self":              combineDoc(a, [2]string{"c", combo("union", "a", "c")}),
		"cycle":             combineDoc(a, [2]string{"c", combo("union", "a", "d")}, [2]string{"d", combo("union", "a", "c")}),
		"depth three":       combineDoc(a, b, [2]string{"c", combo("union", "a", "b")}, [2]string{"d", combo("union", "c", "a")}, [2]string{"e", combo("union", "d", "a")}),
		"shape of operands": combineDoc(a, o, [2]string{"c", combo("union", "a", "b")}, b, [2]string{"d", combo("union", "c", "o")}),
	}
	for name, doc := range bad {
		err := ValidateDocument([]byte(doc))
		if !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: err = %v, want ErrInvalid", name, err)
		}
	}
}

func TestParseCombination(t *testing.T) {
	c, ok := ParseCombination([]byte(combo("except", "a", "b")))
	if !ok || c != (Combination{Op: "except", Left: "a", Right: "b"}) {
		t.Errorf("parsed %+v %v", c, ok)
	}
	for _, q := range []string{qSales, qSQL, `[1]`, `{}`} {
		if _, ok := ParseCombination([]byte(q)); ok {
			t.Errorf("%s parsed as a combination", q)
		}
	}
}
