// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package datasource_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/AxelBroberg/kpivia/internal/datasource"
)

func TestResolveDataFile(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "ok.db"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(outside, "secret.db"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, "secret.db"), filepath.Join(root, "link.db")); err != nil {
		t.Fatal(err)
	}
	got, err := datasource.ResolveDataFile(root, "ok.db", "Test")
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(got) != "ok.db" {
		t.Fatalf("resolved %q", got)
	}
	for _, name := range []string{"", "../x.db", "/etc/passwd", "link.db", "missing.db"} {
		if _, err := datasource.ResolveDataFile(root, name, "Test"); !errors.Is(err, datasource.ErrInvalidConfig) {
			t.Errorf("%q: err = %v, want ErrInvalidConfig", name, err)
		}
	}
	if _, err := datasource.ResolveDataFile("", "ok.db", "Test"); !errors.Is(err, datasource.ErrInvalidConfig) {
		t.Errorf("no data dir: err = %v", err)
	}
}
