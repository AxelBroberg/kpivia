// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPGEnvKeepsPasswordOutOfArgs(t *testing.T) {
	env, err := pgEnv("postgres://kp:s3cret@db.example:5433/kpivia?sslmode=require")
	if err != nil {
		t.Fatal(err)
	}
	got := strings.Join(env, " ")
	for _, want := range []string{"PGHOST=db.example", "PGPORT=5433", "PGUSER=kp", "PGDATABASE=kpivia", "PGPASSWORD=s3cret", "PGSSLMODE=require"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %s in %v", want, env)
		}
	}
	env, err = pgEnv("host=h user=u dbname=d sslmode=disable")
	if err != nil || !strings.Contains(strings.Join(env, " "), "PGSSLMODE=disable") {
		t.Fatalf("key=value DSN: %v %v", env, err)
	}
	if _, err := pgEnv("::bad"); err == nil || strings.Contains(err.Error(), "::bad") {
		t.Fatalf("error must not echo the DSN: %v", err)
	}
}

// fakeTool puts an executable named tool on PATH that records its arguments
// and environment into dir/<tool>.log and creates the file given by --file.
func fakeTool(t *testing.T, tool string) string {
	t.Helper()
	dir := t.TempDir()
	script := `#!/bin/sh
echo "$@" > '` + dir + "/" + tool + `.args'
echo "$PGPASSWORD" > '` + dir + "/" + tool + `.pw'
while [ $# -gt 0 ]; do if [ "$1" = --file ]; then echo dump > "$2"; fi; shift; done
`
	if err := os.WriteFile(filepath.Join(dir, tool), []byte(script), 0o755); err != nil { // #nosec G306 -- test helper must be executable
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return dir
}

func TestBackupAndRestore(t *testing.T) {
	t.Setenv("KPIVIA_DATABASE_URL", "postgres://kp:s3cret@db.example/kpivia")
	dir := fakeTool(t, "pg_dump")
	out := filepath.Join(t.TempDir(), "b.dump")
	var so, se bytes.Buffer
	if err := backupCmd([]string{"-o", out}, &so, &se); err != nil {
		t.Fatalf("%v %s", err, se.String())
	}
	if st, err := os.Stat(out); err != nil || st.Mode().Perm() != 0o600 {
		t.Fatalf("dump file: %v %v", st, err)
	}
	args, _ := os.ReadFile(filepath.Join(dir, "pg_dump.args"))
	pw, _ := os.ReadFile(filepath.Join(dir, "pg_dump.pw"))
	if strings.Contains(string(args), "s3cret") || strings.TrimSpace(string(pw)) != "s3cret" {
		t.Fatalf("password must travel by environment only: args=%q pw=%q", args, pw)
	}
	if err := backupCmd([]string{"-o", out}, &so, &se); err == nil {
		t.Fatal("must not overwrite an existing backup")
	}

	rdir := fakeTool(t, "pg_restore")
	if err := restoreCmd([]string{out}, &so, &se); err == nil || !strings.Contains(err.Error(), "-yes") {
		t.Fatalf("restore without -yes: %v", err)
	}
	if err := restoreCmd([]string{"-yes", out}, &so, &se); err != nil {
		t.Fatalf("%v %s", err, se.String())
	}
	rargs, _ := os.ReadFile(filepath.Join(rdir, "pg_restore.args"))
	if !strings.Contains(string(rargs), "--dbname kpivia") || strings.Contains(string(rargs), "s3cret") {
		t.Fatalf("restore args: %q", rargs)
	}
}
