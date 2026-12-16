// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package crypto

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Field names a database column that holds ciphertexts produced by Service.
// Modules that store encrypted values export their Fields, and the
// composition root (internal/app) lists them all for `kpivia keys rotate`.
type Field struct {
	// Table and Column hold the bytea ciphertext; NULLs are skipped.
	Table, Column string
	// IDColumn is the table's uuid primary key, used to page through rows.
	IDColumn string
}

func (f Field) String() string { return f.Table + "." + f.Column }

// RotateStats reports the work done for one Field.
type RotateStats struct {
	Field     Field
	Scanned   int
	Rewrapped int
}

// rotateBatch is the number of rows read per round trip.
const rotateBatch = 500

// Rotate re-wraps every ciphertext in fields whose data key is not wrapped
// by the active KEK. It is idempotent and resumable: values already under
// the active key are left alone, so it can be re-run after an interruption.
// With dryRun it only counts. Each batch commits separately, so readers
// never wait on a long transaction.
func Rotate(ctx context.Context, pool *pgxpool.Pool, svc *Service, fields []Field, dryRun bool) ([]RotateStats, error) {
	stats := make([]RotateStats, 0, len(fields))
	for _, f := range fields {
		st, err := rotateField(ctx, pool, svc, f, dryRun)
		stats = append(stats, st)
		if err != nil {
			return stats, fmt.Errorf("rotate %s: %w", f, err)
		}
	}
	return stats, nil
}

func rotateField(ctx context.Context, pool *pgxpool.Pool, svc *Service, f Field, dryRun bool) (RotateStats, error) {
	st := RotateStats{Field: f}
	tbl := pgx.Identifier{f.Table}.Sanitize()
	col := pgx.Identifier{f.Column}.Sanitize()
	idc := pgx.Identifier{f.IDColumn}.Sanitize()
	// The identifiers come from code, never from input, and are quoted.
	selectFirst := fmt.Sprintf("SELECT %s::text, %s FROM %s WHERE %s IS NOT NULL ORDER BY %s LIMIT %d", idc, col, tbl, col, idc, rotateBatch)
	selectNext := fmt.Sprintf("SELECT %s::text, %s FROM %s WHERE %s IS NOT NULL AND %s > $1::uuid ORDER BY %s LIMIT %d",
		idc, col, tbl, col, idc, idc, rotateBatch)
	// Compare-and-swap: only replace the value we read, so a concurrent
	// update by the application is never overwritten.
	update := fmt.Sprintf("UPDATE %s SET %s = $1 WHERE %s = $2::uuid AND %s = $3", tbl, col, idc, col)

	last := ""
	for {
		var rows pgx.Rows
		var err error
		if last == "" {
			rows, err = pool.Query(ctx, selectFirst)
		} else {
			rows, err = pool.Query(ctx, selectNext, last)
		}
		if err != nil {
			return st, err
		}
		type row struct {
			id string
			ct []byte
		}
		batch, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (row, error) {
			var x row
			err := r.Scan(&x.id, &x.ct)
			return x, err
		})
		if err != nil {
			return st, err
		}
		if len(batch) == 0 {
			return st, nil
		}
		b := &pgx.Batch{}
		for _, r := range batch {
			st.Scanned++
			out, changed, err := svc.Rewrap(ctx, r.ct)
			if err != nil {
				return st, fmt.Errorf("row %s: %w", r.id, err)
			}
			if !changed {
				continue
			}
			st.Rewrapped++
			if !dryRun {
				b.Queue(update, out, r.id, r.ct)
			}
		}
		if b.Len() > 0 {
			if err := pool.SendBatch(ctx, b).Close(); err != nil {
				return st, err
			}
		}
		last = batch[len(batch)-1].id
	}
}
