// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/AxelBroberg/kpivia/internal/audit"
	"github.com/AxelBroberg/kpivia/internal/testutil/pgtest"
)

func TestMain(m *testing.M) { pgtest.Main(m) }

func TestRun(t *testing.T) {
	tests := []struct {
		args        []string
		code        int
		out, errOut string
	}{
		{nil, 2, "", "Usage:"},
		{[]string{"help"}, 0, "Commands:", ""},
		{[]string{"version"}, 0, "kpivia dev", ""},
		{[]string{"bogus"}, 2, "", `unknown command "bogus"`},
		{[]string{"serve", "extra"}, 1, "", "unexpected arguments"},
		{[]string{"migrate"}, 1, "", "expected one of up, down or status"},
		{[]string{"migrate", "sideways"}, 1, "", `unknown action "sideways"`},
		{[]string{"audit"}, 1, "", "expected subcommand verify or export"},
		{[]string{"audit", "export", "-after", "5", "-to", "2"}, 1, "", "-to must be greater"},
		{[]string{"audit", "verify", "extra"}, 1, "", "unexpected arguments"},
		{[]string{"keys"}, 1, "", "expected generate or rotate"},
		{[]string{"keys", "spin"}, 1, "", `unknown action "spin"`},
		{[]string{"keys", "generate", "-id", "k1"}, 0, "k1:", ""},
		{[]string{"keys", "generate", "-id", "bad id"}, 1, "", "may only contain"},
		{[]string{"validate"}, 1, "Usage: kpivia validate", "expected at least one file"},
		{[]string{"validate", "../../internal/semantic/testdata/shop"}, 0, "ok: 2 models valid (0 warnings)", ""},
		{[]string{"validate", "-json", "../../internal/semantic/testdata/shop"}, 0, `"valid": true`, ""},
		{[]string{"validate", "testdata/invalid.yaml"}, 1, `testdata/invalid.yaml:7: error: models[0].dimensions[0].type: unknown type "strng" (did you mean "string"?)`, "1 errors, 0 warnings"},
		{[]string{"validate", "no/such/dir"}, 1, "no such file", ""},
		{[]string{"import-dbt", "../../internal/semantic/dbt/testdata/legacy"}, 1, "", "a data source is required"},
		{[]string{"import-dbt", "-data-source", "dw"}, 1, "", "expected one project directory"},
		{[]string{"import-dbt", "-data-source", "dw", "../../internal/semantic/dbt/testdata/legacy"}, 0, "data_source: dw", "imported 3 models; 3 items skipped"},
		{[]string{"import-dbt", "-data-source", "dw", "-strict", "../../internal/semantic/dbt/testdata/legacy"}, 1, "", "3 items skipped, 0 warnings"},
		{[]string{"import-dbt", "-data-source", "dw", "-schema", "analytics", "../../internal/semantic/dbt/testdata/manifest.json"}, 0, "schema: analytics", "imported 2 models; 0 items skipped"},
	}
	for _, tt := range tests {
		t.Run(strings.Join(tt.args, " "), func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := run(tt.args, &stdout, &stderr); code != tt.code {
				t.Errorf("exit code = %d, want %d (stderr %q)", code, tt.code, stderr.String())
			}
			if !strings.Contains(stdout.String(), tt.out) {
				t.Errorf("stdout %q lacks %q", stdout.String(), tt.out)
			}
			if !strings.Contains(stderr.String(), tt.errOut) {
				t.Errorf("stderr %q lacks %q", stderr.String(), tt.errOut)
			}
		})
	}
}

