// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Package dialect looks up semantic.Dialect implementations by name. The
// names match datasource.Info.Dialect.
package dialect

import (
	"slices"

	"github.com/AxelBroberg/kpivia/internal/semantic"
	"github.com/AxelBroberg/kpivia/internal/semantic/dialect/bigquery"
	"github.com/AxelBroberg/kpivia/internal/semantic/dialect/clickhouse"
	"github.com/AxelBroberg/kpivia/internal/semantic/dialect/databricks"
	"github.com/AxelBroberg/kpivia/internal/semantic/dialect/duckdb"
	"github.com/AxelBroberg/kpivia/internal/semantic/dialect/mssql"
	"github.com/AxelBroberg/kpivia/internal/semantic/dialect/mysql"
	"github.com/AxelBroberg/kpivia/internal/semantic/dialect/oracle"
	"github.com/AxelBroberg/kpivia/internal/semantic/dialect/postgres"
	"github.com/AxelBroberg/kpivia/internal/semantic/dialect/redshift"
	"github.com/AxelBroberg/kpivia/internal/semantic/dialect/snowflake"
	"github.com/AxelBroberg/kpivia/internal/semantic/dialect/sqlite"
	"github.com/AxelBroberg/kpivia/internal/semantic/dialect/trino"
)

var all = []semantic.Dialect{
	postgres.New(),
	bigquery.New(),
	databricks.New(),
	redshift.New(),
	snowflake.New(),
	trino.New(),
	oracle.New(),
	mysql.New(),
	mssql.New(),
	sqlite.New(),
	clickhouse.New(),
	duckdb.New(),
}

// ByName returns the dialect with the given name ("postgres", "redshift",
// "snowflake", "bigquery", "databricks", "trino", "oracle", "mysql", "mssql",
// "sqlite", "clickhouse" or "duckdb").
func ByName(name string) (semantic.Dialect, bool) {
	i := slices.IndexFunc(all, func(d semantic.Dialect) bool { return d.Name() == name })
	if i < 0 {
		return nil, false
	}
	return all[i], true
}

// All returns every dialect.
func All() []semantic.Dialect { return slices.Clone(all) }
