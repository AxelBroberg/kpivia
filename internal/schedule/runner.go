// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package schedule

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/AxelBroberg/kpivia/internal/authz"
	"github.com/AxelBroberg/kpivia/internal/content"
	"github.com/AxelBroberg/kpivia/internal/query"
)

// ErrUnsupported means the question cannot be run by the scheduler yet (for
// example semantic questions before the semantic query endpoint exists).
var ErrUnsupported = errors.New("schedule: question kind not supported")

// Runner evaluates a question as the subject carried by ctx.
type Runner interface {
	Run(ctx context.Context, q content.Item, maxRows int64) (*Table, error)
}

// ReportRenderer renders a paginated report as a PDF for the subject carried
// by ctx. The item was read as that subject, and rendering runs its dataset
// with that subject's data permissions, so a recipient never receives more
// than the report would show them.
type ReportRenderer interface {
	RenderPDF(ctx context.Context, item content.Item) ([]byte, error)
	// RenderTable returns the report's dataset for a CSV or Excel attachment.
	RenderTable(ctx context.Context, item content.Item) (*Table, error)
	// RenderDocument prints a document, all its report tabs, as a PDF.
	RenderDocument(ctx context.Context, item content.Item) ([]byte, error)
	// DocumentTable is the result behind one table or chart of a document.
	DocumentTable(ctx context.Context, item content.Item, blockID string) (*Table, error)
}

// SQLRunner runs SQL questions through the query engine. The subject in ctx
// must be able to view the data source; the check happens here so that no
// caller can forget it.
type SQLRunner struct {
	Engine    *query.Engine
	Checker   authz.Checker
	Principal func(ctx context.Context) query.Principal
}

// DataSourceResource is the authz resource type of data sources.
const dataSourceResource = "datasource"

// Run implements Runner.
func (r SQLRunner) Run(ctx context.Context, q content.Item, maxRows int64) (*Table, error) {
	var d struct {
		Kind         string    `json:"kind"`
		DataSourceID uuid.UUID `json:"dataSourceId"`
		SQL          string    `json:"sql"`
	}
	if err := json.Unmarshal(q.Definition, &d); err != nil {
		return nil, fmt.Errorf("schedule: question definition: %w", err)
	}
	if d.Kind != content.QuestionSQL {
		return nil, ErrUnsupported
	}
	if err := r.Checker.RequireResource(ctx, authz.LevelView, authz.Resource{Type: dataSourceResource, ID: d.DataSourceID}); err != nil {
		return nil, err
	}
	x, err := r.Engine.Run(ctx, r.Principal(ctx), query.Request{DataSourceID: d.DataSourceID, SQL: d.SQL, MaxRows: maxRows})
	if err != nil {
		return nil, err
	}
	return CollectTable(ctx, x)
}

// Warmer refreshes a question's cached result for the subject in ctx.
type Warmer interface {
	Warm(ctx context.Context, q content.Item, ttl time.Duration) error
}

// Warm implements Warmer: it runs the query bypassing the cached copy and
// reads it in full, so that the engine stores a fresh result under the
// subject's cache partition.
func (r SQLRunner) Warm(ctx context.Context, q content.Item, ttl time.Duration) error {
	var d struct {
		Kind         string    `json:"kind"`
		DataSourceID uuid.UUID `json:"dataSourceId"`
		SQL          string    `json:"sql"`
	}
	if err := json.Unmarshal(q.Definition, &d); err != nil {
		return fmt.Errorf("schedule: question definition: %w", err)
	}
	if d.Kind != content.QuestionSQL {
		return ErrUnsupported
	}
	if err := r.Checker.RequireResource(ctx, authz.LevelView, authz.Resource{Type: dataSourceResource, ID: d.DataSourceID}); err != nil {
		return err
	}
	x, err := r.Engine.Run(ctx, r.Principal(ctx), query.Request{DataSourceID: d.DataSourceID, SQL: d.SQL, Cache: query.CacheRefresh, CacheTTL: ttl})
	if err != nil {
		return err
	}
	return Drain(ctx, x)
}

// CollectTable reads an execution to the end into a Table and closes it.
func CollectTable(ctx context.Context, x *query.Execution) (*Table, error) {
	defer func() { _ = x.Close(ctx) }()
	cols := query.Columns(x.Schema())
	data := make([][]any, len(cols))
	for i := range data {
		data[i] = []any{}
	}
	for x.Stream.Next() {
		data = query.AppendColumns(data, x.Stream.RecordBatch())
	}
	if err := x.Stream.Err(); err != nil {
		return nil, err
	}
	return &Table{Columns: cols, Data: data, Rows: x.Rows(), Truncated: x.Stream.Truncated()}, nil
}

// Drain reads an execution to the end, discarding the rows, and closes it.
func Drain(ctx context.Context, x *query.Execution) error {
	defer func() { _ = x.Close(ctx) }()
	for x.Stream.Next() {
	}
	return x.Stream.Err()
}

// Chain tries each runner in turn and moves on when one answers
// ErrUnsupported, so SQL and semantic questions each reach their runner.
// Runners that are also Warmers are chained for Warm in the same way.
type Chain []Runner

// Run implements Runner.
func (c Chain) Run(ctx context.Context, q content.Item, maxRows int64) (*Table, error) {
	for _, r := range c {
		t, err := r.Run(ctx, q, maxRows)
		if errors.Is(err, ErrUnsupported) {
			continue
		}
		return t, err
	}
	return nil, ErrUnsupported
}

// Warm implements Warmer.
func (c Chain) Warm(ctx context.Context, q content.Item, ttl time.Duration) error {
	for _, r := range c {
		w, ok := r.(Warmer)
		if !ok {
			continue
		}
		err := w.Warm(ctx, q, ttl)
		if errors.Is(err, ErrUnsupported) {
			continue
		}
		return err
	}
	return ErrUnsupported
}
