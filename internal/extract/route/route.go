// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Package route decides whether a semantic query can be answered from an
// extract and, if so, compiles it against the extract (ADR-0010).
//
// There is still one enforcement point for data policies: the semantic
// compiler. The planner only swaps the model's table for the extract's table
// and compiles with the DuckDB dialect and the caller's policies, exactly as
// for a live source. Anything the planner is not sure about runs live.
package route

import (
	"context"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"

	"github.com/AxelBroberg/kpivia/internal/datasource"
	duckdbconn "github.com/AxelBroberg/kpivia/internal/datasource/connectors/duckdb"
	"github.com/AxelBroberg/kpivia/internal/extract"
	"github.com/AxelBroberg/kpivia/internal/extract/store"
	"github.com/AxelBroberg/kpivia/internal/query"
	"github.com/AxelBroberg/kpivia/internal/semantic"
	duckdialect "github.com/AxelBroberg/kpivia/internal/semantic/dialect/duckdb"
)

// Lookup returns the extracts and modes of a data source;
// *extract.Service implements it.
type Lookup interface {
	Routing(ctx context.Context, dataSourceID uuid.UUID, dataSourceName string) (extract.Routing, error)
	TouchUsed(ctx context.Context, id uuid.UUID) error
}

// Opener opens an extract generation read-only; *store.Manager implements it.
type Opener interface {
	Open(ctx context.Context, generation uuid.UUID) (*store.Reader, error)
}

// Router plans queries. A nil *Router never routes.
type Router struct {
	Lookup Lookup
	Opener Opener
	Logger *slog.Logger
	Now    func() time.Time
}

// Input is a semantic query to plan.
type Input struct {
	Project        *semantic.Project
	Query          *semantic.Query
	DataSourceID   uuid.UUID
	DataSourceName string
	// Options carry the caller's policies and principal, as for a live run.
	Options semantic.CompileOptions
}

// Decision is a query answered from an extract.
type Decision struct {
	Compiled *semantic.Compiled
	Route    *query.Route
}

// Table is where the planner expects an extract's rows: the generation is
// attached read-only as store.Alias and holds one table.
var table = semantic.TableRef{Catalog: store.Alias, Schema: "main", Name: extract.TableName}

const unroutable = "kpivia_unroutable"

// routed counts planned queries by where they were answered. The global meter
// is a no-op unless telemetry is configured.
var routed, _ = otel.Meter("github.com/AxelBroberg/kpivia/internal/extract/route").Int64Counter(
	"kpivia.extract.route", metric.WithDescription("Queries considered for an extract, by where they were served from."))

// Plan returns the extract decision for in, or nil when the query must run
// live. It never returns an error: every doubt means live.
func (r *Router) Plan(ctx context.Context, in Input) *Decision {
	if r == nil || r.Lookup == nil || r.Opener == nil || in.Project == nil || in.Query == nil {
		return nil
	}
	d, reason := r.plan(ctx, in)
	served := "live"
	if d != nil {
		served = "extract"
	}
	routed.Add(ctx, 1, metric.WithAttributes(attribute.String("served_from", served)))
	if d == nil && reason != "" && r.Logger != nil {
		r.Logger.DebugContext(ctx, "query not served from an extract", slog.String("reason", reason))
	}
	return d
}

func (r *Router) now() time.Time {
	if r.Now != nil {
		return r.Now()
	}
	return time.Now()
}

func (r *Router) plan(ctx context.Context, in Input) (*Decision, string) {
	name, ok := singleModel(in.Query)
	if !ok {
		return nil, "query reads more than one model"
	}
	model := in.Project.Model(name)
	if model == nil {
		return nil, "unknown model"
	}
	routing, err := r.Lookup.Routing(ctx, in.DataSourceID, in.DataSourceName)
	if err != nil {
		if r.Logger != nil {
			r.Logger.WarnContext(ctx, "extract routing lookup failed; running live", slog.Any("error", err))
		}
		return nil, "lookup failed"
	}
	mode := routing.ModeFor(name)
	if mode != extract.ModeAuto && mode != extract.ModeExtract {
		return nil, ""
	}
	c := pick(routing.Candidates, model)
	if c == nil {
		return nil, "no extract for the model"
	}
	if mode == extract.ModeAuto {
		if c.Filtered {
			return nil, "partial extracts are used only in extract mode"
		}
		if c.MaxStaleness > 0 && r.now().Sub(c.RefreshedAt) > c.MaxStaleness {
			return nil, "extract is older than its maximum staleness"
		}
	}
	if why := unsupported(model); why != "" {
		return nil, why
	}
	proj := rewrite(in.Project, model)
	comp, err := semantic.Compile(proj, duckdialect.New(), in.Query, in.Options)
	if err != nil {
		return nil, "compile for the extract failed"
	}
	if strings.Contains(comp.SQL, unroutable) {
		return nil, "query needs another model"
	}
	// A column the extract does not hold must not appear in the statement.
	lower := strings.ToLower(comp.SQL)
	for _, col := range missingColumns(model, c) {
		if strings.Contains(lower, quote(strings.ToLower(col))) {
			return nil, "the extract lacks column " + col
		}
	}
	rt := &query.Route{
		ExtractID: c.ExtractID, GenerationID: c.GenerationID, Generation: c.Generation,
		RefreshedAt: c.RefreshedAt, MaxStaleness: c.MaxStaleness,
		Open: r.opener(c.GenerationID),
		Used: func(ctx context.Context) { _ = r.Lookup.TouchUsed(ctx, c.ExtractID) },
	}
	return &Decision{Compiled: comp, Route: rt}, ""
}

