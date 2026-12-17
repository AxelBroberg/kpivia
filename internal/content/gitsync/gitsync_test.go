// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package gitsync

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/AxelBroberg/kpivia/internal/content"
)

var (
	orders = uuid.MustParse("0198a000-0000-7000-8000-000000000001")
	wh     = uuid.MustParse("0198a000-0000-7000-8000-000000000002")
)

func testNames() Names {
	return NewNames(map[uuid.UUID]string{orders: "orders"}, map[uuid.UUID]string{wh: "Warehouse"})
}

func TestPortableReferencesRoundTrip(t *testing.T) {
	n := testNames()
	q := map[string]any{"kind": "semantic", "modelId": orders.String(), "query": map[string]any{}}
	n.ToPortable("question", q)
	if q["model"] != "orders" || q["modelId"] != nil {
		t.Fatalf("not portable: %v", q)
	}
	if err := n.FromPortable("question", q); err != nil {
		t.Fatal(err)
	}
	if q["modelId"] != orders.String() || q["model"] != nil {
		t.Fatalf("not restored: %v", q)
	}

	sql := map[string]any{"kind": "sql", "dataSourceId": wh.String(), "sql": "select 1"}
	n.ToPortable("question", sql)
	if sql["dataSource"] != "Warehouse" {
		t.Fatalf("data source not named: %v", sql)
	}
	sql["dataSource"] = "warehouse" // data source names match ignoring case
	if err := n.FromPortable("question", sql); err != nil || sql["dataSourceId"] != wh.String() {
		t.Fatalf("restore: %v %v", err, sql)
	}

	dash := map[string]any{"filters": []any{map[string]any{"mappings": []any{map[string]any{"modelId": orders.String(), "field": "orders.status"}}}}}
	n.ToPortable("dashboard", dash)
	m := dash["filters"].([]any)[0].(map[string]any)["mappings"].([]any)[0].(map[string]any)
	if m["model"] != "orders" {
		t.Fatalf("mapping not portable: %v", m)
	}
}

func TestDocumentReferencesRoundTrip(t *testing.T) {
	n := testNames()
	doc := map[string]any{"queries": []any{
		map[string]any{"id": "q1", "query": map[string]any{"kind": "sql", "dataSourceId": wh.String(), "sql": "select {{y}}",
			"variables": []any{map[string]any{"name": "y", "type": "number", "default": int64(2026), "prompt": "p1"}}}},
		map[string]any{"id": "q2", "query": map[string]any{"kind": "semantic", "measures": []any{"orders.revenue"}}},
	}}
	n.ToPortable("document", doc)
	q1 := doc["queries"].([]any)[0].(map[string]any)["query"].(map[string]any)
	if q1["dataSource"] != "Warehouse" || q1["dataSourceId"] != nil {
		t.Fatalf("not portable: %v", q1)
	}
	if err := n.FromPortable("document", doc); err != nil || q1["dataSourceId"] != wh.String() || q1["dataSource"] != nil {
		t.Fatalf("not restored: %v %v", err, q1)
	}
	// The statement and its variables travel unchanged.
	if v := q1["variables"].([]any)[0].(map[string]any); q1["sql"] != "select {{y}}" || v["prompt"] != "p1" || v["default"] != int64(2026) {
		t.Fatalf("variables changed: %v", q1)
	}
	q1["dataSource"], q1["dataSourceId"] = "nowhere", nil
	delete(q1, "dataSourceId")
	if err := n.FromPortable("document", doc); err == nil {
		t.Fatal("unknown data source accepted")
	}
}

func TestUnknownAndDeletedReferences(t *testing.T) {
	n := testNames()
	gone := uuid.NewString()
	q := map[string]any{"kind": "semantic", "modelId": gone}
	n.ToPortable("question", q) // a deleted model keeps its id
	if q["modelId"] != gone {
		t.Fatalf("deleted model changed: %v", q)
	}
	err := n.FromPortable("question", map[string]any{"model": "nope"})
	if err == nil || !strings.Contains(err.Error(), `unknown semantic model "nope"`) {
		t.Fatalf("err = %v", err)
	}
	if err := n.FromPortable("question", map[string]any{"model": "orders", "modelId": gone}); err == nil {
		t.Fatal("both model and modelId should fail")
	}
}

func TestItemFileRoundTrip(t *testing.T) {
	def := map[string]any{
		"kind": "semantic", "model": "orders",
		"query":      map[string]any{"limit": int64(100), "ratio": 0.5, "on": true, "none": nil, "date": "2024-01-01", "text": "yes"},
		"parameters": []any{map[string]any{"name": "from", "default": "2024-01-01"}},
	}
	id := uuid.Must(uuid.NewV7())
	b, err := MarshalItem(ItemFile{Kind: "question", ID: id, Name: "Revenue: by month", Description: "multi\nline", Definition: def})
	if err != nil {
		t.Fatal(err)
	}
	got, err := ParseItem(b)
	if err != nil {
		t.Fatalf("%v\n%s", err, b)
	}
	if got.ID != id || got.Name != "Revenue: by month" || got.Description != "multi\nline" {
		t.Fatalf("header: %+v", got)
	}
	// Numbers come back as ints and floats, strings that look like dates stay strings.
	q := got.Definition.(map[string]any)["query"].(map[string]any)
	if q["limit"] != 100 && q["limit"] != int64(100) && q["limit"] != float64(100) {
		t.Fatalf("limit = %#v", q["limit"])
	}
	if q["date"] != "2024-01-01" || q["on"] != true || q["none"] != nil {
		t.Fatalf("scalars: %#v", q)
	}
	again, err := MarshalItem(got)
	if err != nil {
		t.Fatal(err)
	}
	if string(again) != string(b) {
		t.Fatalf("not stable:\n%s\n%s", b, again)
	}
}

