// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package athena

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql/driver"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// This file is a minimal database/sql driver over the Amazon Athena API
// (StartQueryExecution, GetQueryExecution, GetQueryResults and
// StopQueryExecution) signed with AWS Signature Version 4. It avoids the AWS
// SDK and its dependency tree; the connector reuses
// internal/datasource/sqlexec.

const (
	maxResponseBytes = 64 << 20
	pageSize         = 1000 // GetQueryResults maximum
)

type apiConfig struct {
	baseURL      string // https://athena.eu-north-1.amazonaws.com
	http         *http.Client
	region       string
	accessKey    string
	secretKey    string
	sessionToken string
	catalog      string
	database     string
	workgroup    string
	output       string
}

type apiConnector struct{ cfg apiConfig }

func (c *apiConnector) Connect(context.Context) (driver.Conn, error) {
	return &apiConn{cfg: c.cfg}, nil
}
func (c *apiConnector) Driver() driver.Driver { return nil }

type apiConn struct{ cfg apiConfig }

func (c *apiConn) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("athena: prepare not supported")
}
func (c *apiConn) Close() error { return nil }
func (c *apiConn) Begin() (driver.Tx, error) {
	return nil, errors.New("athena: transactions not supported")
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
var ErrNotReadOnly = errors.New("athena: only read-only statements are allowed")

// checkReadOnly returns whether the statement's result starts with a header
// row (Athena puts column names into the first row of a query's results).
// Athena has no read-only session; the IAM policy and the workgroup are the
// real protection.
func checkReadOnly(query string) (header bool, err error) {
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
			return false, ErrNotReadOnly
		}
		q = strings.TrimLeft(rest, " \t\r\n")
	}
	up := strings.ToUpper(q)
	for _, p := range []string{"SELECT", "WITH", "VALUES", "TABLE"} {
		if strings.HasPrefix(up, p) && (len(up) == len(p) || !isIdentChar(up[len(p)])) {
			return true, nil
		}
	}
	if strings.HasPrefix(up, "(") {
		return true, nil
	}
	for _, p := range []string{"SHOW", "DESCRIBE"} {
		if strings.HasPrefix(up, p) && (len(up) == len(p) || !isIdentChar(up[len(p)])) {
			return false, nil
		}
	}
	return false, ErrNotReadOnly
}

func isIdentChar(b byte) bool {
	return b == '_' || (b >= '0' && b <= '9') || (b >= 'A' && b <= 'Z')
}

// Error is an error reported by Athena.
type Error struct {
	Type    string
	Message string
}

func (e *Error) Error() string { return fmt.Sprintf("athena: %s (%s)", e.Message, e.Type) }

func (c *apiConn) call(ctx context.Context, target string, in, out any) error {
	body, err := json.Marshal(in)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.cfg.baseURL+"/", bytes.NewReader(body)) // #nosec G704 -- host fixed by the connection config; the egress dialer enforces the policy
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-amz-json-1.1")
	req.Header.Set("X-Amz-Target", "AmazonAthena."+target)
	req.Header.Set("User-Agent", "kpivia")
	signV4(req, body, c.cfg.accessKey, c.cfg.secretKey, c.cfg.sessionToken, c.cfg.region, "athena", time.Now())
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
		return errors.New("athena: response too large")
	}
	if resp.StatusCode != http.StatusOK {
		var e struct {
			Type    string `json:"__type"`
			Message string `json:"message"`
		}
		_ = json.Unmarshal(raw, &e)
		if i := strings.LastIndexByte(e.Type, '#'); i >= 0 {
			e.Type = e.Type[i+1:]
		}
		if e.Message == "" {
			e.Message = fmt.Sprintf("http %d", resp.StatusCode)
		}
		return &Error{Type: e.Type, Message: e.Message}
	}
	if out != nil {
		if err := json.Unmarshal(raw, out); err != nil {
			return fmt.Errorf("athena: invalid response: %w", err)
		}
	}
	return nil
}

// literal renders a bound value as an Athena literal for ExecutionParameters.
// The query text keeps its "?" markers; Athena substitutes the literals when
// it parses the statement, so values never become part of the SQL text.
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
	return "", fmt.Errorf("athena: unsupported argument type %T", v)
}

type columnInfo struct {
	Name      string `json:"Name"`
	Type      string `json:"Type"`
	Precision int64  `json:"Precision"`
	Scale     int64  `json:"Scale"`
	Nullable  string `json:"Nullable"`
}

type resultsPage struct {
	NextToken string `json:"NextToken"`
	ResultSet struct {
		Rows []struct {
			Data []struct {
				VarCharValue *string `json:"VarCharValue"`
			} `json:"Data"`
		} `json:"Rows"`
		ResultSetMetadata struct {
			ColumnInfo []columnInfo `json:"ColumnInfo"`
		} `json:"ResultSetMetadata"`
	} `json:"ResultSet"`
}

