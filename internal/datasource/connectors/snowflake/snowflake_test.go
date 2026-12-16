// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package snowflake_test

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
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

	"github.com/apache/arrow-go/v18/arrow"
	"github.com/apache/arrow-go/v18/arrow/array"

	"github.com/AxelBroberg/kpivia/internal/datasource"
	"github.com/AxelBroberg/kpivia/internal/datasource/connectors/snowflake"
)

func testKey(t *testing.T) (*rsa.PrivateKey, string) {
	t.Helper()
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(k)
	if err != nil {
		t.Fatal(err)
	}
	return k, string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))
}

// fake is a minimal Snowflake SQL API: a statement answers 202 on the first
// poll, then returns two partitions.
type fake struct {
	t         *testing.T
	pub       *rsa.PublicKey
	mu        sync.Mutex
	statement map[string]any
	polls     int
	cancelled atomic.Bool
	hang      atomic.Bool
}

func (f *fake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !f.authorised(r) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"code":"390144","message":"JWT token is invalid.","sqlState":"08004"}`))
		return
	}
	w.Header().Set("Content-Type", "application/json")
	switch {
	case r.Method == http.MethodPost && r.URL.Path == "/api/v2/statements":
		f.mu.Lock()
		defer f.mu.Unlock()
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		f.statement = body
		f.polls = 0
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write([]byte(`{"code":"333334","message":"Asynchronous execution in progress.","statementHandle":"h1"}`))
	case r.Method == http.MethodPost && r.URL.Path == "/api/v2/statements/h1/cancel":
		f.cancelled.Store(true)
		_, _ = w.Write([]byte(`{"code":"000604","message":"cancelled","statementHandle":"h1"}`))
	case r.Method == http.MethodGet && r.URL.Path == "/api/v2/statements/h1":
		if f.hang.Load() {
			w.WriteHeader(http.StatusAccepted)
			_, _ = w.Write([]byte(`{"statementHandle":"h1"}`))
			return
		}
		f.mu.Lock()
		f.polls++
		n := f.polls
		f.mu.Unlock()
		if n == 1 {
			w.WriteHeader(http.StatusAccepted)
			_, _ = w.Write([]byte(`{"statementHandle":"h1"}`))
			return
		}
		if r.URL.Query().Get("partition") == "1" {
			_, _ = w.Write([]byte(`{"data":[["3","three",null,"19000","1700000000.500000000","1.50"]]}`))
			return
		}
		_, _ = w.Write([]byte(`{"statementHandle":"h1","resultSetMetaData":{"numRows":3,"partitionInfo":[{"rowCount":2},{"rowCount":1}],"rowType":[
		 {"name":"ID","type":"fixed","nullable":false,"precision":18,"scale":0},
		 {"name":"NAME","type":"text","nullable":true},
		 {"name":"X","type":"real","nullable":true},
		 {"name":"D","type":"date","nullable":true},
		 {"name":"TS","type":"timestamp_ntz","nullable":true,"scale":9},
		 {"name":"AMT","type":"fixed","nullable":true,"precision":10,"scale":2}]},
		 "data":[["1","one","0.5","18000","-1.500000000","12.34"],["2",null,"NaN",null,null,null]]}`))
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func (f *fake) authorised(r *http.Request) bool {
	tt := r.Header.Get("X-Snowflake-Authorization-Token-Type")
	tok := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	if tt == "PROGRAMMATIC_ACCESS_TOKEN" {
		return tok == "pat-secret"
	}
	parts := strings.Split(tok, ".")
	if tt != "KEYPAIR_JWT" || len(parts) != 3 {
		return false
	}
	claims, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return false
	}
	var c struct {
		Iss, Sub string
		Exp, Iat int64
	}
	if json.Unmarshal(claims, &c) != nil {
		return false
	}
	der, _ := x509.MarshalPKIXPublicKey(f.pub)
	if c.Sub != "MYORG-ACCT.KPIVIA_USER" || !strings.HasPrefix(c.Iss, "MYORG-ACCT.KPIVIA_USER.SHA256:") || len(der) == 0 {
		return false
	}
	return c.Exp-c.Iat <= 3600 && time.Now().Unix()-c.Iat < 60
}

func setup(t *testing.T) (*fake, datasource.Config, string) {
	t.Helper()
	k, pemText := testKey(t)
	f := &fake{t: t, pub: &k.PublicKey}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	host, port, _ := net.SplitHostPort(strings.TrimPrefix(srv.URL, "http://"))
	p, _ := net.LookupPort("tcp", port)
	return f, datasource.Config{
		Host: host, Port: p, Database: "ANALYTICS", Username: "kpivia_user",
		TLS: datasource.TLSConfig{Mode: datasource.TLSDisable},
		Options: map[string]string{
			snowflake.OptionAccount: "myorg-acct", snowflake.OptionWarehouse: "WH",
			snowflake.OptionRole: "READER", snowflake.OptionPrivateKey: pemText,
		},
		Limits: datasource.Limits{StatementTimeout: 30 * time.Second},
	}, pemText
}

func open(t *testing.T, cfg datasource.Config) *datasource.Source {
	t.Helper()
	src, err := datasource.Open(t.Context(), snowflake.New(), cfg, datasource.OpenOptions{Dialer: &net.Dialer{}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = src.Close() })
	return src
}

func TestQueryAcrossPartitions(t *testing.T) {
	f, cfg, _ := setup(t)
	src := open(t, cfg)
	rs, err := src.Query(t.Context(), datasource.Query{SQL: "SELECT * FROM t WHERE id > ?", Args: []any{int64(0)}})
	if err != nil {
		t.Fatal(err)
	}
	defer rs.Close()
	var ids []int64
	var names []string
	for rs.Next() {
		rec := rs.RecordBatch()
		for i := 0; i < int(rec.NumRows()); i++ {
			ids = append(ids, rec.Column(0).(*array.Int64).Value(i))
			if rec.Column(1).IsNull(i) {
				names = append(names, "<null>")
			} else {
				names = append(names, rec.Column(1).(*array.String).Value(i))
			}
		}
		if rec.Column(4).(*array.Timestamp).Value(0) == 0 {
			t.Error("timestamp not converted")
		}
		if rec.Schema().Field(5).Type.ID() != arrow.DECIMAL128 {
			t.Errorf("amount type = %v", rec.Schema().Field(5).Type)
		}
	}
	if err := rs.Err(); err != nil {
		t.Fatal(err)
	}
	if len(ids) != 3 || ids[2] != 3 || names[1] != "<null>" || names[2] != "three" {
		t.Fatalf("ids %v names %v", ids, names)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.statement["warehouse"] != "WH" || f.statement["role"] != "READER" || f.statement["database"] != "ANALYTICS" {
		t.Errorf("session fields: %v", f.statement)
	}
	b := f.statement["bindings"].(map[string]any)["1"].(map[string]any)
	if b["type"] != "FIXED" || b["value"] != "0" {
		t.Errorf("binding = %v", b)
	}
	if f.statement["timeout"] != float64(30) {
		t.Errorf("timeout = %v", f.statement["timeout"])
	}
	params := f.statement["parameters"].(map[string]any)
	if params["WEEK_START"] != "1" || params["TIMEZONE"] != "UTC" {
		t.Errorf("parameters = %v", params)
	}
}

func TestProgrammaticAccessToken(t *testing.T) {
	_, cfg, _ := setup(t)
	delete(cfg.Options, snowflake.OptionPrivateKey)
	cfg.Password = "pat-secret"
	if err := open(t, cfg).Ping(t.Context()); err != nil {
		t.Fatal(err)
	}
	cfg.Password = "wrong"
	err := open(t, cfg).Ping(t.Context())
	if err == nil || !strings.Contains(err.Error(), "JWT token is invalid") {
		t.Fatalf("err = %v", err)
	}
}

func TestRejectsWrites(t *testing.T) {
	_, cfg, _ := setup(t)
	src := open(t, cfg)
	for _, q := range []string{
		"INSERT INTO t VALUES (1)", "DROP TABLE t", "CREATE TABLE x (a int)", "COPY INTO t", "CALL p()",
		"-- select\nDELETE FROM t", "/* select */ UPDATE t SET a = 1", "SELECTX", "",
	} {
		_, err := src.Query(t.Context(), datasource.Query{SQL: q})
		if !errors.Is(err, snowflake.ErrNotReadOnly) {
			t.Errorf("%q: err = %v, want ErrNotReadOnly", q, err)
		}
	}
	for _, q := range []string{"select 1", "  WITH a AS (SELECT 1) SELECT * FROM a", "(SELECT 1)", "-- c\nSELECT 1", "SHOW TABLES", "DESC TABLE t"} {
		rs, err := src.Query(t.Context(), datasource.Query{SQL: q})
		if err != nil {
			t.Errorf("%q: %v", q, err)
			continue
		}
		_ = rs.Close()
	}
}

func TestCancelReachesSource(t *testing.T) {
	f, cfg, _ := setup(t)
	f.hang.Store(true)
	src := open(t, cfg)
	ctx, cancel := contextWithTimeout(t, 300*time.Millisecond)
	defer cancel()
	_, err := src.Query(ctx, datasource.Query{SQL: "SELECT SYSTEM$WAIT(30)"})
	if err == nil {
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

func TestOpenValidation(t *testing.T) {
	_, cfg, pemText := setup(t)
	mut := func(f func(*datasource.Config)) datasource.Config {
		c := cfg
		c.Options = map[string]string{}
		for k, v := range cfg.Options {
			c.Options[k] = v
		}
		f(&c)
		return c
	}
	bad := map[string]datasource.Config{
		"no account":   mut(func(c *datasource.Config) { delete(c.Options, snowflake.OptionAccount) }),
		"bad account":  mut(func(c *datasource.Config) { c.Options[snowflake.OptionAccount] = "a/b" }),
		"no warehouse": mut(func(c *datasource.Config) { delete(c.Options, snowflake.OptionWarehouse) }),
		"no user":      mut(func(c *datasource.Config) { c.Username = "" }),
		"no creds":     mut(func(c *datasource.Config) { delete(c.Options, snowflake.OptionPrivateKey) }),
		"bad key":      mut(func(c *datasource.Config) { c.Options[snowflake.OptionPrivateKey] = "nope" }),
		"encrypted key": mut(func(c *datasource.Config) {
			c.Options[snowflake.OptionPrivateKey] = strings.ReplaceAll(pemText, "PRIVATE KEY", "ENCRYPTED PRIVATE KEY")
		}),
	}
	for name, c := range bad {
		_, err := snowflake.New().Open(t.Context(), c, datasource.Env{Dialer: &net.Dialer{}})
		if !errors.Is(err, datasource.ErrInvalidConfig) {
			t.Errorf("%s: err = %v, want ErrInvalidConfig", name, err)
		}
	}
	if info := snowflake.New().Info(); info.Kind != "snowflake" || info.Dialect != "snowflake" || info.DefaultPort != 443 {
		t.Errorf("info = %+v", info)
	}
	for _, o := range snowflake.New().Info().Options {
		if o.Key == snowflake.OptionPrivateKey && !o.Secret {
			t.Error("private key option must be secret")
		}
	}
}
