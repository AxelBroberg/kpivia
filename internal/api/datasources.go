// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/AxelBroberg/kpivia/internal/api/gen"
	"github.com/AxelBroberg/kpivia/internal/authz"
	"github.com/AxelBroberg/kpivia/internal/datasource"
	"github.com/AxelBroberg/kpivia/internal/datasource/sources"
	"github.com/AxelBroberg/kpivia/internal/datasource/uploads"
	"github.com/AxelBroberg/kpivia/internal/platform/logging"
)

var errNoDataSources = clientError(http.StatusServiceUnavailable, "Data sources need the metadata database.")

func (s *Server) dataSources() (*sources.Service, error) {
	if s.deps.DataSources == nil {
		return nil, errNoDataSources
	}
	return s.deps.DataSources, nil
}

// dataSourceError maps service errors onto problem responses.
func dataSourceError(err error) error {
	switch {
	case errors.Is(err, sources.ErrNotFound):
		return errNotFound
	case errors.Is(err, sources.ErrConflict):
		return clientError(http.StatusConflict, err.Error())
	case errors.Is(err, sources.ErrInvalid):
		return clientError(http.StatusUnprocessableEntity, err.Error())
	}
	return err
}

// ListDataSourceKinds implements gen.StrictServerInterface.
func (s *Server) ListDataSourceKinds(context.Context, gen.ListDataSourceKindsRequestObject) (gen.ListDataSourceKindsResponseObject, error) {
	svc, err := s.dataSources()
	if err != nil {
		return nil, err
	}
	infos := svc.Kinds()
	items := make([]gen.DataSourceKind, 0, len(infos))
	for _, info := range infos {
		opts := make([]gen.ConnectorOption, 0, len(info.Options))
		for _, o := range info.Options {
			opts = append(opts, gen.ConnectorOption{Key: o.Key, Description: o.Description, Secret: o.Secret})
		}
		c := info.Capabilities
		items = append(items, gen.DataSourceKind{
			Kind: string(info.Kind), DisplayName: info.DisplayName, Dialect: info.Dialect,
			DefaultPort: info.DefaultPort, Options: opts,
			Capabilities: gen.ConnectorCapabilities{
				Network: c.Network, Tls: c.TLS, SshTunnel: c.SSHTunnel, ReadOnly: c.ReadOnly,
				Cancel: c.Cancel, Schemas: c.Schemas, ForeignKeys: c.ForeignKeys,
			},
		})
	}
	return gen.ListDataSourceKinds200JSONResponse{Items: items}, nil
}

// ListDataSources implements gen.StrictServerInterface.
func (s *Server) ListDataSources(ctx context.Context, _ gen.ListDataSourcesRequestObject) (gen.ListDataSourcesResponseObject, error) {
	svc, err := s.dataSources()
	if err != nil {
		return nil, err
	}
	list, err := svc.List(ctx)
	if err != nil {
		return nil, err
	}
	ids := make([]uuid.UUID, len(list))
	for i, src := range list {
		ids[i] = src.ID
	}
	visible, err := s.checker().Filter(ctx, authz.LevelView, dataSourceResource, ids)
	if err != nil {
		return nil, err
	}
	allowed := make(map[uuid.UUID]bool, len(visible))
	for _, id := range visible {
		allowed[id] = true
	}
	items := make([]gen.DataSource, 0, len(visible))
	for _, src := range list {
		if allowed[src.ID] {
			items = append(items, toAPIDataSource(src))
		}
	}
	return gen.ListDataSources200JSONResponse{Items: items}, nil
}

// GetDataSource implements gen.StrictServerInterface.
func (s *Server) GetDataSource(ctx context.Context, req gen.GetDataSourceRequestObject) (gen.GetDataSourceResponseObject, error) {
	svc, err := s.dataSources()
	if err != nil {
		return nil, err
	}
	if err := s.requireDataSource(ctx, authz.LevelView, req.DataSourceId); err != nil {
		return nil, err
	}
	src, err := svc.Get(ctx, req.DataSourceId)
	if err != nil {
		return nil, dataSourceError(err)
	}
	return gen.GetDataSource200JSONResponse(toAPIDataSource(src)), nil
}

