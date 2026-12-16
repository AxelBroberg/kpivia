// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package api

import (
	"context"
	"errors"
	"net/http"

	"github.com/google/uuid"

	"github.com/AxelBroberg/kpivia/internal/api/gen"
	"github.com/AxelBroberg/kpivia/internal/authz"
	"github.com/AxelBroberg/kpivia/internal/datasource/catalog"
	"github.com/AxelBroberg/kpivia/internal/platform/logging"
)

var errNoCatalog = clientError(http.StatusServiceUnavailable, "The catalogue needs the metadata database.")

func catalogError(err error) error {
	switch {
	case errors.Is(err, catalog.ErrNotFound):
		return errNotFound
	case errors.Is(err, catalog.ErrInvalid):
		return clientError(http.StatusUnprocessableEntity, err.Error())
	}
	return err
}

// GetDataSourceCatalog implements gen.StrictServerInterface.
func (s *Server) GetDataSourceCatalog(ctx context.Context, req gen.GetDataSourceCatalogRequestObject) (gen.GetDataSourceCatalogResponseObject, error) {
	if s.deps.Catalog == nil {
		return nil, errNoCatalog
	}
	if err := s.requireDataSource(ctx, authz.LevelView, req.DataSourceId); err != nil {
		return nil, err
	}
	if err := s.mustDataSource(ctx, req.DataSourceId); err != nil {
		return nil, err
	}
	c, err := s.deps.Catalog.Get(ctx, req.DataSourceId)
	if err != nil {
		return nil, catalogError(err)
	}
	out := gen.DataSourceCatalog{Tables: make([]gen.CatalogTable, 0, len(c.Tables))}
	if c.Sync != nil {
		st := toAPISync(*c.Sync)
		out.Sync = &st
	}
	for _, t := range c.Tables {
		ct := gen.CatalogTable{
			Id: t.ID, Schema: t.Schema, Name: t.Name, Kind: gen.CatalogTableKind(t.Kind), Comment: t.Comment,
			RowEstimate: t.RowEstimate, PrimaryKey: nonNil(t.PrimaryKey), SyncedAt: t.SyncedAt,
			ForeignKeys: make([]gen.CatalogForeignKey, 0, len(t.ForeignKeys)),
			Columns:     make([]gen.CatalogColumn, 0, len(t.Columns)),
		}
		for _, fk := range t.ForeignKeys {
			ct.ForeignKeys = append(ct.ForeignKeys, gen.CatalogForeignKey{
				Name: fk.Name, Columns: nonNil(fk.Columns), ReferencedSchema: fk.ReferencedSchema,
				ReferencedTable: fk.ReferencedTable, ReferencedColumns: nonNil(fk.ReferencedColumns),
			})
		}
		for _, col := range t.Columns {
			ct.Columns = append(ct.Columns, toAPIColumn(col))
		}
		out.Tables = append(out.Tables, ct)
	}
	return gen.GetDataSourceCatalog200JSONResponse(out), nil
}

// SyncDataSource implements gen.StrictServerInterface.
func (s *Server) SyncDataSource(ctx context.Context, req gen.SyncDataSourceRequestObject) (gen.SyncDataSourceResponseObject, error) {
	if s.deps.Catalog == nil {
		return nil, errNoCatalog
	}
	if err := s.mustDataSource(ctx, req.DataSourceId); err != nil {
		return nil, err
	}
	st, err := s.deps.Catalog.RequestSync(ctx, req.DataSourceId)
	if err != nil {
		return nil, catalogError(err)
	}
	return gen.SyncDataSource202JSONResponse(toAPISync(st)), nil
}

// UpdateCatalogColumn implements gen.StrictServerInterface.
func (s *Server) UpdateCatalogColumn(ctx context.Context, req gen.UpdateCatalogColumnRequestObject) (gen.UpdateCatalogColumnResponseObject, error) {
	if s.deps.Catalog == nil {
		return nil, errNoCatalog
	}
	col, err := s.deps.Catalog.SetOverride(ctx, req.ColumnId, catalog.Override{
		SemanticType: req.Body.SemanticType, PII: req.Body.Pii,
	})
	if err != nil {
		return nil, catalogError(err)
	}
	return gen.UpdateCatalogColumn200JSONResponse(toAPIColumn(col)), nil
}

// mustDataSource returns 404 for unknown sources.
func (s *Server) mustDataSource(ctx context.Context, id uuid.UUID) error {
	svc, err := s.dataSources()
	if err != nil {
		return err
	}
	if _, err := svc.Get(ctx, id); err != nil {
		return dataSourceError(err)
	}
	return nil
}

// requestSync queues a schema sync after a data source changed. Failures
// are logged: the daily sync catches up.
func (s *Server) requestSync(ctx context.Context, id uuid.UUID) {
	if s.deps.Catalog == nil {
		return
	}
	if _, err := s.deps.Catalog.RequestSync(ctx, id); err != nil {
		logging.FromContext(ctx).WarnContext(ctx, "queue schema sync", "data_source_id", id.String(), "error", err)
	}
}

func toAPISync(st catalog.SyncStatus) gen.CatalogSync {
	out := gen.CatalogSync{
		Status: gen.CatalogSyncStatus(st.Status), TableCount: st.TableCount, RequestedAt: st.RequestedAt,
		StartedAt: st.StartedAt, FinishedAt: st.FinishedAt,
	}
	if st.Error != "" {
		msg := st.Error
		out.Error = &msg
	}
	return out
}

func toAPIColumn(c catalog.Column) gen.CatalogColumn {
	return gen.CatalogColumn{
		Id: c.ID, Name: c.Name, Position: c.Position, DatabaseType: c.DatabaseType, Type: string(c.Type),
		Nullable: c.Nullable, Comment: c.Comment, SemanticType: string(c.SemanticType), Pii: c.PII,
		InferredSemanticType: string(c.InferredSemanticType), InferredPii: c.InferredPII, Overridden: c.Overridden,
	}
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}
