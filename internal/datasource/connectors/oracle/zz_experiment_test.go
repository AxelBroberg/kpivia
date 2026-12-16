package oracle_test

import (
	"database/sql"
	"testing"

	"github.com/AxelBroberg/kpivia/internal/datasource/conntest"
)

// Temporary experiment: which AT TIME ZONE spellings does Oracle parse?
func TestZZExperiment(t *testing.T) {
	db, err := sql.Open("oracle", dsn(conntest.OracleUser, server.Addr(t)))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	_, _ = db.ExecContext(t.Context(), `ALTER SESSION SET TIME_ZONE = 'UTC' NLS_TIMESTAMP_TZ_FORMAT = 'YYYY-MM-DD HH24:MI:SS.FF TZH:TZM' NLS_TIMESTAMP_FORMAT = 'YYYY-MM-DD HH24:MI:SS.FF'`)
	const ts = "2024-07-01 12:00:00+00:00"
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`SELECT CAST(:1 AS TIMESTAMP WITH TIME ZONE) FROM dual`, []any{ts}},
		{`SELECT CAST(:1 AS TIMESTAMP WITH TIME ZONE) AT TIME ZONE 'Europe/Stockholm' FROM dual`, []any{ts}},
		{`SELECT CAST(TO_TIMESTAMP_TZ(:1) AT TIME ZONE 'Europe/Stockholm' AS TIMESTAMP) FROM dual`, []any{ts}},
		{`SELECT CAST(TO_TIMESTAMP_TZ(:1) AT TIME ZONE :2 AS TIMESTAMP) FROM dual`, []any{ts, "Europe/Stockholm"}},
		{`SELECT CAST(TO_TIMESTAMP_TZ(:1) AT TIME ZONE TO_CHAR(:2) AS TIMESTAMP) FROM dual`, []any{ts, "Europe/Stockholm"}},
		{`SELECT CAST(CAST(:1 AS TIMESTAMP WITH TIME ZONE) AT TIME ZONE 'Europe/Stockholm' AS TIMESTAMP) FROM dual`, []any{ts}},
		{`SELECT CAST(FROM_TZ(CAST(:1 AS TIMESTAMP), 'UTC') AT TIME ZONE :2 AS TIMESTAMP) FROM dual`, []any{"2024-01-01 12:00:00", "America/New_York"}},
		{`SELECT CAST(FROM_TZ(TO_TIMESTAMP(:1), 'UTC') AT TIME ZONE :2 AS TIMESTAMP) FROM dual`, []any{"2024-01-01 12:00:00", "America/New_York"}},
		{`SELECT CAST(TIMESTAMP '2024-07-01 12:00:00 +00:00' AT TIME ZONE :1 AS TIMESTAMP) FROM dual`, []any{"Europe/Stockholm"}},
		{`SELECT CAST(TIMESTAMP '2024-07-01 12:00:00 +00:00' AT TIME ZONE 'Europe/Stockholm' AS TIMESTAMP) FROM dual`, nil},
	} {
		var v any
		if err := db.QueryRowContext(t.Context(), q.sql, q.args...).Scan(&v); err != nil {
			t.Errorf("EXPERIMENT FAIL %s => %v", q.sql, err)
			continue
		}
		t.Errorf("EXPERIMENT OK   %s => %v", q.sql, v)
	}
}
