// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package databricks

import (
	"bytes"
	"context"
	"database/sql/driver"
	"encoding/base64"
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
)

// This file is a minimal database/sql driver over the Databricks SQL
// Statement Execution API (/api/2.0/sql/statements) with inline JSON
// results. It avoids the official driver and its dependency tree; the
// connector reuses internal/datasource/sqlexec. Statements start
// asynchronously, so cancelling the context can always cancel the statement
// at the source.

const maxResponseBytes = 64 << 20

type apiConfig struct {
	baseURL   string // https://adb-123.4.azuredatabricks.net
	http      *http.Client
	token     string // personal access token or OAuth token
	warehouse string
	catalog   string
	schema    string
}

type apiConnector struct{ cfg apiConfig }

func (c *apiConnector) Connect(context.Context) (driver.Conn, error) {
	return &apiConn{cfg: c.cfg}, nil
}
func (c *apiConnector) Driver() driver.Driver { return nil }

type apiConn struct{ cfg apiConfig }

func (c *apiConn) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("databricks: prepare not supported")
}
func (c *apiConn) Close() error { return nil }
func (c *apiConn) Begin() (driver.Tx, error) {
	return nil, errors.New("databricks: transactions not supported")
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
var ErrNotReadOnly = errors.New("databricks: only read-only statements are allowed")

// checkReadOnly accepts queries and metadata statements. Databricks has no
// read-only session; Unity Catalog privileges (SELECT, USE CATALOG, USE
// SCHEMA and CAN USE on the warehouse) are the real protection.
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
	for _, p := range []string{"SELECT", "WITH", "SHOW", "DESCRIBE", "DESC", "VALUES", "TABLE"} {
		if strings.HasPrefix(up, p) && (len(up) == len(p) || !isIdentChar(up[len(p)])) {
			return nil
		}
	}
	if strings.HasPrefix(up, "(") {
		return nil
	}
	return ErrNotReadOnly
}

func isIdentChar(b byte) bool {
	return b == '_' || (b >= '0' && b <= '9') || (b >= 'A' && b <= 'Z')
}

// Error is an error reported by Databricks.
type Error struct {
	Code    string
	Message string
}

func (e *Error) Error() string { return fmt.Sprintf("databricks: %s (%s)", e.Message, e.Code) }

type column struct {
	Name      string `json:"name"`
	TypeName  string `json:"type_name"`
	Precision int64  `json:"type_precision"`
	Scale     int64  `json:"type_scale"`
}

type statementResponse struct {
	StatementID string `json:"statement_id"`
	Status      struct {
		State string `json:"state"`
		Error *struct {
			ErrorCode string `json:"error_code"`
			Message   string `json:"message"`
		} `json:"error"`
	} `json:"status"`
	Manifest *struct {
		TotalChunkCount int `json:"total_chunk_count"`
		Schema          struct {
			Columns []column `json:"columns"`
		} `json:"schema"`
	} `json:"manifest"`
	Result *chunk `json:"result"`
}

type chunk struct {
	NextChunkIndex *int        `json:"next_chunk_index"`
	DataArray      [][]*string `json:"data_array"`
}

func (c *apiConn) do(ctx context.Context, method, path string, body, out any) error {
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.cfg.baseURL+path, rd) // #nosec G704 -- host fixed by the connection config; the egress dialer enforces the policy
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.cfg.token)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "kpivia")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.cfg.http.Do(req) // #nosec G704 -- see above
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil {
		return err
	}
	if len(raw) > maxResponseBytes {
		return errors.New("databricks: response too large")
	}
	if resp.StatusCode >= 300 {
		var e struct {
			ErrorCode string `json:"error_code"`
			Message   string `json:"message"`
		}
		_ = json.Unmarshal(raw, &e)
		if e.Message == "" {
			e.Message = fmt.Sprintf("http %d", resp.StatusCode)
		}
		return &Error{Code: e.ErrorCode, Message: e.Message}
	}
	if out != nil {
		if err := json.Unmarshal(raw, out); err != nil {
			return fmt.Errorf("databricks: invalid response: %w", err)
		}
	}
	return nil
}

type parameter struct {
	Name  string  `json:"name"`
	Value *string `json:"value"`
	Type  string  `json:"type"`
}

func bindArgs(args []driver.NamedValue) ([]parameter, error) {
	out := make([]parameter, len(args))
	for i, a := range args {
		p := parameter{Name: "p" + strconv.Itoa(i+1), Type: "STRING"}
		set := func(typ, v string) { p.Type, p.Value = typ, &v }
		switch v := a.Value.(type) {
		case nil:
		case int64:
			set("BIGINT", strconv.FormatInt(v, 10))
		case float64:
			set("DOUBLE", strconv.FormatFloat(v, 'g', -1, 64))
		case bool:
			set("BOOLEAN", strconv.FormatBool(v))
		case string:
			set("STRING", v)
		case []byte:
			set("BINARY", base64.StdEncoding.EncodeToString(v))
		case time.Time:
			set("TIMESTAMP", v.UTC().Format("2006-01-02 15:04:05.000000"))
		default:
			return nil, fmt.Errorf("databricks: unsupported argument type %T", a.Value)
		}
		out[i] = p
	}
	return out, nil
}

