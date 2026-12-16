// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package crypto_test

import (
	"fmt"
	"testing"

	"github.com/google/uuid"

	"github.com/AxelBroberg/kpivia/internal/crypto"
	"github.com/AxelBroberg/kpivia/internal/testutil/pgtest"
)

func TestMain(m *testing.M) { pgtest.Main(m) }

func TestRotate(t *testing.T) {
	db := pgtest.New(t)
	ctx := t.Context()
	if _, err := db.Pool.Exec(ctx, `CREATE TABLE secrets (id uuid PRIMARY KEY, value bytea)`); err != nil {
		t.Fatal(err)
	}

	oldEntry, _ := crypto.GenerateKeyEntry("old")
	newEntry, _ := crypto.GenerateKeyEntry("new")
	oldRing, _ := crypto.ParseKeyring(oldEntry)
	oldSvc := crypto.NewService(oldRing)

	const n = 1234 // more than one batch
	ids := make([]uuid.UUID, n)
	for i := range n {
		ids[i] = uuid.Must(uuid.NewV7())
		ct, err := oldSvc.Encrypt(ctx, fmt.Appendf(nil, "secret-%d", i), ids[i][:])
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Pool.Exec(ctx, `INSERT INTO secrets VALUES ($1, $2)`, ids[i], ct); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Pool.Exec(ctx, `INSERT INTO secrets VALUES ($1, NULL)`, uuid.Must(uuid.NewV7())); err != nil {
		t.Fatal(err)
	}

	both, _ := crypto.ParseKeyring(newEntry + "," + oldEntry)
	svc := crypto.NewService(both)
	fields := []crypto.Field{{Table: "secrets", Column: "value", IDColumn: "id"}}

	st, err := crypto.Rotate(ctx, db.Pool, svc, fields, true)
	if err != nil || st[0].Scanned != n || st[0].Rewrapped != n {
		t.Fatalf("dry run: %+v %v", st, err)
	}
	st, err = crypto.Rotate(ctx, db.Pool, svc, fields, false)
	if err != nil || st[0].Rewrapped != n {
		t.Fatalf("rotate: %+v %v", st, err)
	}
	st, err = crypto.Rotate(ctx, db.Pool, svc, fields, false)
	if err != nil || st[0].Scanned != n || st[0].Rewrapped != 0 {
		t.Fatalf("second rotate: %+v %v", st, err)
	}

	// Everything decrypts with the new key alone.
	newOnly, _ := crypto.ParseKeyring(newEntry)
	newSvc := crypto.NewService(newOnly)
	for i, id := range ids {
		var ct []byte
		if err := db.Pool.QueryRow(ctx, `SELECT value FROM secrets WHERE id = $1`, id).Scan(&ct); err != nil {
			t.Fatal(err)
		}
		pt, err := newSvc.Decrypt(ctx, ct, id[:])
		if err != nil || string(pt) != fmt.Sprintf("secret-%d", i) {
			t.Fatalf("row %d: %q %v", i, pt, err)
		}
	}
}
