// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package snowflake

import (
	"bytes"
	"context"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// This file is a minimal database/sql driver over the Snowflake SQL API v2
// (https://docs.snowflake.com/en/developer-guide/sql-api). It avoids the
// official Go driver and its cloud SDK dependencies; Kpivia only needs
// read-only statements, so the REST API is enough. The connector reuses
// internal/datasource/sqlexec for Arrow conversion.

const maxResponseBytes = 256 << 20

// authenticator signs requests.
type authenticator interface {
	// header returns the Authorization and token-type header values.
	header(now time.Time) (auth, tokenType string, err error)
}

type apiConfig struct {
	baseURL   string // https://account.snowflakecomputing.com
	auth      authenticator
	http      *http.Client
	database  string
	schema    string
	warehouse string
	role      string
	timeout   time.Duration // statement timeout
}

type apiConnector struct{ cfg apiConfig }

func (c *apiConnector) Connect(context.Context) (driver.Conn, error) {
	return &apiConn{cfg: c.cfg}, nil
}
func (c *apiConnector) Driver() driver.Driver { return nil }

type apiConn struct{ cfg apiConfig }

func (c *apiConn) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("snowflake: prepare not supported")
}
func (c *apiConn) Close() error { return nil }
func (c *apiConn) Begin() (driver.Tx, error) {
	return nil, errors.New("snowflake: transactions not supported")
}

// Ping implements driver.Pinger.
func (c *apiConn) Ping(ctx context.Context) error {
	rows, err := c.QueryContext(ctx, "SELECT 1", nil)
	if err != nil {
		return err
	}
	return rows.Close()
}

// readOnlyPrefixes are the statement kinds Kpivia sends. The role's grants
// are the real protection; this refuses writes early and gives a clear
// error. Multi-statement requests are rejected by Snowflake's default
// MULTI_STATEMENT_COUNT of 1.
var readOnlyPrefixes = []string{"SELECT", "WITH", "SHOW", "DESCRIBE", "DESC", "EXPLAIN", "(", "VALUES"}

// ErrNotReadOnly is returned for statements that are not queries.
var ErrNotReadOnly = errors.New("snowflake: only read-only statements are allowed")

func checkReadOnly(query string) error {
	q := strings.TrimLeft(query, " \t\r\n")
	for strings.HasPrefix(q, "--") || strings.HasPrefix(q, "/*") {
		if strings.HasPrefix(q, "--") {
			i := strings.IndexByte(q, '\n')
			if i < 0 {
				return ErrNotReadOnly
			}
			q = strings.TrimLeft(q[i:], " \t\r\n")
			continue
		}
		i := strings.Index(q, "*/")
		if i < 0 {
			return ErrNotReadOnly
		}
		q = strings.TrimLeft(q[i+2:], " \t\r\n")
	}
	up := strings.ToUpper(q)
	for _, p := range readOnlyPrefixes {
		if strings.HasPrefix(up, p) {
			if p == "(" || len(up) == len(p) || !isIdentChar(up[len(p)]) {
				return nil
			}
		}
	}
	return ErrNotReadOnly
}

func isIdentChar(b byte) bool {
	return b == '_' || b == '$' || (b >= '0' && b <= '9') || (b >= 'A' && b <= 'Z')
}

type statementRequest struct {
	Statement  string             `json:"statement"`
	Timeout    int64              `json:"timeout,omitempty"`
	Database   string             `json:"database,omitempty"`
	Schema     string             `json:"schema,omitempty"`
	Warehouse  string             `json:"warehouse,omitempty"`
	Role       string             `json:"role,omitempty"`
	Bindings   map[string]binding `json:"bindings,omitempty"`
	Parameters map[string]any     `json:"parameters,omitempty"`
}

type binding struct {
	Type  string `json:"type"`
	Value string `json:"value"`
}

type rowType struct {
	Name      string `json:"name"`
	Type      string `json:"type"`
	Nullable  bool   `json:"nullable"`
	Precision *int64 `json:"precision"`
	Scale     *int64 `json:"scale"`
}

type statementResponse struct {
	Code            string `json:"code"`
	Message         string `json:"message"`
	SQLState        string `json:"sqlState"`
	StatementHandle string `json:"statementHandle"`
	ResultSetMeta   struct {
		NumRows       int64             `json:"numRows"`
		RowType       []rowType         `json:"rowType"`
		PartitionInfo []json.RawMessage `json:"partitionInfo"`
	} `json:"resultSetMetaData"`
	Data [][]*string `json:"data"`
}

// APIError is an error reported by Snowflake.
type APIError struct {
	HTTPStatus int
	Code       string
	SQLState   string
	Message    string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("snowflake: %s (code %s, sqlstate %s, http %d)", e.Message, e.Code, e.SQLState, e.HTTPStatus)
}

