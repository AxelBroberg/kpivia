// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/google/uuid"

	"github.com/AxelBroberg/kpivia/internal/api/gen"
	"github.com/AxelBroberg/kpivia/internal/auth"
	"github.com/AxelBroberg/kpivia/internal/authz"
	"github.com/AxelBroberg/kpivia/internal/extract/route"
	"github.com/AxelBroberg/kpivia/internal/grid"
	"github.com/AxelBroberg/kpivia/internal/platform/logging"
	"github.com/AxelBroberg/kpivia/internal/query"
	"github.com/AxelBroberg/kpivia/internal/semantic"
	"github.com/AxelBroberg/kpivia/internal/semantic/dialect"
	"github.com/AxelBroberg/kpivia/internal/semantic/dialect/postgres"
)

// gridBaseRows caps the rows of a grid's base query. Aggregates over a
// truncated base would be wrong, so this is far above the 10 000 rows of an
// ordinary semantic query; the data source's own statement and row limits
// still apply.
const gridBaseRows = 1_000_000

// gridPreviewRows is the sample a preview runs on: big enough for the shape of
// the answer, small enough to come back in well under a second (#151).
const gridPreviewRows = 100_000

// RunGridQuery runs a spreadsheet-style analysis: the semantic base is
// compiled with the caller's data policies, the steps wrap it, and the whole
// statement runs on the base's data source (ADR-0013).
func (s *Server) RunGridQuery(ctx context.Context, r gen.RunGridQueryRequestObject) (gen.RunGridQueryResponseObject, error) {
	st, err := s.semanticStore()
	if err != nil {
		return nil, err
	}
	if s.deps.Queries == nil {
		return nil, errNoQueries
	}
	if s.deps.DataSources == nil || s.deps.AuthzService == nil {
		return nil, errNoSemantic
	}
	gq, err := gridQueryFromAPI(r.Body)
	if err != nil {
		return nil, clientError(http.StatusBadRequest, err.Error())
	}
	p, err := st.Project(ctx)
	if err != nil {
		return nil, err
	}
	name, err := queryDataSource(p, &gq.Base)
	if err != nil {
		return nil, err
	}
	src, err := s.dataSourceByName(ctx, name)
	if err != nil {
		return nil, err
	}
	if err := s.requireDataSource(ctx, authz.LevelView, src.ID); err != nil {
		return nil, err
	}
	d, err := s.dialectOf(src.Kind)
	if err != nil {
		return nil, err
	}

	// Policies fail closed: without a signed-in user there is no principal.
	user, ok := auth.CurrentUser(ctx)
	if !ok {
		return nil, authz.ErrDenied
	}
	pc, err := s.deps.AuthzService.PolicyContext(ctx, user.ID)
	if err != nil {
		return nil, err
	}
	pol, err := st.Policies(ctx)
	if err != nil {
		return nil, err
	}
	copts := semantic.CompileOptions{
		MaxRows:  gridBaseRows,
		Policies: pol.Set,
		Principal: &semantic.Principal{
			UserID: user.ID.String(), Groups: pc.Groups, Attributes: pc.Attributes, Unrestricted: pc.Unrestricted,
		},
	}
	// A fresh extract that covers the base answers instead of the source: the
	// same policies are compiled in, and the steps then run in DuckDB.
	var xroute *query.Route
	var base *semantic.Compiled
	servedFrom := "live"
	if dec := s.deps.ExtractRouter.Plan(ctx, route.Input{
		Project: p, Query: &gq.Base, DataSourceID: src.ID, DataSourceName: src.Name, Options: copts,
	}); dec != nil {
		if dd, ok := dialect.ByName("duckdb"); ok {
			base, d, xroute, servedFrom = dec.Compiled, dd, dec.Route, "extract"
		}
	}
	if base == nil {
		base, err = semantic.Compile(p, d, &gq.Base, copts)
		if err != nil {
			return nil, err
		}
	}

	var res *grid.Result
	opts := grid.Options{PivotKeys: map[string]grid.PivotKeys{}}
	if gq.Preview {
		opts.SampleRows = gridPreviewRows
	}
	// Each pivot step first needs its column keys, found by a bounded query
	// that runs under the same policies as the base.
	for attempt := 0; ; attempt++ {
		res, err = grid.Compile(base, d, gq, opts)
		var need *grid.NeedPivotKeys
		if !errors.As(err, &need) {
			break
		}
		if attempt >= len(gq.Steps) {
			return nil, clientError(http.StatusUnprocessableEntity, "pivot column keys could not be resolved")
		}
		keys, kerr := s.pivotKeys(ctx, src.ID, xroute, need)
		if kerr != nil {
			return nil, kerr
		}
		opts.PivotKeys[need.StepID] = keys
	}
	if err != nil {
		var se *grid.StepError
		if errors.As(err, &se) {
			return gridFailure{steps: gq.Steps, failed: se}, nil
		}
		if errors.Is(err, semantic.ErrUnsupported) {
			return nil, clientError(http.StatusUnprocessableEntity, err.Error())
		}
		var dg *grid.Diagnostic
		if errors.As(err, &dg) {
			return nil, clientError(http.StatusUnprocessableEntity, dg.Message)
		}
		return nil, err
	}

	// The row count is best effort: a failure to count does not fail the page.
	// A preview has no total: it would only count the sample.
	var total *int64
	if !res.Sampled {
		if cx, err := s.deps.Queries.Run(ctx, s.principal(ctx), query.Request{DataSourceID: src.ID, SQL: res.CountSQL, Args: res.Args, Route: xroute}); err == nil {
			total = readCount(ctx, cx)
		} else {
			logging.FromContext(ctx).Warn("grid row count failed", "error", err.Error())
		}
	}

	// The request context reaches the source: when the client abandons this
	// request (it was superseded by a newer edit) the running statement is
	// cancelled there, not left to finish.
	x, err := s.deps.Queries.Run(ctx, s.principal(ctx), query.Request{DataSourceID: src.ID, SQL: res.SQL, Args: res.Args, Route: xroute})
	if err != nil {
		return nil, queryError(err)
	}
	out := gridSuccess{jsonResult: jsonResult{x: x, ctx: ctx}, res: res, steps: gq.Steps, total: total, servedFrom: servedFrom, warnings: grid.CostWarnings(gq)}
	if gq.Explain {
		execution := "database"
		if servedFrom == "extract" {
			execution = "duckdb"
		}
		out.plan = &gridPlan{Execution: execution, SQL: res.SQL, Dialect: d.Name()}
	}
	return out, nil
}

