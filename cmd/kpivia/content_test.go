// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/AxelBroberg/kpivia/internal/testutil/pgtest"
)

func writeFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

// snapshot returns every file below dir by relative path.
func snapshot(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := os.ReadFile(p) //nolint:gosec // Test files.
		rel, _ := filepath.Rel(dir, p)
		out[rel] = string(b)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestIntegrationContentSync(t *testing.T) {
	db := pgtest.New(t)
	t.Setenv("KPIVIA_DATABASE_URL", db.URL)
	t.Setenv("KPIVIA_LOG_LEVEL", "error")

	// The models the content refers to, and a data source, by name.
	repo := t.TempDir()
	for _, f := range []string{"customers.yaml", "orders.yaml"} {
		b, err := os.ReadFile(filepath.Join("../../internal/semantic/testdata/shop", f))
		if err != nil {
			t.Fatal(err)
		}
		writeFile(t, filepath.Join(repo, "models", f), string(b))
	}
	if out, errOut, code := runCLI(t, "models", "push", repo); code != 0 {
		t.Fatalf("models push: exit %d\n%s%s", code, out, errOut)
	}
	if _, err := db.Pool.Exec(t.Context(), "INSERT INTO data_sources (id, name, kind) VALUES ($1, 'Warehouse', 'postgres')", uuid.Must(uuid.NewV7())); err != nil {
		t.Fatal(err)
	}

	semQ, sqlQ, dash, ana := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	content := filepath.Join(repo, "content")
	writeFile(t, filepath.Join(content, "sales", "collection.yaml"), "version: 1\nname: Sales\ndescription: Revenue and orders\n")
	writeFile(t, filepath.Join(content, "sales", "revenue.question.yaml"), `version: 1
kind: question
id: `+semQ+`
name: Revenue by status
description: Orders per status
definition:
  kind: semantic
  model: orders
  query:
    measures: [orders.order_count]
    dimensions:
      - field: orders.status
  visualisation:
    type: bar
`)
	writeFile(t, filepath.Join(content, "sales", "emea", "collection.yaml"), "version: 1\nname: EMEA\n")
	writeFile(t, filepath.Join(content, "sales", "emea", "raw.question.yaml"), `version: 1
kind: question
id: `+sqlQ+`
name: Raw orders
definition:
  kind: sql
  dataSource: warehouse
  sql: select 1
`)
	writeFile(t, filepath.Join(content, "sales", "overview.dashboard.yaml"), `version: 1
kind: dashboard
id: `+dash+`
name: Sales overview
definition:
  schemaVersion: 1
  tabs: [{id: main, name: Main}]
  filters:
    - id: status
      label: Status
      type: text
      op: eq
      mappings:
        - model: orders
          field: orders.status
  cards:
    - {id: c1, tab: main, type: question, questionId: `+semQ+`, x: 0, y: 0, w: 6, h: 4}
    - {id: c2, tab: main, type: text, markdown: "# Hello", x: 6, y: 0, w: 6, h: 4}
`)
	writeFile(t, filepath.Join(content, "grid.analysis.yaml"), `version: 1
kind: analysis
id: `+ana+`
name: Orders grid
definition:
  schemaVersion: 1
  query:
    base:
      measures: [orders.order_count]
    steps:
      - {id: doubled, op: formula, formula: "order_count * 2"}
`)

	out, errOut, code := runCLI(t, "content", "push", "-dry-run", repo)
	if code != 0 || !strings.Contains(out, "6 created") || !strings.Contains(out, "(dry run)") {
		t.Fatalf("dry run: exit %d\n%s%s", code, out, errOut)
	}
	if n := count(t, db, "content_items") + count(t, db, "collections"); n != 0 {
		t.Fatalf("dry run stored %d rows", n)
	}
	if n := count(t, db, "audit_events WHERE action LIKE 'content.%' OR action LIKE 'collection.%'"); n != 0 {
		t.Fatalf("dry run audited %d events", n)
	}

	out, errOut, code = runCLI(t, "content", "push", repo)
	if code != 0 || !strings.Contains(out, "6 created, 0 updated, 0 moved, 0 unchanged, 0 deleted") {
		t.Fatalf("push: exit %d\n%s%s", code, out, errOut)
	}
	if n := count(t, db, "collections"); n != 2 {
		t.Fatalf("collections = %d, want 2", n)
	}
	// References were resolved to ids.
	if n := count(t, db, "content_items WHERE id = '"+semQ+"' AND definition->>'modelId' IN (SELECT id::text FROM semantic_models WHERE name = 'orders')"); n != 1 {
		t.Fatal("the model name was not resolved to its id")
	}
	if n := count(t, db, "content_items WHERE id = '"+sqlQ+"' AND definition->>'dataSourceId' IN (SELECT id::text FROM data_sources)"); n != 1 {
		t.Fatal("the data source name was not resolved to its id")
	}
	if out, _, code = runCLI(t, "content", "push", repo); code != 0 || !strings.Contains(out, "0 created, 0 updated, 0 moved, 6 unchanged, 0 deleted") {
		t.Fatalf("second push should change nothing: exit %d\n%s", code, out)
	}
	if n := count(t, db, "content_versions"); n != 4 {
		t.Fatalf("versions = %d, want 4", n)
	}

	// Lossless: pull, push the pull (a no-op), pull again: identical files.
	pulled := t.TempDir()
	if out, errOut, code = runCLI(t, "content", "pull", pulled); code != 0 || !strings.Contains(out, "wrote 4 items in 2 collections") {
		t.Fatalf("pull: exit %d\n%s%s", code, out, errOut)
	}
	if out, errOut, code = runCLI(t, "content", "push", "-dry-run", pulled); code != 0 || !strings.Contains(out, "6 unchanged") {
		t.Fatalf("push of pulled files should change nothing: exit %d\n%s%s", code, out, errOut)
	}
	again := t.TempDir()
	if _, _, code = runCLI(t, "content", "pull", again); code != 0 {
		t.Fatal("second pull failed")
	}
	a, b := snapshot(t, pulled), snapshot(t, again)
	if len(a) != len(b) || len(a) != 6 { // 4 items and 2 collection.yaml
		t.Fatalf("pulled %d and %d files", len(a), len(b))
	}
	for f, body := range a {
		if b[f] != body {
			t.Errorf("%s differs between pulls", f)
		}
	}
	if body := a[filepath.Join("content", "sales", "revenue-by-status.question.yaml")]; !strings.Contains(body, "model: orders") || strings.Contains(body, "modelId") {
		t.Errorf("pulled question is not portable:\n%s", body)
	}

	// An edit and a move become a new version and a move.
	writeFile(t, filepath.Join(content, "sales", "revenue.question.yaml"), strings.Replace(snapshot(t, content)[filepath.Join("sales", "revenue.question.yaml")], "Orders per status", "Edited in git", 1))
	if err := os.Rename(filepath.Join(content, "grid.analysis.yaml"), filepath.Join(content, "sales", "grid.analysis.yaml")); err != nil {
		t.Fatal(err)
	}
	if out, errOut, code = runCLI(t, "content", "push", repo); code != 0 || !strings.Contains(out, "updated: question: Revenue by status") || !strings.Contains(out, "moved: analysis: Orders grid") {
		t.Fatalf("push of an edit: exit %d\n%s%s", code, out, errOut)
	}
	if n := count(t, db, "content_items WHERE id = '"+semQ+"' AND version = 2 AND description = 'Edited in git'"); n != 1 {
		t.Fatal("the edit did not become version 2")
	}

	// Problems store nothing and are all listed.
	good := snapshot(t, content)
	writeFile(t, filepath.Join(content, "sales", "emea", "raw.question.yaml"), strings.Replace(good[filepath.Join("sales", "emea", "raw.question.yaml")], "dataSource: warehouse", "dataSource: nowhere", 1))
	writeFile(t, filepath.Join(content, "sales", "overview.dashboard.yaml"), strings.Replace(good[filepath.Join("sales", "overview.dashboard.yaml")], "questionId: "+semQ, "questionId: "+uuid.NewString(), 1))
	out, _, code = runCLI(t, "content", "push", repo)
	if code != 1 || !strings.Contains(out, `unknown data source "nowhere"`) || !strings.Contains(out, "neither in the files nor stored") {
		t.Fatalf("invalid push: exit %d\n%s", code, out)
	}
	if n := count(t, db, "content_items WHERE name = 'Raw orders' AND definition->>'dataSourceId' IS NOT NULL"); n != 1 {
		t.Fatal("an invalid push changed stored content")
	}
	for f, body := range good {
		writeFile(t, filepath.Join(content, f), body)
	}

	// Pruning deletes what is not in the files: first a question, then all.
	if err := os.Remove(filepath.Join(content, "sales", "emea", "raw.question.yaml")); err != nil {
		t.Fatal(err)
	}
	if out, _, code = runCLI(t, "content", "push", repo); code != 0 || !strings.Contains(out, "0 deleted") {
		t.Fatalf("push without -prune deletes nothing: exit %d\n%s", code, out)
	}
	if out, _, code = runCLI(t, "content", "push", "-prune", repo); code != 0 || !strings.Contains(out, "deleted: question: Raw orders") {
		t.Fatalf("prune: exit %d\n%s", code, out)
	}
	if n := count(t, db, "content_items"); n != 3 {
		t.Fatalf("items = %d, want 3", n)
	}
	if err := os.RemoveAll(filepath.Join(content, "sales")); err != nil {
		t.Fatal(err)
	}
	// Questions the dashboard used are gone with it: nothing dangles.
	if out, _, code = runCLI(t, "content", "push", "-prune", repo); code != 0 || !strings.Contains(out, "deleted: collection: Sales") {
		t.Fatalf("prune all: exit %d\n%s", code, out)
	}
	if n := count(t, db, "content_items") + count(t, db, "collections"); n != 0 {
		t.Fatalf("%d rows left", n)
	}

	// Audited as the system with the source named.
	if n := count(t, db, "audit_events WHERE action = 'content.create' AND details::jsonb->>'source' = 'sync'"); n != 4 {
		t.Errorf("content.create events = %d, want 4", n)
	}
	if n := count(t, db, "audit_events WHERE action = 'content.update'"); n != 1 {
		t.Errorf("content.update events = %d, want 1", n)
	}
	if n := count(t, db, "audit_events WHERE action IN ('content.delete','collection.delete')"); n != 6 {
		t.Errorf("delete events = %d, want 6", n)
	}
}

func TestIntegrationContentPromotion(t *testing.T) {
	db := pgtest.New(t)
	t.Setenv("KPIVIA_DATABASE_URL", db.URL)
	t.Setenv("KPIVIA_LOG_LEVEL", "error")

	repo := t.TempDir()
	b, err := os.ReadFile("../../internal/semantic/testdata/shop/orders.yaml")
	if err != nil {
		t.Fatal(err)
	}
	cust, err := os.ReadFile("../../internal/semantic/testdata/shop/customers.yaml")
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(repo, "models", "orders.yaml"), string(b))
	writeFile(t, filepath.Join(repo, "models", "customers.yaml"), string(cust))
	if out, errOut, code := runCLI(t, "models", "push", repo); code != 0 {
		t.Fatalf("models push: exit %d\n%s%s", code, out, errOut)
	}

	id := uuid.NewString()
	file := filepath.Join(repo, "content", "ops", "orders.question.yaml")
	body := func(desc string) string {
		return "version: 1\nkind: question\nid: " + id + "\nname: Orders\ndescription: " + desc + "\ndefinition:\n  kind: semantic\n  model: orders\n  query:\n    measures: [orders.order_count]\n"
	}
	writeFile(t, filepath.Join(repo, "content", "ops", "collection.yaml"), "version: 1\nname: Ops\n")
	writeFile(t, file, body("first"))

	// Without approval a promotion only shows the diff and the digest.
	out, errOut, code := runCLI(t, "content", "promote", repo)
	_, digest, ok := strings.Cut(out, "plan digest: ")
	digest = strings.TrimSpace(digest)
	if code != 0 || !ok || len(digest) != 64 || !strings.Contains(out, "+ name: Orders") {
		t.Fatalf("promote: exit %d\n%s%s", code, out, errOut)
	}
	if n := count(t, db, "content_items"); n != 0 {
		t.Fatalf("an unapproved promotion stored %d items", n)
	}
	// A wrong digest, or approval without a name, stores nothing.
	if out, _, code = runCLI(t, "content", "promote", "-approve", strings.Repeat("0", 64), "-approved-by", "Ada", repo); code != 1 || !strings.Contains(out+errOut, "") {
		t.Fatalf("wrong digest: exit %d\n%s", code, out)
	}
	if _, _, code = runCLI(t, "content", "promote", "-approve", digest, repo); code == 0 {
		t.Fatal("approval without a name was accepted")
	}
	if n := count(t, db, "content_items"); n != 0 {
		t.Fatal("a refused promotion stored content")
	}
	if out, errOut, code = runCLI(t, "content", "promote", "-approve", digest, "-approved-by", "Ada", repo); code != 0 || !strings.Contains(out, "2 created") {
		t.Fatalf("approved promotion: exit %d\n%s%s", code, out, errOut)
	}
	if n := count(t, db, "content_promotions WHERE approved_by = 'Ada'"); n != 1 {
		t.Fatalf("promotions = %d", n)
	}
	// The digest of an approved plan does not apply to later changes.
	writeFile(t, file, body("second"))
	if _, _, code = runCLI(t, "content", "promote", "-approve", digest, "-approved-by", "Ada", repo); code != 1 {
		t.Fatalf("a stale approval must be refused, exit %d", code)
	}

	// A direct push is a promotion too; -diff shows the change.
	out, _, code = runCLI(t, "content", "push", "-diff", repo)
	if code != 0 || !strings.Contains(out, "- description: first") || !strings.Contains(out, "+ description: second") {
		t.Fatalf("push -diff: exit %d\n%s", code, out)
	}
	list, _, _ := runCLI(t, "content", "promotions")
	ids := strings.Fields(list)
	if len(ids) < 2 {
		t.Fatalf("promotions:\n%s", list)
	}
	latest := ids[0]
	first := strings.Fields(strings.Split(strings.TrimSpace(list), "\n")[1])[0]

	// Rollback restores the earlier version, once.
	if out, errOut, code = runCLI(t, "content", "rollback", latest); code != 0 {
		t.Fatalf("rollback: exit %d\n%s%s", code, out, errOut)
	}
	if n := count(t, db, "content_items WHERE id = '"+id+"' AND description = 'first' AND version = 3"); n != 1 {
		t.Fatal("rollback did not restore the first description as a new version")
	}
	if _, _, code = runCLI(t, "content", "rollback", latest); code == 0 {
		t.Fatal("a second rollback was accepted")
	}
	// A change made after the promotion blocks its rollback unless forced.
	if _, err := db.Pool.Exec(t.Context(), "UPDATE content_items SET description = 'edited in the editor' WHERE id = $1", id); err != nil {
		t.Fatal(err)
	}
	if out, _, code = runCLI(t, "content", "rollback", first); code == 0 {
		t.Fatalf("rollback over a later edit was accepted\n%s", out)
	}
	if out, errOut, code = runCLI(t, "content", "rollback", "-force", first); code != 0 {
		t.Fatalf("forced rollback: exit %d\n%s%s", code, out, errOut)
	}
	if n := count(t, db, "content_items") + count(t, db, "collections"); n != 0 {
		t.Fatalf("%d rows left after rolling back the creation", n)
	}
	if n := count(t, db, "audit_events WHERE action = 'content.promotion.rollback'"); n != 2 {
		t.Errorf("rollback events = %d, want 2", n)
	}
}

