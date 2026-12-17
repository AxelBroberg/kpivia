// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package pgtest

import "testing"

func TestMirrorImage(t *testing.T) {
	t.Setenv(ImageMirrorEnvVar, "mirror.example")
	for in, want := range map[string]string{
		"postgres:18":                      "mirror.example/library/postgres:18",
		"trinodb/trino:484":                "mirror.example/trinodb/trino:484",
		"mcr.microsoft.com/mssql/server:1": "mcr.microsoft.com/mssql/server:1",
		"localhost/x:1":                    "localhost/x:1",
	} {
		if got := MirrorImage(in); got != want {
			t.Errorf("MirrorImage(%q) = %q, want %q", in, got, want)
		}
	}
	t.Setenv(ImageMirrorEnvVar, "")
	if got := MirrorImage("postgres:18"); got != "postgres:18" {
		t.Errorf("without mirror: %q", got)
	}
}
