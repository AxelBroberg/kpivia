// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package content

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

const promptDoc = `{"schemaVersion":1,
"prompts":[
 {"id":"p1","label":"Region","type":"text","multi":true,"default":["North"],"values":{"kind":"static","items":[{"value":"North","label":"The north"},{"value":"South"}]}},
 {"id":"p2","label":"Year","type":"number","optional":true,"default":2026},
 {"id":"p3","label":"From","type":"date","default":"2026-01-01"},
 {"id":"p4","label":"Active","type":"boolean","default":true},
 {"id":"p5","label":"Country","type":"text","values":{"kind":"query","queryId":"q2","column":"country"}},
 {"id":"p6","label":"City","type":"text","values":{"kind":"field","model":"sales","field":"city"}}],
"queries":[{"id":"q1","name":"Sales","query":{"kind":"semantic","measures":["sales.total"],"filters":[
  {"field":"sales.region","op":"in","prompt":"p1"},{"field":"sales.year","op":"gte","prompt":"p2"},
  {"field":"sales.day","op":"gte","prompt":"p3"},{"field":"sales.active","op":"eq","prompt":"p4"},
  {"field":"sales.x","op":"eq","values":[1]}]}},
 {"id":"q2","name":"Countries","query":{"kind":"sql","dataSourceId":"d","sql":"select 1","filters":[{"prompt":"nope"}]}}],
"reports":[]}`

func TestValidateDocumentPrompts(t *testing.T) {
	if err := ValidateDocument([]byte(promptDoc)); err != nil {
		t.Fatalf("valid prompts rejected: %v", err)
	}
	rep := func(from, to string) string {
		if !strings.Contains(promptDoc, from) {
			t.Fatalf("test setup: %q not in document", from)
		}
		return strings.Replace(promptDoc, from, to, 1)
	}
	many := func(n int, item string) string { return strings.TrimSuffix(strings.Repeat(item+",", n), ",") }
	cases := map[string]string{
		"id":                rep(`"id":"p2"`, `"id":"p 2"`),
		"duplicate id":      rep(`"id":"p2"`, `"id":"p1"`),
		"label":             rep(`"label":"Year"`, `"label":""`),
		"long label":        rep(`"label":"Year"`, `"label":"`+strings.Repeat("a", 201)+`"`),
		"type":              rep(`"type":"number","optional"`, `"type":"blob","optional"`),
		"boolean multi":     rep(`"type":"boolean"`, `"type":"boolean","multi":true`),
		"default type":      rep(`"default":2026`, `"default":"2026"`),
		"default date":      rep(`"default":"2026-01-01"`, `"default":"yesterday"`),
		"default not list":  rep(`"default":["North"]`, `"default":"North"`),
		"default list":      rep(`"default":2026`, `"default":[2026]`),
		"default empty":     rep(`"default":["North"]`, `"default":[]`),
		"default too many":  rep(`"default":["North"]`, `"default":[`+many(MaxPromptValues+1, `"a"`)+`]`),
		"default long text": rep(`"default":["North"]`, `"default":["`+strings.Repeat("a", MaxPromptValueChars+1)+`"]`),
		"values kind":       rep(`"kind":"static"`, `"kind":"magic"`),
		"static empty":      rep(`[{"value":"North","label":"The north"},{"value":"South"}]`, `[]`),
		"static type":       rep(`{"value":"South"}`, `{"value":3}`),
		"static too many":   rep(`[{"value":"North","label":"The north"},{"value":"South"}]`, `[`+many(MaxPromptValues+1, `{"value":"a"}`)+`]`),
		"query ref":         rep(`"queryId":"q2","column":"country"`, `"queryId":"zz","column":"country"`),
		"query column":      rep(`"queryId":"q2","column":"country"`, `"queryId":"q2","column":""`),
		"field":             rep(`"model":"sales","field":"city"`, `"model":"sales","field":""`),
		"too many prompts": `{"schemaVersion":1,"queries":[],"reports":[],"prompts":[` +
			func() string {
				var b []string
				for i := range MaxDocumentPrompts + 1 {
					b = append(b, `{"id":"p`+string(rune('a'+i))+`","label":"l","type":"text"}`)
				}
				return strings.Join(b, ",")
			}() + `]}`,
		"unknown prompt":    rep(`"prompt":"p3"`, `"prompt":"p9"`),
		"list op single":    rep(`"op":"in","prompt":"p1"`, `"op":"eq","prompt":"p1"`),
		"single op list":    rep(`"op":"gte","prompt":"p2"`, `"op":"in","prompt":"p2"`),
		"between single":    rep(`"op":"gte","prompt":"p2"`, `"op":"between","prompt":"p2"`),
		"is_null on prompt": rep(`"op":"gte","prompt":"p2"`, `"op":"is_null","prompt":"p2"`),
		"unknown op":        rep(`"op":"gte","prompt":"p2"`, `"op":"like","prompt":"p2"`),
		// Prompts inside a filter group are checked like the flat ones.
		"group unknown prompt": rep(`"query":{"kind":"semantic","measures":["sales.total"],"filters":[`, `"query":{"kind":"semantic","measures":["sales.total"],"where":{"op":"or","filters":[{"field":"sales.a","op":"eq","prompt":"p9"}]},"filters":[`),
		"group op mismatch":    rep(`"query":{"kind":"semantic","measures":["sales.total"],"filters":[`, `"query":{"kind":"semantic","measures":["sales.total"],"where":{"op":"or","filters":[{"op":"and","filters":[{"field":"sales.a","op":"in","prompt":"p2"}]}]},"filters":[`),
	}
	for name, doc := range cases {
		err := ValidateDocument([]byte(doc))
		if !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: err = %v, want ErrInvalid", name, err)
		}
	}
	// A prompt may feed a filter in a group, with the new operators.
	grp := rep(`"query":{"kind":"semantic","measures":["sales.total"],"filters":[`, `"query":{"kind":"semantic","measures":["sales.total"],"where":{"op":"or","filters":[{"field":"sales.a","op":"ends_with","prompt":"p3"},{"op":"and","filters":[{"field":"sales.b","op":"not_between","prompt":"p1"}]}]},"filters":[`)
	if err := ValidateDocument([]byte(grp)); err != nil {
		t.Errorf("prompts in a group: %v", err)
	}
	// A multi prompt may feed between.
	if err := ValidateDocument([]byte(rep(`"op":"in","prompt":"p1"`, `"op":"between","prompt":"p1"`))); err != nil {
		t.Errorf("between with a multi prompt: %v", err)
	}
}

