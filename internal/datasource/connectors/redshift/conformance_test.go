// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package redshift_test

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	"github.com/AxelBroberg/kpivia/internal/datasource"
	"github.com/AxelBroberg/kpivia/internal/datasource/conformance"
	"github.com/AxelBroberg/kpivia/internal/datasource/connectors/redshift"
)

// EnvURL names the variable holding a writable Redshift URL
// (postgres://user:pass@host:5439/dev?sslmode=require). The suite creates a
// throw-away schema in that database and drops it afterwards. Redshift
// cannot run in CI, so this is the manual verification step; see
// docs/operations/data-sources.md.
const EnvURL = "KPIVIA_TEST_REDSHIFT_URL"

func TestConformance(t *testing.T) {
	raw := os.Getenv(EnvURL)
	if raw == "" {
		t.Skipf("manual test: set %s to a Redshift URL", EnvURL)
	}
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	admin, err := sql.Open("pgx", raw)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = admin.Close() })

	schema := fmt.Sprintf("kp_conf_%d", time.Now().UnixNano())
	d := conformance.Dialect{
		Qualifier: schema + ".",
		Integer:   "bigint", Float: "double precision", Decimal: "numeric(10,2)", String: "varchar(200)",
		Boolean: "boolean", Date: "date", Timestamp: "timestamp", True: "true", False: "false",
		InsertBatch: 200,
	}
	ctx := t.Context()
	if _, err := admin.ExecContext(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = admin.ExecContext(context.Background(), "DROP SCHEMA IF EXISTS "+schema+" CASCADE") })
	for _, s := range d.Statements() {
		if _, err := admin.ExecContext(ctx, s); err != nil {
			t.Fatalf("%s: %v", s[:min(len(s), 80)], err)
		}
	}
	port, _ := strconv.Atoi(u.Port())
	pw, _ := u.User.Password()
	mode := datasource.TLSRequire
	if u.Query().Get("sslmode") == "disable" {
		mode = datasource.TLSDisable
	}
	cfg := datasource.Config{
		Host: u.Hostname(), Port: port, Database: u.Path[1:],
		Username: u.User.Username(), Password: pw,
		TLS: datasource.TLSConfig{Mode: mode},
	}
	conformance.Run(t, conformance.Harness{
		Connector:   redshift.New(),
		Config:      cfg,
		Dialect:     d,
		Placeholder: func(n int) string { return "$" + strconv.Itoa(n) },
		SleepQuery:  "SELECT pg_sleep(30) /* kpivia-conformance-sleep */",
		Schema:      schema,
		SessionEscapes: []string{
			"SET SESSION CHARACTERISTICS AS TRANSACTION READ WRITE",
			"COMMIT",
		},
		RunningQueries: func(ctx context.Context) (int, error) {
			var n int
			err := admin.QueryRowContext(ctx,
				`SELECT count(*) FROM stv_recents WHERE status = 'Running' AND query LIKE '%kpivia-conformance-sleep%' AND query NOT LIKE '%stv_recents%'`).Scan(&n)
			return n, err
		},
	})
}
