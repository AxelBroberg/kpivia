// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package trino

import (
	"bytes"
	"context"
	"database/sql/driver"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/AxelBroberg/kpivia/internal/datasource"
)

// This file is a minimal database/sql driver over the Trino client REST
// protocol (POST /v1/statement, then follow nextUri). It avoids a driver
// dependency; the connector reuses internal/datasource/sqlexec. Trino
// answers a query in pages; Next fetches them lazily and closing the rows
// early (row limit reached) or cancelling the context abandons the query on
// the server with DELETE.

const maxResponseBytes = 128 << 20

type apiConfig struct {
	baseURL  string // https://host:8443, no trailing slash
	http     *http.Client
	user     string
	password string // HTTP basic auth, TLS only
	token    string // bearer token (JWT or OAuth2)
	catalog  string
	schema   string
	timeout  time.Duration
}

type apiConnector struct{ cfg apiConfig }

func (c *apiConnector) Connect(context.Context) (driver.Conn, error) {
	return &apiConn{cfg: c.cfg}, nil
}
func (c *apiConnector) Driver() driver.Driver { return nil }

type apiConn struct{ cfg apiConfig }

func (c *apiConn) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("trino: prepare not supported")
}
func (c *apiConn) Close() error { return nil }
func (c *apiConn) Begin() (driver.Tx, error) {
	return nil, errors.New("trino: transactions not supported")
}

// Ping implements driver.Pinger.
func (c *apiConn) Ping(ctx context.Context) error {
	rows, err := c.QueryContext(ctx, "SELECT 1", nil)
	if err != nil {
		return err
	}
	return rows.Close()
}

// ErrNotReadOnly is returned for statements that are not queries.
var ErrNotReadOnly = errors.New("trino: only read-only statements are allowed")

// checkReadOnly accepts queries and metadata statements. Trino has no
// read-only session; the catalogs' access control (and the connector's own
// read-only settings, for example hive.non-managed-table-writes-enabled) are
// the real protection.
func checkReadOnly(query string) error {
	q := strings.TrimLeft(query, " \t\r\n")
	for strings.HasPrefix(q, "--") || strings.HasPrefix(q, "/*") {
		var rest string
		var ok bool
		if strings.HasPrefix(q, "/*") {
			_, rest, ok = strings.Cut(q, "*/")
		} else {
			_, rest, ok = strings.Cut(q, "\n")
		}
		if !ok {
			return ErrNotReadOnly
		}
		q = strings.TrimLeft(rest, " \t\r\n")
	}
	up := strings.ToUpper(q)
	for _, p := range []string{"SELECT", "WITH", "SHOW", "DESCRIBE", "VALUES", "TABLE"} {
		if strings.HasPrefix(up, p) && (len(up) == len(p) || !isIdentChar(up[len(p)])) {
			return nil
		}
	}
	if strings.HasPrefix(up, "(") {
		return nil
	}
	// Plain EXPLAIN only plans; the analysing variant runs the statement.
	if strings.HasPrefix(up, "EXPLAIN") && !strings.Contains(up, "ANALYZE") { //nolint:misspell // Trino keyword
		return checkReadOnly(strings.TrimSpace(q[len("EXPLAIN"):]))
	}
	return ErrNotReadOnly
}

func isIdentChar(b byte) bool {
	return b == '_' || (b >= '0' && b <= '9') || (b >= 'A' && b <= 'Z')
}

// Error is an error reported by Trino.
type Error struct {
	Name    string
	Type    string
	Message string
}

func (e *Error) Error() string { return fmt.Sprintf("trino: %s (%s)", e.Message, e.Name) }

// Is reports Trino's own query time limit (query_max_run_time, set from the
// statement timeout) as datasource.ErrTimeout.
func (e *Error) Is(target error) bool {
	return target == datasource.ErrTimeout && e.Name == "EXCEEDED_TIME_LIMIT"
}

type column struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

type response struct {
	ID      string              `json:"id"`
	NextURI string              `json:"nextUri"`
	Columns []column            `json:"columns"`
	Data    [][]json.RawMessage `json:"data"`
	Error   *struct {
		Message   string `json:"message"`
		ErrorName string `json:"errorName"`
		ErrorType string `json:"errorType"`
	} `json:"error"`
}