func TestImportDBTWritesFiles(t *testing.T) {
	dir := t.TempDir()
	var stdout, stderr bytes.Buffer
	if code := run([]string{"import-dbt", "-data-source", "dw", "-out", dir, "../../internal/semantic/dbt/testdata/current"}, &stdout, &stderr); code != 0 {
		t.Fatalf("exit code %d: %s", code, stderr.String())
	}
	if stdout.Len() != 0 {
		t.Errorf("stdout = %q, want nothing with -out", stdout.String())
	}
	// The written files are a valid content-as-code project.
	stdout.Reset()
	if code := run([]string{"validate", dir}, &stdout, &stderr); code != 0 {
		t.Fatalf("validate: exit code %d: %s", code, stdout.String())
	}
	if !strings.Contains(stdout.String(), "ok: 2 models valid") {
		t.Errorf("validate output %q", stdout.String())
	}
}

func TestVersionJSON(t *testing.T) {
	var stdout bytes.Buffer
	if code := run([]string{"version", "-json"}, &stdout, &bytes.Buffer{}); code != 0 {
		t.Fatalf("exit code %d", code)
	}
	var v map[string]string
	if err := json.Unmarshal(stdout.Bytes(), &v); err != nil {
		t.Fatal(err)
	}
	if v["version"] == "" || v["goVersion"] == "" {
		t.Errorf("got %v", v)
	}
}

func TestServeInvalidConfig(t *testing.T) {
	t.Setenv("KPIVIA_LOG_LEVEL", "loud")
	var stderr bytes.Buffer
	if code := run([]string{"serve"}, &bytes.Buffer{}, &stderr); code != 1 {
		t.Fatalf("exit code %d", code)
	}
	if !strings.Contains(stderr.String(), "KPIVIA_LOG_LEVEL") {
		t.Errorf("stderr %q", stderr.String())
	}
}

func TestServeRequiresDatabaseURL(t *testing.T) {
	t.Setenv("KPIVIA_DATABASE_URL", "")
	var stderr bytes.Buffer
	if code := run([]string{"serve"}, &bytes.Buffer{}, &stderr); code != 1 {
		t.Fatalf("exit code %d", code)
	}
	if !strings.Contains(stderr.String(), "KPIVIA_DATABASE_URL is not set") {
		t.Errorf("stderr %q", stderr.String())
	}
}

func TestServeUnreachableDatabaseFailsFast(t *testing.T) {
	t.Setenv("KPIVIA_DATABASE_URL", "postgres://kpivia:s3cret@127.0.0.1:1/kpivia?sslmode=disable")
	t.Setenv("KPIVIA_DATABASE_STARTUP_TIMEOUT", "0s")
	t.Setenv("KPIVIA_ENCRYPTION_KEYS", testKey(t))
	t.Setenv("KPIVIA_LOG_LEVEL", "error")
	var stderr bytes.Buffer
	if code := run([]string{"serve"}, &bytes.Buffer{}, &stderr); code != 1 {
		t.Fatalf("exit code %d", code)
	}
	if !strings.Contains(stderr.String(), "unreachable") || strings.Contains(stderr.String(), "s3cret") {
		t.Errorf("stderr %q", stderr.String())
	}
}

func TestIntegrationMigrateCommand(t *testing.T) {
	db := pgtest.NewEmpty(t)
	t.Setenv("KPIVIA_DATABASE_URL", "")
	t.Setenv("KPIVIA_DATABASE_MIGRATE_URL", db.URL)
	t.Setenv("KPIVIA_LOG_LEVEL", "error")

	steps := []struct {
		action string
		want   string
	}{
		{"status", "pending"},
		{"up", "up 00001 00001_bootstrap.sql"},
		{"up", "no migrations to apply"},
		{"status", "applied"},
		{"down", "down"},
		{"status", "pending"},
	}
	for _, s := range steps {
		var stdout, stderr bytes.Buffer
		if code := run([]string{"migrate", s.action}, &stdout, &stderr); code != 0 {
			t.Fatalf("migrate %s: exit %d: %s", s.action, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), s.want) {
			t.Errorf("migrate %s: stdout %q lacks %q", s.action, stdout.String(), s.want)
		}
	}
}

