// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Package setop combines two query results with a set operation (union,
// union all, intersect, except) in memory. It is used for the combined
// queries of a document (ADR-0029): each operand was run on its own as the
// caller, under the caller's data policies, and only the finished rows are
// combined here. No SQL text is built or run.
package setop

import (
	"errors"
	"fmt"
	"math"
	"math/big"
	"strconv"
	"strings"
)

// Op is a set operation.
type Op string

// The operations of a combined query.
const (
	Union     Op = "union"     // distinct rows of both
	UnionAll  Op = "union_all" // every row of both
	Intersect Op = "intersect" // distinct rows of left that right also has
	Except    Op = "except"    // distinct rows of left that right does not have
)

// Valid reports whether o is one of the four operations.
func (o Op) Valid() bool {
	switch o {
	case Union, UnionAll, Intersect, Except:
		return true
	}
	return false
}

// ErrShape is returned when the two results do not have the same columns.
var ErrShape = errors.New("the results of a combined query must have the same columns")

// Input is a result, column-major as the engine returns it. Types holds the
// column types of the engine (string, integer, decimal, float, boolean, date,
// timestamp, time, json, unknown); Data one slice of cells per column. Cells
// are nil, bool, int64, float64 or string, as query.AppendColumns encodes them.
type Input struct {
	Types     []string
	Data      [][]any
	Truncated bool
}

// Output is the combined result. Types are the output column types (see
// MergeTypes).
type Output struct {
	Types     []string
	Data      [][]any
	Truncated bool
}

// group maps a column type to the group within which values are compared and
// combined. Different groups never combine.
func group(t string) string {
	switch t {
	case "integer", "decimal", "float":
		return "number"
	}
	return t
}

// MergeTypes returns the output column types of two results, or ErrShape when
// the column count or the type of a column does not fit. Types of one group
// fit (integer, decimal and float are all numbers): the output is the common
// type, or decimal when an integer and a decimal meet, or float when either
// is a float.
func MergeTypes(l, r []string) ([]string, error) {
	if len(l) != len(r) {
		return nil, fmt.Errorf("%w: %d columns against %d", ErrShape, len(l), len(r))
	}
	out := make([]string, len(l))
	for i := range l {
		if group(l[i]) != group(r[i]) {
			return nil, fmt.Errorf("%w: column %d is %s in one and %s in the other", ErrShape, i+1, l[i], r[i])
		}
		switch {
		case l[i] == r[i]:
			out[i] = l[i]
		case l[i] == "float" || r[i] == "float":
			out[i] = "float"
		default:
			out[i] = "decimal"
		}
	}
	return out, nil
}

// Combine applies op to left and right. Rows keep the order of their first
// appearance: the rows of left in order, then (for union and union all) those
// of right. Two rows are equal when each pair of cells is equal; NULL equals
// NULL, as in SQL set operations. Numbers compare by value whatever their
// encoding, text exactly, and values of different type groups never match.
// At most maxRows rows are returned; when more were available, or an operand
// was already cut short, Truncated is set.
func Combine(op Op, left, right Input, maxRows int) (Output, error) {
	if !op.Valid() {
		return Output{}, fmt.Errorf("unknown set operation %q", op)
	}
	nl, nr := rows(left), rows(right)
	// A result without rows carries no reliable types (a driver may report
	// an unknown type for an empty column), so the other operand's types are
	// used. The column count must still match.
	lt, rt := left.Types, right.Types
	switch {
	case len(lt) != len(rt):
	case nl == 0 && nr > 0:
		lt = rt
	case nr == 0:
		rt = lt
	}
	types, err := MergeTypes(lt, rt)
	if err != nil {
		return Output{}, err
	}
	if err := checkData(left, nl); err != nil {
		return Output{}, err
	}
	if err := checkData(right, nr); err != nil {
		return Output{}, err
	}
	cols := len(types)
	out := Output{Types: types, Data: make([][]any, cols), Truncated: left.Truncated || right.Truncated}
	for i := range out.Data {
		out.Data[i] = []any{}
	}
	n := 0
	add := func(in Input, i int) bool {
		if maxRows >= 0 && n >= maxRows {
			out.Truncated = true
			return false
		}
		for c := range out.Data {
			out.Data[c] = append(out.Data[c], in.Data[c][i])
		}
		n++
		return true
	}
	key := func(in Input, i int) string {
		var b strings.Builder
		for c := 0; c < cols; c++ {
			writeKey(&b, group(types[c]), in.Data[c][i])
		}
		return b.String()
	}

	switch op {
	case UnionAll:
		for i := 0; i < nl; i++ {
			if !add(left, i) {
				return out, nil
			}
		}
		for i := 0; i < nr; i++ {
			if !add(right, i) {
				return out, nil
			}
		}
	case Union:
		seen := map[string]bool{}
		for _, in := range []struct {
			in Input
			n  int
		}{{left, nl}, {right, nr}} {
			for i := 0; i < in.n; i++ {
				k := key(in.in, i)
				if seen[k] {
					continue
				}
				seen[k] = true
				if !add(in.in, i) {
					return out, nil
				}
			}
		}
	case Intersect, Except:
		inRight := make(map[string]bool, nr)
		for i := 0; i < nr; i++ {
			inRight[key(right, i)] = true
		}
		seen := map[string]bool{}
		for i := 0; i < nl; i++ {
			k := key(left, i)
			if seen[k] {
				continue
			}
			seen[k] = true
			if inRight[k] != (op == Intersect) {
				continue
			}
			if !add(left, i) {
				return out, nil
			}
		}
	}
	return out, nil
}

func rows(in Input) int {
	if len(in.Data) == 0 {
		return 0
	}
	return len(in.Data[0])
}

func checkData(in Input, n int) error {
	if len(in.Data) != len(in.Types) {
		return fmt.Errorf("%w: data has %d columns, types %d", ErrShape, len(in.Data), len(in.Types))
	}
	for _, c := range in.Data {
		if len(c) != n {
			return fmt.Errorf("%w: columns of different length", ErrShape)
		}
	}
	return nil
}

// writeKey appends an unambiguous, type-tagged form of v to b. Cells of one
// column that are equal have the same form; cells that differ in value or
// type group do not. Text carries its length, so no value can run into the
// next cell.
func writeKey(b *strings.Builder, grp string, v any) {
	switch x := v.(type) {
	case nil:
		b.WriteString("n;")
	case bool:
		b.WriteString("b")
		b.WriteString(strconv.FormatBool(x))
		b.WriteString(";")
	case string:
		if grp == "number" {
			if r, ok := new(big.Rat).SetString(strings.TrimSpace(x)); ok {
				writeNumber(b, r)
				return
			}
		}
		b.WriteString("s")
		b.WriteString(strconv.Itoa(len(x)))
		b.WriteString(":")
		b.WriteString(x)
	case int64:
		writeNumber(b, new(big.Rat).SetInt64(x))
	case int:
		writeNumber(b, new(big.Rat).SetInt64(int64(x)))
	case float64:
		switch {
		case math.IsNaN(x):
			b.WriteString("fnan;")
		case math.IsInf(x, 0):
			b.WriteString("finf" + strconv.Itoa(int(math.Copysign(1, x))) + ";")
		default:
			// A float that is a whole number equals the same integer.
			writeNumber(b, new(big.Rat).SetFloat64(x))
		}
	default:
		s := fmt.Sprintf("%v", x)
		b.WriteString("o" + strconv.Itoa(len(s)) + ":" + s)
	}
}

func writeNumber(b *strings.Builder, r *big.Rat) {
	b.WriteString("d")
	b.WriteString(r.RatString())
	b.WriteString(";")
}