func (c *apiConn) do(ctx context.Context, method, path string, query url.Values, body any) (int, *statementResponse, error) {
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return 0, nil, err
		}
		rd = bytes.NewReader(b)
	}
	u := c.cfg.baseURL + path
	if len(query) > 0 {
		u += "?" + query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, method, u, rd)
	if err != nil {
		return 0, nil, err
	}
	auth, tokenType, err := c.cfg.auth.header(time.Now())
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Authorization", "Bearer "+auth)
	req.Header.Set("X-Snowflake-Authorization-Token-Type", tokenType)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "kpivia")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.cfg.http.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil {
		return resp.StatusCode, nil, err
	}
	if len(raw) > maxResponseBytes {
		return resp.StatusCode, nil, errors.New("snowflake: response too large")
	}
	var sr statementResponse
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &sr); err != nil && resp.StatusCode < 300 {
			return resp.StatusCode, nil, fmt.Errorf("snowflake: invalid response: %w", err)
		}
	}
	if resp.StatusCode >= 300 && resp.StatusCode != http.StatusAccepted {
		return resp.StatusCode, &sr, &APIError{HTTPStatus: resp.StatusCode, Code: sr.Code, SQLState: sr.SQLState, Message: sr.Message}
	}
	return resp.StatusCode, &sr, nil
}

func bindArgs(args []driver.NamedValue) (map[string]binding, error) {
	if len(args) == 0 {
		return nil, nil
	}
	out := make(map[string]binding, len(args))
	for i, a := range args {
		k := strconv.Itoa(i + 1)
		switch v := a.Value.(type) {
		case nil:
			out[k] = binding{Type: "TEXT"} // a NULL binding has no value
		case int64:
			out[k] = binding{Type: "FIXED", Value: strconv.FormatInt(v, 10)}
		case float64:
			out[k] = binding{Type: "REAL", Value: strconv.FormatFloat(v, 'g', -1, 64)}
		case bool:
			out[k] = binding{Type: "BOOLEAN", Value: strconv.FormatBool(v)}
		case string:
			out[k] = binding{Type: "TEXT", Value: v}
		case []byte:
			out[k] = binding{Type: "TEXT", Value: string(v)}
		case time.Time:
			out[k] = binding{Type: "TIMESTAMP_NTZ", Value: strconv.FormatInt(v.UTC().UnixNano(), 10)}
		default:
			return nil, fmt.Errorf("snowflake: unsupported argument type %T", a.Value)
		}
	}
	return out, nil
}

// QueryContext implements driver.QueryerContext.
func (c *apiConn) QueryContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	if err := checkReadOnly(query); err != nil {
		return nil, err
	}
	bindings, err := bindArgs(args)
	if err != nil {
		return nil, err
	}
	req := statementRequest{
		Statement: query, Database: c.cfg.database, Schema: c.cfg.schema,
		Warehouse: c.cfg.warehouse, Role: c.cfg.role, Bindings: bindings,
		Parameters: map[string]any{
			"MULTI_STATEMENT_COUNT": "1",
			"TIMEZONE":              "UTC",
			"WEEK_START":            "1", // weeks start on Monday (ISO 8601)
			"DATE_OUTPUT_FORMAT":    "YYYY-MM-DD",
		},
	}
	if c.cfg.timeout > 0 {
		req.Timeout = int64(c.cfg.timeout.Seconds())
	}
	// async=true returns a statement handle at once, so cancelling the
	// context can always cancel the statement at the source.
	status, resp, err := c.do(ctx, http.MethodPost, "/api/v2/statements", url.Values{"async": {"true"}}, req)
	if err != nil {
		return nil, err
	}
	handle := resp.StatementHandle
	delay := 50 * time.Millisecond
	for status == http.StatusAccepted {
		if handle == "" {
			return nil, errors.New("snowflake: no statement handle returned")
		}
		select {
		case <-ctx.Done():
			c.cancel(handle)
			return nil, ctx.Err()
		case <-time.After(delay):
		}
		delay = min(delay*2, 2*time.Second)
		status, resp, err = c.do(ctx, http.MethodGet, "/api/v2/statements/"+url.PathEscape(handle), nil, nil)
		if err != nil {
			if ctx.Err() != nil {
				c.cancel(handle)
				return nil, ctx.Err()
			}
			return nil, err
		}
	}
	return newRows(ctx, c, handle, resp)
}

func (c *apiConn) cancel(handle string) {
	ctx, stop := context.WithTimeout(context.Background(), 10*time.Second)
	defer stop()
	_, _, _ = c.do(ctx, http.MethodPost, "/api/v2/statements/"+url.PathEscape(handle)+"/cancel", nil, nil)
}

type rows struct {
	ctx        context.Context
	conn       *apiConn
	handle     string
	cols       []rowType
	partitions int
	next       int // next partition to fetch
	data       [][]*string
	i          int
}

func newRows(ctx context.Context, c *apiConn, handle string, resp *statementResponse) (*rows, error) {
	r := &rows{ctx: ctx, conn: c, handle: handle, cols: resp.ResultSetMeta.RowType,
		partitions: max(len(resp.ResultSetMeta.PartitionInfo), 1), next: 1, data: resp.Data}
	if len(r.cols) == 0 {
		return nil, errors.New("snowflake: result has no column metadata")
	}
	return r, nil
}

