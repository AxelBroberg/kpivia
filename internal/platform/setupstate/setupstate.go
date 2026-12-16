// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Package setupstate reports which first-run steps of an installation are
// done, for the checklist on the admin home. It only counts rows.
package setupstate

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

// State says which database-backed steps are done.
type State struct {
	DataSource bool
	Dashboard  bool
}

// Load reads the state.
func Load(ctx context.Context, db *pgxpool.Pool) (State, error) {
	var s State
	err := db.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM data_sources),
		       EXISTS (SELECT 1 FROM content_items WHERE kind = 'dashboard')`).Scan(&s.DataSource, &s.Dashboard)
	if err != nil {
		return State{}, fmt.Errorf("setupstate: %w", err)
	}
	return s, nil
}
