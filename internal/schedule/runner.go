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
	defer func() { _ = x.Close(ctx) }()
	for x.Stream.Next() {
	}
	return x.Stream.Err()
}