// QueryContext implements driver.QueryerContext.
func (c *apiConn) QueryContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	if err := checkReadOnly(query); err != nil {
		return nil, err
	}
	params, err := bindArgs(args)
	if err != nil {
		return nil, err
	}
	body := map[string]any{
		"warehouse_id": c.cfg.warehouse, "statement": query,
		"wait_timeout": "0s", "on_wait_timeout": "CONTINUE",
		"disposition": "INLINE", "format": "JSON_ARRAY",
	}
	if c.cfg.catalog != "" {
		body["catalog"] = c.cfg.catalog
	}
	if c.cfg.schema != "" {
		body["schema"] = c.cfg.schema
	}
	if len(params) > 0 {
		body["parameters"] = params
	}
	var res statementResponse
	if err := c.do(ctx, http.MethodPost, "/api/2.0/sql/statements", body, &res); err != nil {
		return nil, err
	}
	id := res.StatementID
	delay := 50 * time.Millisecond
	for {
		switch res.Status.State {
		case "SUCCEEDED":
			return newRows(ctx, c, id, &res)
		case "FAILED", "CANCELED", "CLOSED":
			if e := res.Status.Error; e != nil {
				return nil, &Error{Code: e.ErrorCode, Message: e.Message}
			}
			return nil, fmt.Errorf("databricks: statement %s", strings.ToLower(res.Status.State))
		}
		select {
		case <-ctx.Done():
			c.cancel(id)
			return nil, ctx.Err()
		case <-time.After(delay):
		}
		delay = min(delay*2, 2*time.Second)
		res = statementResponse{}
		if err := c.do(ctx, http.MethodGet, "/api/2.0/sql/statements/"+url.PathEscape(id), nil, &res); err != nil {
			if ctx.Err() != nil {
				c.cancel(id)
				return nil, ctx.Err()
			}
			return nil, err
		}
	}
}

func (c *apiConn) cancel(id string) {
	ctx, stop := context.WithTimeout(context.Background(), 10*time.Second)
	defer stop()
	_ = c.do(ctx, http.MethodPost, "/api/2.0/sql/statements/"+url.PathEscape(id)+"/cancel", nil, nil)
}

type rows struct {
	ctx  context.Context
	conn *apiConn
	id   string
	cols []column
	data [][]*string
	next *int
	i    int
}

func newRows(ctx context.Context, c *apiConn, id string, res *statementResponse) (*rows, error) {
	if res.Manifest == nil || len(res.Manifest.Schema.Columns) == 0 {
		return nil, errors.New("databricks: result has no schema")
	}
	r := &rows{ctx: ctx, conn: c, id: id, cols: res.Manifest.Schema.Columns}
	if res.Result != nil {
		r.data, r.next = res.Result.DataArray, res.Result.NextChunkIndex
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
func (r *rows) ColumnTypeDatabaseTypeName(i int) string { return strings.ToUpper(r.cols[i].TypeName) }

// ColumnTypePrecisionScale implements driver.RowsColumnTypePrecisionScale.
func (r *rows) ColumnTypePrecisionScale(i int) (int64, int64, bool) {
	c := r.cols[i]
	if strings.EqualFold(c.TypeName, "DECIMAL") {
		return c.Precision, c.Scale, true
	}
	return 0, 0, false
}

func (r *rows) Next(dest []driver.Value) error {
	for r.i >= len(r.data) {
		if r.next == nil {
			return io.EOF
		}
		var ch chunk
		path := "/api/2.0/sql/statements/" + url.PathEscape(r.id) + "/result/chunks/" + strconv.Itoa(*r.next)
		if err := r.conn.do(r.ctx, http.MethodGet, path, nil, &ch); err != nil {
			return err
		}
		r.data, r.next, r.i = ch.DataArray, ch.NextChunkIndex, 0
	}
	row := r.data[r.i]
	r.i++
	if len(row) != len(r.cols) {
		return fmt.Errorf("databricks: row has %d values, want %d", len(row), len(r.cols))
	}
	for j, cell := range row {
		if cell == nil {
			dest[j] = nil
			continue
		}
		v, err := convert(r.cols[j].TypeName, *cell)
		if err != nil {
			return fmt.Errorf("databricks: column %q: %w", r.cols[j].Name, err)
		}
		dest[j] = v
	}
	return nil
}

// convert turns Databricks' text encoding of a value into a Go value.
func convert(typ, s string) (driver.Value, error) {
	switch strings.ToUpper(typ) {
	case "BYTE", "SHORT", "INT", "LONG":
		return strconv.ParseInt(s, 10, 64)
	case "FLOAT", "DOUBLE":
		switch s {
		case "NaN":
			return math.NaN(), nil
		case "Infinity":
			return math.Inf(1), nil
		case "-Infinity":
			return math.Inf(-1), nil
		}
		return strconv.ParseFloat(s, 64)
	case "BOOLEAN":
		return strconv.ParseBool(s)
	case "DATE":
		return time.Parse("2006-01-02", s)
	case "TIMESTAMP":
		return parseTimestamp(s, true)
	case "TIMESTAMP_NTZ":
		return parseTimestamp(s, false)
	case "BINARY":
		return base64.StdEncoding.DecodeString(s)
	}
	return s, nil // STRING, CHAR, DECIMAL, INTERVAL, ARRAY, MAP, STRUCT, VARIANT, ...
}

var timestampLayouts = []string{
	"2006-01-02T15:04:05.999999999Z07:00",
	"2006-01-02T15:04:05.999999999",
	"2006-01-02 15:04:05.999999999",
}

func parseTimestamp(s string, _ bool) (time.Time, error) {
	for _, l := range timestampLayouts {
		if t, err := time.Parse(l, s); err == nil {
			return t.UTC(), nil
		}
	}
	return time.Time{}, fmt.Errorf("unrecognised timestamp %q", s)
}
