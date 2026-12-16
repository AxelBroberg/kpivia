// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package athena

import (
	"context"
	"encoding/json"
	"errors"
	"io"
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
)

type fake struct {
	mu      sync.Mutex
	start   map[string]any
	auth    string
	token   string
	polls   int
	starts  int
	stopped atomic.Bool
	hang    atomic.Bool
}

func (f *fake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/x-amz-json-1.1")
	body, _ := io.ReadAll(r.Body)
	var in map[string]any
	_ = json.Unmarshal(body, &in)
	f.mu.Lock()
	f.auth = r.Header.Get("Authorization")
	f.token = r.Header.Get("X-Amz-Security-Token")
	f.mu.Unlock()
	if !strings.HasPrefix(f.auth, "AWS4-HMAC-SHA256 Credential=AKIDEXAMPLE/") || !strings.Contains(f.auth, "/eu-north-1/athena/aws4_request") {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"__type":"com.amazon.coral.service#UnrecognizedClientException","message":"bad signature"}`))
		return
	}
	switch r.Header.Get("X-Amz-Target") {
	case "AmazonAthena.StartQueryExecution":
		f.mu.Lock()
		f.start = in
		f.polls = 0
		f.starts++
		f.mu.Unlock()
		_, _ = w.Write([]byte(`{"QueryExecutionId":"q1"}`))
	case "AmazonAthena.StopQueryExecution":
		f.stopped.Store(true)
		_, _ = w.Write([]byte(`{}`))
	case "AmazonAthena.GetQueryExecution":
		f.mu.Lock()
		f.polls++
		n := f.polls
		f.mu.Unlock()
		state := "RUNNING"
		if !f.hang.Load() && n > 1 {
			state = "SUCCEEDED"
		}
		_, _ = w.Write([]byte(`{"QueryExecution":{"Status":{"State":"` + state + `"}}}`))
	case "AmazonAthena.GetQueryResults":
		if in["NextToken"] == nil {
			_, _ = w.Write([]byte(`{"NextToken":"t2","ResultSet":{"ResultSetMetadata":{"ColumnInfo":[
			 {"Name":"id","Type":"bigint"},{"Name":"name","Type":"varchar"},{"Name":"amt","Type":"decimal","Precision":10,"Scale":2},
			 {"Name":"d","Type":"date"},{"Name":"ts","Type":"timestamp"},{"Name":"x","Type":"double"}]},
			 "Rows":[{"Data":[{"VarCharValue":"id"},{"VarCharValue":"name"},{"VarCharValue":"amt"},{"VarCharValue":"d"},{"VarCharValue":"ts"},{"VarCharValue":"x"}]},
			 {"Data":[{"VarCharValue":"1"},{"VarCharValue":"one"},{"VarCharValue":"12.34"},{"VarCharValue":"2024-02-29"},{"VarCharValue":"2024-02-29 12:34:56.789"},{"VarCharValue":"1.5"}]}]}}`))
			return
		}
		_, _ = w.Write([]byte(`{"ResultSet":{"ResultSetMetadata":{"ColumnInfo":[
		 {"Name":"id","Type":"bigint"},{"Name":"name","Type":"varchar"},{"Name":"amt","Type":"decimal","Precision":10,"Scale":2},
		 {"Name":"d","Type":"date"},{"Name":"ts","Type":"timestamp"},{"Name":"x","Type":"double"}]},
		 "Rows":[{"Data":[{"VarCharValue":"2"},{},{},{},{},{"VarCharValue":"NaN"}]}]}}`))
	default:
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"__type":"InvalidRequestException","message":"unknown target"}`))
	}
}

func setup(t *testing.T) (*fake, datasource.Config) {
	t.Helper()
	f := &fake{}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	host, port, _ := net.SplitHostPort(strings.TrimPrefix(srv.URL, "http://"))
	p, _ := net.LookupPort("tcp", port)
	return f, datasource.Config{
		Host: host, Port: p, Database: "sales", Username: "AKIDEXAMPLE", Password: "secret",
		TLS: datasource.TLSConfig{Mode: datasource.TLSDisable},
		Options: map[string]string{
			OptionRegion: "eu-north-1", OptionWorkgroup: "wg", OptionOutput: "s3://bucket/out/",
			OptionCatalog: "AwsDataCatalog", OptionSessionToken: "tok",
		},
	}
}

func open(t *testing.T, cfg datasource.Config) *datasource.Source {
	t.Helper()
	src, err := datasource.Open(t.Context(), New(), cfg, datasource.OpenOptions{Dialer: &net.Dialer{}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = src.Close() })
	return src
}