// pivotKeys runs a pivot's key-discovery query and returns the keys it found.
func (s *Server) pivotKeys(ctx context.Context, sourceID uuid.UUID, xroute *query.Route, need *grid.NeedPivotKeys) (grid.PivotKeys, error) {
	x, err := s.deps.Queries.Run(ctx, s.principal(ctx), query.Request{DataSourceID: sourceID, SQL: need.SQL, Args: need.Args, Route: xroute})
	if err != nil {
		return grid.PivotKeys{}, queryError(err)
	}
	defer func() { _ = x.Close(ctx) }()
	data := make([][]any, len(need.Dims))
	for x.Stream.Next() {
		data = query.AppendColumns(data, x.Stream.RecordBatch())
	}
	if err := x.Stream.Err(); err != nil {
		return grid.PivotKeys{}, queryError(err)
	}
	var keys [][]any
	if len(data) > 0 {
		for r := range data[0] {
			k := make([]any, len(data))
			for c := range data {
				k[c] = data[c][r]
			}
			keys = append(keys, k)
		}
	}
	return grid.PivotKeys{Keys: keys}, nil
}

func readCount(ctx context.Context, x *query.Execution) *int64 {
	defer func() { _ = x.Close(ctx) }()
	data := [][]any{{}}
	for x.Stream.Next() {
		data = query.AppendColumns(data, x.Stream.RecordBatch())
	}
	if x.Stream.Err() != nil || len(data) == 0 || len(data[0]) == 0 {
		return nil
	}
	n, ok := cellInt(data[0][0])
	if !ok {
		return nil
	}
	return &n
}

func cellInt(v any) (int64, bool) {
	switch n := v.(type) {
	case int64:
		return n, true
	case int:
		return int64(n), true
	case float64:
		return int64(n), true
	case json.Number:
		i, err := n.Int64()
		return i, err == nil
	case string: // large integers are strings in the QueryResult encoding
		var i int64
		if err := json.Unmarshal([]byte(n), &i); err != nil {
			return 0, false
		}
		return i, true
	}
	return 0, false
}

// gridQueryFromAPI maps the request onto grid.Query. The base goes through
// the semantic mapper; the steps share their JSON field names with the spec.
func gridQueryFromAPI(in *gen.GridQuery) (*grid.Query, error) {
	if in == nil {
		return nil, errors.New("the request body is required")
	}
	base, err := queryFromAPI(in.Base)
	if err != nil {
		return nil, err
	}
	raw, err := json.Marshal(in)
	if err != nil {
		return nil, err
	}
	var q grid.Query
	dec := json.NewDecoder(bytes.NewReader(raw))
	if err := dec.Decode(&q); err != nil {
		return nil, err
	}
	q.Base = *base
	if err := q.Validate(); err != nil {
		return nil, err
	}
	return &q, nil
}