func (r *Router) opener(gen uuid.UUID) func(context.Context, datasource.Query) (datasource.ResultStream, error) {
	return func(ctx context.Context, q datasource.Query) (datasource.ResultStream, error) {
		rd, err := r.Opener.Open(ctx, gen)
		if err != nil {
			return nil, err
		}
		var once sync.Once
		return duckdbconn.QueryDB(ctx, rd.DB, q, func() error {
			once.Do(rd.Close)
			return nil
		})
	}
}

// singleModel returns the one model a query reads. Queries across joined
// models run live: each extract is a single table.
func singleModel(q *semantic.Query) (string, bool) {
	name := ""
	var refs []string
	refs = append(refs, q.Measures...)
	refs = append(refs, q.Segments...)
	for _, d := range q.Dimensions {
		refs = append(refs, d.Field)
	}
	for _, f := range q.AllFilters() {
		refs = append(refs, f.Field)
	}
	for _, s := range q.Sort {
		refs = append(refs, s.Field)
	}
	for _, ref := range refs {
		mod, _, _ := strings.Cut(ref, ".")
		if name != "" && mod != name {
			return "", false
		}
		name = mod
	}
	return name, name != ""
}

// pick finds the extract built from model: from the model itself, or from
// the table it reads.
func pick(cands []extract.Candidate, m *semantic.Model) *extract.Candidate {
	var byTable *extract.Candidate
	for i := range cands {
		c := &cands[i]
		if c.Kind == "model" && c.ModelName == m.Name {
			return c
		}
		if c.Kind == "table" && byTable == nil && m.Table != nil && m.SQL == "" && m.Table.Catalog == "" &&
			strings.EqualFold(c.SourceTable, m.Table.Name) && strings.EqualFold(c.SourceSchema, m.Table.Schema) {
			byTable = c
		}
	}
	return byTable
}

// unsupported explains why a model cannot be compiled against an extract.
func unsupported(m *semantic.Model) string {
	for _, d := range m.Dimensions {
		if d.Expr != "" {
			return "dimension " + d.Name + " uses a raw SQL expression"
		}
	}
	for _, x := range m.Measures {
		if x.Expr != "" {
			return "measure " + x.Name + " uses a raw SQL expression"
		}
	}
	for _, x := range m.Metrics {
		for _, ref := range []string{x.Numerator, x.Denominator, x.Expr, x.Measure} {
			if strings.Contains(ref, ".") {
				return "metric " + x.Name + " reads another model"
			}
		}
	}
	return ""
}

// missingColumns lists the columns the model reads that the extract does not
// hold (for example columns denied to everyone are never extracted).
func missingColumns(m *semantic.Model, c *extract.Candidate) []string {
	if len(c.Columns) == 0 {
		return nil
	}
	have := map[string]bool{}
	for _, col := range c.Columns {
		have[strings.ToLower(col)] = true
	}
	var out []string
	add := func(col string) {
		if col != "" && !have[strings.ToLower(col)] {
			out = append(out, col)
		}
	}
	for _, d := range m.Dimensions {
		add(d.SourceColumn())
	}
	for _, x := range m.Measures {
		add(x.Column)
	}
	for _, j := range m.Joins {
		for _, k := range j.On {
			add(k.From)
		}
	}
	for _, col := range m.PrimaryKey {
		add(col)
	}
	return out
}

// rewrite returns a copy of p in which model reads the extract and every
// other model reads a table that cannot exist, so a query that unexpectedly
// reaches another model is detected instead of failing at run time.
func rewrite(p *semantic.Project, model *semantic.Model) *semantic.Project {
	out := *p
	out.Models = make([]*semantic.Model, len(p.Models))
	for i, m := range p.Models {
		cp := *m
		if m == model {
			t := table
			cp.Table, cp.SQL = &t, ""
			if sql := extractSQL(m); sql != "" {
				cp.Table, cp.SQL = nil, sql
			}
		} else {
			cp.Table, cp.SQL = &semantic.TableRef{Name: unroutable}, ""
		}
		out.Models[i] = &cp
	}
	return &out
}

// extractSQL adapts the extract's columns to what the dialect expects of
// the model's types: timestamps with time zone are stored as UTC wall-clock
// TIMESTAMP and must be read as TIMESTAMPTZ. Empty means read the table as is.
func extractSQL(m *semantic.Model) string {
	var repl []string
	seen := map[string]bool{}
	for _, d := range m.Dimensions {
		if d.Type == semantic.TypeTimestampTZ && d.Expr == "" && !seen[d.SourceColumn()] {
			seen[d.SourceColumn()] = true
			col := quote(d.SourceColumn())
			repl = append(repl, "timezone('UTC', "+col+") AS "+col)
		}
	}
	if len(repl) == 0 {
		return ""
	}
	return `SELECT * REPLACE (` + strings.Join(repl, ", ") + `) FROM "` + store.Alias + `"."main"."` + extract.TableName + `"`
}

func quote(s string) string { return `"` + strings.ReplaceAll(s, `"`, `""`) + `"` }
