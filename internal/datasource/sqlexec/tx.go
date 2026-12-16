// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package sqlexec

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"

	"github.com/AxelBroberg/kpivia/internal/datasource"
)

// QueryInTx runs q inside its own transaction that is always rolled back
// when the stream closes. With readOnly the transaction is started READ
// ONLY, so the engine rejects writes; without it, any write the statement
// makes is discarded by the rollback. Session changes made with SET inside
// the transaction are reverted too, so a statement cannot weaken the
// session for the next query on the same pooled connection.
func QueryInTx(ctx context.Context, db *sql.DB, q datasource.Query, readOnly bool, opts Options) (datasource.ResultStream, error) {
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: readOnly})
	if err != nil {
		return nil, err
	}
	prev := opts.OnClose
	opts.OnClose = func() error {
		err := tx.Rollback()
		if errors.Is(err, sql.ErrTxDone) {
			// database/sql already rolled back after cancellation.
			err = nil
		}
		if prev != nil {
			err = errors.Join(err, prev())
		}
		return err
	}
	return Query(ctx, tx, q, opts)
}

// Discard closes a dedicated connection without returning it to the pool.
// Use it after a statement on the connection was interrupted, when the
// driver's connection state is uncertain.
func Discard(sc *sql.Conn) error {
	_ = sc.Raw(func(any) error { return driver.ErrBadConn })
	err := sc.Close()
	if errors.Is(err, sql.ErrConnDone) {
		err = nil
	}
	return err
}
