// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package dialect_test

import (
	"testing"

	"github.com/AxelBroberg/kpivia/internal/semantic/dialect"
	"github.com/AxelBroberg/kpivia/internal/semantic/dialecttest"
)

// TestConformance runs the static suite on every dialect; live suites run
// in each dialect's package or in the connector tests.
func TestConformance(t *testing.T) {
	for _, d := range dialect.All() {
		t.Run(d.Name(), func(t *testing.T) { dialecttest.Static(t, d) })
	}
}

func TestByName(t *testing.T) {
	for _, name := range []string{"postgres", "redshift", "snowflake", "bigquery", "databricks", "trino", "oracle", "mysql", "mssql", "sqlite", "clickhouse", "duckdb"} {
		if d, ok := dialect.ByName(name); !ok || d.Name() != name {
			t.Errorf("ByName(%q) = %v, %v", name, d, ok)
		}
	}
	if _, ok := dialect.ByName("db2"); ok {
		t.Error("ByName(db2) succeeded")
	}
}
