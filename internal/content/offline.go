// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package content

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/AxelBroberg/kpivia/internal/content/queries"
)

// OfflineSettings is an administrator's decision about offline snapshots of
// one dashboard (ADR-0036). The zero value is the default: off.
type OfflineSettings struct {
	Enabled bool
	// AllowRestricted also allows snapshots of data the viewer's row or
	// column policies restrict.
	AllowRestricted bool
}

// OfflineSettings returns the settings of a dashboard. It needs view access.
func (s *Service) OfflineSettings(ctx context.Context, dashboard uuid.UUID) (OfflineSettings, error) {
	it, err := s.GetItem(ctx, KindDashboard, dashboard)
	if err != nil {
		return OfflineSettings{}, err
	}
	row, err := s.q.GetOfflineSettings(ctx, it.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return OfflineSettings{}, nil
	}
	if err != nil {
		return OfflineSettings{}, err
	}
	return OfflineSettings{Enabled: row.Enabled, AllowRestricted: row.AllowRestricted}, nil
}

// SetOfflineSettings stores the settings and audits the change. The caller
// holds the settings.manage permission (checked by the API); it also needs
// view access to the dashboard.
func (s *Service) SetOfflineSettings(ctx context.Context, dashboard uuid.UUID, in OfflineSettings) error {
	if in.AllowRestricted && !in.Enabled {
		return fmt.Errorf("%w: allowRestricted needs enabled", ErrInvalid)
	}
	it, err := s.GetItem(ctx, KindDashboard, dashboard)
	if err != nil {
		return err
	}
	return s.inTx(ctx, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		if _, err := q.UpsertOfflineSettings(ctx, queries.UpsertOfflineSettingsParams{
			DashboardID: it.ID, Enabled: in.Enabled, AllowRestricted: in.AllowRestricted, Actor: s.actorID(ctx),
		}); err != nil {
			return err
		}
		return s.record(ctx, tx, "dashboard.offline.update", KindDashboard, it.ID, map[string]any{
			"enabled": in.Enabled, "allowRestricted": in.AllowRestricted,
		})
	})
}
