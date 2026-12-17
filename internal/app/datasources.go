// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"github.com/AxelBroberg/kpivia/internal/audit"
	"github.com/AxelBroberg/kpivia/internal/authz"
	"github.com/AxelBroberg/kpivia/internal/crypto/kms"
	"github.com/AxelBroberg/kpivia/internal/datasource"
	"github.com/AxelBroberg/kpivia/internal/datasource/connectors/athena"
	"github.com/AxelBroberg/kpivia/internal/datasource/connectors/bigquery"
	"github.com/AxelBroberg/kpivia/internal/datasource/connectors/clickhouse"
	"github.com/AxelBroberg/kpivia/internal/datasource/connectors/databricks"
	"github.com/AxelBroberg/kpivia/internal/datasource/connectors/duckdb"
	"github.com/AxelBroberg/kpivia/internal/datasource/connectors/mssql"
	"github.com/AxelBroberg/kpivia/internal/datasource/connectors/mysql"
	"github.com/AxelBroberg/kpivia/internal/datasource/connectors/oracle"
	"github.com/AxelBroberg/kpivia/internal/datasource/connectors/postgres"
	"github.com/AxelBroberg/kpivia/internal/datasource/connectors/redshift"
	"github.com/AxelBroberg/kpivia/internal/datasource/connectors/snowflake"
	"github.com/AxelBroberg/kpivia/internal/datasource/connectors/sqlite"
	"github.com/AxelBroberg/kpivia/internal/datasource/connectors/trino"
	uploadsconn "github.com/AxelBroberg/kpivia/internal/datasource/connectors/uploads"
	"github.com/AxelBroberg/kpivia/internal/datasource/netguard"
	"github.com/AxelBroberg/kpivia/internal/datasource/sources"
	"github.com/AxelBroberg/kpivia/internal/platform/logging"
	"github.com/AxelBroberg/kpivia/internal/query"
)

// Connectors returns every built-in connector.
func Connectors() *datasource.Registry {
	return datasource.NewRegistry(postgres.New(), bigquery.New(), databricks.New(), redshift.New(), snowflake.New(), trino.New(), athena.New(), oracle.New(), mysql.New(), mssql.New(), clickhouse.New(), duckdb.New(), sqlite.New(), uploadsconn.New())
}

func newDataSources(a *App) (*sources.Service, error) {
	allow, err := netguard.ParsePrefixes(a.Config.DataSource.EgressAllow)
	if err != nil {
		return nil, fmt.Errorf("data source egress allow list: %w", err)
	}
	deny, err := netguard.ParsePrefixes(a.Config.DataSource.EgressDeny)
	if err != nil {
		return nil, fmt.Errorf("data source egress deny list: %w", err)
	}
	deps := sources.Deps{
		DB:       a.DB,
		Registry: Connectors(),
		Audit:    a.Audit,
		Actor:    a.actor,
		Logger:   a.Logger,
		Open: datasource.OpenOptions{
			Egress:  netguard.Policy{Allow: allow, Deny: deny},
			Logger:  a.Logger,
			DataDir: a.Config.DataSource.DataDir,
		},
	}
	if a.Crypto != nil {
		deps.Cipher = a.Crypto
	}
	if a.Config.DataSource.SecretStores != "" {
		stores, err := kms.LoadSecretStores(context.Background(), a.Config.DataSource.SecretStores)
		if err != nil {
			return nil, err
		}
		deps.Secrets = stores
	}
	return sources.New(deps), nil
}

// actor describes the signed-in caller for audit events.
func (a *App) actor(ctx context.Context) audit.Actor {
	s, ok := a.subject(ctx)
	if !ok {
		return audit.Actor{Type: audit.ActorAnonymous}
	}
	typ := audit.ActorUser
	if s.Kind == authz.KindServiceAccount {
		typ = audit.ActorServiceAccount
	}
	return audit.Actor{Type: typ, ID: s.UserID.String()}
}

// principal identifies the caller of a query for queuing, cancellation
// and history.
func (a *App) principal(ctx context.Context) query.Principal {
	key := "anonymous"
	if s, ok := a.subject(ctx); ok {
		key = s.UserID.String()
	}
	return query.Principal{Key: key, Actor: a.actor(ctx)}
}

// uploadsChanged refreshes what depends on a source's tables after an
// upload, a drop or an expiry: cached results and the catalogue.
func (a *App) uploadsChanged(ctx context.Context, id uuid.UUID) {
	if a.Queries != nil {
		a.Queries.InvalidateCache(ctx, id)
	}
	if a.Catalog == nil {
		return
	}
	if _, err := a.Catalog.RequestSync(ctx, id); err != nil {
		logging.FromContext(ctx).WarnContext(ctx, "queue schema sync after upload", "error", err)
	}
}