func TestIntegrationAuditVerifyCommand(t *testing.T) {
	db := pgtest.New(t)
	t.Setenv("KPIVIA_DATABASE_URL", db.URL)
	t.Setenv("KPIVIA_LOG_LEVEL", "error")
	rec := audit.NewStore(db.Pool)
	for range 3 {
		if err := rec.Record(t.Context(), audit.Event{
			Actor: audit.Actor{Type: audit.ActorSystem}, Action: "test.event", Outcome: audit.Success,
		}); err != nil {
			t.Fatal(err)
		}
	}

	var stdout, stderr bytes.Buffer
	if code := run([]string{"audit", "verify"}, &stdout, &stderr); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "audit log: OK") || !strings.Contains(stdout.String(), "events: 3") {
		t.Errorf("stdout %q", stdout.String())
	}

	stdout.Reset()
	if code := run([]string{"audit", "export", "-after", "1"}, &stdout, &stderr); code != 0 {
		t.Fatalf("export: exit %d: %s", code, stderr.String())
	}
	if lines := strings.Split(strings.TrimSpace(stdout.String()), "\n"); len(lines) != 2 || !strings.Contains(lines[0], `"seq":2`) {
		t.Errorf("export output %q", stdout.String())
	}

	// Tamper with an event, bypassing the append-only triggers.
	if _, err := db.Pool.Exec(t.Context(), `
		BEGIN;
		SET LOCAL session_replication_role = replica;
		UPDATE audit_events SET outcome = 'failure' WHERE seq = 2;
		COMMIT;`); err != nil {
		t.Fatal(err)
	}
	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"audit", "verify", "-json"}, &stdout, &stderr); code != 1 {
		t.Fatalf("exit %d, want 1", code)
	}
	var rep struct {
		OK           bool `json:"ok"`
		ProblemCount int  `json:"problemCount"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &rep); err != nil {
		t.Fatalf("%v: %s", err, stdout.String())
	}
	if rep.OK || rep.ProblemCount == 0 || !strings.Contains(stderr.String(), "integrity check failed") {
		t.Errorf("report %+v, stderr %q", rep, stderr.String())
	}
}

func testKey(t *testing.T) string {
	t.Helper()
	var stdout bytes.Buffer
	if code := run([]string{"keys", "generate", "-id", "test"}, &stdout, &bytes.Buffer{}); code != 0 {
		t.Fatalf("keys generate: exit %d", code)
	}
	return strings.TrimSpace(stdout.String())
}

func TestServeRequiresEncryptionKeys(t *testing.T) {
	t.Setenv("KPIVIA_DATABASE_URL", "postgres://kpivia@127.0.0.1:1/kpivia?sslmode=disable")
	t.Setenv("KPIVIA_ENCRYPTION_KEYS", "")
	t.Setenv("KPIVIA_ENCRYPTION_KEYS_FILE", "")
	var stderr bytes.Buffer
	if code := run([]string{"serve"}, &bytes.Buffer{}, &stderr); code != 1 {
		t.Fatalf("exit code %d", code)
	}
	if !strings.Contains(stderr.String(), "no encryption keys configured") {
		t.Errorf("stderr %q", stderr.String())
	}
}

func TestIntegrationKeysRotate(t *testing.T) {
	db := pgtest.New(t)
	t.Setenv("KPIVIA_DATABASE_URL", db.URL)
	t.Setenv("KPIVIA_ENCRYPTION_KEYS", testKey(t))
	t.Setenv("KPIVIA_LOG_LEVEL", "error")
	for _, args := range [][]string{{"keys", "rotate", "-dry-run"}, {"keys", "rotate"}} {
		var stdout, stderr bytes.Buffer
		if code := run(args, &stdout, &stderr); code != 0 {
			t.Fatalf("%v: exit %d: %s", args, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), `"test"`) {
			t.Errorf("%v: stdout %q", args, stdout.String())
		}
	}
	var n int
	if err := db.Pool.QueryRow(t.Context(), `SELECT count(*) FROM audit_events WHERE action = 'crypto.keys.rotate'`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("audit events: %d %v", n, err)
	}
}
