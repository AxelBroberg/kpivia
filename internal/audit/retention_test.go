// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package audit_test

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/AxelBroberg/kpivia/internal/audit"
	"github.com/AxelBroberg/kpivia/internal/testutil/pgtest"
)

func recordAt(t *testing.T, s *audit.Store, ages ...time.Duration) {
	t.Helper()
	ctx := audit.WithClient(t.Context(), audit.Client{IP: "192.0.2.1", UserAgent: "test"})
	for i, age := range ages {
		e := event(i)
		e.OccurredAt = time.Now().Add(-age)
		if err := s.Record(ctx, e); err != nil {
			t.Fatal(err)
		}
	}
}

const day = 24 * time.Hour

func TestIntegrationRetention(t *testing.T) {
	t.Parallel()
	db := pgtest.New(t)
	store := audit.NewStore(db.Pool)
	// Events 1-3 are old; event 4 is recent but event 5 is old again: only
	// the prefix 1-3 may go, or the chain would have a gap.
	recordAt(t, store, 400*day, 300*day, 200*day, 1*day, 500*day, 0)

	m := audit.NewMaintainer(db.Pool, store, audit.RetentionPolicy{PseudonymiseAfter: 100 * day, DeleteAfter: 250 * day}, slog.New(slog.DiscardHandler))
	pseud, deleted, err := m.RunOnce(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if pseud != 4 || deleted != 2 {
		t.Errorf("pseudonymised %d (want 4), deleted %d (want 2)", pseud, deleted)
	}
	rep := verifyOK(t, db)
	// 6 recorded - 2 pruned + audit.pseudonymise + audit.prune events.
	if rep.PrunedThrough != 2 || rep.Events != 6 {
		t.Errorf("report %+v", rep)
	}
	// Idempotent.
	if p, d, err := m.RunOnce(t.Context()); err != nil || p != 0 || d != 0 {
		t.Errorf("second run: %d %d %v", p, d, err)
	}
	// Further pruning continues from the checkpoint.
	m2 := audit.NewMaintainer(db.Pool, store, audit.RetentionPolicy{DeleteAfter: 150 * day}, slog.New(slog.DiscardHandler))
	if _, d, err := m2.RunOnce(t.Context()); err != nil || d != 1 {
		t.Fatalf("second prune: %d %v", d, err)
	}
	if rep := verifyOK(t, db); rep.PrunedThrough != 3 {
		t.Errorf("after second prune %+v", rep)
	}
}

func verifyOK(t *testing.T, db *pgtest.DB) audit.Report {
	t.Helper()
	rep, err := audit.Verify(t.Context(), db.Pool)
	if err != nil {
		t.Fatal(err)
	}
	if !rep.OK() {
		t.Fatalf("chain broken: %v", rep.Problems)
	}
	return rep
}

func TestIntegrationPruneLimits(t *testing.T) {
	t.Parallel()
	db := pgtest.New(t)
	recordAt(t, audit.NewStore(db.Pool), 400*day)

	_, err := db.Pool.Exec(t.Context(), "SELECT audit_prune(now() - interval '10 days')")
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || !strings.Contains(pgErr.Message, "at least 30 days") {
		t.Errorf("young cutoff: %v", err)
	}
	m := audit.NewMaintainer(db.Pool, audit.Nop{}, audit.RetentionPolicy{DeleteAfter: day}, slog.New(slog.DiscardHandler))
	if _, _, err := m.RunOnce(t.Context()); err == nil {
		t.Error("short retention accepted")
	}
	// Pruning everything leaves an empty, still verifiable chain.
	if _, err := db.Pool.Exec(t.Context(), "SELECT audit_prune(now() - interval '31 days')"); err != nil {
		t.Fatal(err)
	}
	if rep := verifyOK(t, db); rep.Events != 0 || rep.PrunedThrough != 1 {
		t.Errorf("report %+v", rep)
	}
	// Deleting a pruned-chain checkpoint is refused.
	if _, err := db.Pool.Exec(t.Context(), "DELETE FROM audit_checkpoints"); err == nil {
		t.Error("checkpoint deleted")
	}
	// Direct deletes stay forbidden outside audit_prune.
	recordAt(t, audit.NewStore(db.Pool), 0)
	if _, err := db.Pool.Exec(t.Context(), "DELETE FROM audit_events"); err == nil {
		t.Error("direct delete allowed")
	}
}

func TestIntegrationVerifyDetectsPrefixDeletionWithoutCheckpoint(t *testing.T) {
	t.Parallel()
	db := pgtest.New(t)
	recordAt(t, audit.NewStore(db.Pool), 0, 0, 0)
	tamper(t, db.Pool, "DELETE FROM audit_event_personal WHERE seq = 1; DELETE FROM audit_events WHERE seq = 1")
	rep, err := audit.Verify(t.Context(), db.Pool)
	if err != nil || rep.OK() {
		t.Fatalf("prefix deletion not detected: %+v %v", rep, err)
	}
}

// TestIntegrationAppRoleCanPruneOnlyViaFunction checks the application
// role: it may call audit_prune but cannot delete events itself, even by
// setting the flag audit_prune uses.
func TestIntegrationAppRoleCanPruneOnlyViaFunction(t *testing.T) {
	t.Parallel()
	db := pgtest.NewEmpty(t)
	ctx := t.Context()
	role := "audit_ret_" + db.Name
	for _, sql := range []string{
		"CREATE ROLE " + role + " NOLOGIN",
		"ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO " + role,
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
	recordAt(t, audit.NewStore(db.Pool), 400*day, 0)

	asApp := func(sql string) error {
		return pgx.BeginFunc(ctx, db.Pool, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, "SET LOCAL ROLE "+role); err != nil {
				return err
			}
			_, err := tx.Exec(ctx, sql)
			return err
		})
	}
	if err := asApp("SET LOCAL kpivia.audit_prune = 'on'; DELETE FROM audit_events WHERE seq = 2"); err == nil {
		t.Error("app role deleted an event directly")
	}
	if err := asApp("INSERT INTO audit_checkpoints (seq, hash, occurred_at) VALUES (99, '\\x" + strings.Repeat("00", 32) + "', now())"); err == nil {
		t.Error("app role forged a checkpoint")
	}
	if err := asApp("SELECT audit_prune(now() - interval '100 days')"); err != nil {
		t.Errorf("app role cannot prune: %v", err)
	}
	if rep := verifyOK(t, db); rep.PrunedThrough != 1 {
		t.Errorf("report %+v", rep)
	}
}