func TestParseItemRejectsMistakes(t *testing.T) {
	id := uuid.NewString()
	for name, in := range map[string]string{
		"unknown field": "version: 1\nkind: question\nid: " + id + "\nname: x\ndefinition: {a: 1}\nextra: 1\n",
		"no id":         "version: 1\nkind: question\nname: x\ndefinition: {a: 1}\n",
		"bad version":   "version: 2\nkind: question\nid: " + id + "\nname: x\ndefinition: {a: 1}\n",
		"list def":      "version: 1\nkind: question\nid: " + id + "\nname: x\ndefinition: [1]\n",
		"duplicate key": "version: 1\nkind: question\nid: " + id + "\nname: x\ndefinition: {a: 1, a: 2}\n",
	} {
		if _, err := ParseItem([]byte(in)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestWriteAndReadTree(t *testing.T) {
	dir := t.TempDir()
	a, b, c := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	def := func() any { return map[string]any{"kind": "sql", "dataSource": "w", "sql": "select 1"} }
	tree := &Tree{
		Collections: []Collection{
			{Path: []string{"Sales / EMEA"}, Description: "Europe"},
			{Path: []string{"Sales / EMEA", "Q1"}},
		},
		Items: []Item{
			{ItemFile: ItemFile{Kind: "question", ID: a, Name: "Revenue", Definition: def()}, Path: []string{"Sales / EMEA"}},
			{ItemFile: ItemFile{Kind: "question", ID: b, Name: "Revenue", Definition: def()}, Path: []string{"Sales / EMEA"}}, // same name
			{ItemFile: ItemFile{Kind: "question", ID: c, Name: "Root one", Definition: def()}},
		},
	}
	if _, err := Write(dir, tree, false); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"sales-emea/collection.yaml", "sales-emea/q1/collection.yaml", "root-one.question.yaml", "sales-emea/revenue.question.yaml"} {
		if _, err := os.Stat(filepath.Join(dir, Dir, f)); err != nil {
			t.Errorf("missing %s: %v", f, err)
		}
	}
	got, err := Read(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Items) != 3 || len(got.Collections) != 2 {
		t.Fatalf("read %d items, %d collections", len(got.Items), len(got.Collections))
	}
	if !reflect.DeepEqual(got.Collections[0], Collection{Path: []string{"Sales / EMEA"}, Description: "Europe"}) {
		t.Fatalf("collection: %+v", got.Collections[0])
	}

	// Prune removes files the tree does not account for, and empty directories.
	tree.Items = tree.Items[:1]
	tree.Collections = tree.Collections[:1]
	removed, err := Write(dir, tree, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(removed) != 3 { // second revenue, root one, q1 collection.yaml
		t.Fatalf("removed %v", removed)
	}
	if _, err := os.Stat(filepath.Join(dir, Dir, "sales-emea", "q1")); !os.IsNotExist(err) {
		t.Fatalf("q1 directory should be gone: %v", err)
	}
}

func TestReadRejectsDuplicates(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, Dir)
	if err := os.MkdirAll(root, 0o750); err != nil {
		t.Fatal(err)
	}
	f := "version: 1\nkind: question\nid: " + uuid.NewString() + "\nname: x\ndefinition: {a: 1}\n"
	if err := os.WriteFile(filepath.Join(root, "a.question.yaml"), []byte(f), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "b.question.yaml"), []byte(f), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Read(dir); err == nil || !strings.Contains(err.Error(), "is also used in") {
		t.Fatalf("err = %v", err)
	}
	if _, err := Read(t.TempDir()); err == nil {
		t.Fatal("a missing content directory must be an error")
	}
}

func TestSlug(t *testing.T) {
	for in, want := range map[string]string{"Revenue by month": "revenue-by-month", "  ../Etc/passwd ": "etc-passwd", "💥": "untitled", "Åre – försäljning": "åre-försäljning"} {
		if got := Slug(in); got != want {
			t.Errorf("Slug(%q) = %q, want %q", in, got, want)
		}
	}
}

// The demo deployment seeds its example documents through content sync: every
// document file must parse, resolve its names and validate.
func TestDemoDocumentsAreValid(t *testing.T) {
	tree, err := Read("../../../deploy/demo/analytics")
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, it := range tree.Items {
		if it.Kind != content.KindDocument {
			continue
		}
		n++
		def, err := json.Marshal(it.Definition)
		if err != nil {
			t.Fatal(err)
		}
		if err := content.ValidateDocument(def); err != nil {
			t.Errorf("%s: %v", it.Source, err)
		}
	}
	if n < 2 {
		t.Fatalf("expected the demo documents, found %d", n)
	}
}
