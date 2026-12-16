// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package bigquery

import (
	"bytes"
	"context"
	"crypto/rand"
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
)

// This file is a minimal database/sql driver over the BigQuery REST API
// (jobs.insert, jobs.getQueryResults, jobs.cancel). It avoids the Google
// Cloud client libraries and their dependency tree; the connector reuses
// internal/datasource/sqlexec for Arrow conversion. Jobs are created with
// a client-chosen job ID, so cancelling the context can always cancel the
// job at the source, even before the insert call has returned.

const (
	maxResponseBytes = 256 << 20
	pageSize         = 10000
)

type apiConfig struct {
	baseURL  string // https://bigquery.googleapis.com
	tokens   *tokenSource
	http     *http.Client
	project  string
	dataset  string
	location string
	maxBytes int64         // maximumBytesBilled; 0 means unlimited
	timeout  time.Duration // job timeout
}

type apiConnector struct{ cfg apiConfig }

func (c *apiConnector) Connect(context.Context) (driver.Conn, error) {
	return &apiConn{cfg: c.cfg}, nil
}
func (c *apiConnector) Driver() driver.Driver { return nil }

type apiConn struct{ cfg apiConfig }

func (c *apiConn) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("bigquery: prepare not supported")
}
func (c *apiConn) Close() error { return nil }
func (c *apiConn) Begin() (driver.Tx, error) {
	return nil, errors.New("bigquery: transactions not supported")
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
var ErrNotReadOnly = errors.New("bigquery: only read-only statements are allowed")

// checkReadOnly accepts SELECT, WITH and parenthesised queries. BigQuery has
// no read-only mode; the service account's IAM roles are the real
// protection (BigQuery Data Viewer and Job User).
func checkReadOnly(query string) error {
	q := strings.TrimLeft(query, " \t\r\n")
	for strings.HasPrefix(q, "--") || strings.HasPrefix(q, "#") || strings.HasPrefix(q, "/*") {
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
	for _, p := range []string{"SELECT", "WITH"} {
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

// APIError is an error reported by BigQuery.
type APIError struct {
	HTTPStatus int
	Reason     string
	Message    string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("bigquery: %s (%s, http %d)", e.Message, e.Reason, e.HTTPStatus)
}

func (c *apiConn) do(ctx context.Context, method, path string, query url.Values, body, out any) error {
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rd = bytes.NewReader(b)
	}
	u := c.cfg.baseURL + path
	if len(query) > 0 {
		u += "?" + query.Encode()
	}
	tok, err := c.cfg.tokens.Token(ctx)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, method, u, rd) // #nosec G704 -- host is fixed by the connection config; the egress dialer enforces the policy
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+tok)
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
		return errors.New("bigquery: response too large")
	}
	if resp.StatusCode >= 300 {
		var e struct {
			Error struct {
				Message string `json:"message"`
				Errors  []struct {
					Reason string `json:"reason"`
				} `json:"errors"`
			} `json:"error"`
		}
		_ = json.Unmarshal(raw, &e)
		ae := &APIError{HTTPStatus: resp.StatusCode, Message: e.Error.Message}
		if len(e.Error.Errors) > 0 {
			ae.Reason = e.Error.Errors[0].Reason
		}
		return ae
	}
	if out != nil {
		if err := json.Unmarshal(raw, out); err != nil {
			return fmt.Errorf("bigquery: invalid response: %w", err)
		}
	}
	return nil
}

type queryParameter struct {
	ParameterType  map[string]string `json:"parameterType"`
	ParameterValue map[string]any    `json:"parameterValue"`
}

func bindArgs(args []driver.NamedValue) ([]queryParameter, error) {
	out := make([]queryParameter, len(args))
	for i, a := range args {
		typ, val := "STRING", any(nil)
		switch v := a.Value.(type) {
		case nil:
		case int64:
			typ, val = "INT64", strconv.FormatInt(v, 10)
		case float64:
			typ, val = "FLOAT64", strconv.FormatFloat(v, 'g', -1, 64)
		case bool:
			typ, val = "BOOL", strconv.FormatBool(v)
		case string:
			val = v
		case []byte:
			typ, val = "BYTES", base64.StdEncoding.EncodeToString(v)
		case time.Time:
			typ, val = "TIMESTAMP", v.UTC().Format(time.RFC3339Nano)
		default:
			return nil, fmt.Errorf("bigquery: unsupported argument type %T", a.Value)
		}
		out[i] = queryParameter{ParameterType: map[string]string{"type": typ}, ParameterValue: map[string]any{"value": val}}
	}
	return out, nil
}

type schemaField struct {
	Name      string        `json:"name"`
	Type      string        `json:"type"`
	Mode      string        `json:"mode"`
	Precision string        `json:"precision"`
	Scale     string        `json:"scale"`
	Fields    []schemaField `json:"fields"`
}

