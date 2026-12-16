// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package trino

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/apache/arrow-go/v18/arrow/array"

	"github.com/AxelBroberg/kpivia/internal/datasource"
	"github.com/AxelBroberg/kpivia/internal/datasource/conformance"
	"github.com/AxelBroberg/kpivia/internal/datasource/conntest"
)

func TestMain(m *testing.M) {
	code := m.Run()
	conntest.Trino.Terminate()
	os.Exit(code)
}

// exec runs a statement with write access, which the connector refuses by
// design, by speaking the protocol directly and following nextUri to the end.
func (c *apiConn) exec(ctx context.Context, stmt string) error {
	req, err := c.newRequest(ctx, "POST", c.cfg.baseURL+"/v1/statement", strings.NewReader(stmt))
	if err != nil {
		return err
	}
	req.Header.Set("X-Trino-Catalog", c.cfg.catalog)
	res, err := c.fetch(req)
	if err != nil {
		return err
	}
	for res.NextURI != "" {
		next, err := c.sameHost(res.NextURI)
		if err != nil {
			return err
		}
		req, err := c.newRequest(ctx, "GET", next, nil)
		if err != nil {
			return err
		}
		if res, err = c.fetch(req); err != nil {
			return err
		}
		time.Sleep(10 * time.Millisecond)
	}
	return nil
}

func TestConformance(t *testing.T) {
	addr := conntest.Trino.Addr(t)
	u, err := url.Parse(addr)
	if err != nil {
		t.Fatal(err)
	}
	port, _ := strconv.Atoi(u.Port())
	cfg := datasource.Config{
		Host: u.Hostname(), Port: port, Database: "memory", Username: "kpivia",
		TLS: datasource.TLSConfig{Mode: datasource.TLSDisable},
	}
	admin := &apiConn{cfg: apiConfig{
		baseURL: "http://" + net.JoinHostPort(u.Hostname(), u.Port()),
		http:    &http.Client{Transport: &http.Transport{DialContext: (&net.Dialer{}).DialContext}, CheckRedirect: noRedirect}, user: "admin", catalog: "memory",
	}}
	schema := fmt.Sprintf("kp_conf_%d", time.Now().UnixNano())
	d := conformance.Dialect{
		Qualifier: "memory." + schema + ".",
		Integer:   "bigint", Float: "double", Decimal: "decimal(10,2)", String: "varchar",
		Boolean: "boolean", Date: "date", Timestamp: "timestamp(3)", True: "true", False: "false",
		DatePrefix: "DATE ", TimestampPrefix: "TIMESTAMP ", NoConstraints: true, InsertBatch: 250,
	}
	if err := admin.exec(t.Context(), "CREATE SCHEMA memory."+schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		for _, tbl := range []string{conformance.TableCustomers, conformance.TableOrders, conformance.TableNumbers, conformance.TableTypes} {
			_ = admin.exec(context.Background(), "DROP TABLE IF EXISTS memory."+schema+"."+tbl)
		}
		_ = admin.exec(context.Background(), "DROP SCHEMA IF EXISTS memory."+schema)
	})
	for _, s := range d.Statements() {
		if err := admin.exec(t.Context(), s); err != nil {
			t.Fatalf("%s: %v", s[:min(len(s), 80)], err)
		}
	}
	watcher, err := datasource.Open(t.Context(), New(), cfg, datasource.OpenOptions{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = watcher.Close() })
	conformance.Run(t, conformance.Harness{
		Connector:   New(),
		Config:      cfg,
		Dialect:     d,
		Placeholder: func(int) string { return "?" },
		// 10^12 rows (sequence() is capped at 10000 entries): runs far
		// longer than the suite waits.
		SleepQuery: "SELECT sum(x * y * z) /* kpivia-conformance-sleep */ FROM (SELECT sequence(1, 10000) AS a) " +
			"CROSS JOIN UNNEST(a) AS t(x) CROSS JOIN UNNEST(a) AS u(y) CROSS JOIN UNNEST(a) AS v(z)",
		Schema: schema,
		RunningQueries: func(ctx context.Context) (int, error) {
			rs, err := watcher.Query(ctx, datasource.Query{SQL: "SELECT count(*) FROM system.runtime.queries " +
				"WHERE state = 'RUNNING' AND query LIKE '%kpivia-conformance-sleep%' AND query NOT LIKE '%system.runtime.queries%'"})
			if err != nil {
				return 0, err
			}
			defer rs.Close()
			n := 0
			for rs.Next() {
				n = int(rs.RecordBatch().Column(0).(*array.Int64).Value(0))
			}
			return n, rs.Err()
		},
	})
}