type gridPlan struct {
	Execution string `json:"execution"`
	SQL       string `json:"sql,omitempty"`
	Dialect   string `json:"dialect,omitempty"`
}

type gridColumnJSON struct {
	Name       string `json:"name"`
	Type       string `json:"type"`
	Origin     string `json:"origin"`
	StepID     string `json:"stepId,omitempty"`
	Expression string `json:"expression,omitempty"`
	IsGroup    bool   `json:"isGroup,omitempty"`
}

type gridDiagnosticJSON struct {
	Severity   string `json:"severity"`
	Code       string `json:"code"`
	Message    string `json:"message"`
	Field      string `json:"field,omitempty"`
	Start      *int   `json:"start,omitempty"`
	End        *int   `json:"end,omitempty"`
	Suggestion string `json:"suggestion,omitempty"`
}

type gridStepJSON struct {
	ID     string              `json:"id"`
	Status string              `json:"status"`
	Error  *gridDiagnosticJSON `json:"error,omitempty"`
}

type gridRowKind struct {
	Kind  string `json:"kind"`
	Level *int   `json:"level,omitempty"`
}

type gridResultJSON struct {
	Result    resultJSON       `json:"result"`
	Columns   []gridColumnJSON `json:"columns"`
	RowKinds  []gridRowKind    `json:"rowKinds,omitempty"`
	Steps     []gridStepJSON   `json:"steps"`
	TotalRows *int64           `json:"totalRows,omitempty"`
	Plan      *gridPlan        `json:"plan,omitempty"`
	Pivot     *gridPivotJSON   `json:"pivot,omitempty"`
	// Approximate is true for a sampled preview.
	Approximate bool              `json:"approximate,omitempty"`
	ServedFrom  string            `json:"servedFrom,omitempty"`
	Warnings    []gridWarningJSON `json:"warnings,omitempty"`
}