type queryResults struct {
	JobComplete  bool `json:"jobComplete"`
	JobReference struct {
		Location string `json:"location"`
	} `json:"jobReference"`
	Schema struct {
		Fields []schemaField `json:"fields"`
	} `json:"schema"`
	Rows      []struct{ F []cell } `json:"rows"`
	PageToken string               `json:"pageToken"`
}

type cell struct {
	V json.RawMessage `json:"v"`
}

func newJobID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return "kpivia_" + hex.EncodeToString(b[:]), nil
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
	jobID, err := newJobID()
	if err != nil {
		return nil, err
	}
	q := map[string]any{
		"query": query, "useLegacySql": false, "useQueryCache": true,
		"parameterMode": "POSITIONAL", "queryParameters": params,
	}
	if len(params) == 0 {
		delete(q, "parameterMode")
		delete(q, "queryParameters")
	}
	if c.cfg.maxBytes > 0 {
		q["maximumBytesBilled"] = strconv.FormatInt(c.cfg.maxBytes, 10)
	}
	if c.cfg.dataset != "" {
		q["defaultDataset"] = map[string]string{"projectId": c.cfg.project, "datasetId": c.cfg.dataset}
	}
	conf := map[string]any{"query": q, "labels": map[string]string{"kpivia": "1"}}
	if c.cfg.timeout > 0 {
		conf["jobTimeoutMs"] = strconv.FormatInt(c.cfg.timeout.Milliseconds(), 10)
	}
	ref := map[string]string{"projectId": c.cfg.project, "jobId": jobID}
	if c.cfg.location != "" {
		ref["location"] = c.cfg.location
	}
	var job struct {
		JobReference struct {
			Location string `json:"location"`
		} `json:"jobReference"`
	}
	path := "/bigquery/v2/projects/" + url.PathEscape(c.cfg.project) + "/jobs"
	if err := c.do(ctx, http.MethodPost, path, nil, map[string]any{"jobReference": ref, "configuration": conf}, &job); err != nil {
		if ctx.Err() != nil {
			c.cancel(jobID, c.cfg.location)
			return nil, ctx.Err()
		}
		return nil, err
	}
	loc := job.JobReference.Location
	if loc == "" {
		loc = c.cfg.location
	}
	r := &rows{ctx: ctx, conn: c, jobID: jobID, location: loc}
	for {
		res, err := c.results(ctx, jobID, loc, "")
		if err != nil {
			if ctx.Err() != nil {
				c.cancel(jobID, loc)
				return nil, ctx.Err()
			}
			return nil, err
		}
		if res.JobComplete {
			r.fields = res.Schema.Fields
			r.data, r.token = res.Rows, res.PageToken
			break
		}
	}
	if len(r.fields) == 0 {
		return nil, errors.New("bigquery: result has no schema")
	}
	return r, nil
}

func (c *apiConn) results(ctx context.Context, jobID, location, pageToken string) (*queryResults, error) {
	q := url.Values{"maxResults": {strconv.Itoa(pageSize)}, "timeoutMs": {"10000"}}
	if location != "" {
		q.Set("location", location)
	}
	if pageToken != "" {
		q.Set("pageToken", pageToken)
	}
	var res queryResults
	path := "/bigquery/v2/projects/" + url.PathEscape(c.cfg.project) + "/queries/" + url.PathEscape(jobID)
	if err := c.do(ctx, http.MethodGet, path, q, nil, &res); err != nil {
		return nil, err
	}
	return &res, nil
}

func (c *apiConn) cancel(jobID, location string) {
	ctx, stop := context.WithTimeout(context.Background(), 10*time.Second)
	defer stop()
	q := url.Values{}
	if location != "" {
		q.Set("location", location)
	}
	_ = c.do(ctx, http.MethodPost, "/bigquery/v2/projects/"+url.PathEscape(c.cfg.project)+"/jobs/"+url.PathEscape(jobID)+"/cancel", q, nil, nil)
}

type rows struct {
	ctx      context.Context
	conn     *apiConn
	jobID    string
	location string
	fields   []schemaField
	data     []struct{ F []cell }
	token    string
	i        int
}

func (r *rows) Columns() []string {
	out := make([]string, len(r.fields))
	for i, f := range r.fields {
		out[i] = f.Name
	}
	return out
}

func (r *rows) Close() error { return nil }

// ColumnTypeDatabaseTypeName implements driver.RowsColumnTypeDatabaseTypeName.
func (r *rows) ColumnTypeDatabaseTypeName(i int) string {
	f := r.fields[i]
	if strings.EqualFold(f.Mode, "REPEATED") {
		return "ARRAY"
	}
	return strings.ToUpper(f.Type)
}

// ColumnTypeNullable implements driver.RowsColumnTypeNullable.
func (r *rows) ColumnTypeNullable(i int) (bool, bool) {
	return !strings.EqualFold(r.fields[i].Mode, "REQUIRED"), true
}

