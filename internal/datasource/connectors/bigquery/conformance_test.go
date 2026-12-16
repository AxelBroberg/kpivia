// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package bigquery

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

// The conformance suite needs a real BigQuery project (the emulators lack
// job cancellation and INFORMATION_SCHEMA), so it is a manual step, see
// docs/operations/data-sources.md. Set:
//
//	KPIVIA_TEST_BIGQUERY_PROJECT           project that runs the test jobs
//	KPIVIA_TEST_BIGQUERY_SERVICE_ACCOUNT   service account key JSON (BigQuery Admin on the project)
//	KPIVIA_TEST_BIGQUERY_LOCATION          optional dataset location, default US
//
// The test creates a dataset and deletes it afterwards.
func TestConformance(t *testing.T) {
	project := os.Getenv("KPIVIA_TEST_BIGQUERY_PROJECT")
	key := os.Getenv("KPIVIA_TEST_BIGQUERY_SERVICE_ACCOUNT")
	location := os.Getenv("KPIVIA_TEST_BIGQUERY_LOCATION")
	if project == "" || key == "" {
		t.Skip("manual test: set KPIVIA_TEST_BIGQUERY_PROJECT and KPIVIA_TEST_BIGQUERY_SERVICE_ACCOUNT")
	}
	if location == "" {
		location = "US"
	}
	sa, rk, err := parseServiceAccount(key, false)
	if err != nil {
		t.Fatal(err)
	}
	hc := &http.Client{Timeout: 5 * time.Minute}
	admin := &apiConn{cfg: apiConfig{
		baseURL: "https://" + defaultHost, tokens: &tokenSource{sa: sa, key: rk, http: hc},
		http: hc, project: project, location: location,
	}}
	// Fixture DDL needs write access, which the connector refuses by
	// design: submit the jobs directly and wait for them.
	exec := func(ctx context.Context, stmt string) error {
		id, err := newJobID()
		if err != nil {
			return err
		}
		path := "/bigquery/v2/projects/" + project + "/jobs"
		body := map[string]any{
			"jobReference":  map[string]string{"projectId": project, "jobId": id, "location": location},
			"configuration": map[string]any{"query": map[string]any{"query": stmt, "useLegacySql": false}},
		}
		if err := admin.do(ctx, http.MethodPost, path, nil, body, nil); err != nil {
			return err
		}
		for {
			res, err := admin.results(ctx, id, location, "")
			if err != nil {
				return err
			}
			if res.JobComplete {
				return nil
			}
		}
	}
	ds := fmt.Sprintf("kp_conf_%d", time.Now().UnixNano())
	qual := "`" + project + "`.`" + ds + "`"
	if err := exec(t.Context(), "CREATE SCHEMA "+qual+" OPTIONS(location='"+location+"')"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = exec(context.Background(), "DROP SCHEMA IF EXISTS "+qual+" CASCADE") })
	d := conformance.Dialect{
		Qualifier: qual + ".",
		Integer:   "INT64", Float: "FLOAT64", Decimal: "NUMERIC(10,2)", String: "STRING",
		Boolean: "BOOL", Date: "DATE", Timestamp: "DATETIME", True: "TRUE", False: "FALSE",
		NoConstraints: true, InsertBatch: 200,
	}
	for _, s := range d.Statements() {
		if err := exec(t.Context(), s); err != nil {
			t.Fatalf("%s: %v", s[:min(len(s), 80)], err)
		}
	}
	conformance.Run(t, conformance.Harness{
		Connector: New(),
		Config: datasource.Config{
			Database: project,
			Options:  map[string]string{OptionServiceAccount: key, OptionLocation: location},
		},
		Dialect:     d,
		Placeholder: func(int) string { return "?" },
		// BigQuery has no sleep function: a deliberately huge cross join.
		SleepQuery: "SELECT SUM(FARM_FINGERPRINT(CONCAT(CAST(a AS STRING), CAST(b AS STRING), CAST(c AS STRING)))) /* kpivia-conformance-sleep */ " +
			"FROM UNNEST(GENERATE_ARRAY(1, 1000000)) a, UNNEST(GENERATE_ARRAY(1, 1000000)) b, UNNEST(GENERATE_ARRAY(1, 1000)) c",
		Schema: ds,
	})
}
