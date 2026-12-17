// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package content

import (
	"errors"
	"strings"
	"testing"
)

func TestValidateDocumentHierarchies(t *testing.T) {
	doc := func(h string) string {
		return `{"schemaVersion":1,"queries":[],"reports":[],"hierarchies":[` + h + `]}`
	}
	good := `{"id":"h1","name":"Geography","levels":["sales.region","sales.country","sales.city"]}`
	if err := ValidateDocument([]byte(doc(good))); err != nil {
		t.Fatalf("valid hierarchy rejected: %v", err)
	}
	if got := DocumentHierarchies([]byte(doc(good))); len(got) != 1 || len(got[0].Levels) != 3 {
		t.Errorf("DocumentHierarchies = %+v", got)
	}
	// Documents without hierarchies stay valid (additive field).
	if err := ValidateDocument([]byte(`{"schemaVersion":1,"queries":[],"reports":[]}`)); err != nil {
		t.Fatal(err)
	}
	level := func(i int) string { return `"m.f` + strings.Repeat("x", i) + `"` }
	var many []string
	for i := range MaxHierarchyLevels + 1 {
		many = append(many, level(i))
	}
	var hs []string
	for i := range MaxDocumentHierarchies + 1 {
		hs = append(hs, `{"id":"h`+strings.Repeat("a", i)+`","name":"n`+strings.Repeat("a", i)+`","levels":["a.b","a.c"]}`)
	}
	cases := map[string]string{
		"bad id":         doc(`{"id":"h 1","name":"G","levels":["a.b","a.c"]}`),
		"duplicate id":   doc(`{"id":"h","name":"G","levels":["a.b","a.c"]},{"id":"h","name":"H","levels":["a.b","a.c"]}`),
		"duplicate name": doc(`{"id":"h","name":"G","levels":["a.b","a.c"]},{"id":"i","name":"G","levels":["a.b","a.c"]}`),
		"no name":        doc(`{"id":"h","name":"","levels":["a.b","a.c"]}`),
		"long name":      doc(`{"id":"h","name":"` + strings.Repeat("a", 201) + `","levels":["a.b","a.c"]}`),
		"one level":      doc(`{"id":"h","name":"G","levels":["a.b"]}`),
		"too many lvls":  doc(`{"id":"h","name":"G","levels":[` + strings.Join(many, ",") + `]}`),
		"duplicate lvl":  doc(`{"id":"h","name":"G","levels":["a.b","a.b"]}`),
		"no model":       doc(`{"id":"h","name":"G","levels":["a.b","c"]}`),
		"merged level":   doc(`{"id":"h","name":"G","levels":["a.b","m:x"]}`),
		"long level":     doc(`{"id":"h","name":"G","levels":["a.b","a.` + strings.Repeat("c", 200) + `"]}`),
		"too many":       doc(strings.Join(hs, ",")),
		"wrong type":     `{"schemaVersion":1,"queries":[],"reports":[],"hierarchies":"x"}`,
	}
	for name, d := range cases {
		if err := ValidateDocument([]byte(d)); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: err = %v, want ErrInvalid", name, err)
		}
	}
}