// CreateDataSource implements gen.StrictServerInterface.
func (s *Server) CreateDataSource(ctx context.Context, req gen.CreateDataSourceRequestObject) (gen.CreateDataSourceResponseObject, error) {
	svc, err := s.dataSources()
	if err != nil {
		return nil, err
	}
	if req.Body.Kind == nil || *req.Body.Kind == "" {
		return nil, clientError(http.StatusUnprocessableEntity, "kind is required")
	}
	in := fromAPIInput(*req.Body)
	if uploads.IsUploads(in.Kind) && in.Database == "" {
		in.Database = uploads.DefaultFolder()
	}
	src, err := svc.Create(ctx, in)
	if err != nil {
		return nil, dataSourceError(err)
	}
	// The creator manages the new source; others need a grant to see it.
	if s.deps.AuthzService != nil {
		if err := s.deps.AuthzService.GrantCreator(ctx, authz.Resource{Type: dataSourceResource, ID: src.ID}, authz.LevelManage); err != nil {
			return nil, err
		}
	}
	s.requestSync(ctx, src.ID)
	return gen.CreateDataSource201JSONResponse(toAPIDataSource(src)), nil
}

// UpdateDataSource implements gen.StrictServerInterface.
func (s *Server) UpdateDataSource(ctx context.Context, req gen.UpdateDataSourceRequestObject) (gen.UpdateDataSourceResponseObject, error) {
	svc, err := s.dataSources()
	if err != nil {
		return nil, err
	}
	if err := s.requireDataSource(ctx, authz.LevelManage, req.DataSourceId); err != nil {
		return nil, err
	}
	// DataSourceUpdate is DataSourceInput plus a version.
	raw, err := json.Marshal(req.Body)
	if err != nil {
		return nil, err
	}
	var in gen.DataSourceInput
	if err := json.Unmarshal(raw, &in); err != nil {
		return nil, err
	}
	src, err := svc.Update(ctx, req.DataSourceId, req.Body.Version, fromAPIInput(in))
	if err != nil {
		return nil, dataSourceError(err)
	}
	s.invalidateResults(ctx, req.DataSourceId)
	s.requestSync(ctx, src.ID)
	return gen.UpdateDataSource200JSONResponse(toAPIDataSource(src)), nil
}

// DeleteDataSource implements gen.StrictServerInterface.
func (s *Server) DeleteDataSource(ctx context.Context, req gen.DeleteDataSourceRequestObject) (gen.DeleteDataSourceResponseObject, error) {
	svc, err := s.dataSources()
	if err != nil {
		return nil, err
	}
	if err := s.requireDataSource(ctx, authz.LevelManage, req.DataSourceId); err != nil {
		return nil, err
	}
	src, err := svc.Get(ctx, req.DataSourceId)
	if err != nil {
		return nil, dataSourceError(err)
	}
	if err := svc.Delete(ctx, req.DataSourceId); err != nil {
		return nil, dataSourceError(err)
	}
	if uploads.IsUploads(src.Kind) && s.deps.Uploads != nil {
		// The source is gone whatever happens here; a failure is for the
		// operator to see, not for the caller.
		if err := s.deps.Uploads.RemoveFiles(context.WithoutCancel(ctx), src.ID, src.Database); err != nil {
			// The message can name the source's folder, which a user chose.
			msg := strings.ReplaceAll(strings.ReplaceAll(err.Error(), "\n", " "), "\r", " ")
			logging.FromContext(ctx).ErrorContext(ctx, "remove uploaded files", "data_source_id", src.ID, "error", msg)
		}
	}
	s.invalidateResults(ctx, req.DataSourceId)
	if s.deps.AuthzService != nil {
		if err := s.deps.AuthzService.RemoveResource(ctx, authz.Resource{Type: dataSourceResource, ID: req.DataSourceId}); err != nil {
			return nil, err
		}
	}
	return gen.DeleteDataSource204Response{}, nil
}

// invalidateResults drops cached query results of a changed data source:
// new settings (another database, other credentials) can change them.
func (s *Server) invalidateResults(ctx context.Context, id uuid.UUID) {
	if s.deps.Queries != nil {
		s.deps.Queries.InvalidateCache(ctx, id)
	}
}

// TestDataSourceSettings implements gen.StrictServerInterface.
func (s *Server) TestDataSourceSettings(ctx context.Context, req gen.TestDataSourceSettingsRequestObject) (gen.TestDataSourceSettingsResponseObject, error) {
	svc, err := s.dataSources()
	if err != nil {
		return nil, err
	}
	res, err := svc.Test(ctx, nil, fromAPIInput(*req.Body))
	if err != nil {
		return nil, dataSourceError(err)
	}
	return gen.TestDataSourceSettings200JSONResponse(toAPITestResult(res)), nil
}

