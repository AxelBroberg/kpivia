// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package bigquery_test

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/apache/arrow-go/v18/arrow/array"

	"github.com/AxelBroberg/kpivia/internal/datasource"
	"github.com/AxelBroberg/kpivia/internal/datasource/connectors/bigquery"
)

// fake is a minimal BigQuery REST API plus token endpoint.
type fake struct {
	mu        sync.Mutex
	insert    map[string]any
	jobs      map[string]string // job id -> query
	tokens    atomic.Int32
	cancelled atomic.Bool
	hang      atomic.Bool
	srvURL    string
}

func (f *fake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if r.URL.Path == "/token" {
		_ = r.ParseForm()
		if r.Form.Get("grant_type") != "urn:ietf:params:oauth:grant-type:jwt-bearer" || strings.Count(r.Form.Get("assertion"), ".") != 2 {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"invalid_grant"}`))
			return
		}
		f.tokens.Add(1)
		_, _ = w.Write([]byte(`{"access_token":"tok-1","expires_in":3600}`))
		return
	}
	if r.Header.Get("Authorization") != "Bearer tok-1" {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":{"message":"bad token","errors":[{"reason":"authError"}]}}`))
		return
	}
	base := "/bigquery/v2/projects/proj"
	switch {
	case r.Method == http.MethodPost && r.URL.Path == base+"/jobs":
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		f.mu.Lock()
		f.insert = body
		id := body["jobReference"].(map[string]any)["jobId"].(string)
		f.jobs[id] = body["configuration"].(map[string]any)["query"].(map[string]any)["query"].(string)
		f.mu.Unlock()
		_, _ = w.Write([]byte(`{"jobReference":{"jobId":"` + id + `","location":"EU"}}`))
	case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/cancel"):
		f.cancelled.Store(true)
		_, _ = w.Write([]byte(`{"job":{}}`))
	case r.Method == http.MethodGet && r.URL.Path == base+"/datasets":
		_, _ = w.Write([]byte(`{"datasets":[{"datasetReference":{"datasetId":"sales"}}]}`))
	case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, base+"/queries/"):
		if f.hang.Load() {
			time.Sleep(50 * time.Millisecond)
			_, _ = w.Write([]byte(`{"jobComplete":false}`))
			return
		}
		id := strings.TrimPrefix(r.URL.Path, base+"/queries/")
		f.mu.Lock()
		q := f.jobs[id]
		f.mu.Unlock()
		switch {
		case strings.Contains(q, "INFORMATION_SCHEMA.TABLES"):
			_, _ = w.Write([]byte(`{"jobComplete":true,"schema":{"fields":[{"name":"table_name","type":"STRING"},{"name":"table_type","type":"STRING"}]},
			 "rows":[{"f":[{"v":"orders"},{"v":"BASE TABLE"}]},{"f":[{"v":"v_orders"},{"v":"VIEW"}]}]}`))
		case strings.Contains(q, "INFORMATION_SCHEMA.COLUMNS"):
			_, _ = w.Write([]byte(`{"jobComplete":true,"schema":{"fields":[{"name":"table_name","type":"STRING"},{"name":"ordinal_position","type":"INTEGER"},{"name":"column_name","type":"STRING"},{"name":"data_type","type":"STRING"},{"name":"is_nullable","type":"BOOLEAN"}]},
			 "rows":[{"f":[{"v":"orders"},{"v":"1"},{"v":"id"},{"v":"INT64"},{"v":"false"}]},
			         {"f":[{"v":"orders"},{"v":"2"},{"v":"tags"},{"v":"ARRAY<STRING>"},{"v":"true"}]},
			         {"f":[{"v":"orders"},{"v":"3"},{"v":"amount"},{"v":"NUMERIC(10, 2)"},{"v":"true"}]}]}`))
		case r.URL.Query().Get("pageToken") == "p2":
			_, _ = w.Write([]byte(`{"jobComplete":true,"rows":[{"f":[{"v":"3"},{"v":null},{"v":null},{"v":null},{"v":null},{"v":null}]}]}`))
		default:
			_, _ = w.Write([]byte(`{"jobComplete":true,"pageToken":"p2","jobReference":{"location":"EU"},"schema":{"fields":[
			 {"name":"id","type":"INTEGER","mode":"REQUIRED"},
			 {"name":"name","type":"STRING"},
			 {"name":"ts","type":"TIMESTAMP"},
			 {"name":"d","type":"DATE"},
			 {"name":"tags","type":"STRING","mode":"REPEATED"},
			 {"name":"rec","type":"RECORD","fields":[{"name":"a","type":"INTEGER"},{"name":"b","type":"STRING"}]}]},
			 "rows":[
			  {"f":[{"v":"1"},{"v":"one"},{"v":"1.7E9"},{"v":"2024-02-29"},{"v":[{"v":"x"},{"v":"y"}]},{"v":{"f":[{"v":"7"},{"v":"z"}]}}]},
			  {"f":[{"v":"2"},{"v":null},{"v":"1.700000000123456E9"},{"v":null},{"v":[]},{"v":null}]}]}`))
		}
	default:
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"error":{"message":"not found"}}`))
	}
}

func serviceAccountJSON(t *testing.T, tokenURI string) string {
	t.Helper()
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	der, _ := x509.MarshalPKCS8PrivateKey(k)
	b, _ := json.Marshal(map[string]string{
		"type": "service_account", "client_email": "kpivia@proj.iam.gserviceaccount.com",
		"private_key": string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})),
		"token_uri":   tokenURI,
	})
	return string(b)
}

func setup(t *testing.T) (*fake, datasource.Config) {
	t.Helper()
	f := &fake{jobs: map[string]string{}}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	f.srvURL = srv.URL
	host, port, _ := net.SplitHostPort(strings.TrimPrefix(srv.URL, "http://"))
	p, _ := net.LookupPort("tcp", port)
	return f, datasource.Config{
		Host: host, Port: p, Database: "proj",
		TLS: datasource.TLSConfig{Mode: datasource.TLSDisable},
		Options: map[string]string{
			bigquery.OptionServiceAccount: serviceAccountJSON(t, srv.URL+"/token"),
			bigquery.OptionDataset:        "sales",
			bigquery.OptionLocation:       "EU",
		},
		Limits: datasource.Limits{StatementTimeout: 30 * time.Second},
	}
}

func open(t *testing.T, cfg datasource.Config) *datasource.Source {
	t.Helper()
	src, err := datasource.Open(t.Context(), bigquery.New(), cfg, datasource.OpenOptions{Dialer: &net.Dialer{}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = src.Close() })
	return src
}

func TestQueryPagesAndTypes(t *testing.T) {
	f, cfg := setup(t)
	src := open(t, cfg)
	rs, err := src.Query(t.Context(), datasource.Query{SQL: "SELECT * FROM t WHERE id > ?", Args: []any{int64(0)}})
	if err != nil {
		t.Fatal(err)
	}
	defer rs.Close()
	var ids []int64
	var tags, recs []string
	var firstTS, secondTS int64
	for rs.Next() {
		rec := rs.RecordBatch()
		for i := 0; i < int(rec.NumRows()); i++ {
			id := rec.Column(0).(*array.Int64).Value(i)
			ids = append(ids, id)
			if rec.Column(4).IsNull(i) {
				tags, recs = append(tags, "<null>"), append(recs, "<null>")
				continue
			}
			tags = append(tags, rec.Column(4).(*array.String).Value(i))
			recs = append(recs, rec.Column(5).ValueStr(i))
			ts := rec.Column(2).(*array.Timestamp).Value(i)
			if id == 1 {
				firstTS = int64(ts)
			} else {
				secondTS = int64(ts)
			}
		}
	}
	if err := rs.Err(); err != nil {
		t.Fatal(err)
	}
	if len(ids) != 3 || ids[2] != 3 {
		t.Fatalf("ids = %v", ids)
	}
	if tags[0] != `["x","y"]` || tags[1] != `[]` || tags[2] != "<null>" {
		t.Errorf("tags = %q", tags)
	}
	if !strings.Contains(recs[0], `"a":7`) || !strings.Contains(recs[0], `"b":"z"`) {
		t.Errorf("record = %q", recs[0])
	}
	if firstTS != 1_700_000_000_000_000 || secondTS != 1_700_000_000_123_456 {
		t.Errorf("timestamps = %d, %d", firstTS, secondTS)
	}
	if f.tokens.Load() != 1 {
		t.Errorf("token requests = %d, want 1 (cached)", f.tokens.Load())
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	conf := f.insert["configuration"].(map[string]any)
	q := conf["query"].(map[string]any)
	if q["useLegacySql"] != false || q["maximumBytesBilled"] != "107374182400" || q["parameterMode"] != "POSITIONAL" {
		t.Errorf("query config = %v", q)
	}
	if ds := q["defaultDataset"].(map[string]any); ds["datasetId"] != "sales" || ds["projectId"] != "proj" {
		t.Errorf("defaultDataset = %v", ds)
	}
	if p := q["queryParameters"].([]any)[0].(map[string]any); p["parameterType"].(map[string]any)["type"] != "INT64" {
		t.Errorf("parameter = %v", p)
	}
	if conf["jobTimeoutMs"] != "30000" || f.insert["jobReference"].(map[string]any)["location"] != "EU" {
		t.Errorf("job settings = %v", f.insert)
	}
}

func TestMaxBytesBilledOption(t *testing.T) {
	f, cfg := setup(t)
	cfg.Options[bigquery.OptionMaxBytesBilled] = "5000"
	rs, err := open(t, cfg).Query(t.Context(), datasource.Query{SQL: "SELECT 1"})
	if err != nil {
		t.Fatal(err)
	}
	_ = rs.Close()
	f.mu.Lock()
	got := f.insert["configuration"].(map[string]any)["query"].(map[string]any)["maximumBytesBilled"]
	f.mu.Unlock()
	if got != "5000" {
		t.Errorf("maximumBytesBilled = %v", got)
	}
	cfg.Options[bigquery.OptionMaxBytesBilled] = "0"
	rs, err = open(t, cfg).Query(t.Context(), datasource.Query{SQL: "SELECT 1"})
	if err != nil {
		t.Fatal(err)
	}
	_ = rs.Close()
	f.mu.Lock()
	_, has := f.insert["configuration"].(map[string]any)["query"].(map[string]any)["maximumBytesBilled"]
	f.mu.Unlock()
	if has {
		t.Error("maximumBytesBilled sent although disabled")
	}
}

func TestIntrospect(t *testing.T) {
	_, cfg := setup(t)
	schema, err := open(t, cfg).Introspect(t.Context(), datasource.Scope{})
	if err != nil {
		t.Fatal(err)
	}
	if len(schema.Tables) != 2 {
		t.Fatalf("tables = %+v", schema.Tables)
	}
	o := schema.Tables[0]
	if o.Schema != "sales" || o.Name != "orders" || o.Kind != datasource.KindTable || len(o.Columns) != 3 {
		t.Fatalf("orders = %+v", o)
	}
	if o.Columns[0].Type != datasource.TypeInteger || o.Columns[0].Nullable ||
		o.Columns[1].Type != datasource.TypeJSON || o.Columns[2].Type != datasource.TypeDecimal {
		t.Errorf("columns = %+v", o.Columns)
	}
	if schema.Tables[1].Kind != datasource.KindView {
		t.Errorf("view = %+v", schema.Tables[1])
	}
}

func TestRejectsWrites(t *testing.T) {
	_, cfg := setup(t)
	src := open(t, cfg)
	for _, q := range []string{
		"INSERT INTO t VALUES (1)", "DELETE FROM t WHERE true", "DROP TABLE t", "CREATE TABLE x (a INT64)",
		"MERGE t USING s ON FALSE WHEN NOT MATCHED THEN INSERT ROW", "CALL p()", "BEGIN SELECT 1; END",
		"EXPORT DATA OPTIONS(uri='gs://x') AS SELECT 1", "-- select\nDROP TABLE t", "SELECTX", "",
	} {
		_, err := src.Query(t.Context(), datasource.Query{SQL: q})
		if !errors.Is(err, bigquery.ErrNotReadOnly) {
			t.Errorf("%q: err = %v, want ErrNotReadOnly", q, err)
		}
	}
	for _, q := range []string{"select 1", "WITH a AS (SELECT 1) SELECT * FROM a", "(SELECT 1)", "#standardSQL\nSELECT 1"} {
		rs, err := src.Query(t.Context(), datasource.Query{SQL: q})
		if err != nil {
			t.Errorf("%q: %v", q, err)
			continue
		}
		_ = rs.Close()
	}
}

func TestCancelReachesSource(t *testing.T) {
	f, cfg := setup(t)
	f.hang.Store(true)
	src := open(t, cfg)
	ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
	defer cancel()
	if _, err := src.Query(ctx, datasource.Query{SQL: "SELECT 1"}); err == nil {
		t.Fatal("expected an error")
	}
	deadline := time.Now().Add(5 * time.Second)
	for !f.cancelled.Load() && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if !f.cancelled.Load() {
		t.Fatal("job was not cancelled at the source")
	}
}

func TestOpenValidation(t *testing.T) {
	_, cfg := setup(t)
	clone := func(f func(*datasource.Config)) datasource.Config {
		c := cfg
		c.Options = map[string]string{}
		for k, v := range cfg.Options {
			c.Options[k] = v
		}
		f(&c)
		return c
	}
	good := serviceAccountJSON(t, "https://oauth2.googleapis.com/token")
	bad := map[string]datasource.Config{
		"no project":       clone(func(c *datasource.Config) { c.Database = "" }),
		"bad project":      clone(func(c *datasource.Config) { c.Database = "a/b" }),
		"no key":           clone(func(c *datasource.Config) { delete(c.Options, bigquery.OptionServiceAccount) }),
		"key not json":     clone(func(c *datasource.Config) { c.Options[bigquery.OptionServiceAccount] = "{" }),
		"user credentials": clone(func(c *datasource.Config) { c.Options[bigquery.OptionServiceAccount] = `{"type":"authorized_user"}` }),
		"bad bytes":        clone(func(c *datasource.Config) { c.Options[bigquery.OptionMaxBytesBilled] = "-1" }),
		"token uri foreign": clone(func(c *datasource.Config) {
			c.TLS = datasource.TLSConfig{}
			c.Options[bigquery.OptionServiceAccount] = serviceAccountJSON(t, "https://evil.example/token")
		}),
	}
	for name, c := range bad {
		_, err := bigquery.New().Open(t.Context(), c, datasource.Env{Dialer: &net.Dialer{}})
		if !errors.Is(err, datasource.ErrInvalidConfig) {
			t.Errorf("%s: err = %v, want ErrInvalidConfig", name, err)
		}
	}
	ok := clone(func(c *datasource.Config) {
		c.TLS = datasource.TLSConfig{}
		c.Options[bigquery.OptionServiceAccount] = good
	})
	conn, err := bigquery.New().Open(t.Context(), ok, datasource.Env{Dialer: &net.Dialer{}})
	if err != nil {
		t.Fatalf("valid config: %v", err)
	}
	_ = conn.Close()
	info := bigquery.New().Info()
	if info.Kind != "bigquery" || info.Dialect != "bigquery" {
		t.Errorf("info = %+v", info)
	}
	for _, o := range info.Options {
		if o.Key == bigquery.OptionServiceAccount && !o.Secret {
			t.Error("service account key must be a secret option")
		}
	}
}