type gridWarningJSON struct {
	StepID  string `json:"stepId"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

type gridPivotJSON struct {
	RowColumns       []string        `json:"rowColumns"`
	Cells            []gridPivotCell `json:"cells"`
	TruncatedColumns *int            `json:"truncatedColumns,omitempty"`
}

type gridPivotCell struct {
	Column string `json:"column"`
	Value  string `json:"value"`
	Key    []any  `json:"key"`
	Total  *bool  `json:"total,omitempty"`
}

func diagJSON(d *grid.Diagnostic) *gridDiagnosticJSON {
	out := &gridDiagnosticJSON{Severity: d.Severity, Code: d.Code, Message: d.Message, Field: d.Field, Suggestion: d.Suggestion}
	if d.Start != 0 || d.End != 0 {
		s, e := d.Start, d.End
		out.Start, out.End = &s, &e
	}
	return out
}

func resultType(t semantic.DataType) string {
	switch t {
	case semantic.TypeString, semantic.TypeInteger, semantic.TypeDecimal, semantic.TypeFloat, semantic.TypeBoolean,
		semantic.TypeDate, semantic.TypeTimestamp, semantic.TypeJSON:
		return string(t)
	case semantic.TypeTimestampTZ:
		return "timestamp"
	}
	return "unknown"
}

func stepStatuses(steps []grid.Step, failed *grid.StepError) []gridStepJSON {
	out := make([]gridStepJSON, len(steps))
	after := false
	for i, st := range steps {
		switch {
		case st.Disabled:
			out[i] = gridStepJSON{ID: st.ID, Status: "disabled"}
		case failed != nil && st.ID == failed.StepID:
			out[i] = gridStepJSON{ID: st.ID, Status: "error", Error: diagJSON(failed.Diag)}
			after = true
		case after:
			out[i] = gridStepJSON{ID: st.ID, Status: "skipped"}
		default:
			out[i] = gridStepJSON{ID: st.ID, Status: "ok"}
		}
	}
	return out
}

// gridFailure answers 200 with the failing step's diagnostic, so the UI can
// mark the step and the formula position instead of showing a bare error.
type gridFailure struct {
	steps  []grid.Step
	failed *grid.StepError
}

func (g gridFailure) VisitRunGridQueryResponse(w http.ResponseWriter) error {
	res := gridResultJSON{
		Result:  resultJSON{Columns: []resultColumn{}, Data: [][]any{}},
		Columns: []gridColumnJSON{},
		Steps:   stepStatuses(g.steps, g.failed),
	}
	if g.failed.StepID == "" { // a failure of the whole query, e.g. totals without a group
		res.Steps = append(res.Steps, gridStepJSON{ID: "query", Status: "error", Error: diagJSON(g.failed.Diag)})
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	return json.NewEncoder(w).Encode(res)
}

type gridSuccess struct {
	jsonResult
	res   *grid.Result
	steps []grid.Step
	total *int64
	plan  *gridPlan

	servedFrom string
	warnings   []grid.CostWarning
}

func (g gridSuccess) VisitRunGridQueryResponse(w http.ResponseWriter) error {
	x := g.x
	defer func() { _ = x.Close(g.ctx) }()
	extendDeadline(w)
	cols := columnsJSON(x, nil)
	data := make([][]any, len(cols))
	for i := range data {
		data[i] = []any{}
	}
	for x.Stream.Next() {
		data = query.AppendColumns(data, x.Stream.RecordBatch())
	}
	if err := x.Stream.Err(); err != nil {
		writeQueryProblem(g.ctx, w, err)
		return nil
	}

	var kinds []gridRowKind
	if li := g.res.LevelIndex; li >= 0 && li < len(data) {
		levels := data[li]
		kinds = make([]gridRowKind, len(levels))
		for i, v := range levels {
			l64, _ := cellInt(v)
			l := int(l64)
			switch {
			case l >= g.res.GroupLevels:
				kinds[i] = gridRowKind{Kind: "data"}
			case l == 0:
				kinds[i] = gridRowKind{Kind: "grandTotal", Level: &l}
			default:
				kinds[i] = gridRowKind{Kind: "subtotal", Level: &l}
			}
		}
		data, cols = data[:li], cols[:li]
	}
	rows := x.Rows()
	out := gridResultJSON{
		Result: resultJSON{
			QueryID: x.ID.String(), Columns: cols, Data: data, RowCount: rows,
			Truncated: x.Stream.Truncated(), DurationMs: x.Duration().Milliseconds(),
			Cached: x.Cached, CachedAt: cachedAt(x),
		},
		RowKinds:  kinds,
		Steps:     stepStatuses(g.steps, nil),
		TotalRows: g.total,
		Plan:      g.plan,

		Approximate: g.res.Sampled,
		ServedFrom:  g.servedFrom,
	}
	for _, w := range g.warnings {
		out.Warnings = append(out.Warnings, gridWarningJSON{StepID: w.StepID, Code: w.Code, Message: w.Message})
	}
	if pv := g.res.Pivot; pv != nil {
		pj := &gridPivotJSON{RowColumns: pv.RowColumns, Cells: []gridPivotCell{}}
		if pj.RowColumns == nil {
			pj.RowColumns = []string{}
		}
		if pv.TruncatedColumns > 0 {
			n := pv.TruncatedColumns
			pj.TruncatedColumns = &n
		}
		for _, c := range pv.Cells {
			pc := gridPivotCell{Column: c.Column, Value: c.Value, Key: []any{}}
			for _, k := range c.Key {
				pc.Key = append(pc.Key, previewValue(k))
			}
			if c.Total {
				t := true
				pc.Total = &t
			}
			pj.Cells = append(pj.Cells, pc)
		}
		out.Pivot = pj
	}
	for _, c := range g.res.Columns {
		out.Columns = append(out.Columns, gridColumnJSON{
			Name: c.Name, Type: resultType(c.Type), Origin: c.Origin, StepID: c.StepID, Expression: c.Expression, IsGroup: c.IsGroup,
		})
	}
	// Results carry the engine's own column types; the declared ones above are
	// for display (aggregates keep their declared kind even when the source
	// reports a wider numeric type).
	for i := range out.Columns {
		if i < len(cols) {
			out.Columns[i].Type = cols[i].Type
		}
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	return json.NewEncoder(w).Encode(out)
}

// CheckGridFormula type-checks one formula without running anything.
func (s *Server) CheckGridFormula(_ context.Context, r gen.CheckGridFormulaRequestObject) (gen.CheckGridFormulaResponseObject, error) {
	b := r.Body
	if b == nil {
		return nil, clientError(http.StatusBadRequest, "The request body is required.")
	}
	if len(b.Columns) > 1024 || len(b.Expression) > grid.MaxFormulaLen {
		return nil, clientError(http.StatusBadRequest, "The formula or the column list is too large.")
	}
	in := grid.CheckInput{Expression: b.Expression, Context: string(deref(b.Context)), Cursor: -1}
	if b.Cursor != nil {
		in.Cursor = *b.Cursor
	}
	for _, c := range b.Columns {
		in.Columns = append(in.Columns, grid.Column{Name: c.Name, Type: semanticType(string(c.Type))})
	}
	res := grid.Check(postgres.New(), in)

	out := gen.GridFormulaCheck{Valid: res.Valid, Diagnostics: []gen.GridDiagnostic{}}
	for _, d := range res.Diagnostics {
		out.Diagnostics = append(out.Diagnostics, apiDiagnostic(d))
	}
	if res.Valid {
		t := gen.ResultColumnType(resultType(res.Type))
		k := gen.GridFormulaCheckKind(res.Kind)
		out.Type, out.Kind = &t, &k
	}
	if res.References != nil {
		out.References = &res.References
	}
	if res.Explanation != "" {
		out.Explanation = &res.Explanation
	}
	if len(res.Completions) > 0 {
		cs := make([]struct {
			Detail *string                             `json:"detail,omitempty"`
			Insert *string                             `json:"insert,omitempty"`
			Kind   gen.GridFormulaCheckCompletionsKind `json:"kind"`
			Label  string                              `json:"label"`
		}, len(res.Completions))
		for i, c := range res.Completions {
			cs[i].Label, cs[i].Kind = c.Label, gen.GridFormulaCheckCompletionsKind(c.Kind)
			if c.Detail != "" {
				d := c.Detail
				cs[i].Detail = &d
			}
			if c.Insert != "" {
				in := c.Insert
				cs[i].Insert = &in
			}
		}
		out.Completions = &cs
	}
	return gen.CheckGridFormula200JSONResponse(out), nil
}

func apiDiagnostic(d grid.Diagnostic) gen.GridDiagnostic {
	out := gen.GridDiagnostic{Code: d.Code, Message: d.Message, Severity: gen.GridDiagnosticSeverity(d.Severity)}
	if d.Field != "" {
		out.Field = &d.Field
	}
	if d.Start != 0 || d.End != 0 {
		s, e := d.Start, d.End
		out.Start, out.End = &s, &e
	}
	if d.Suggestion != "" {
		out.Suggestion = &d.Suggestion
	}
	return out
}

func semanticType(t string) semantic.DataType {
	switch t {
	case "string", "integer", "decimal", "float", "boolean", "date", "timestamp", "json":
		return semantic.DataType(t)
	}
	return semantic.TypeUnknown
}

// ListGridFunctions lists the formula function library.
func (s *Server) ListGridFunctions(context.Context, gen.ListGridFunctionsRequestObject) (gen.ListGridFunctionsResponseObject, error) {
	out := gen.GridFunctionList{Version: grid.LibraryVersion, Functions: []gen.GridFunction{}}
	for _, f := range grid.Functions() {
		g := gen.GridFunction{
			Name: f.Name, Category: gen.GridFunctionCategory(f.Category), Kind: gen.GridFunctionKind(f.Kind),
			Summary: f.Summary, Signature: f.Signature,
		}
		if f.Returns != "" {
			r := f.Returns
			g.Returns = &r
		}
		if len(f.Aliases) > 0 {
			a := f.Aliases
			g.Aliases = &a
		}
		if f.Fallback != "" {
			fb := f.Fallback
			g.Fallback = &fb
		}
		if len(f.Args) > 0 {
			args := make([]struct {
				Description *string `json:"description,omitempty"`
				Name        string  `json:"name"`
				Optional    *bool   `json:"optional,omitempty"`
				Type        string  `json:"type"`
				Variadic    *bool   `json:"variadic,omitempty"`
			}, len(f.Args))
			for i, a := range f.Args {
				args[i].Name, args[i].Type = a.Name, a.Type
				if a.Description != "" {
					d := a.Description
					args[i].Description = &d
				}
				if a.Optional {
					t := true
					args[i].Optional = &t
				}
				if a.Variadic {
					t := true
					args[i].Variadic = &t
				}
			}
			g.Args = &args
		}
		if len(f.Examples) > 0 {
			ex := make([]struct {
				Description *string `json:"description,omitempty"`
				Formula     string  `json:"formula"`
			}, len(f.Examples))
			for i, e := range f.Examples {
				ex[i].Formula = e.Formula
				if e.Description != "" {
					d := e.Description
					ex[i].Description = &d
				}
			}
			g.Examples = &ex
		}
		out.Functions = append(out.Functions, g)
	}
	return gen.ListGridFunctions200JSONResponse(out), nil
}
