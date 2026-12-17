// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package setop

import (
	"errors"
	"fmt"
	"reflect"
	"testing"
)

// in builds a two-column input (text, number) from rows.
func in(rows ...[2]any) Input {
	i := Input{Types: []string{"string", "integer"}, Data: [][]any{{}, {}}}
	for _, r := range rows {
		i.Data[0] = append(i.Data[0], r[0])
		i.Data[1] = append(i.Data[1], r[1])
	}
	return i
}

func rowsOf(o Output) [][2]any {
	var out [][2]any
	for i := range o.Data[0] {
		out = append(out, [2]any{o.Data[0][i], o.Data[1][i]})
	}
	return out
}

func TestCombine(t *testing.T) {
	l := in([2]any{"a", int64(1)}, [2]any{"b", int64(2)}, [2]any{"a", int64(1)}, [2]any{"c", nil}, [2]any{nil, int64(3)})
	r := in([2]any{"b", int64(2)}, [2]any{"c", nil}, [2]any{"d", int64(4)}, [2]any{nil, int64(3)}, [2]any{"d", int64(4)})
	for name, c := range map[string]struct {
		op   Op
		want [][2]any
	}{
		// Duplicates inside one side go in union_all and are removed otherwise.
		"union_all": {UnionAll, [][2]any{{"a", int64(1)}, {"b", int64(2)}, {"a", int64(1)}, {"c", nil}, {nil, int64(3)}, {"b", int64(2)}, {"c", nil}, {"d", int64(4)}, {nil, int64(3)}, {"d", int64(4)}}},
		"union":     {Union, [][2]any{{"a", int64(1)}, {"b", int64(2)}, {"c", nil}, {nil, int64(3)}, {"d", int64(4)}}},
		// NULLs are equal for set operations: (c, NULL) and (NULL, 3) are in both.
		"intersect": {Intersect, [][2]any{{"b", int64(2)}, {"c", nil}, {nil, int64(3)}}},
		"except":    {Except, [][2]any{{"a", int64(1)}}},
	} {
		t.Run(name, func(t *testing.T) {
			out, err := Combine(c.op, l, r, 100)
			if err != nil {
				t.Fatal(err)
			}
			if got := rowsOf(out); !reflect.DeepEqual(got, c.want) {
				t.Errorf("rows = %v, want %v", got, c.want)
			}
			if out.Truncated {
				t.Error("truncated")
			}
		})
	}
}

func TestCombineEmpty(t *testing.T) {
	empty := in()
	l := in([2]any{"a", int64(1)})
	for op, want := range map[Op]int{UnionAll: 1, Union: 1, Intersect: 0, Except: 1} {
		out, err := Combine(op, l, empty, 10)
		if err != nil || len(out.Data[0]) != want {
			t.Errorf("%s with empty right: %v rows, err %v, want %d", op, out.Data, err, want)
		}
	}
	// Both empty, and a result with no columns at all.
	if out, err := Combine(Union, empty, empty, 10); err != nil || len(out.Data) != 2 || len(out.Data[0]) != 0 {
		t.Errorf("empty union: %v %v", out, err)
	}
	if out, err := Combine(Union, Input{}, Input{}, 10); err != nil || len(out.Data) != 0 {
		t.Errorf("no columns: %v %v", out, err)
	}
}

func TestCombineOrderIsFirstAppearance(t *testing.T) {
	l := in([2]any{"z", int64(1)}, [2]any{"a", int64(1)})
	r := in([2]any{"m", int64(1)}, [2]any{"a", int64(1)}, [2]any{"b", int64(1)})
	out, _ := Combine(Union, l, r, 10)
	want := [][2]any{{"z", int64(1)}, {"a", int64(1)}, {"m", int64(1)}, {"b", int64(1)}}
	if got := rowsOf(out); !reflect.DeepEqual(got, want) {
		t.Errorf("union order = %v, want %v", got, want)
	}
	// Intersect keeps the order of the left side.
	out, _ = Combine(Intersect, r, l, 10)
	if got, want := rowsOf(out), [][2]any{{"a", int64(1)}}; !reflect.DeepEqual(got, want) {
		t.Errorf("intersect = %v, want %v", got, want)
	}
	// The same input twice gives the same output.
	a, _ := Combine(Union, l, r, 10)
	b, _ := Combine(Union, l, r, 10)
	if !reflect.DeepEqual(a, b) {
		t.Error("not deterministic")
	}
}

