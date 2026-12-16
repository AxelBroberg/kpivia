// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

//go:build cgo

package extract

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"

	"github.com/apache/arrow-go/v18/arrow"
	"github.com/apache/arrow-go/v18/arrow/array"
	"github.com/duckdb/duckdb-go/v2"

	"github.com/AxelBroberg/kpivia/internal/datasource"
	"github.com/AxelBroberg/kpivia/internal/extract/store"
)

// TableName is the table inside every generation file.
const TableName = "data"

// duckType maps an Arrow type of a source result to the DuckDB column type.
// Source connectors already normalise to a small vocabulary
// (datasource.ArrowType); anything else is stored as text.
func duckType(t arrow.DataType) string {
	switch t.ID() {
	case arrow.BOOL:
		return "BOOLEAN"
	case arrow.INT8, arrow.INT16, arrow.INT32, arrow.INT64, arrow.UINT8, arrow.UINT16, arrow.UINT32, arrow.UINT64:
		return "BIGINT"
	case arrow.FLOAT16, arrow.FLOAT32, arrow.FLOAT64:
		return "DOUBLE"
	case arrow.DECIMAL128:
		d := t.(*arrow.Decimal128Type)
		return fmt.Sprintf("DECIMAL(%d,%d)", d.Precision, d.Scale)
	case arrow.DATE32, arrow.DATE64:
		return "DATE"
	case arrow.TIME32, arrow.TIME64:
		return "TIME"
	case arrow.TIMESTAMP:
		return "TIMESTAMP" // an instant normalised to UTC: stored as the UTC wall clock
	case arrow.BINARY, arrow.LARGE_BINARY:
		return "BLOB"
	}
	return "VARCHAR"
}

// loadOptions control loadStream.
type loadOptions struct {
	// MaxRows fails the load when more rows arrive; 0 is unlimited.
	MaxRows int64
	// RowsPerSecond throttles reading; 0 is unlimited.
	RowsPerSecond int
	// OnBatch is called after every batch with the rows loaded so far; an
	// error aborts the load.
	OnBatch func(rows int64) error
	// Table is the table to fill; default TableName.
	Table string
	// Existing appends to a table that already holds rows instead of
	// creating it.
	Existing bool
}

// ErrTooManyRows means the source produced more rows than the extract allows.
var ErrTooManyRows = errors.New("the source has more rows than the extract's row limit")

// loadStream creates the data table in the staging generation from the
// stream's schema and appends every batch. It returns the row count and the
// column names.
func loadStream(ctx context.Context, db *sql.DB, rs datasource.ResultStream, o loadOptions) (int64, []string, error) {
	schema := rs.Schema()
	if schema == nil || len(schema.Fields()) == 0 {
		return 0, nil, errors.New("the source returned no columns")
	}
	seen := map[string]bool{}
	cols := make([]string, len(schema.Fields()))
	defs := make([]string, len(schema.Fields()))
	for i, f := range schema.Fields() {
		if f.Name == "" || seen[strings.ToLower(f.Name)] {
			return 0, nil, fmt.Errorf("the source returned an empty or duplicate column name %q", f.Name)
		}
		seen[strings.ToLower(f.Name)] = true
		cols[i] = f.Name
		defs[i] = quoteDuck(f.Name) + " " + duckType(f.Type)
	}
	table := o.Table
	if table == "" {
		table = TableName
	}
	conn, err := db.Conn(ctx)
	if err != nil {
		return 0, nil, err
	}
	defer conn.Close()
	if !o.Existing {
		if _, err := conn.ExecContext(ctx, "CREATE TABLE "+store.Alias+".main."+quoteDuck(table)+" ("+strings.Join(defs, ", ")+")"); err != nil {
			return 0, nil, fmt.Errorf("create extract table: %w", err)
		}
	}
	var total int64
	err = conn.Raw(func(dc any) error {
		drv, ok := dc.(driver.Conn)
		if !ok {
			return errors.New("unexpected duckdb connection type")
		}
		app, err := duckdb.NewAppender(drv, store.Alias, "main", table)
		if err != nil {
			return fmt.Errorf("open extract appender: %w", err)
		}
		closed := false
		defer func() {
			if !closed {
				_ = app.Close()
			}
		}()
		throttle := newThrottle(o.RowsPerSecond)
		row := make([]driver.Value, len(cols))
		for rs.Next() {
			rec := rs.RecordBatch()
			n := int(rec.NumRows())
			if o.MaxRows > 0 && total+int64(n) > o.MaxRows {
				return ErrTooManyRows
			}
			for r := 0; r < n; r++ {
				for c := range cols {
					v, err := arrowValue(rec.Column(c), r)
					if err != nil {
						return fmt.Errorf("column %q: %w", cols[c], err)
					}
					row[c] = v
				}
				if err := app.AppendRow(row...); err != nil {
					return fmt.Errorf("append row: %w", err)
				}
			}
			total += int64(n)
			if err := throttle.wait(ctx, n); err != nil {
				return err
			}
			if o.OnBatch != nil {
				if err := o.OnBatch(total); err != nil {
					return err
				}
			}
			if err := ctx.Err(); err != nil {
				return err
			}
		}
		if err := rs.Err(); err != nil {
			return err
		}
		closed = true
		if err := app.Close(); err != nil {
			return fmt.Errorf("flush extract: %w", err)
		}
		return nil
	})
	if err != nil {
		return 0, nil, err
	}
	if rs.Truncated() {
		return 0, nil, errors.New("the source's row limit cut the result short; the extract would be incomplete")
	}
	return total, cols, nil
}

