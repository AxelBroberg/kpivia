// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

func cascadeDef(parentType string, parentMulti bool) json.RawMessage {
	return json.RawMessage(fmt.Sprintf(`{"schemaVersion":1,"prompts":[
 {"id":"region","label":"Region","type":%q,"multi":%v,"values":{"kind":"field","model":"r","field":"region"}},
 {"id":"city","label":"City","type":"text","values":{"kind":"field","model":"r","field":"city"},"dependsOn":"region"},
 {"id":"plain","label":"Plain","type":"text","values":{"kind":"field","model":"r","field":"plain"}},
 {"id":"stat","label":"Static","type":"text","dependsOn":"region","values":{"kind":"static","items":[]}},
 {"id":"orph","label":"Orphan","type":"text","dependsOn":"gone","values":{"kind":"field","model":"r","field":"orph"}}]}`, parentType, parentMulti))
}

func statusOf(t *testing.T, err error) int {
	t.Helper()
	he, ok := asHTTPError(err)
	if !ok {
		t.Fatalf("error %v is not a client error", err)
	}
	return he.status
}

func TestCascadeFilter(t *testing.T) {
	inj := []string{`x'; DROP TABLE t;--`, `" OR 1=1 --`, `100%`, `a_b%`, `\`}
	t.Run("single value is eq on the parent's stored field", func(t *testing.T) {
		for _, v := range inj {
			f, err := cascadeFilter(cascadeDef("text", false), "r.city", "city", []string{v})
			if err != nil {
				t.Fatal(err)
			}
			if f.Field != "r.region" || f.Op != "eq" || !reflect.DeepEqual(f.Values, []any{v}) {
				t.Errorf("%q: filter = %+v", v, f)
			}
		}
	})
	t.Run("several values are in", func(t *testing.T) {
		f, err := cascadeFilter(cascadeDef("text", true), "r.city", "city", inj)
		if err != nil {
			t.Fatal(err)
		}
		if f.Field != "r.region" || f.Op != "in" || len(f.Values) != len(inj) {
			t.Fatalf("filter = %+v", f)
		}
		for i, v := range inj {
			if f.Values[i] != v {
				t.Errorf("value %d = %v", i, f.Values[i])
			}
		}
	})
	t.Run("coerces by the parent's stored type", func(t *testing.T) {
		f, err := cascadeFilter(cascadeDef("number", false), "r.city", "city", []string{"12.5"})
		if err != nil {
			t.Fatal(err)
		}
		if n, ok := f.Values[0].(json.Number); !ok || n.String() != "12.5" {
			t.Errorf("number = %#v", f.Values[0])
		}
		f, err = cascadeFilter(cascadeDef("boolean", false), "r.city", "city", []string{"true"})
		if err != nil || f.Values[0] != true {
			t.Errorf("boolean = %+v %v", f, err)
		}
		f, err = cascadeFilter(cascadeDef("date", false), "r.city", "city", []string{"2026-03-01"})
		if err != nil || f.Values[0] != "2026-03-01" {
			t.Errorf("date = %+v %v", f, err)
		}
	})
	t.Run("a value that does not fit is 400", func(t *testing.T) {
		for typ, v := range map[string]string{
			"number": "1; DROP TABLE t", "boolean": "yes", "date": "yesterday",
			"text": strings.Repeat("a", 1001),
		} {
			_, err := cascadeFilter(cascadeDef(typ, false), "r.city", "city", []string{v})
			if err == nil || statusOf(t, err) != http.StatusBadRequest {
				t.Errorf("%s %.20q: err = %v, want 400", typ, v, err)
			}
		}
		for _, v := range []string{`"1"`, "[1]", "NaN", "1e999", "0x10", "true", ""} {
			if _, err := cascadeFilter(cascadeDef("number", false), "r.city", "city", []string{v}); err == nil || statusOf(t, err) != http.StatusBadRequest {
				t.Errorf("number %q: err = %v, want 400", v, err)
			}
		}
	})
	t.Run("several values for a single parent, or too many, is 400", func(t *testing.T) {
		if _, err := cascadeFilter(cascadeDef("text", false), "r.city", "city", []string{"a", "b"}); err == nil || statusOf(t, err) != http.StatusBadRequest {
			t.Errorf("single parent with two values: %v", err)
		}
		many := make([]string, maxCascadeParentValues+1)
		if _, err := cascadeFilter(cascadeDef("text", true), "r.city", "city", many); err == nil || statusOf(t, err) != http.StatusBadRequest {
			t.Errorf("too many values: %v", err)
		}
	})
	t.Run("no parent answer narrows nothing", func(t *testing.T) {
		if f, err := cascadeFilter(cascadeDef("text", false), "r.city", "city", nil); f != nil || err != nil {
			t.Errorf("= %+v %v", f, err)
		}
		if f, err := cascadeFilter(cascadeDef("text", false), "r.city", "", nil); f != nil || err != nil {
			t.Errorf("no promptId = %+v %v", f, err)
		}
	})
	t.Run("a parent answer without promptId is 400", func(t *testing.T) {
		if _, err := cascadeFilter(cascadeDef("text", false), "r.city", "", []string{"EU"}); err == nil || statusOf(t, err) != http.StatusBadRequest {
			t.Errorf("err = %v", err)
		}
	})
	t.Run("a prompt that cannot be narrowed is 404", func(t *testing.T) {
		for name, c := range map[string]struct{ field, id string }{
			"unknown prompt":        {"r.city", "nope"},
			"without dependsOn":     {"r.plain", "plain"},
			"parent is the field":   {"r.region", "region"},
			"mismatched field":      {"r.region", "city"},
			"other field":           {"r.other", "city"},
			"not a field list":      {"r.city", "stat"},
			"parent does not exist": {"r.orph", "orph"},
		} {
			if _, err := cascadeFilter(cascadeDef("text", false), c.field, c.id, []string{"EU"}); err == nil || statusOf(t, err) != http.StatusNotFound {
				t.Errorf("%s: err = %v, want 404", name, err)
			}
		}
	})
	t.Run("a definition that cannot be read offers nothing", func(t *testing.T) {
		if _, err := cascadeFilter(json.RawMessage(`not json`), "r.city", "city", []string{"a"}); err == nil || statusOf(t, err) != http.StatusNotFound {
			t.Errorf("err = %v", err)
		}
	})
}