func TestQueryPagesHeaderAndTypes(t *testing.T) {
	f, cfg := setup(t)
	rs, err := open(t, cfg).Query(t.Context(), datasource.Query{SQL: "SELECT * FROM t WHERE a = ? AND b = ?", Args: []any{int64(3), "it's"}})
	if err != nil {
		t.Fatal(err)
	}
	defer rs.Close()
	rows := 0
	for rs.Next() {
		rec := rs.RecordBatch()
		for i := 0; i < int(rec.NumRows()); i++ {
			rows++
			if rows == 1 {
				if rec.Column(0).(*array.Int64).Value(i) != 1 || rec.Column(1).(*array.String).Value(i) != "one" {
					t.Errorf("row 1 wrong (header row not skipped?)")
				}
				if got := int64(rec.Column(4).(*array.Timestamp).Value(i)); got != 1_709_210_096_789_000 {
					t.Errorf("timestamp = %d", got)
				}
			}
		}
	}
	if err := rs.Err(); err != nil {
		t.Fatal(err)
	}
	if rows != 2 {
		t.Fatalf("rows = %d, want 2", rows)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.start["WorkGroup"] != "wg" || f.start["ClientRequestToken"] == "" {
		t.Errorf("start = %v", f.start)
	}
	if rc := f.start["ResultConfiguration"].(map[string]any); rc["OutputLocation"] != "s3://bucket/out/" {
		t.Errorf("result config = %v", rc)
	}
	qc := f.start["QueryExecutionContext"].(map[string]any)
	if qc["Database"] != "sales" || qc["Catalog"] != "AwsDataCatalog" {
		t.Errorf("context = %v", qc)
	}
	ps := f.start["ExecutionParameters"].([]any)
	if len(ps) != 2 || ps[0] != "3" || ps[1] != "'it''s'" {
		t.Errorf("parameters = %v", ps)
	}
	if strings.Contains(f.start["QueryString"].(string), "it") {
		t.Error("value interpolated into the query text")
	}
	if f.token != "tok" {
		t.Errorf("session token header = %q", f.token)
	}
}

func TestCancelReachesSource(t *testing.T) {
	f, cfg := setup(t)
	f.hang.Store(true)
	ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
	defer cancel()
	if _, err := open(t, cfg).Query(ctx, datasource.Query{SQL: "SELECT 1"}); err == nil {
		t.Fatal("expected an error")
	}
	deadline := time.Now().Add(5 * time.Second)
	for !f.stopped.Load() && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if !f.stopped.Load() {
		t.Fatal("StopQueryExecution was not called")
	}
}

func TestWritesRefusedWithoutCallingAthena(t *testing.T) {
	f, cfg := setup(t)
	src := open(t, cfg)
	for _, q := range []string{"DROP TABLE t", "INSERT INTO t SELECT 1", "CREATE TABLE x AS SELECT 1", "UNLOAD (SELECT 1) TO 's3://x'", "-- c\nDELETE FROM t", "SELECTX 1"} {
		_, err := src.Query(t.Context(), datasource.Query{SQL: q})
		if !errors.Is(err, ErrNotReadOnly) {
			t.Errorf("%q: err = %v", q, err)
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.starts != 0 {
		t.Errorf("Athena received %d statements", f.starts)
	}
}

func TestCheckReadOnly(t *testing.T) {
	for q, want := range map[string]bool{"select 1": true, "/* x */ WITH a AS (SELECT 1) SELECT * FROM a": true, "(SELECT 1)": true, "SHOW TABLES": false, "describe t": false} {
		got, err := checkReadOnly(q)
		if err != nil || got != want {
			t.Errorf("%q: header=%v err=%v", q, got, err)
		}
	}
}

func TestAPIError(t *testing.T) {
	_, cfg := setup(t)
	cfg.Password = "wrong"
	cfg.Username = "BAD"
	src := open(t, cfg)
	_, err := src.Query(t.Context(), datasource.Query{SQL: "SELECT 1"})
	var ae *Error
	if !errors.As(err, &ae) || ae.Type != "UnrecognizedClientException" {
		t.Fatalf("err = %v", err)
	}
}

func TestOpenValidation(t *testing.T) {
	_, good := setup(t)
	for name, mut := range map[string]func(*datasource.Config){
		"no region":  func(c *datasource.Config) { c.Options = map[string]string{} },
		"bad region": func(c *datasource.Config) { c.Options = map[string]string{OptionRegion: "x/y"} },
		"no keys":    func(c *datasource.Config) { c.Username = "" },
		"no secret":  func(c *datasource.Config) { c.Password = "" },
		"bad output": func(c *datasource.Config) { c.Options[OptionOutput] = "http://x" },
	} {
		cfg := good
		cfg.Options = map[string]string{}
		for k, v := range good.Options {
			cfg.Options[k] = v
		}
		mut(&cfg)
		_, err := datasource.Open(t.Context(), New(), cfg, datasource.OpenOptions{Dialer: &net.Dialer{}})
		if !errors.Is(err, datasource.ErrInvalidConfig) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}

func TestInfoSecretsAndDialect(t *testing.T) {
	info := New().Info()
	if info.Dialect != "trino" {
		t.Errorf("dialect = %q", info.Dialect)
	}
	for _, o := range info.Options {
		if o.Key == OptionSessionToken && !o.Secret {
			t.Error("session_token must be secret")
		}
	}
}

func TestColumnType(t *testing.T) {
	for in, want := range map[string]datasource.Type{
		"bigint": datasource.TypeInteger, "decimal(10,2)": datasource.TypeDecimal, "array(varchar)": datasource.TypeJSON,
		"timestamp(3)": datasource.TypeTimestamp, "varchar(10)": datasource.TypeString, "weird": datasource.TypeUnknown,
	} {
		if got := columnType(in); got != want {
			t.Errorf("%s: %v want %v", in, got, want)
		}
	}
}