// TestDataSource implements gen.StrictServerInterface.
func (s *Server) TestDataSource(ctx context.Context, req gen.TestDataSourceRequestObject) (gen.TestDataSourceResponseObject, error) {
	svc, err := s.dataSources()
	if err != nil {
		return nil, err
	}
	if err := s.requireDataSource(ctx, authz.LevelManage, req.DataSourceId); err != nil {
		return nil, err
	}
	var res sources.TestResult
	if req.Body == nil {
		res, err = svc.TestStored(ctx, req.DataSourceId)
	} else {
		id := req.DataSourceId
		res, err = svc.Test(ctx, &id, fromAPIInput(*req.Body))
	}
	if err != nil {
		return nil, dataSourceError(err)
	}
	return gen.TestDataSource200JSONResponse(toAPITestResult(res)), nil
}

func toAPITestResult(r sources.TestResult) gen.ConnectionTestResult {
	out := gen.ConnectionTestResult{Ok: r.OK, LatencyMs: r.Latency.Milliseconds()}
	if r.Error != "" {
		out.Error = &r.Error
	}
	return out
}

func deref[T any](p *T) T {
	var zero T
	if p == nil {
		return zero
	}
	return *p
}

func ms(p *int64) time.Duration { return time.Duration(deref(p)) * time.Millisecond }

func fromAPIInput(in gen.DataSourceInput) sources.Input {
	out := sources.Input{
		Name: deref(in.Name), Description: deref(in.Description), Kind: datasource.Kind(deref(in.Kind)),
		Host: deref(in.Host), Port: deref(in.Port), Database: deref(in.Database), Username: deref(in.Username),
		Password: in.Password,
		TLS: sources.TLSInput{
			Mode: datasource.TLSMode(deref(in.TlsMode)), ServerName: deref(in.TlsServerName),
			CACertPEM: deref(in.TlsCaCert), ClientCertPEM: deref(in.TlsClientCert), ClientKeyPEM: in.TlsClientKey,
		},
		Options: deref(in.Options),
	}
	if l := in.Limits; l != nil {
		out.Limits = datasource.Limits{
			MaxOpenConns: deref(l.MaxOpenConns), MaxConcurrentQueries: deref(l.MaxConcurrentQueries),
			StatementTimeout: ms(l.StatementTimeoutMs), MaxRows: deref(l.MaxRows),
			QueueTimeout: ms(l.QueueTimeoutMs), ConnectTimeout: ms(l.ConnectTimeoutMs),
		}
	}
	if s := in.Ssh; s != nil {
		out.SSH = &sources.SSHInput{
			Host: s.Host, Port: deref(s.Port), User: s.User, HostKey: s.HostKey,
			PrivateKeyPEM: s.PrivateKey, Passphrase: s.Passphrase, Password: s.Password,
		}
	}
	return out
}

func ptrIfNonZero[T comparable](v T) *T {
	var zero T
	if v == zero {
		return nil
	}
	return &v
}

func toAPIDataSource(s sources.Source) gen.DataSource {
	secretOptions := slices.Clone(s.SecretOptions)
	if secretOptions == nil {
		secretOptions = []string{}
	}
	slices.Sort(secretOptions)
	out := gen.DataSource{
		Id: s.ID, Name: s.Name, Description: s.Description, Kind: string(s.Kind),
		Host: s.Host, Port: s.Port, Database: s.Database, Username: s.Username, HasPassword: s.HasPassword,
		TlsMode: gen.TLSMode(s.TLS.Mode), TlsServerName: s.TLS.ServerName, TlsCaCert: s.TLS.CACertPEM,
		TlsClientCert: s.TLS.ClientCertPEM, HasTlsClientKey: s.TLS.HasClientKey,
		Options: s.Options, SecretOptions: secretOptions, Version: s.Version,
		CreatedAt: s.CreatedAt, UpdatedAt: s.UpdatedAt,
		Limits: gen.DataSourceLimits{
			MaxOpenConns:         ptrIfNonZero(s.Limits.MaxOpenConns),
			MaxConcurrentQueries: ptrIfNonZero(s.Limits.MaxConcurrentQueries),
			StatementTimeoutMs:   ptrIfNonZero(s.Limits.StatementTimeout.Milliseconds()),
			MaxRows:              ptrIfNonZero(s.Limits.MaxRows),
			QueueTimeoutMs:       ptrIfNonZero(s.Limits.QueueTimeout.Milliseconds()),
			ConnectTimeoutMs:     ptrIfNonZero(s.Limits.ConnectTimeout.Milliseconds()),
		},
	}
	if s.SSH != nil {
		out.Ssh = &gen.DataSourceSSH{
			Host: s.SSH.Host, Port: ptrIfNonZero(s.SSH.Port), User: s.SSH.User, HostKey: s.SSH.HostKey,
			HasPrivateKey: &s.SSH.HasPrivateKey, HasPassword: &s.SSH.HasPassword,
		}
	}
	return out
}