func TestCombineCap(t *testing.T) {
	var rows [][2]any
	for i := 0; i < 6; i++ {
		rows = append(rows, [2]any{fmt.Sprint(i), int64(i)})
	}
	l, r := in(rows[:4]...), in(rows[2:]...)
	for op, want := range map[Op]int{UnionAll: 5, Union: 5, Intersect: 2, Except: 2} {
		out, err := Combine(op, l, r, 5)
		if err != nil {
			t.Fatal(err)
		}
		wantTrunc := op == UnionAll || op == Union
		if len(out.Data[0]) != want || out.Truncated != wantTrunc {
			t.Errorf("%s cap 5: %d rows, truncated %v; want %d, %v", op, len(out.Data[0]), out.Truncated, want, wantTrunc)
		}
	}
	// Exactly at the cap is not truncated.
	if out, _ := Combine(Union, l, r, 6); len(out.Data[0]) != 6 || out.Truncated {
		t.Errorf("cap 6: %d rows, truncated %v", len(out.Data[0]), out.Truncated)
	}
	// An operand that was cut short taints the result, whatever the cap.
	cut := l
	cut.Truncated = true
	for _, op := range []Op{Union, UnionAll, Intersect, Except} {
		if out, _ := Combine(op, cut, r, 100); !out.Truncated {
			t.Errorf("%s: truncated operand not flagged", op)
		}
	}
	if out, _ := Combine(Except, l, cut, 100); !out.Truncated {
		t.Error("truncated right operand not flagged")
	}
}

func TestCombineTypes(t *testing.T) {
	num := func(typ string, v ...any) Input { return Input{Types: []string{typ}, Data: [][]any{v}} }
	// Numbers compare by value across encodings; a text "1" is not the number 1.
	out, err := Combine(Intersect, num("integer", int64(1), int64(2)), num("decimal", "1.00", "3"), 10)
	if err != nil || len(out.Data[0]) != 1 || out.Data[0][0] != int64(1) || out.Types[0] != "decimal" {
		t.Errorf("integer against decimal: %v %v", out, err)
	}
	out, err = Combine(Intersect, num("integer", int64(2)), num("float", float64(2)), 10)
	if err != nil || len(out.Data[0]) != 1 || out.Types[0] != "float" {
		t.Errorf("integer against float: %v %v", out, err)
	}
	out, _ = Combine(Union, num("string", "1", "01"), num("string", "1"), 10)
	if len(out.Data[0]) != 2 {
		t.Errorf("text is compared exactly: %v", out.Data)
	}
	// A cell that merely looks like another with a separator in it stays apart.
	two := Input{Types: []string{"string", "string"}, Data: [][]any{{"a", "a;b"}, {"b;c", "c"}}}
	if out, _ := Combine(Union, two, two, 10); len(out.Data[0]) != 2 {
		t.Errorf("keys ran together: %v", out.Data)
	}
	// NULL is not an empty string or zero.
	out, _ = Combine(Union, num("string", nil, ""), num("string", ""), 10)
	if len(out.Data[0]) != 2 {
		t.Errorf("null against empty text: %v", out.Data)
	}
	out, _ = Combine(Union, num("integer", nil, int64(0)), num("integer", int64(0)), 10)
	if len(out.Data[0]) != 2 {
		t.Errorf("null against zero: %v", out.Data)
	}
	out, _ = Combine(Union, num("boolean", true, false), num("boolean", false), 10)
	if len(out.Data[0]) != 2 {
		t.Errorf("booleans: %v", out.Data)
	}

	for name, c := range map[string][2]Input{
		"text against number":  {num("string", "a"), num("integer", int64(1))},
		"date against text":    {num("date", "2024-01-01"), num("string", "2024-01-01")},
		"date against stamp":   {num("date", "2024-01-01"), num("timestamp", "2024-01-01T00:00:00Z")},
		"boolean against text": {num("boolean", true), num("string", "true")},
		"column counts":        {num("string", "a"), in()},
	} {
		if _, err := Combine(Union, c[0], c[1], 10); !errors.Is(err, ErrShape) {
			t.Errorf("%s: err = %v, want ErrShape", name, err)
		}
	}
	if _, err := Combine("zip", in(), in(), 10); err == nil {
		t.Error("unknown operation accepted")
	}
	bad := Input{Types: []string{"string"}, Data: [][]any{{"a"}, {"b"}}}
	if _, err := Combine(Union, bad, bad, 10); !errors.Is(err, ErrShape) {
		t.Errorf("ragged input: %v", err)
	}
}

func TestCombineEmptyOperandTypesDoNotCount(t *testing.T) {
	full := Input{Types: []string{"integer", "decimal"}, Data: [][]any{{int64(7)}, {"7"}}}
	empty := Input{Types: []string{"text", "text"}, Data: [][]any{{}, {}}}
	for _, op := range []Op{Union, UnionAll, Intersect, Except} {
		for _, in := range [][2]Input{{full, empty}, {empty, full}, {empty, empty}} {
			if _, err := Combine(op, in[0], in[1], 100); err != nil {
				t.Errorf("%s: an empty operand with other types was refused: %v", op, err)
			}
		}
	}
	// With rows on both sides a type mismatch is still refused, and so is a different column count.
	other := Input{Types: []string{"text", "decimal"}, Data: [][]any{{"a"}, {"7"}}}
	if _, err := Combine(Union, full, other, 100); !errors.Is(err, ErrShape) {
		t.Errorf("type mismatch with rows: %v, want ErrShape", err)
	}
	one := Input{Types: []string{"integer"}, Data: [][]any{{}}}
	if _, err := Combine(Union, full, one, 100); !errors.Is(err, ErrShape) {
		t.Errorf("column count mismatch: %v, want ErrShape", err)
	}
}
