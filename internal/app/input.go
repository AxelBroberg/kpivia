// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"bytes"
	"context"

	"github.com/google/uuid"

	"github.com/AxelBroberg/kpivia/internal/datasource/uploads"
	"github.com/AxelBroberg/kpivia/internal/input"
)

// newInput builds governed input tables. They need the database, the
// authorisation services and an audit store that records inside transactions.
func (a *App) newInput() *input.Service {
	aud, ok := a.Audit.(input.Auditor)
	if a.DB == nil || a.Authz == nil || a.AuthzService == nil || !ok {
		return nil
	}
	d := input.Deps{DB: a.DB, Checker: a.Authz, Subject: a.subject, Grants: a.AuthzService, Audit: aud}
	if a.Uploads != nil {
		d.Publisher = inputPublisher{a.Uploads}
	}
	return input.New(d)
}

// inputPublisher mirrors published input tables into uploads data sources
// (ADR-0027). The uploads service stages the CSV, loads it into DuckDB,
// replaces the table and bumps the data source's version.
type inputPublisher struct{ svc *uploads.Service }

func (p inputPublisher) Publish(ctx context.Context, source uuid.UUID, table string, csv []byte) error {
	st, err := p.svc.Stage(ctx, source, "input-table.csv", bytes.NewReader(csv))
	if err != nil {
		return err
	}
	defer st.Remove()
	_, err = p.svc.Load(ctx, st, uploads.LoadInput{Table: table, Mode: uploads.ModeReplace})
	return err
}

func (p inputPublisher) Drop(ctx context.Context, source uuid.UUID, table string) error {
	return p.svc.Drop(ctx, source, table)
}