// QueryContext implements driver.QueryerContext.
func (c *apiConn) QueryContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	header, err := checkReadOnly(query)
	if err != nil {
		return nil, err
	}
	in := map[string]any{"QueryString": query}
	if len(args) > 0 {
		lits := make([]string, len(args))
		for i, a := range args {
			if lits[i], err = literal(a.Value); err != nil {
				return nil, err
			}
		}
		in["ExecutionParameters"] = lits
	}
	var token [16]byte
	if _, err := rand.Read(token[:]); err != nil {
		return nil, err
	}
	in["ClientRequestToken"] = hex.EncodeToString(token[:])
	ec := map[string]string{}
	if c.cfg.database != "" {
		ec["Database"] = c.cfg.database
	}
	if c.cfg.catalog != "" {
		ec["Catalog"] = c.cfg.catalog
	}
	if len(ec) > 0 {
		in["QueryExecutionContext"] = ec
	}
	if c.cfg.workgroup != "" {
		in["WorkGroup"] = c.cfg.workgroup
	}
	if c.cfg.output != "" {
		in["ResultConfiguration"] = map[string]string{"OutputLocation": c.cfg.output}
	}
	var start struct {
		QueryExecutionID string `json:"QueryExecutionId"`
	}
	if err := c.call(ctx, "StartQueryExecution", in, &start); err != nil {
		return nil, err
	}
	id := start.QueryExecutionID
	delay := 100 * time.Millisecond
	for {
		var ex struct {
			QueryExecution struct {
				Status struct {
					State             string `json:"State"`
					StateChangeReason string `json:"StateChangeReason"`
				} `json:"Status"`
			} `json:"QueryExecution"`
		}
		if err := c.call(ctx, "GetQueryExecution", map[string]string{"QueryExecutionId": id}, &ex); err != nil {
			if ctx.Err() != nil {
				c.stop(id)
				return nil, ctx.Err()
			}
			return nil, err
		}
		switch st := ex.QueryExecution.Status; st.State {
		case "SUCCEEDED":
			return newRows(ctx, c, id, header)
		case "FAILED", "CANCELLED":
			return nil, &Error{Type: st.State, Message: st.StateChangeReason}
		}
		select {
		case <-ctx.Done():
			c.stop(id)
			return nil, ctx.Err()
		case <-time.After(delay):
		}
		delay = min(delay*2, 2*time.Second)
	}
}

func (c *apiConn) stop(id string) {
	ctx, stop := context.WithTimeout(context.Background(), 10*time.Second)
	defer stop()
	_ = c.call(ctx, "StopQueryExecution", map[string]string{"QueryExecutionId": id}, nil)
}

type rows struct {
	ctx    context.Context
	conn   *apiConn
	id     string
	cols   []columnInfo
	page   *resultsPage
	i      int
	header bool // the next row is the header row
}

func newRows(ctx context.Context, c *apiConn, id string, header bool) (*rows, error) {
	r := &rows{ctx: ctx, conn: c, id: id, header: header}
	if err := r.fetch(""); err != nil {
		return nil, err
	}
	r.cols = r.page.ResultSet.ResultSetMetadata.ColumnInfo
	if len(r.cols) == 0 {
		return nil, errors.New("athena: result has no columns")
	}
	return r, nil
}

func (r *rows) fetch(token string) error {
	in := map[string]any{"QueryExecutionId": r.id, "MaxResults": pageSize}
	if token != "" {
		in["NextToken"] = token
	}
	var p resultsPage
	if err := r.conn.call(r.ctx, "GetQueryResults", in, &p); err != nil {
		return err
	}
	r.page, r.i = &p, 0
	if r.header && token == "" {
		r.i, r.header = 1, false // the first row of the first page names the columns
	}
	return nil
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
func (r *rows) ColumnTypeNullable(i int) (bool, bool) {
	return !strings.EqualFold(r.cols[i].Nullable, "NOT_NULL"), true
}

// ColumnTypePrecisionScale implements driver.RowsColumnTypePrecisionScale.
func (r *rows) ColumnTypePrecisionScale(i int) (int64, int64, bool) {
	c := r.cols[i]
	if strings.EqualFold(c.Type, "decimal") {
		return c.Precision, c.Scale, true
	}
	return 0, 0, false
}

func (r *rows) Next(dest []driver.Value) error {
	for r.i >= len(r.page.ResultSet.Rows) {
		if r.page.NextToken == "" {
			return io.EOF
		}
		if err := r.fetch(r.page.NextToken); err != nil {
			return err
		}
	}
	row := r.page.ResultSet.Rows[r.i].Data
	r.i++
	if len(row) != len(r.cols) {
		return fmt.Errorf("athena: row has %d values, want %d", len(row), len(r.cols))
	}
	for j, cell := range row {
		if cell.VarCharValue == nil {
			dest[j] = nil
			continue
		}
		v, err := convert(r.cols[j].Type, *cell.VarCharValue)
		if err != nil {
			return fmt.Errorf("athena: column %q: %w", r.cols[j].Name, err)
		}
		dest[j] = v
	}
	return nil
}

func convert(typ, s string) (driver.Value, error) {
	switch strings.ToLower(typ) {
	case "tinyint", "smallint", "integer", "bigint":
		return strconv.ParseInt(s, 10, 64)
	case "float", "real", "double":
		switch s {
		case "NaN":
			return math.NaN(), nil
		case "Infinity":
			return math.Inf(1), nil
		case "-Infinity":
			return math.Inf(-1), nil
		}
		return strconv.ParseFloat(s, 64)
	case "boolean":
		return strconv.ParseBool(s)
	case "date":
		return time.Parse("2006-01-02", s)
	case "timestamp":
		return time.Parse("2006-01-02 15:04:05.999999999", s)
	case "timestamp with time zone":
		i := strings.LastIndexByte(s, ' ')
		if i < 0 {
			return nil, fmt.Errorf("bad timestamp %q", s)
		}
		loc := time.UTC
		if zone := s[i+1:]; zone != "UTC" {
			l, err := time.LoadLocation(zone)
			if err != nil {
				return nil, fmt.Errorf("unknown time zone %q", zone)
			}
			loc = l
		}
		t, err := time.ParseInLocation("2006-01-02 15:04:05.999999999", s[:i], loc)
		return t.UTC(), err
	}
	return s, nil
}
