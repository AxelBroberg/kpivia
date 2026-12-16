// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package trino

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/apache/arrow-go/v18/arrow/array"

	"github.com/AxelBroberg/kpivia/internal/datasource"
)

// fake is a minimal Trino coordinator: the statement is queued, then
// returns columns with the first page, then a second page, then ends.
type fake struct {
	t         *testing.T
	headers   http.Header
	body      string
	deleted   atomic.Int32
	advertise string // nextUri host the server pretends to have
	hang      atomic.Bool
}

func (f *fake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	next := func(id string) string { return f.advertise + "/v1/statement/executing/q1/" + id }
	switch {
	case r.Method == http.MethodPost && r.URL.Path == "/v1/statement":
		b, _ := io.ReadAll(r.Body)
		f.body, f.headers = string(b), r.Header.Clone()
		_, _ = w.Write([]byte(`{"id":"q1","nextUri":"` + next("1") + `"}`))
	case r.Method == http.MethodDelete:
		f.deleted.Add(1)
		w.WriteHeader(http.StatusNoContent)
	case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/1"):
		if f.hang.Load() {
			_, _ = w.Write([]byte(`{"id":"q1","nextUri":"` + next("1") + `"}`))
			return
		}
		_, _ = w.Write([]byte(`{"id":"q1","nextUri":"` + next("2") + `","columns":[
		 {"name":"id","type":"bigint"},{"name":"name","type":"varchar(10)"},{"name":"amt","type":"decimal(10,2)"},
		 {"name":"d","type":"date"},{"name":"ts","type":"timestamp(3)"},{"name":"tstz","type":"timestamp(3) with time zone"},
		 {"name":"x","type":"double"},{"name":"b","type":"varbinary"},{"name":"arr","type":"array(integer)"}],
		 "data":[[1,"one","12.34","2024-02-29","2024-02-29 12:34:56.789","2024-02-29 12:34:56.789 Europe/Stockholm",1.5,"aGk=",[1,2]]]}`))
	case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/2"):
		_, _ = w.Write([]byte(`{"id":"q1","nextUri":"` + next("3") + `","data":[[2,null,null,null,null,null,"NaN",null,null]]}`))
	case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/3"):
		_, _ = w.Write([]byte(`{"id":"q1"}`))
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func setup(t *testing.T) (*fake, datasource.Config) {
	t.Helper()
	f := &fake{t: t}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	// The coordinator advertises an unreachable internal host; Kpivia must
	// keep talking to the configured one.
	f.advertise = "http://coordinator.internal:8080"
	host, port, _ := net.SplitHostPort(strings.TrimPrefix(srv.URL, "http://"))
	p, _ := net.LookupPort("tcp", port)
	return f, datasource.Config{
		Host: host, Port: p, Database: "hive", Username: "kpivia",
		TLS:     datasource.TLSConfig{Mode: datasource.TLSDisable},
		Options: map[string]string{OptionSchema: "sales"},
		Limits:  datasource.Limits{StatementTimeout: 45 * time.Second},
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

func TestQueryTypesAndPaging(t *testing.T) {
	f, cfg := setup(t)
	rs, err := open(t, cfg).Query(t.Context(), datasource.Query{SQL: "SELECT * FROM t WHERE a = ? AND b = ?", Args: []any{int64(7), "o'brien"}})
	if err != nil {
		t.Fatal(err)
	}
	defer rs.Close()
	var ids []int64
	rows := 0
	for rs.Next() {
		rec := rs.RecordBatch()
		for i := 0; i < int(rec.NumRows()); i++ {
			rows++
			ids = append(ids, rec.Column(0).(*array.Int64).Value(i))
			if i == 0 && rows == 1 {
				if rec.Column(1).(*array.String).Value(0) != "one" || rec.Column(8).ValueStr(0) != "[1,2]" {
					t.Errorf("row 1: %q %q", rec.Column(1).ValueStr(0), rec.Column(8).ValueStr(0))
				}
				if got := int64(rec.Column(5).(*array.Timestamp).Value(0)); got != 1_709_206_496_789_000 {
					t.Errorf("timestamp with time zone = %d", got) // 2024-02-29 11:34:56.789 UTC
				}
				if got := rec.Column(7).(*array.Binary).Value(0); string(got) != "hi" {
					t.Errorf("varbinary = %q", got)
				}
			}
		}
	}
	if err := rs.Err(); err != nil {
		t.Fatal(err)
	}
	if rows != 2 || ids[1] != 2 {
		t.Fatalf("rows %d ids %v", rows, ids)
	}
	h := f.headers
	if h.Get("X-Trino-User") != "kpivia" || h.Get("X-Trino-Catalog") != "hive" || h.Get("X-Trino-Schema") != "sales" ||
		h.Get("X-Trino-Source") != "kpivia" || h.Get("X-Trino-Session") != "query_max_run_time=45s" || h.Get("Authorization") != "" {
		t.Errorf("headers = %v", h)
	}
	if f.body != "EXECUTE kpivia USING 7, 'o''brien'" {
		t.Errorf("body = %q", f.body)
	}
	ps, _ := url.QueryUnescape(strings.TrimPrefix(h.Get("X-Trino-Prepared-Statement"), "kpivia="))
	if ps != "SELECT * FROM t WHERE a = ? AND b = ?" || strings.Contains(h.Get("X-Trino-Prepared-Statement"), "+") {
		t.Errorf("prepared statement = %q", h.Get("X-Trino-Prepared-Statement"))
	}
}

func TestEarlyCloseDeletesQuery(t *testing.T) {
	f, cfg := setup(t)
	rs, err := open(t, cfg).Query(t.Context(), datasource.Query{SQL: "SELECT * FROM t", MaxRows: 1})
	if err != nil {
		t.Fatal(err)
	}
	for rs.Next() {
	}
	_ = rs.Close()
	deadline := time.Now().Add(3 * time.Second)
	for f.deleted.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if f.deleted.Load() == 0 {
		t.Fatal("the query was not deleted on the coordinator")
	}
}

func TestCancelDeletesQuery(t *testing.T) {
	f, cfg := setup(t)
	f.hang.Store(true)
	ctx, cancel := contextTimeout(t, 300*time.Millisecond)
	defer cancel()
	if _, err := open(t, cfg).Query(ctx, datasource.Query{SQL: "SELECT 1"}); err == nil {
		t.Fatal("expected an error")
	}
	deadline := time.Now().Add(3 * time.Second)
	for f.deleted.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if f.deleted.Load() == 0 {
		t.Fatal("the query was not deleted on the coordinator")
	}
}

func TestRejectsWrites(t *testing.T) {
	_, cfg := setup(t)
	src := open(t, cfg)
	for _, q := range []string{
		"INSERT INTO t VALUES (1)", "DELETE FROM t", "DROP TABLE t", "CREATE TABLE x (a int)", "CALL system.runtime.kill_query('x')",
		"EXPLAIN ANALYZE INSERT INTO t VALUES (1)", //nolint:misspell // Trino keyword
		"EXPLAIN INSERT INTO t VALUES (1)", "SET SESSION a = 1", "USE x.y",
		"-- select\nDROP TABLE t", "SELECTX", "",
	} {
		if _, err := src.Query(t.Context(), datasource.Query{SQL: q}); !errors.Is(err, ErrNotReadOnly) {
			t.Errorf("%q: err = %v, want ErrNotReadOnly", q, err)
		}
	}
	for _, q := range []string{"select 1", "WITH a AS (SELECT 1) SELECT * FROM a", "(SELECT 1)", "SHOW TABLES", "DESCRIBE t", "EXPLAIN SELECT 1", "VALUES 1"} {
		rs, err := src.Query(t.Context(), datasource.Query{SQL: q})
		if err != nil {
			t.Errorf("%q: %v", q, err)
			continue
		}
		_ = rs.Close()
	}
}

func TestLiterals(t *testing.T) {
	tm := time.Date(2024, 2, 29, 12, 34, 56, 789_000_000, time.UTC)
	cases := map[string]any{
		"NULL": nil, "42": int64(42), "DOUBLE '1.5'": 1.5, "true": true,
		"'a''b'": "a'b", "X'6869'": []byte("hi"), "TIMESTAMP '2024-02-29 12:34:56.789000 UTC'": tm,
		"'; DROP TABLE t; --'": "; DROP TABLE t; --",
	}
	for want, v := range cases {
		if got, err := literal(v); err != nil || got != want {
			t.Errorf("literal(%v) = %q, %v; want %q", v, got, err, want)
		}
	}
	if _, err := literal(struct{}{}); err == nil {
		t.Error("unsupported type accepted")
	}
}

func TestCredentials(t *testing.T) {
	f, cfg := setup(t)
	cfg.TLS = datasource.TLSConfig{}
	cfg.Password = "secret"
	if _, err := New().Open(t.Context(), cfg, datasource.Env{Dialer: &net.Dialer{}}); err != nil {
		t.Fatalf("password over TLS: %v", err)
	}
	cfg.TLS = datasource.TLSConfig{Mode: datasource.TLSDisable}
	if _, err := New().Open(t.Context(), cfg, datasource.Env{Dialer: &net.Dialer{}}); !errors.Is(err, datasource.ErrInvalidConfig) {
		t.Errorf("password without TLS: %v", err)
	}
	cfg.Password = ""
	cfg.Options[OptionAccessToken] = "tok"
	if _, err := New().Open(t.Context(), cfg, datasource.Env{Dialer: &net.Dialer{}}); !errors.Is(err, datasource.ErrInvalidConfig) {
		t.Errorf("token without TLS: %v", err)
	}
	_ = f
}

func TestAuthHeaders(t *testing.T) {
	c := &apiConn{cfg: apiConfig{user: "u", password: "p"}}
	req, _ := c.newRequest(t.Context(), "GET", "http://x/v1/info", nil)
	want := "Basic " + base64.StdEncoding.EncodeToString([]byte("u:p"))
	if req.Header.Get("Authorization") != want {
		t.Errorf("basic auth = %q", req.Header.Get("Authorization"))
	}
	c.cfg.token = "jwt"
	req, _ = c.newRequest(t.Context(), "GET", "http://x/v1/info", nil)
	if req.Header.Get("Authorization") != "Bearer jwt" {
		t.Errorf("bearer = %q", req.Header.Get("Authorization"))
	}
}

func TestOpenValidation(t *testing.T) {
	_, cfg := setup(t)
	for name, mut := range map[string]func(*datasource.Config){
		"no host": func(c *datasource.Config) { c.Host = "" }, "no user": func(c *datasource.Config) { c.Username = "" },
		"no catalog": func(c *datasource.Config) { c.Database = "" },
	} {
		c := cfg
		mut(&c)
		if _, err := New().Open(t.Context(), c, datasource.Env{Dialer: &net.Dialer{}}); !errors.Is(err, datasource.ErrInvalidConfig) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if info := New().Info(); info.Kind != "trino" || info.Dialect != "trino" {
		t.Errorf("info = %+v", info)
	}
}

func TestColumnTypeAndNextURI(t *testing.T) {
	c := &apiConn{cfg: apiConfig{baseURL: "https://trino.example:8443"}}
	got, err := c.sameHost("http://10.0.0.5:8080/v1/statement/executing/q/1?x=y")
	if err != nil || got != "https://trino.example:8443/v1/statement/executing/q/1?x=y" {
		t.Errorf("sameHost = %q, %v", got, err)
	}
	if _, err := c.sameHost("http://evil.example/admin"); err == nil {
		t.Error("nextUri outside /v1/ accepted")
	}
	for in, want := range map[string]datasource.Type{
		"bigint": datasource.TypeInteger, "varchar(20)": datasource.TypeString, "decimal(10,2)": datasource.TypeDecimal,
		"timestamp(3) with time zone": datasource.TypeTimestamp, "array(varchar)": datasource.TypeJSON, "hyperloglog": datasource.TypeUnknown,
	} {
		if got := columnType(in); got != want {
			t.Errorf("columnType(%q) = %q, want %q", in, got, want)
		}
	}
	_ = json.Valid
}

func TestTimeLimitIsErrTimeout(t *testing.T) {
	err := error(&Error{Name: "EXCEEDED_TIME_LIMIT", Message: "Query exceeded maximum time limit"})
	if !errors.Is(err, datasource.ErrTimeout) {
		t.Fatal("EXCEEDED_TIME_LIMIT must match ErrTimeout")
	}
	if errors.Is(&Error{Name: "SYNTAX_ERROR"}, datasource.ErrTimeout) {
		t.Fatal("other errors must not match")
	}
}
