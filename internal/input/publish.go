// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package input

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/AxelBroberg/kpivia/internal/audit"
	"github.com/AxelBroberg/kpivia/internal/authz"
	"github.com/AxelBroberg/kpivia/internal/input/queries"
)

// MaxPublishRows bounds the rows of a published table.
const MaxPublishRows = 200_000

var publishTableName = regexp.MustCompile(`^[a-z][a-z0-9_]{0,62}$`)

// Publisher writes the published copy of a table into a data source and
// removes it again. It is implemented outside this package (internal/app) so
// that input tables never import data source code (ADR-0021).
type Publisher interface {
	// Publish replaces the table of the data source with the CSV.
	Publish(ctx context.Context, source uuid.UUID, table string, csv []byte) error
	// Drop removes the table of the data source.
	Drop(ctx context.Context, source uuid.UUID, table string) error
}

// Publication says where a table is mirrored to.
type Publication struct {
	SourceID    uuid.UUID
	Table       string
	PublishedAt *time.Time
	// Pending is true while changes have not reached the copy yet.
	Pending bool
	// Error is the last failure, empty when the last attempt worked.
	Error string
}

func toPublication(r queries.InputTable) *Publication {
	if r.PublishSourceID == nil || r.PublishTable == nil {
		return nil
	}
	p := &Publication{
		SourceID: *r.PublishSourceID, Table: *r.PublishTable,
		Pending: r.ChangeSeq > r.PublishedSeq, Error: r.PublishError,
	}
	if r.PublishedAt.Valid {
		at := r.PublishedAt.Time
		p.PublishedAt = &at
	}
	return p
}

// PublishedColumns are the columns that reach the semantic layer: everything
// except restricted and personal ones, which stay inside Kpivia.
func PublishedColumns(cols []Column) []Column {
	var out []Column
	for _, c := range cols {
		if !c.Restricted && !c.Personal {
			out = append(out, c)
		}
	}
	return out
}

// Publish starts mirroring a table into a table of a data source (an uploads
// source), so that models, policies and dashboards can use it (ADR-0027). It
// needs manage on the table and permission to manage data sources, because it
// writes into one. Only tables whose rows everyone with access sees (read
// scope all) can be published, and restricted and personal columns are left
// out.
func (s *Service) Publish(ctx context.Context, tableID, source uuid.UUID, table string) (Table, error) {
	if s.d.Publisher == nil {
		return Table{}, fmt.Errorf("%w: publishing is not available", ErrInvalid)
	}
	if err := s.require(ctx, authz.InputManage); err != nil {
		return Table{}, err
	}
	if err := s.require(ctx, authz.DataSourcesManage); err != nil {
		return Table{}, err
	}
	if !publishTableName.MatchString(table) {
		return Table{}, invalidf("the table name must be lower case letters, digits and underscores, starting with a letter")
	}
	var out Table
	err := s.inTx(ctx, func(tx pgx.Tx, q *queries.Queries) error {
		cur, err := s.load(ctx, q, tableID, true)
		if err != nil {
			return err
		}
		if cur.Level < authz.LevelManage {
			return s.denied(ctx, tx, "input.publish", tableID, "manage")
		}
		if cur.ReadScope != ScopeAll {
			return invalidf("only tables whose rows everyone with access may read can be published")
		}
		if len(PublishedColumns(cur.Columns)) == 0 {
			return invalidf("the table has no column that can be published")
		}
		r, err := q.SetPublication(ctx, queries.SetPublicationParams{ID: tableID, SourceID: &source, TableName: &table})
		if err != nil {
			return err
		}
		out, err = toTable(r)
		out.Level = cur.Level
		if err != nil {
			return err
		}
		return s.record(ctx, tx, "input.publish", tableID, audit.Success, map[string]any{
			"source": source.String(), "table": table, "columns": len(PublishedColumns(cur.Columns)),
		})
	})
	if err != nil {
		return Table{}, err
	}
	// Publish once now so that a wrong target surfaces to the caller.
	if err := s.publishOne(ctx, s.q, tableID); err != nil {
		_, _ = s.q.ClearPublication(ctx, tableID)
		return Table{}, invalidf("could not write to the data source: %v", err)
	}
	return s.GetTable(ctx, tableID)
}

