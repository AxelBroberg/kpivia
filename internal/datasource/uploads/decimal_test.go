// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

//go:build cgo

package uploads

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestDecimalCommas(t *testing.T) {
	for _, tc := range []struct {
		name, content string
		types         []string
		first         string
	}{
		{"semicolons", "name;amount\na;1200,50\nb;-0,25\n", []string{"VARCHAR", "DOUBLE"}, "1200.5"},
		{"tabs", "name\tamount\na\t12,5\nb\t3\n", []string{"VARCHAR", "DOUBLE"}, "12.5"},
		{"dots stay", "name;amount\na;1.5\nb;2.25\n", []string{"VARCHAR", "DOUBLE"}, "1.5"},
		{"dots beside commas", "dot;comma\n1.5;2,5\n3.5;4,5\n", []string{"DOUBLE", "VARCHAR"}, "1.5"},
		{"comma separated", "name,amount\na,\"1,234\"\nb,\"2,500\"\n", []string{"VARCHAR", "VARCHAR"}, "a"},
		{"text with commas", "name;note\na;1,2,3\nb;x, y\n", []string{"VARCHAR", "VARCHAR"}, "a"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			st := &Staged{Format: FormatCSV, dir: dir}
			if err := os.Mkdir(st.stagingDir(), 0o700); err != nil {
				t.Fatal(err)
			}
			st.path = filepath.Join(st.stagingDir(), "file.csv")
			path := st.path
			if err := os.WriteFile(path, []byte(tc.content), 0o600); err != nil {
				t.Fatal(err)
			}
			p, err := preview(t.Context(), st, "256MB")
			if err != nil {
				t.Fatal(err)
			}
			var types []string
			for _, c := range p.Columns {
				types = append(types, c.Type)
			}
			if !slices.Equal(types, tc.types) {
				t.Fatalf("types = %v, want %v", types, tc.types)
			}
			got := p.Rows[0][0]
			if tc.types[0] == "VARCHAR" && tc.types[1] == "DOUBLE" {
				got = p.Rows[0][1]
			}
			if got == nil || *got != tc.first {
				t.Fatalf("first value = %v, want %s", got, tc.first)
			}
		})
	}
}
