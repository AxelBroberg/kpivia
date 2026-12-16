// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

//go:build !cgo

package duckdb

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/AxelBroberg/kpivia/internal/datasource"
)

// Open implements datasource.Connector. DuckDB is linked through cgo; a
// binary built with CGO_ENABLED=0 cannot open DuckDB files.
func (Connector) Open(context.Context, datasource.Config, datasource.Env) (datasource.Conn, error) {
	return nil, fmt.Errorf("%w: this Kpivia binary was built without cgo, which DuckDB needs", datasource.ErrInvalidConfig)
}

// OpenFile is not available without cgo; see Open.
func OpenFile(string, datasource.Config) (datasource.Conn, error) {
	return nil, fmt.Errorf("%w: this Kpivia binary was built without cgo, which DuckDB needs", datasource.ErrInvalidConfig)
}

// QueryDB is not available without cgo; see Open.
func QueryDB(context.Context, *sql.DB, datasource.Query, func() error) (datasource.ResultStream, error) {
	return nil, fmt.Errorf("%w: this Kpivia binary was built without cgo, which DuckDB needs", datasource.ErrInvalidConfig)
}