// Unpublish stops mirroring a table and drops the copy.
func (s *Service) Unpublish(ctx context.Context, tableID uuid.UUID) error {
	if err := s.require(ctx, authz.InputManage); err != nil {
		return err
	}
	var pub *Publication
	err := s.inTx(ctx, func(tx pgx.Tx, q *queries.Queries) error {
		cur, err := s.load(ctx, q, tableID, true)
		if err != nil {
			return err
		}
		if cur.Level < authz.LevelManage {
			return s.denied(ctx, tx, "input.unpublish", tableID, "manage")
		}
		if cur.Publication == nil {
			return ErrNotFound
		}
		pub = cur.Publication
		if _, err := q.ClearPublication(ctx, tableID); err != nil {
			return err
		}
		return s.record(ctx, tx, "input.unpublish", tableID, audit.Success, map[string]any{
			"source": pub.SourceID.String(), "table": pub.Table,
		})
	})
	if err != nil {
		return err
	}
	if s.d.Publisher != nil {
		_ = s.d.Publisher.Drop(ctx, pub.SourceID, pub.Table) // the copy may already be gone
	}
	return nil
}

// PublishStale refreshes the copies of published tables that changed since
// their last publication and returns how many it tried.
func (s *Service) PublishStale(ctx context.Context, limit int) (int, error) {
	if s.d.Publisher == nil {
		return 0, nil
	}
	rows, err := s.q.ListStaleTables(ctx, int32(limit)) //nolint:gosec // small constant
	if err != nil {
		return 0, err
	}
	for _, r := range rows {
		if err := s.publishOne(ctx, s.q, r.ID); err != nil {
			_ = s.q.MarkPublishFailed(ctx, queries.MarkPublishFailedParams{ID: r.ID, Error: truncateErr(err)})
		}
	}
	return len(rows), nil
}

func truncateErr(err error) string {
	m := err.Error()
	if len(m) > 400 {
		m = m[:400]
	}
	return m
}

// publishOne writes the current rows of one table to its data source. The
// change counter is read before the rows, so a change made meanwhile leaves
// the table stale for the next round.
func (s *Service) publishOne(ctx context.Context, q *queries.Queries, id uuid.UUID) error {
	r, err := q.GetTable(ctx, id)
	if err != nil {
		return err
	}
	t, err := toTable(r)
	if err != nil {
		return err
	}
	if t.Publication == nil {
		return nil
	}
	seq := r.ChangeSeq
	data, err := s.exportCSV(ctx, q, t)
	if err != nil {
		return err
	}
	if err := s.d.Publisher.Publish(ctx, t.Publication.SourceID, t.Publication.Table, data); err != nil {
		return err
	}
	return q.MarkPublished(ctx, queries.MarkPublishedParams{ID: id, Seq: seq})
}

// exportCSV renders the published columns of every row. Column "_id" and
// "_updated_at" identify the row and its last change.
func (s *Service) exportCSV(ctx context.Context, q *queries.Queries, t Table) ([]byte, error) {
	cols := PublishedColumns(t.Columns)
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	header := []string{"_id", "_updated_at"}
	for _, c := range cols {
		header = append(header, c.Name)
	}
	if err := w.Write(header); err != nil {
		return nil, err
	}
	var after *uuid.UUID
	total := 0
	for {
		page, err := q.ListRows(ctx, queries.ListRowsParams{TableID: t.ID, AfterID: after, MaxRows: MaxPage})
		if err != nil {
			return nil, err
		}
		for _, r := range page {
			row, err := toRow(Table{Columns: t.Columns, Level: authz.LevelManage}, r)
			if err != nil {
				return nil, err
			}
			rec := []string{row.ID.String(), row.UpdatedAt.UTC().Format(time.RFC3339)}
			for _, c := range cols {
				rec = append(rec, csvValue(row.Values[c.Name]))
			}
			if err := w.Write(rec); err != nil {
				return nil, err
			}
		}
		total += len(page)
		if total > MaxPublishRows {
			return nil, errors.New("the table has too many rows to publish")
		}
		if len(page) < MaxPage {
			break
		}
		id := page[len(page)-1].ID
		after = &id
	}
	w.Flush()
	return buf.Bytes(), w.Error()
}

func csvValue(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case bool:
		return strconv.FormatBool(x)
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	default:
		return fmt.Sprint(x)
	}
}
