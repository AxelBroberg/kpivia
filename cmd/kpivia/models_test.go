// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/AxelBroberg/kpivia/internal/testutil/pgtest"
)

func runCLI(t *testing.T, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	var out, errb bytes.Buffer
	code = run(args, &out, &errb)
	return out.String(), errb.String(), code
}

func TestIntegrationModelsSync(t *testing.T) {
	db := pgtest.New(t)
	t.Setenv("KPIVIA_DATABASE_URL", db.URL)
	t.Setenv("KPIVIA_LOG_LEVEL", "error")

	// Push the shop fixture (two models joined, with filters), then pull it
	// back: the files are the same models and pushing them is a no-op.
	repo := t.TempDir()
	modelsDir := filepath.Join(repo, "models")
	if err := os.MkdirAll(modelsDir, 0o750); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"customers.yaml", "orders.yaml"} {
		b, err := os.ReadFile(filepath.Join("../../internal/semantic/testdata/shop", f))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(modelsDir, f), b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	ordersFile := filepath.Join(modelsDir, "orders.yaml")
	shop, err := os.ReadFile(ordersFile)
	if err != nil {
		t.Fatal(err)
	}

	out, errOut, code := runCLI(t, "models", "push", "-dry-run", repo)
	if code != 0 || !strings.Contains(out, "would be created: orders") || !strings.Contains(out, "(dry run)") {
		t.Fatalf("dry run: exit %d\n%s%s", code, out, errOut)
	}
	if n := count(t, db, "semantic_models"); n != 0 {
		t.Fatalf("dry run stored %d models", n)
	}
	out, errOut, code = runCLI(t, "models", "push", repo)
	if code != 0 || !strings.Contains(out, "2 created, 0 updated, 0 unchanged, 0 deleted") {
		t.Fatalf("push: exit %d\n%s%s", code, out, errOut)
	}
	out, _, code = runCLI(t, "models", "push", repo)
	if code != 0 || !strings.Contains(out, "0 created, 0 updated, 2 unchanged, 0 deleted") {
		t.Fatalf("second push: exit %d\n%s", code, out)
	}

	pulled := t.TempDir()
	if out, errOut, code = runCLI(t, "models", "pull", pulled); code != 0 || !strings.Contains(out, "wrote 2 models") {
		t.Fatalf("pull: exit %d\n%s%s", code, out, errOut)
	}
	if out, _, code = runCLI(t, "validate", filepath.Join(pulled, "models")); code != 0 {
		t.Fatalf("validate pulled files: exit %d\n%s", code, out)
	}
	out, errOut, code = runCLI(t, "models", "push", "-dry-run", pulled)
	if code != 0 || !strings.Contains(out, "0 created, 0 updated, 2 unchanged, 0 deleted") {
		t.Fatalf("push of pulled files should change nothing: exit %d\n%s%s", code, out, errOut)
	}

	// An edit in git flows into the database as a new version.
	edited := strings.Replace(string(shop), "description: One row per order.", "description: Edited in git", 1)
	if edited == string(shop) {
		t.Fatal("fixture has no description to edit")
	}
	if err := os.WriteFile(ordersFile, []byte(edited), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, _, code = runCLI(t, "models", "push", repo); code != 0 || !strings.Contains(out, "updated: orders") {
		t.Fatalf("push of an edit: exit %d\n%s", code, out)
	}

	// An invalid file stores nothing and fails with the problem named.
	bad := strings.Replace(edited, "type: string", "type: strng", 1)
	if err := os.WriteFile(ordersFile, []byte(bad), 0o600); err != nil {
		t.Fatal(err)
	}
	out, _, code = runCLI(t, "models", "push", repo)
	if code != 1 || !strings.Contains(out, "unknown type") {
		t.Fatalf("push of an invalid file: exit %d\n%s", code, out)
	}

	// Sync is audited as the system, per model.
	if n := count(t, db, "audit_events WHERE action = 'semantic.model.create'"); n != 2 {
		t.Errorf("create events = %d, want 2", n)
	}
	if n := count(t, db, "audit_events WHERE action = 'semantic.model.update'"); n != 1 {
		t.Errorf("update events = %d, want 1", n)
	}

	// Policies travel with the models, and a pull writes them back. Their
	// fixture needs the models of the compiler tests, so start over with those.
	compileModels, err := os.ReadFile("../../internal/semantic/testdata/compile/shop.yaml")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"customers.yaml", "orders.yaml"} {
		if err := os.Remove(filepath.Join(modelsDir, f)); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(modelsDir, "shop.yaml"), compileModels, 0o600); err != nil {
		t.Fatal(err)
	}
	if out, errOut, code = runCLI(t, "models", "push", "-prune", repo); code != 0 {
		t.Fatalf("push of the compile fixture: exit %d\n%s%s", code, out, errOut)
	}
	pol, err := os.ReadFile("../../internal/semantic/testdata/policy/policies.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "policies.yaml"), pol, 0o600); err != nil {
		t.Fatal(err)
	}
	if out, errOut, code = runCLI(t, "models", "push", repo); code != 0 || !strings.Contains(out, "policies replaced") {
		t.Fatalf("push with policies: exit %d\n%s%s", code, out, errOut)
	}
	if out, _, code = runCLI(t, "models", "push", repo); code != 0 || strings.Contains(out, "policies") {
		t.Fatalf("second push with policies: exit %d\n%s", code, out)
	}
	repulled := t.TempDir()
	if out, errOut, code = runCLI(t, "models", "pull", repulled); code != 0 || !strings.Contains(out, "and the policies") {
		t.Fatalf("pull with policies: exit %d\n%s%s", code, out, errOut)
	}
	if out, errOut, code = runCLI(t, "models", "push", "-dry-run", repulled); code != 0 || strings.Contains(out, "policies") {
		t.Fatalf("push of pulled policies should change nothing: exit %d\n%s%s", code, out, errOut)
	}

	// Usage errors.
	if _, _, code = runCLI(t, "models"); code != 1 {
		t.Errorf("models without subcommand: exit %d", code)
	}
	if _, errOut, code = runCLI(t, "models", "push"); code != 1 || !strings.Contains(errOut, "expected one directory") {
		t.Errorf("push without a directory: exit %d, %q", code, errOut)
	}
	if _, errOut, code = runCLI(t, "models", "push", t.TempDir()); code != 1 || !strings.Contains(errOut, "models") {
		t.Errorf("push of an empty directory: exit %d, %q", code, errOut)
	}
}

func count(t *testing.T, db *pgtest.DB, from string) int {
	t.Helper()
	var n int
	if err := db.Pool.QueryRow(t.Context(), "SELECT count(*) FROM "+from).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}
