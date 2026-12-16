// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package migrations

import (
	"regexp"
	"strings"
	"testing"
)

// TestVersionsAreUnique fails when two migrations share a version: goose
// refuses to run them, and parallel branches pick timestamps independently, so
// the clash only shows once both are on main.
func TestVersionsAreUnique(t *testing.T) {
	entries, err := FS.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	name := regexp.MustCompile(`^(\d+)_[a-z0-9_]+\.sql$`)
	seen := map[string]string{}
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".sql") {
			continue
		}
		m := name.FindStringSubmatch(e.Name())
		if m == nil {
			t.Errorf("%s: migrations are named <version>_name.sql", e.Name())
			continue
		}
		if prev, dup := seen[m[1]]; dup {
			t.Errorf("version %s is used by both %s and %s", m[1], prev, e.Name())
		}
		seen[m[1]] = e.Name()
	}
}
