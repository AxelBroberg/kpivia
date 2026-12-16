// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

//go:build !cgo

package extract

import (
	"context"
	"database/sql"
	"errors"

	"github.com/AxelBroberg/kpivia/internal/datasource"
	"github.com/AxelBroberg/kpivia/internal/extract/store"
)

// TableName is the table inside every generation file.
const TableName = "data"

// ErrTooManyRows means the source produced more rows than the extract allows.
var ErrTooManyRows = errors.New("the source has more rows than the extract's row limit")

type loadOptions struct {
	MaxRows       int64
	RowsPerSecond int
	OnBatch       func(rows int64) error
	Table         string
	Existing      bool
}

func loadStream(context.Context, *sql.DB, datasource.ResultStream, loadOptions) (int64, []string, error) {
	return 0, nil, store.ErrUnavailable
}