func (c *apiConn) newRequest(ctx context.Context, method, rawURL string, body io.Reader) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, method, rawURL, body) // #nosec G704 -- host fixed by the connection config; the egress dialer enforces the policy
	if err != nil {
		return nil, err
	}
	req.Header.Set("X-Trino-User", c.cfg.user)
	req.Header.Set("X-Trino-Source", "kpivia")
	req.Header.Set("X-Trino-Time-Zone", "UTC")
	req.Header.Set("User-Agent", "kpivia")
	switch {
	case c.cfg.token != "":
		req.Header.Set("Authorization", "Bearer "+c.cfg.token)
	case c.cfg.password != "":
		req.SetBasicAuth(c.cfg.user, c.cfg.password)
	}
	return req, nil
}

func (c *apiConn) fetch(req *http.Request) (*response, error) {
	resp, err := c.cfg.http.Do(req) // #nosec G704 -- see newRequest
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > maxResponseBytes {
		return nil, errors.New("trino: response too large")
	}
	if resp.StatusCode == http.StatusServiceUnavailable || resp.StatusCode == http.StatusBadGateway || resp.StatusCode == http.StatusGatewayTimeout {
		return &response{NextURI: "retry"}, nil
	}
	if resp.StatusCode != http.StatusOK {
		msg := strings.TrimSpace(string(raw))
		if len(msg) > 300 {
			msg = msg[:300]
		}
		return nil, fmt.Errorf("trino: http %d: %s", resp.StatusCode, msg)
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var r response
	if err := dec.Decode(&r); err != nil {
		return nil, fmt.Errorf("trino: invalid response: %w", err)
	}
	if r.Error != nil {
		return nil, &Error{Name: r.Error.ErrorName, Type: r.Error.ErrorType, Message: r.Error.Message}
	}
	return &r, nil
}

// sameHost rewrites a nextUri from the server onto the configured base URL,
// so a coordinator advertising an internal address never redirects Kpivia's
// credentials or traffic to another host.
func (c *apiConn) sameHost(next string) (string, error) {
	u, err := url.Parse(next)
	if err != nil || !strings.HasPrefix(u.Path, "/v1/") {
		return "", errors.New("trino: unexpected nextUri")
	}
	return c.cfg.baseURL + u.RequestURI(), nil
}

// QueryContext implements driver.QueryerContext.
func (c *apiConn) QueryContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	if err := checkReadOnly(query); err != nil {
		return nil, err
	}
	body := query
	var prepared string
	if len(args) > 0 {
		lits := make([]string, len(args))
		for i, a := range args {
			l, err := literal(a.Value)
			if err != nil {
				return nil, err
			}
			lits[i] = l
		}
		prepared = "kpivia=" + strings.ReplaceAll(url.QueryEscape(query), "+", "%20")
		body = "EXECUTE kpivia USING " + strings.Join(lits, ", ")
	}
	req, err := c.newRequest(ctx, http.MethodPost, c.cfg.baseURL+"/v1/statement", strings.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "text/plain; charset=utf-8")
	if c.cfg.catalog != "" {
		req.Header.Set("X-Trino-Catalog", c.cfg.catalog)
	}
	if c.cfg.schema != "" {
		req.Header.Set("X-Trino-Schema", c.cfg.schema)
	}
	if prepared != "" {
		req.Header.Set("X-Trino-Prepared-Statement", prepared)
	}
	if c.cfg.timeout > 0 {
		req.Header.Set("X-Trino-Session", "query_max_run_time="+strconv.FormatInt(int64(c.cfg.timeout.Seconds()), 10)+"s")
	}
	r := &rows{ctx: ctx, conn: c}
	res, err := c.fetch(req)
	if err != nil {
		return nil, err
	}
	if err := r.advance(res); err != nil {
		return nil, err
	}
	// Columns arrive with the first response that has them; keep polling
	// until then.
	for r.cols == nil && r.next != "" {
		if err := r.poll(); err != nil {
			return nil, r.fail(err)
		}
	}
	if r.cols == nil {
		return nil, errors.New("trino: result has no columns")
	}
	return r, nil
}