// ColumnTypePrecisionScale implements driver.RowsColumnTypePrecisionScale.
func (r *rows) ColumnTypePrecisionScale(i int) (int64, int64, bool) {
	f := r.fields[i]
	switch strings.ToUpper(f.Type) {
	case "NUMERIC":
		p, s := int64(38), int64(9)
		if v, err := strconv.ParseInt(f.Precision, 10, 64); err == nil {
			p = v
		}
		if v, err := strconv.ParseInt(f.Scale, 10, 64); err == nil {
			s = v
		}
		return p, s, true
	}
	return 0, 0, false
}

func (r *rows) Next(dest []driver.Value) error {
	for r.i >= len(r.data) {
		if r.token == "" {
			return io.EOF
		}
		res, err := r.conn.results(r.ctx, r.jobID, r.location, r.token)
		if err != nil {
			return err
		}
		r.data, r.token, r.i = res.Rows, res.PageToken, 0
	}
	row := r.data[r.i].F
	r.i++
	if len(row) != len(r.fields) {
		return fmt.Errorf("bigquery: row has %d values, want %d", len(row), len(r.fields))
	}
	for j, c := range row {
		v, err := convert(r.fields[j], c.V)
		if err != nil {
			return fmt.Errorf("bigquery: column %q: %w", r.fields[j].Name, err)
		}
		dest[j] = v
	}
	return nil
}

func isNull(raw json.RawMessage) bool { return len(raw) == 0 || string(raw) == "null" }

// convert turns a BigQuery cell into a driver value.
func convert(f schemaField, raw json.RawMessage) (driver.Value, error) {
	if isNull(raw) {
		return nil, nil
	}
	if strings.EqualFold(f.Mode, "REPEATED") || strings.EqualFold(f.Type, "RECORD") || strings.EqualFold(f.Type, "STRUCT") {
		v, err := nested(f, raw)
		if err != nil {
			return nil, err
		}
		b, err := json.Marshal(v)
		return string(b), err
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return nil, fmt.Errorf("unexpected value %s", raw)
	}
	return scalar(f.Type, s)
}

func scalar(typ, s string) (driver.Value, error) {
	switch strings.ToUpper(typ) {
	case "INTEGER", "INT64":
		return strconv.ParseInt(s, 10, 64)
	case "FLOAT", "FLOAT64":
		switch s {
		case "Infinity":
			return math.Inf(1), nil
		case "-Infinity":
			return math.Inf(-1), nil
		case "NaN":
			return math.NaN(), nil
		}
		return strconv.ParseFloat(s, 64)
	case "BOOLEAN", "BOOL":
		return strconv.ParseBool(s)
	case "BYTES":
		return base64.StdEncoding.DecodeString(s)
	case "DATE":
		return time.Parse("2006-01-02", s)
	case "DATETIME":
		return time.Parse("2006-01-02T15:04:05.999999999", s)
	case "TIMESTAMP":
		f, err := strconv.ParseFloat(s, 64) // seconds, possibly "1.7E9"
		if err != nil {
			return nil, err
		}
		return time.UnixMicro(int64(math.Round(f * 1e6))).UTC(), nil
	}
	return s, nil // STRING, NUMERIC, BIGNUMERIC, TIME, JSON, GEOGRAPHY, INTERVAL
}

// nested decodes RECORD and REPEATED cells into plain Go values for JSON.
func nested(f schemaField, raw json.RawMessage) (any, error) {
	if isNull(raw) {
		return nil, nil
	}
	if strings.EqualFold(f.Mode, "REPEATED") {
		var items []cell
		if err := json.Unmarshal(raw, &items); err != nil {
			return nil, err
		}
		elem := f
		elem.Mode = ""
		out := make([]any, len(items))
		for i, it := range items {
			v, err := nested(elem, it.V)
			if err != nil {
				return nil, err
			}
			out[i] = v
		}
		return out, nil
	}
	if strings.EqualFold(f.Type, "RECORD") || strings.EqualFold(f.Type, "STRUCT") {
		var rec struct{ F []cell }
		if err := json.Unmarshal(raw, &rec); err != nil {
			return nil, err
		}
		out := make(map[string]any, len(f.Fields))
		for i, sub := range f.Fields {
			if i >= len(rec.F) {
				break
			}
			v, err := nested(sub, rec.F[i].V)
			if err != nil {
				return nil, err
			}
			out[sub.Name] = v
		}
		return out, nil
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return nil, err
	}
	v, err := scalar(f.Type, s)
	if err != nil {
		return nil, err
	}
	switch x := v.(type) {
	case time.Time:
		return x.Format(time.RFC3339Nano), nil
	case []byte:
		return base64.StdEncoding.EncodeToString(x), nil
	case float64:
		if math.IsNaN(x) || math.IsInf(x, 0) {
			return s, nil
		}
	}
	return v, nil
}
