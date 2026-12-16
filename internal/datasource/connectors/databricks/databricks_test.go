// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package databricks

import (
	"context"
	"encoding/json"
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
)

type fake struct {
	mu        sync.Mutex
	body      map[string]any
	auth      string
	polls     int
	cancelled atomic.Bool
	hang      atomic.Bool
}

func (f *fake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	f.mu.Lock()
	f.auth = r.Header.Get("Authorization")
	f.mu.Unlock()
	if f.auth != "Bearer dapi-secret" {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error_code":"UNAUTHENTICATED","message":"Invalid access token."}`))
		return
	}
	switch {
	case r.Method == http.MethodPost && r.URL.Path == "/api/2.0/sql/statements":
		f.mu.Lock()
		_ = json.NewDecoder(r.Body).Decode(&f.body)
		f.polls = 0
		f.mu.Unlock()
		_, _ = w.Write([]byte(`{"statement_id":"st1","status":{"state":"PENDING"}}`))
	case r.Method == http.MethodPost && r.URL.Path == "/api/2.0/sql/statements/st1/cancel":
		f.cancelled.Store(true)
		_, _ = w.Write([]byte(`{}`))
	case r.Method == http.MethodGet && r.URL.Path == "/api/2.0/sql/statements/st1":
		f.mu.Lock()
		f.polls++
		n := f.polls
		f.mu.Unlock()
		if f.hang.Load() || n == 1 {
			_, _ = w.Write([]byte(`{"statement_id":"st1","status":{"state":"RUNNING"}}`))
			return
		}
		_, _ = w.Write([]byte(`{"statement_id":"st1","status":{"state":"SUCCEEDED"},"manifest":{"total_chunk_count":2,"schema":{"columns":[
		 {"name":"id","type_name":"LONG"},{"name":"name","type_name":"STRING"},{"name":"amt","type_name":"DECIMAL","type_precision":10,"type_scale":2},
		 {"name":"d","type_name":"DATE"},{"name":"ts","type_name":"TIMESTAMP"},{"name":"x","type_name":"DOUBLE"},{"name":"arr","type_name":"ARRAY"}]}},
		 "result":{"chunk_index":0,"next_chunk_index":1,"data_array":[["1","one","12.34","2024-02-29","2024-02-29T12:34:56.789Z","1.5","[1,2]"]]}}`))
	case r.Method == http.MethodGet && r.URL.Path == "/api/2.0/sql/statements/st1/result/chunks/1":
		_, _ = w.Write([]byte(`{"chunk_index":1,"data_array":[["2",null,null,null,null,"NaN",null]]}`))
	default:
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message":"not found"}`))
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
		Host: host, Port: p, Database: "main", Password: "dapi-secret",
		TLS:     datasource.TLSConfig{Mode: datasource.TLSDisable},
		Options: map[string]string{OptionWarehouseID: "wh123", OptionSchema: "sales"},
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

func TestQueryChunksAndTypes(t *testing.T) {
	f, cfg := setup(t)
	rs, err := open(t, cfg).Query(t.Context(), datasource.Query{SQL: "SELECT * FROM t WHERE a = :p1 AND b = :p2", Args: []any{int64(3), "x"}})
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
				if rec.Column(0).(*array.Int64).Value(i) != 1 || rec.Column(1).(*array.String).Value(i) != "one" || rec.Column(6).ValueStr(i) != "[1,2]" {
					t.Errorf("row 1 wrong")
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
		t.Fatalf("rows = %d", rows)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.body["warehouse_id"] != "wh123" || f.body["catalog"] != "main" || f.body["schema"] != "sales" ||
		f.body["disposition"] != "INLINE" || f.body["wait_timeout"] != "0s" {
		t.Errorf("body = %v", f.body)
	}
	ps := f.body["parameters"].([]any)
	p1 := ps[0].(map[string]any)
	p2 := ps[1].(map[string]any)
	if p1["name"] != "p1" || p1["type"] != "BIGINT" || p1["value"] != "3" || p2["name"] != "p2" || p2["type"] != "STRING" || p2["value"] != "x" {
		t.Errorf("parameters = %v", ps)
	}
	if strings.Contains(f.body["statement"].(string), "'x'") {
		t.Error("value interpolated into the statement")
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
	for !f.cancelled.Load() && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if !f.cancelled.Load() {
		t.Fatal("statement was not cancelled at the source")
	}
}

func TestRejectsWritesAndBadToken(t *testing.T) {
	_, cfg := setup(t)
	src := open(t, cfg)
	for _, q := range []string{"INSERT INTO t VALUES (1)", "DROP TABLE t", "CREATE TABLE x (a INT)", "MERGE INTO t USING s ON 1=1 WHEN MATCHED THEN DELETE",
		"COPY INTO t FROM 's3://x'", "VACUUM t", "-- select\nDELETE FROM t", "SELECTX", ""} {
		if _, err := src.Query(t.Context(), datasource.Query{SQL: q}); !errors.Is(err, ErrNotReadOnly) {
			t.Errorf("%q: err = %v", q, err)
		}
	}
	cfg.Password = "wrong"
	err := open(t, cfg).Ping(t.Context())
	var e *Error
	if !errors.As(err, &e) || e.Code != "UNAUTHENTICATED" {
		t.Errorf("bad token: %v", err)
	}
}

func TestOpenValidation(t *testing.T) {
	_, cfg := setup(t)
	for name, mut := range map[string]func(*datasource.Config){
		"no host": func(c *datasource.Config) { c.Host = "" }, "no token": func(c *datasource.Config) { c.Password = "" },
		"no warehouse":  func(c *datasource.Config) { c.Options = map[string]string{} },
		"bad warehouse": func(c *datasource.Config) { c.Options = map[string]string{OptionWarehouseID: "a/b"} },
	} {
		c := cfg
		mut(&c)
		if _, err := New().Open(t.Context(), c, datasource.Env{Dialer: &net.Dialer{}}); !errors.Is(err, datasource.ErrInvalidConfig) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if info := New().Info(); info.Kind != "databricks" || info.Dialect != "databricks" {
		t.Errorf("info = %+v", info)
	}
	for in, want := range map[string]datasource.Type{
		"BIGINT": datasource.TypeInteger, "DECIMAL(10,2)": datasource.TypeDecimal, "ARRAY<STRING>": datasource.TypeJSON,
		"TIMESTAMP_NTZ": datasource.TypeTimestamp, "STRING": datasource.TypeString, "INTERVAL": datasource.TypeUnknown,
	} {
		if got := columnType(in); got != want {
			t.Errorf("columnType(%q) = %q, want %q", in, got, want)
		}
	}
}
