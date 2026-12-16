// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package audit_test

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/AxelBroberg/kpivia/internal/audit"
	"github.com/AxelBroberg/kpivia/internal/platform/database"
	"github.com/AxelBroberg/kpivia/internal/platform/requestid"
	"github.com/AxelBroberg/kpivia/internal/testutil/pgtest"
)

func TestMain(m *testing.M) { pgtest.Main(m) }

func event(i int) audit.Event {
	return audit.Event{
		Actor:   audit.Actor{Type: audit.ActorUser, ID: fmt.Sprintf("user-%d", i%3), Name: "ada@example.com"},
		Action:  "auth.login",
		Target:  audit.Target{Type: "user", ID: fmt.Sprintf("user-%d", i%3)},
		Outcome: audit.Success,
		Details: map[string]any{"n": i, "method": "password"},
	}
}

func record(t *testing.T, s *audit.Store, n int) {
	t.Helper()
	ctx := audit.WithClient(requestid.NewContext(t.Context(), "req"), audit.Client{IP: "192.0.2.1", UserAgent: "test"})
	for i := range n {
		if err := s.Record(ctx, event(i)); err != nil {
			t.Fatal(err)
		}
	}
}

func verify(t *testing.T, pool *pgxpool.Pool) audit.Report {
	t.Helper()
	rep, err := audit.Verify(t.Context(), pool)
	if err != nil {
		t.Fatal(err)
	}
	return rep
}

// tamper runs sql as the superuser with the append-only triggers disabled,
// as an attacker with full database access could.
func tamper(t *testing.T, pool *pgxpool.Pool, sql string) {
	t.Helper()
	err := pgx.BeginFunc(t.Context(), pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(t.Context(), "SET LOCAL session_replication_role = replica"); err != nil {
			return err
		}
		_, err := tx.Exec(t.Context(), sql)
		return err
	})
	if err != nil {
		t.Fatalf("tamper %q: %v", sql, err)
	}
}

func TestIntegrationRecordAndVerify(t *testing.T) {
	t.Parallel()
	db := pgtest.New(t)
	s := audit.NewStore(db.Pool)

	if rep := verify(t, db.Pool); !rep.OK() || rep.Events != 0 {
		t.Fatalf("empty log: %+v", rep)
	}

	// Concurrent appends must still form one gap-free chain.
	var wg sync.WaitGroup
	errs := make(chan error, 40)
	for i := range 40 {
		wg.Go(func() { errs <- s.Record(t.Context(), event(i)) })
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	record(t, s, 5)

	rep := verify(t, db.Pool)
	if !rep.OK() || rep.Events != 45 || rep.HeadSeq != 45 {
		t.Fatalf("report: %+v", rep)
	}

	var (
		reqID, details, ip string
	)
	err := db.Pool.QueryRow(t.Context(), `
		SELECT e.request_id, e.details, p.client_ip
		FROM audit_events e JOIN audit_event_personal p USING (seq)
		WHERE e.seq = 45`).Scan(&reqID, &details, &ip)
	if err != nil {
		t.Fatal(err)
	}
	if reqID != "req" || ip != "192.0.2.1" || details != `{"method":"password","n":4}` {
		t.Errorf("stored request_id=%q details=%q ip=%q", reqID, details, ip)
	}
}

func TestIntegrationRejectsInvalidEvent(t *testing.T) {
	t.Parallel()
	db := pgtest.New(t)
	err := audit.NewStore(db.Pool).Record(t.Context(), audit.Event{Action: "nope"})
	if !errors.Is(err, audit.ErrInvalidEvent) {
		t.Fatalf("Record = %v", err)
	}
}

func TestIntegrationRecordTxRollsBack(t *testing.T) {
	t.Parallel()
	db := pgtest.New(t)
	s := audit.NewStore(db.Pool)
	record(t, s, 2)

	boom := errors.New("boom")
	err := pgx.BeginFunc(t.Context(), db.Pool, func(tx pgx.Tx) error {
		if err := s.RecordTx(t.Context(), tx, event(9)); err != nil {
			return err
		}
		return boom
	})
	if !errors.Is(err, boom) {
		t.Fatal(err)
	}
	record(t, s, 1)
	if rep := verify(t, db.Pool); !rep.OK() || rep.Events != 3 {
		t.Fatalf("report: %+v", rep)
	}
}

func TestIntegrationAppendOnly(t *testing.T) {
	t.Parallel()
	db := pgtest.New(t)
	record(t, audit.NewStore(db.Pool), 3)

	for _, sql := range []string{
		"UPDATE audit_events SET outcome = 'denied' WHERE seq = 2",
		"DELETE FROM audit_events WHERE seq = 3",
		"TRUNCATE audit_events CASCADE",
		"UPDATE audit_event_personal SET client_ip = '203.0.113.1'",
		"TRUNCATE audit_event_personal",
		"DELETE FROM audit_chain_head",
	} {
		_, err := db.Pool.Exec(context.Background(), sql)
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != "42501" || !strings.Contains(pgErr.Message, "append-only") {
			t.Errorf("%s: err = %v, want append-only rejection", sql, err)
		}
	}
	if rep := verify(t, db.Pool); !rep.OK() || rep.Events != 3 {
		t.Fatalf("report: %+v", rep)
	}
}

func TestIntegrationVerifyDetectsTampering(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		sql  string
		want string
	}{
		{"edited outcome", "UPDATE audit_events SET outcome = 'denied' WHERE seq = 3", "seq 3: hash mismatch"},
		{"edited details", `UPDATE audit_events SET details = '{"method":"sso","n":1}' WHERE seq = 2`, "seq 2: hash mismatch"},
		{"edited timestamp", "UPDATE audit_events SET occurred_at = occurred_at - interval '1 day' WHERE seq = 4", "seq 4: hash mismatch"},
		{"deleted event", "DELETE FROM audit_event_personal WHERE seq = 2; DELETE FROM audit_events WHERE seq = 2", "seq 3: expected sequence number 2"},
		{"deleted tail", "DELETE FROM audit_event_personal WHERE seq = 5; DELETE FROM audit_events WHERE seq = 5", "seq 5: chain head"},
		{"edited personal data", "UPDATE audit_event_personal SET client_ip = '203.0.113.7' WHERE seq = 1", "seq 1: personal data does not match"},
		{"altered head", "UPDATE audit_chain_head SET hash = '\\x" + strings.Repeat("ab", 32) + "'", "seq 5: chain head"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			db := pgtest.New(t)
			record(t, audit.NewStore(db.Pool), 5)
			tamper(t, db.Pool, tt.sql)
			rep := verify(t, db.Pool)
			if rep.OK() {
				t.Fatal("tampering not detected")
			}
			if got := rep.Problems[0].String(); !strings.Contains(got, tt.want) {
				t.Errorf("first problem %q, want %q", got, tt.want)
			}
		})
	}
}

