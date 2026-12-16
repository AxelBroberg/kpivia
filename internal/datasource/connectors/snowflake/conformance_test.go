// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package snowflake

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/AxelBroberg/kpivia/internal/datasource"
	"github.com/AxelBroberg/kpivia/internal/datasource/conformance"
)

// The conformance suite needs a real Snowflake account, so it is a manual
// step (see docs/operations/data-sources.md). Set:
//
//	KPIVIA_TEST_SNOWFLAKE_ACCOUNT      account identifier
//	KPIVIA_TEST_SNOWFLAKE_USER         user that may create schemas
//	KPIVIA_TEST_SNOWFLAKE_PRIVATE_KEY  unencrypted PKCS#8 PEM of that user
//	KPIVIA_TEST_SNOWFLAKE_WAREHOUSE    warehouse
//	KPIVIA_TEST_SNOWFLAKE_DATABASE     database; the test creates and drops a schema in it
func TestConformance(t *testing.T) {
	get := func(k string) string { return os.Getenv("KPIVIA_TEST_SNOWFLAKE_" + k) }
	account, user, key, wh, dbName := get("ACCOUNT"), get("USER"), get("PRIVATE_KEY"), get("WAREHOUSE"), get("DATABASE")
	if account == "" || user == "" || key == "" || wh == "" || dbName == "" {
		t.Skip("manual test: set KPIVIA_TEST_SNOWFLAKE_{ACCOUNT,USER,PRIVATE_KEY,WAREHOUSE,DATABASE}")
	}
	cfg := datasource.Config{
		Database: dbName, Username: user,
		Options: map[string]string{OptionAccount: account, OptionWarehouse: wh, OptionPrivateKey: key},
	}
	// Fixture DDL needs a writable connection, which the connector refuses
	// by design: talk to the API directly.
	rk, err := parsePrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	admin := &apiConn{cfg: apiConfig{
		baseURL: "https://" + account + ".snowflakecomputing.com",
		auth:    keyAuth{key: rk, account: account, user: user},
		http:    &http.Client{Timeout: 5 * time.Minute}, database: dbName, warehouse: wh,
	}}
	exec := func(ctx context.Context, stmt string) error {
		_, _, err := admin.do(ctx, http.MethodPost, "/api/v2/statements", nil, statementRequest{
			Statement: stmt, Database: dbName, Warehouse: wh,
		})
		return err
	}
	schema := fmt.Sprintf("KP_CONF_%d", time.Now().UnixNano())
	d := conformance.Dialect{
		Qualifier: quoteIdent(schema) + ".",
		Integer:   "NUMBER(18,0)", Float: "DOUBLE", Decimal: "NUMBER(10,2)", String: "VARCHAR(200)",
		Boolean: "BOOLEAN", Date: "DATE", Timestamp: "TIMESTAMP_NTZ(3)", True: "TRUE", False: "FALSE",
	}
	if err := exec(t.Context(), "CREATE SCHEMA "+quoteIdent(schema)); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = exec(context.Background(), "DROP SCHEMA IF EXISTS "+quoteIdent(schema)+" CASCADE") })
	for _, s := range d.Statements() {
		if err := exec(t.Context(), s); err != nil {
			t.Fatalf("%s: %v", s[:min(len(s), 80)], err)
		}
	}
	conformance.Run(t, conformance.Harness{
		Connector:   New(),
		Config:      cfg,
		Dialect:     d,
		Placeholder: func(int) string { return "?" },
		SleepQuery:  "SELECT SYSTEM$WAIT(30) /* kpivia-conformance-sleep */",
		Schema:      schema,
		SessionEscapes: []string{
			"ALTER SESSION SET READONLY = FALSE",
			"COMMIT",
		},
	})
}