func TestIntegrationContentSyncDocument(t *testing.T) {
	db := pgtest.New(t)
	t.Setenv("KPIVIA_DATABASE_URL", db.URL)
	t.Setenv("KPIVIA_LOG_LEVEL", "error")
	if _, err := db.Pool.Exec(t.Context(), "INSERT INTO data_sources (id, name, kind) VALUES ($1, 'Warehouse', 'postgres')", uuid.Must(uuid.NewV7())); err != nil {
		t.Fatal(err)
	}

	repo := t.TempDir()
	doc := uuid.NewString()
	file := filepath.Join(repo, "content", "reviews", "q4.document.yaml")
	writeFile(t, filepath.Join(repo, "content", "reviews", "collection.yaml"), "version: 1\nname: Reviews\n")
	writeFile(t, file, `version: 1
kind: document
id: `+doc+`
name: Q4 sales review
definition:
  schemaVersion: 1
  queries:
    - id: q1
      name: Revenue
      query:
        kind: semantic
        measures: [orders.revenue]
    - id: q2
      name: Raw
      query:
        kind: sql
        dataSource: warehouse
        sql: select 1
  reports:
    - id: r1
      name: Overview
      layout: canvas
      blocks:
        - {id: b1, type: table, kind: vertical, queryId: q1, x: 16, y: 16, w: 360, h: 220}
`)
	if out, errOut, code := runCLI(t, "content", "push", repo); code != 0 || !strings.Contains(out, "2 created") {
		t.Fatalf("push: exit %d\n%s%s", code, out, errOut)
	}
	if n := count(t, db, "content_items WHERE id = '"+doc+"' AND kind = 'document' AND definition->'queries'->1->'query'->>'dataSourceId' IN (SELECT id::text FROM data_sources)"); n != 1 {
		t.Fatal("the data source name was not resolved to its id")
	}
	if out, _, code := runCLI(t, "content", "push", repo); code != 0 || !strings.Contains(out, "2 unchanged") {
		t.Fatalf("second push should change nothing: exit %d\n%s", code, out)
	}

	// Pull is portable and push of the pulled files changes nothing.
	pulled := t.TempDir()
	if out, errOut, code := runCLI(t, "content", "pull", pulled); code != 0 || !strings.Contains(out, "wrote 1 items") {
		t.Fatalf("pull: exit %d\n%s%s", code, out, errOut)
	}
	body := snapshot(t, pulled)[filepath.Join("content", "reviews", "q4-sales-review.document.yaml")]
	if !strings.Contains(body, "dataSource: Warehouse") || strings.Contains(body, "dataSourceId") {
		t.Errorf("pulled document is not portable:\n%s", body)
	}
	if out, errOut, code := runCLI(t, "content", "push", "-dry-run", pulled); code != 0 || !strings.Contains(out, "2 unchanged") {
		t.Fatalf("push of pulled files should change nothing: exit %d\n%s%s", code, out, errOut)
	}
	// An invalid document stores nothing.
	writeFile(t, file, strings.Replace(snapshot(t, filepath.Join(repo, "content"))[filepath.Join("reviews", "q4.document.yaml")], "schemaVersion: 1", "schemaVersion: 9", 1))
	if _, _, code := runCLI(t, "content", "push", repo); code != 1 {
		t.Fatalf("invalid document accepted: exit %d", code)
	}
}