func TestIntegrationPseudonymise(t *testing.T) {
	t.Parallel()
	db := pgtest.New(t)
	record(t, audit.NewStore(db.Pool), 3)
	// Deleting personal data is allowed and keeps the chain valid.
	if _, err := db.Pool.Exec(t.Context(), "DELETE FROM audit_event_personal WHERE seq IN (1, 2)"); err != nil {
		t.Fatal(err)
	}
	rep := verify(t, db.Pool)
	if !rep.OK() || rep.Pseudonymised != 2 {
		t.Fatalf("report: %+v", rep)
	}
}

func TestIntegrationNoPersonalData(t *testing.T) {
	t.Parallel()
	db := pgtest.New(t)
	s := audit.NewStore(db.Pool)
	e := audit.Event{Actor: audit.Actor{Type: audit.ActorSystem}, Action: "retention.run", Outcome: audit.Success}
	if err := s.Record(t.Context(), e); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := db.Pool.QueryRow(t.Context(), "SELECT count(*) FROM audit_event_personal").Scan(&n); err != nil || n != 0 {
		t.Fatalf("personal rows = %d, %v", n, err)
	}
	if rep := verify(t, db.Pool); !rep.OK() || rep.Pseudonymised != 0 {
		t.Fatalf("report: %+v", rep)
	}
}

// TestIntegrationAppRolePrivileges checks that the migration strips the
// application role of UPDATE and DELETE on audit events even when default
// privileges grant them (docs/operations/database.md).
func TestIntegrationAppRolePrivileges(t *testing.T) {
	t.Parallel()
	db := pgtest.NewEmpty(t)
	ctx := t.Context()
	role := "audit_app_" + db.Name
	for _, sql := range []string{
		"CREATE ROLE " + role + " NOLOGIN",
		"ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT SELECT, INSERT, UPDATE, DELETE, TRUNCATE ON TABLES TO " + role,
	} {
		if _, err := db.Pool.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		_, _ = db.Pool.Exec(context.Background(), "DROP OWNED BY "+role)
		_, _ = db.Pool.Exec(context.Background(), "DROP ROLE "+role)
	})
	migrate(t, db)

	check := func(table, priv string, want bool) {
		t.Helper()
		var got bool
		if err := db.Pool.QueryRow(ctx, "SELECT has_table_privilege($1, $2, $3)", role, table, priv).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Errorf("%s on %s = %v, want %v", priv, table, got, want)
		}
	}
	check("audit_events", "SELECT", true)
	check("audit_events", "INSERT", true)
	check("audit_events", "UPDATE", false)
	check("audit_events", "DELETE", false)
	check("audit_events", "TRUNCATE", false)
	check("audit_event_personal", "DELETE", true)
	check("audit_event_personal", "TRUNCATE", false)
	check("audit_chain_head", "UPDATE", true)
	check("audit_chain_head", "TRUNCATE", false)
}

// migrate applies all migrations to an empty test database.
func migrate(t *testing.T, db *pgtest.DB) {
	t.Helper()
	cc, err := database.MigrationConnConfig(db.Config())
	if err != nil {
		t.Fatal(err)
	}
	m, err := database.NewMigrator(cc, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = m.Close() }()
	if _, err := m.Up(t.Context()); err != nil {
		t.Fatal(err)
	}
}