func (r *rows) Columns() []string {
	out := make([]string, len(r.cols))
	for i, c := range r.cols {
		out[i] = c.Name
	}
	return out
}

func (r *rows) Close() error { return nil }

// ColumnTypeDatabaseTypeName implements driver.RowsColumnTypeDatabaseTypeName.
func (r *rows) ColumnTypeDatabaseTypeName(i int) string { return strings.ToUpper(r.cols[i].Type) }

// ColumnTypeNullable implements driver.RowsColumnTypeNullable.
func (r *rows) ColumnTypeNullable(i int) (bool, bool) { return r.cols[i].Nullable, true }

// ColumnTypePrecisionScale implements driver.RowsColumnTypePrecisionScale.
func (r *rows) ColumnTypePrecisionScale(i int) (int64, int64, bool) {
	c := r.cols[i]
	if c.Precision == nil || c.Scale == nil {
		return 0, 0, false
	}
	return *c.Precision, *c.Scale, true
}

func (r *rows) Next(dest []driver.Value) error {
	for r.i >= len(r.data) {
		if r.next >= r.partitions {
			return io.EOF
		}
		q := url.Values{"partition": {strconv.Itoa(r.next)}}
		_, resp, err := r.conn.do(r.ctx, http.MethodGet, "/api/v2/statements/"+url.PathEscape(r.handle), q, nil)
		if err != nil {
			return err
		}
		r.next++
		r.data, r.i = resp.Data, 0
	}
	row := r.data[r.i]
	r.i++
	if len(row) != len(r.cols) {
		return fmt.Errorf("snowflake: row has %d values, want %d", len(row), len(r.cols))
	}
	for j, cell := range row {
		if cell == nil {
			dest[j] = nil
			continue
		}
		v, err := convertCell(r.cols[j], *cell)
		if err != nil {
			return fmt.Errorf("snowflake: column %q: %w", r.cols[j].Name, err)
		}
		dest[j] = v
	}
	return nil
}

// convertCell turns Snowflake's text encoding into Go values.
func convertCell(c rowType, s string) (driver.Value, error) {
	switch strings.ToLower(c.Type) {
	case "fixed":
		if c.Scale != nil && *c.Scale == 0 && (c.Precision == nil || *c.Precision <= 18) {
			return strconv.ParseInt(s, 10, 64)
		}
		return s, nil // exact decimal text
	case "real", "float":
		switch strings.ToLower(s) {
		case "inf":
			return strconv.ParseFloat("+Inf", 64)
		case "-inf":
			return strconv.ParseFloat("-Inf", 64)
		case "nan":
			return strconv.ParseFloat("NaN", 64)
		}
		return strconv.ParseFloat(s, 64)
	case "boolean":
		return strconv.ParseBool(s)
	case "date":
		days, err := strconv.ParseInt(s, 10, 64)
		if err != nil {
			return nil, err
		}
		return time.Unix(days*86400, 0).UTC(), nil
	case "time":
		sec, nsec, err := splitEpoch(s)
		if err != nil {
			return nil, err
		}
		return time.Unix(sec, nsec).UTC().Format("15:04:05.999999999"), nil
	case "timestamp_ntz":
		sec, nsec, err := splitEpoch(s)
		if err != nil {
			return nil, err
		}
		return time.Unix(sec, nsec).UTC(), nil
	case "timestamp_ltz":
		sec, nsec, err := splitEpoch(s)
		if err != nil {
			return nil, err
		}
		return time.Unix(sec, nsec).UTC(), nil
	case "timestamp_tz":
		epoch, _, _ := strings.Cut(s, " ") // "<epoch> <offset minutes + 1440>"
		sec, nsec, err := splitEpoch(epoch)
		if err != nil {
			return nil, err
		}
		return time.Unix(sec, nsec).UTC(), nil
	case "binary":
		return hexDecode(s)
	}
	return s, nil // text, variant, object, array, geography, ...
}

// splitEpoch parses "seconds.fraction" without losing precision. Negative
// values (before 1970) are the negation of the text's magnitude.
func splitEpoch(s string) (sec, nsec int64, err error) {
	neg := strings.HasPrefix(s, "-")
	whole, frac, _ := strings.Cut(strings.TrimPrefix(s, "-"), ".")
	sec, err = strconv.ParseInt(whole, 10, 64)
	if err != nil {
		return 0, 0, fmt.Errorf("bad time value %q", s)
	}
	if frac != "" {
		if len(frac) > 9 {
			frac = frac[:9]
		}
		frac += strings.Repeat("0", 9-len(frac))
		if nsec, err = strconv.ParseInt(frac, 10, 64); err != nil {
			return 0, 0, fmt.Errorf("bad time value %q", s)
		}
	}
	if neg {
		sec, nsec = -sec, -nsec // time.Unix normalises a negative nsec
	}
	return sec, nsec, nil
}

func hexDecode(s string) ([]byte, error) {
	n := new(big.Int)
	if _, ok := n.SetString("1"+s, 16); !ok {
		return nil, errors.New("bad binary value")
	}
	return n.Bytes()[1:], nil
}