func TestCheckPromptValues(t *testing.T) {
	raw := func(vs ...string) []json.RawMessage {
		var out []json.RawMessage
		for _, v := range vs {
			out = append(out, json.RawMessage(v))
		}
		return out
	}
	single := func(typ string) DocumentPrompt { return DocumentPrompt{ID: "p", Label: "P", Type: typ} }
	multi := func(typ string) DocumentPrompt { return DocumentPrompt{ID: "p", Label: "P", Type: typ, Multi: true} }
	ok := []struct {
		p  DocumentPrompt
		in []json.RawMessage
		n  int
	}{
		{single("text"), raw(`"a"`), 1},
		{single("number"), raw(`12345678901234567890`), 1},
		{single("date"), raw(`"2026-02-03"`), 1},
		{single("date"), raw(`"2026-02-03T10:00:00Z"`), 1},
		{single("boolean"), raw(`false`), 1},
		{multi("text"), raw(`"a"`, `"b"`, `"c"`), 3},
		{single("text"), nil, 0},
		{multi("number"), raw(), 0},
	}
	for _, c := range ok {
		got, err := CheckPromptValues(c.p, c.in)
		if err != nil || len(got) != c.n {
			t.Errorf("%s %v: %v, %v", c.p.Type, c.in, got, err)
		}
	}
	bad := []struct {
		p  DocumentPrompt
		in []json.RawMessage
	}{
		{single("text"), raw(`1`)},
		{single("text"), raw(`"` + strings.Repeat("a", MaxPromptValueChars+1) + `"`)},
		{single("number"), raw(`"1"`)},
		{single("number"), raw(`1e999`)},
		{single("date"), raw(`"03/02/2026"`)},
		{single("boolean"), raw(`"true"`)},
		{single("text"), raw(`"a"`, `"b"`)},
		{single("text"), raw(`{"a":1}`)},
		{single("text"), raw(`"a" "b"`)},
		{multi("text"), raw(strings.Split(strings.Repeat(`"a",`, MaxPromptValues+1), ",")[:MaxPromptValues+1]...)},
	}
	for _, c := range bad {
		if _, err := CheckPromptValues(c.p, c.in); err == nil {
			t.Errorf("%s %v: accepted", c.p.Type, c.in)
		}
	}
}

func TestValidatePromptDependencies(t *testing.T) {
	doc := func(prompts string) string {
		return `{"schemaVersion":1,"queries":[],"reports":[],"prompts":[` + prompts + `]}`
	}
	field := func(id, model, field, dep string) string {
		d := ""
		if dep != "" {
			d = `,"dependsOn":"` + dep + `"`
		}
		return `{"id":"` + id + `","label":"L","type":"text"` + d + `,"values":{"kind":"field","model":"` + model + `","field":"` + field + `"}}`
	}
	ok := doc(field("a", "sales", "country", "") + "," + field("b", "sales", "city", "a") + "," + field("c", "sales", "shop", "b"))
	if err := ValidateDocument([]byte(ok)); err != nil {
		t.Fatalf("chain rejected: %v", err)
	}
	cases := map[string]string{
		"missing parent": doc(field("a", "sales", "country", "zz")),
		"self":           doc(field("a", "sales", "country", "a")),
		"cycle":          doc(field("a", "sales", "country", "b") + "," + field("b", "sales", "city", "a")),
		"long cycle":     doc(field("a", "sales", "x", "c") + "," + field("b", "sales", "y", "a") + "," + field("c", "sales", "z", "b")),
		"other model":    doc(field("a", "sales", "country", "") + "," + field("b", "hr", "city", "a")),
		"child static":   doc(field("a", "sales", "country", "") + `,{"id":"b","label":"L","type":"text","dependsOn":"a","values":{"kind":"static","items":[{"value":"x"}]}}`),
		"child no list":  doc(field("a", "sales", "country", "") + `,{"id":"b","label":"L","type":"text","dependsOn":"a"}`),
		"parent no list": doc(`{"id":"a","label":"L","type":"text"},` + field("b", "sales", "city", "a")),
		"parent query":   doc(`{"id":"a","label":"L","type":"text","values":{"kind":"query","queryId":"q","column":"c"}},` + field("b", "sales", "city", "a")),
	}
	for name, d := range cases {
		if err := ValidateDocument([]byte(d)); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: err = %v, want ErrInvalid", name, err)
		}
	}
}