// literal renders a bound value as a Trino literal for EXECUTE ... USING.
// Trino has no wire level parameters; the statement text itself stays
// parameterised ("?") in the prepared statement, and values are only ever
// literals here, never part of the query text.
func literal(v any) (string, error) {
	switch x := v.(type) {
	case nil:
		return "NULL", nil
	case int64:
		return strconv.FormatInt(x, 10), nil
	case float64:
		switch {
		case math.IsNaN(x):
			return "nan()", nil
		case math.IsInf(x, 1):
			return "infinity()", nil
		case math.IsInf(x, -1):
			return "-infinity()", nil
		}
		return "DOUBLE '" + strconv.FormatFloat(x, 'g', -1, 64) + "'", nil
	case bool:
		return strconv.FormatBool(x), nil
	case string:
		return "'" + strings.ReplaceAll(x, "'", "''") + "'", nil
	case []byte:
		return "X'" + hex.EncodeToString(x) + "'", nil
	case time.Time:
		return "TIMESTAMP '" + x.UTC().Format("2006-01-02 15:04:05.000000") + " UTC'", nil
	}
	return "", fmt.Errorf("trino: unsupported argument type %T", v)
}

type rows struct {
	ctx  context.Context
	conn *apiConn
	next string // nextUri on the configured host, "" when the query is complete
	cols []column
	data [][]json.RawMessage
	i    int
	done bool
}

func (r *rows) advance(res *response) error {
	if res.NextURI == "retry" { // transient proxy error: poll the same URI again
		time.Sleep(100 * time.Millisecond)
		return nil
	}
	if len(res.Columns) > 0 && r.cols == nil {
		r.cols = res.Columns
	}
	r.data, r.i = res.Data, 0
	r.next = ""
	if res.NextURI != "" {
		n, err := r.conn.sameHost(res.NextURI)
		if err != nil {
			return err
		}
		r.next = n
	}
	return nil
}

// poll fetches the next response page.
func (r *rows) poll() error {
	req, err := r.conn.newRequest(r.ctx, http.MethodGet, r.next, nil)
	if err != nil {
		return err
	}
	res, err := r.conn.fetch(req)
	if err != nil {
		return err
	}
	if len(res.Data) == 0 && res.NextURI != "" && res.NextURI != "retry" {
		select { // Trino asks clients to wait between empty polls
		case <-r.ctx.Done():
			return r.ctx.Err()
		case <-time.After(20 * time.Millisecond):
		}
	}
	return r.advance(res)
}

// fail abandons the query at the server and returns err.
func (r *rows) fail(err error) error {
	r.abandon()
	return err
}

// abandon cancels a running query with DELETE on its nextUri.
func (r *rows) abandon() {
	if r.next == "" || r.done {
		return
	}
	next := r.next
	r.next, r.done = "", true
	ctx, stop := context.WithTimeout(context.Background(), 10*time.Second)
	defer stop()
	req, err := r.conn.newRequest(ctx, http.MethodDelete, next, nil)
	if err != nil {
		return
	}
	if resp, err := r.conn.cfg.http.Do(req); err == nil { // #nosec G704 -- see newRequest
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
		_ = resp.Body.Close()
	}
}

func (r *rows) Close() error {
	r.abandon()
	return nil
}

func (r *rows) Columns() []string {
	out := make([]string, len(r.cols))
	for i, c := range r.cols {
		out[i] = c.Name
	}
	return out
}

// baseType is the type name without parameters: "decimal(10,2)" -> "decimal".
func baseType(t string) string {
	t = strings.ToLower(strings.TrimSpace(t))
	if i := strings.IndexByte(t, '('); i >= 0 {
		rest := ""
		if j := strings.LastIndexByte(t, ')'); j > i {
			rest = t[j+1:]
		}
		t = strings.TrimSpace(t[:i] + rest) // "timestamp(3) with time zone" -> "timestamp with time zone"
	}
	return t
}

// ColumnTypeDatabaseTypeName implements driver.RowsColumnTypeDatabaseTypeName.
func (r *rows) ColumnTypeDatabaseTypeName(i int) string {
	return strings.ToUpper(baseType(r.cols[i].Type))
}