// arrowValue converts one cell to a value the DuckDB appender takes.
func arrowValue(a arrow.Array, i int) (driver.Value, error) {
	if a.IsNull(i) {
		return nil, nil
	}
	switch c := a.(type) {
	case *array.Boolean:
		return c.Value(i), nil
	case *array.Int8:
		return int64(c.Value(i)), nil
	case *array.Int16:
		return int64(c.Value(i)), nil
	case *array.Int32:
		return int64(c.Value(i)), nil
	case *array.Int64:
		return c.Value(i), nil
	case *array.Uint8:
		return int64(c.Value(i)), nil
	case *array.Uint16:
		return int64(c.Value(i)), nil
	case *array.Uint32:
		return int64(c.Value(i)), nil
	case *array.Uint64:
		if c.Value(i) > 1<<63-1 {
			return nil, errors.New("unsigned value does not fit in a signed 64-bit integer")
		}
		return int64(c.Value(i)), nil // #nosec G115 -- checked above
	case *array.Float16:
		return float64(c.Value(i).Float32()), nil
	case *array.Float32:
		return float64(c.Value(i)), nil
	case *array.Float64:
		return c.Value(i), nil
	case *array.Decimal128:
		t := c.DataType().(*arrow.Decimal128Type)
		n := c.Value(i).BigInt()
		return duckdb.Decimal{Width: uint8(t.Precision), Scale: uint8(t.Scale), Value: new(big.Int).Set(n)}, nil // #nosec G115 -- precision <= 38
	case *array.String:
		return c.Value(i), nil
	case *array.LargeString:
		return c.Value(i), nil
	case *array.Binary:
		return append([]byte(nil), c.Value(i)...), nil
	case *array.LargeBinary:
		return append([]byte(nil), c.Value(i)...), nil
	case *array.Date32:
		return c.Value(i).ToTime().UTC(), nil
	case *array.Date64:
		return c.Value(i).ToTime().UTC(), nil
	case *array.Time32:
		return timeOfDay(c.Value(i).ToTime(c.DataType().(*arrow.Time32Type).Unit)), nil
	case *array.Time64:
		return timeOfDay(c.Value(i).ToTime(c.DataType().(*arrow.Time64Type).Unit)), nil
	case *array.Timestamp:
		return c.Value(i).ToTime(c.DataType().(*arrow.TimestampType).Unit).UTC(), nil
	}
	return a.ValueStr(i), nil
}

// timeOfDay places a time of day on the Unix epoch date, as the appender
// expects for TIME columns.
func timeOfDay(t time.Time) time.Time { return t.UTC() }
