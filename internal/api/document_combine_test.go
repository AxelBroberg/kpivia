// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"testing"

	"github.com/AxelBroberg/kpivia/internal/authz"
	"github.com/AxelBroberg/kpivia/internal/query"
)

const combineTestDoc = `{"schemaVersion":1,"queries":[
 {"id":"a","name":"A","query":{"kind":"semantic","dimensions":[{"field":"s.region"}],"measures":["s.total"]}},
 {"id":"b","name":"B","query":{"dimensions":[{"field":"s.region"}],"measures":["s.total"]}},
 {"id":"sq","name":"SQL","query":{"kind":"sql","dataSourceId":"d","sql":"select 1"}},
 {"id":"u","name":"U","query":{"kind":"combine","op":"union","left":"a","right":"b"}},
 {"id":"x","name":"X","query":{"kind":"combine","op":"except","left":"u","right":"b"}},
 {"id":"deep","name":"Deep","query":{"kind":"combine","op":"union","left":"x","right":"a"}},
 {"id":"s","name":"S","query":{"kind":"combine","op":"union","left":"a","right":"sq"}},
 {"id":"gone","name":"Gone","query":{"kind":"combine","op":"union","left":"a","right":"zz"}},
 {"id":"op","name":"Op","query":{"kind":"combine","op":"minus","left":"a","right":"b"}}
],"reports":[]}`

func part(types []string, rows ...[]any) *storedPart {
	p := &storedPart{id: [16]byte{1}}
	for i, t := range types {
		p.columns = append(p.columns, query.Column{Name: fmt.Sprint("c", i), Type: t})
	}
	p.data = make([][]any, len(types))
	for i := range p.data {
		p.data[i] = []any{}
	}
	for _, r := range rows {
		for i := range r {
			p.data[i] = append(p.data[i], r[i])
		}
	}
	return p
}

func TestCombineStored(t *testing.T) {
	def := json.RawMessage(combineTestDoc)
	types := []string{"string", "integer"}
	results := map[string]*storedPart{
		"a": part(types, []any{"N", int64(1)}, []any{"S", int64(2)}),
		"b": part(types, []any{"S", int64(2)}, []any{"E", int64(3)}),
	}
	var ran []string
	run := func(q storedDocQuery) (*storedPart, error) {
		ran = append(ran, q.ID)
		r := results[q.ID]
		cp := *r
		return &cp, nil
	}
	get := func(id string, run operandRunner, limit int) (*storedPart, error) {
		return combineStored(def, *findStoredQuery(def, id), run, limit, 1)
	}

	got, err := get("u", run, 100)
	if err != nil {
		t.Fatal(err)
	}
	if want := [][]any{{"N", "S", "E"}, {int64(1), int64(2), int64(3)}}; !reflect.DeepEqual(got.data, want) {
		t.Errorf("union = %v, want %v", got.data, want)
	}
	// Both operands ran, each through the runner, left first.
	if !reflect.DeepEqual(ran, []string{"a", "b"}) {
		t.Errorf("ran %v, want a then b", ran)
	}
	if got.columns[0].Name != "c0" {
		t.Errorf("columns are those of the left operand: %+v", got.columns)
	}
	// A combination of a combination: (a union b) except b.
	if got, err = get("x", run, 100); err != nil || !reflect.DeepEqual(got.data, [][]any{{"N"}, {int64(1)}}) {
		t.Errorf("nested = %v %v", got, err)
	}
	// The cap truncates and says so.
	if got, err = get("u", run, 2); err != nil || len(got.data[0]) != 2 || !got.truncated {
		t.Errorf("cap = %v %v", got, err)
	}
	// Cached only when every operand was; an operand that was cut short taints the result.
	results["a"].cached, results["b"].cached = true, false
	if got, _ = get("u", run, 100); got.cached {
		t.Error("a result with a fresh operand is cached")
	}
	results["b"].cached, results["a"].truncated = true, true
	if got, _ = get("u", run, 100); !got.cached || !got.truncated {
		t.Errorf("cached %v truncated %v", got.cached, got.truncated)
	}
	results["a"].truncated = false

	// Refused: too deep, SQL operand, missing operand, unknown operation.
	for id, status := range map[string]int{
		"deep": http.StatusUnprocessableEntity, "s": http.StatusUnprocessableEntity,
		"gone": http.StatusUnprocessableEntity, "op": http.StatusUnprocessableEntity,
	} {
		ran = nil
		_, err := get(id, run, 100)
		if err == nil || problemStatus(t, err) != status {
			t.Errorf("%s: err = %v, want %d", id, err, status)
		}
		if id == "s" && len(ran) > 1 {
			t.Errorf("a SQL operand ran: %v", ran)
		}
	}

	// Operands that return different columns at run time are refused, not combined.
	results["b"] = part([]string{"string", "string"}, []any{"S", "2"})
	if _, err := get("u", run, 100); err == nil || problemStatus(t, err) != http.StatusUnprocessableEntity {
		t.Errorf("type mismatch: %v", err)
	}
	results["b"] = part([]string{"string"}, []any{"S"})
	if _, err := get("u", run, 100); err == nil || problemStatus(t, err) != http.StatusUnprocessableEntity {
		t.Errorf("column count mismatch: %v", err)
	}
}

// TestCombineStoredPolicies checks that the combination adds nothing to what
// the caller may see: an operand the caller may not run fails the whole
// combination with that operand's own error, and the other operand's rows are
// never returned on their own.
func TestCombineStoredPolicies(t *testing.T) {
	def := json.RawMessage(combineTestDoc)
	types := []string{"string", "integer"}
	denied := clientError(http.StatusForbidden, "denied")
	for _, op := range []string{"u", "x"} {
		for _, deniedID := range []string{"a", "b"} {
			var ran []string
			run := func(q storedDocQuery) (*storedPart, error) {
				ran = append(ran, q.ID)
				if q.ID == deniedID {
					return nil, fmt.Errorf("operand %s: %w", q.ID, denied)
				}
				return part(types, []any{"N", int64(1)}), nil
			}
			got, err := combineStored(def, *findStoredQuery(def, op), run, 100, 1)
			if got != nil || !errors.Is(err, denied) || problemStatus(t, err) != http.StatusForbidden {
				t.Errorf("%s with %s denied: got %v, err %v; want the operand's 403 and no rows", op, deniedID, got, err)
			}
		}
	}
	// An authorisation error that is not an httpError passes through unchanged too.
	run := func(storedDocQuery) (*storedPart, error) { return nil, authz.ErrDenied }
	if _, err := combineStored(def, *findStoredQuery(def, "u"), run, 100, 1); !errors.Is(err, authz.ErrDenied) {
		t.Errorf("err = %v, want authz.ErrDenied", err)
	}
}
