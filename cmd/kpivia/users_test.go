// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/AxelBroberg/kpivia/internal/testutil/pgtest"
)

func TestUsersCommandUsage(t *testing.T) {
	for _, args := range [][]string{{"users"}, {"users", "bogus"}, {"users", "reset-mfa"}, {"users", "reset-mfa", "-email", "a@example.test", "x"}} {
		if _, _, code := runCLI(t, args...); code != 1 {
			t.Errorf("%v: exit %d, want 1", args, code)
		}
	}
}

func TestIntegrationUsersResetMFA(t *testing.T) {
	db := pgtest.New(t)
	t.Setenv("KPIVIA_DATABASE_URL", db.URL)
	t.Setenv("KPIVIA_LOG_LEVEL", "error")
	ctx := t.Context()

	person := db.NewUser(t)
	other := db.NewUser(t)
	svcAcct := uuid.Must(uuid.NewV7())
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Pool.Exec(ctx, q, args...); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	exec(`INSERT INTO users (id, kind, email, display_name, status) VALUES ($1, 'service_account', $2, 'Bot', 'active')`, svcAcct, "bot-"+svcAcct.String()+"@example.test")
	seed := func(id uuid.UUID) {
		exec(`INSERT INTO user_totp (user_id, secret, confirmed_at) VALUES ($1, '\x01', now())`, id)
		exec(`INSERT INTO user_passkeys (id, user_id, credential_id, name, credential) VALUES ($1, $2, $3, 'key', '{}')`, uuid.Must(uuid.NewV7()), id, id[:])
		exec(`INSERT INTO user_recovery_codes (id, user_id, code_hash) VALUES ($1, $2, $3)`, uuid.Must(uuid.NewV7()), id, id[:])
		exec(`INSERT INTO sessions (id, token_hash, user_id, auth_method, authenticated_at, last_seen_at, expires_at) VALUES ($1, $2, $3, 'password', now(), now(), now() + interval '1 hour')`, uuid.Must(uuid.NewV7()), id[:], id)
	}
	seed(person)
	seed(other)
	var email string
	if err := db.Pool.QueryRow(ctx, `SELECT email FROM users WHERE id = $1`, person).Scan(&email); err != nil {
		t.Fatal(err)
	}

	out, errOut, code := runCLI(t, "users", "reset-mfa", "-email", strings.ToUpper(email))
	if code != 0 || !strings.Contains(out, "Removed the second factors") {
		t.Fatalf("reset: exit %d\n%s%s", code, out, errOut)
	}
	for _, tbl := range []string{"user_totp", "user_passkeys", "user_recovery_codes", "sessions"} {
		var n, others int
		_ = db.Pool.QueryRow(ctx, `SELECT count(*) FROM `+tbl+` WHERE user_id = $1`, person).Scan(&n)
		_ = db.Pool.QueryRow(ctx, `SELECT count(*) FROM `+tbl+` WHERE user_id = $1`, other).Scan(&others)
		if n != 0 || others != 1 {
			t.Errorf("%s: person has %d rows (want 0), other has %d (want 1)", tbl, n, others)
		}
	}
	var actorType, actorID, details string
	if err := db.Pool.QueryRow(ctx, `SELECT actor_type, actor_id, details FROM audit_events WHERE action = 'auth.mfa.reset' AND target_id = $1`, person.String()).Scan(&actorType, &actorID, &details); err != nil {
		t.Fatalf("audit event: %v", err)
	}
	if actorType != "system" || strings.Contains(details, email) {
		t.Errorf("audit event: actor %q details %q", actorType, details)
	}

	var svcEmail string
	_ = db.Pool.QueryRow(ctx, `SELECT email FROM users WHERE id = $1`, svcAcct).Scan(&svcEmail)
	if _, errOut, code = runCLI(t, "users", "reset-mfa", "-email", svcEmail); code != 1 || !strings.Contains(errOut, "service account") {
		t.Errorf("service account: exit %d %s", code, errOut)
	}
	if _, errOut, code = runCLI(t, "users", "reset-mfa", "-email", "nobody@example.test"); code != 1 || !strings.Contains(errOut, "no user") {
		t.Errorf("unknown: exit %d %s", code, errOut)
	}
	if _, errOut, code = runCLI(t, "users", "reset-mfa", "-email", "not an email"); code != 1 {
		t.Errorf("invalid: exit %d %s", code, errOut)
	}
}
