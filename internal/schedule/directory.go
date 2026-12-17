// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package schedule

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/AxelBroberg/kpivia/internal/schedule/queries"
)

// DBDirectory implements Directory on the users table. Only people count:
// service accounts are never recipients. As is supplied by the composition
// root (it sets the authenticated principal).
type DBDirectory struct {
	q  *queries.Queries
	as func(ctx context.Context, u UserRef) context.Context
}

// NewDBDirectory returns a Directory.
func NewDBDirectory(db *pgxpool.Pool, as func(ctx context.Context, u UserRef) context.Context) *DBDirectory {
	return &DBDirectory{q: queries.New(db), as: as}
}

func toRef(id uuid.UUID, email, name, status, region, language string) UserRef {
	return UserRef{ID: id, Email: email, Name: name, Active: status == "active", FormatRegion: region, Language: language}
}

// User implements Directory.
func (d *DBDirectory) User(ctx context.Context, id uuid.UUID) (UserRef, error) {
	r, err := d.q.GetUserRef(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return UserRef{}, ErrNotFound
	}
	if err != nil {
		return UserRef{}, err
	}
	return toRef(r.ID, r.Email, r.DisplayName, r.Status, r.FormatRegion, r.Language), nil
}

// UserByEmail implements Directory.
func (d *DBDirectory) UserByEmail(ctx context.Context, email string) (UserRef, bool, error) {
	r, err := d.q.GetUserRefByEmail(ctx, email)
	if errors.Is(err, pgx.ErrNoRows) {
		return UserRef{}, false, nil
	}
	if err != nil {
		return UserRef{}, false, err
	}
	return toRef(r.ID, r.Email, r.DisplayName, r.Status, r.FormatRegion, r.Language), true, nil
}

// As implements Directory.
func (d *DBDirectory) As(ctx context.Context, u UserRef) context.Context { return d.as(ctx, u) }