// ColumnTypePrecisionScale implements driver.RowsColumnTypePrecisionScale.
func (r *rows) ColumnTypePrecisionScale(i int) (int64, int64, bool) {
	t := strings.ToLower(r.cols[i].Type)
	if !strings.HasPrefix(t, "decimal(") {
		return 0, 0, false
	}
	inner := strings.TrimSuffix(strings.TrimPrefix(t, "decimal("), ")")
	ps := strings.Split(inner, ",")
	if len(ps) != 2 {
		return 0, 0, false
	}
	p, err1 := strconv.ParseInt(strings.TrimSpace(ps[0]), 10, 64)
	s, err2 := strconv.ParseInt(strings.TrimSpace(ps[1]), 10, 64)
	return p, s, err1 == nil && err2 == nil
}

func (r *rows) Next(dest []driver.Value) error {
	for r.i >= len(r.data) {
		if r.next == "" {
			r.done = true
			return io.EOF
		}
		if err := r.poll(); err != nil {
			return r.fail(err)
		}
	}
	row := r.data[r.i]
	r.i++
	if len(row) != len(r.cols) {
		return fmt.Errorf("trino: row has %d values, want %d", len(row), len(r.cols))
	}
	for j, raw := range row {
		v, err := convert(r.cols[j].Type, raw)
		if err != nil {
			return fmt.Errorf("trino: column %q: %w", r.cols[j].Name, err)
		}
		dest[j] = v
	}
	return nil
}

func convert(typ string, raw json.RawMessage) (driver.Value, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	base := baseType(typ)
	switch base {
	case "bigint", "integer", "smallint", "tinyint":
		return strconv.ParseInt(string(raw), 10, 64)
	case "double", "real":
		if raw[0] == '"' {
			var s string
			if err := json.Unmarshal(raw, &s); err != nil {
				return nil, err
			}
			switch s {
			case "NaN":
				return math.NaN(), nil
			case "Infinity":
				return math.Inf(1), nil
			case "-Infinity":
				return math.Inf(-1), nil
			}
			return strconv.ParseFloat(s, 64)
		}
		return strconv.ParseFloat(string(raw), 64)
	case "boolean":
		return strconv.ParseBool(string(raw))
	case "varbinary":
		var s string
		if err := json.Unmarshal(raw, &s); err != nil {
			return nil, err
		}
		return base64.StdEncoding.DecodeString(s)
	case "date":
		var s string
		if err := json.Unmarshal(raw, &s); err != nil {
			return nil, err
		}
		return time.Parse("2006-01-02", s)
	case "timestamp":
		var s string
		if err := json.Unmarshal(raw, &s); err != nil {
			return nil, err
		}
		return time.Parse("2006-01-02 15:04:05.999999999999", s)
	case "timestamp with time zone":
		var s string
		if err := json.Unmarshal(raw, &s); err != nil {
			return nil, err
		}
		return parseZoned(s)
	case "decimal", "varchar", "char", "time", "time with time zone", "uuid", "ipaddress", "json", "interval year to month", "interval day to second":
		var s string
		if err := json.Unmarshal(raw, &s); err != nil {
			return nil, err
		}
		return s, nil
	}
	// array, map, row and anything else: keep the JSON text.
	if raw[0] == '"' {
		var s string
		if err := json.Unmarshal(raw, &s); err == nil {
			return s, nil
		}
	}
	return string(raw), nil
}

// parseZoned parses "2024-02-29 12:34:56.789 Europe/Stockholm" or
// "... +01:00" and returns the instant in UTC.
func parseZoned(s string) (time.Time, error) {
	i := strings.LastIndexByte(s, ' ')
	if i < 0 {
		return time.Time{}, fmt.Errorf("bad timestamp %q", s)
	}
	wall, zone := s[:i], s[i+1:]
	loc := time.UTC
	if zone != "UTC" {
		if l, err := time.LoadLocation(zone); err == nil {
			loc = l
		} else if t, err := time.Parse("-07:00", zone); err == nil {
			_, off := t.Zone()
			loc = time.FixedZone(zone, off)
		} else {
			return time.Time{}, fmt.Errorf("unknown time zone %q", zone)
		}
	}
	t, err := time.ParseInLocation("2006-01-02 15:04:05.999999999999", wall, loc)
	if err != nil {
		return time.Time{}, err
	}
	return t.UTC(), nil
}
