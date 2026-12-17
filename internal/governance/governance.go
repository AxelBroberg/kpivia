// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package governance

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/AxelBroberg/kpivia/internal/audit"
)

// Defaults and limits for the reports.
const (
	DefaultUsageDays  = 30
	MaxUsageDays      = 365
	DefaultStaleDays  = 180
	MaxStaleDays      = 3650
	DefaultInactive   = 90
	staleListLimit    = 50
	topQueriersLimit  = 10
	maxAccessReviewed = 50000
)

// Service computes the governance reports.
type Service struct {
	db    *pgxpool.Pool
	audit audit.Recorder
	actor func(context.Context) audit.Actor
	now   func() time.Time
}

// Option configures a Service.
type Option func(*Service)

// WithClock replaces the clock, for tests.
func WithClock(now func() time.Time) Option { return func(s *Service) { s.now = now } }

// New returns a Service. rec and actor audit exports of the access review.
func New(db *pgxpool.Pool, rec audit.Recorder, actor func(context.Context) audit.Actor, opts ...Option) *Service {
	s := &Service{db: db, audit: rec, actor: actor, now: time.Now}
	for _, o := range opts {
		o(s)
	}
	return s
}

// DayCount is the number of queries on one UTC day.
type DayCount struct {
	Day      time.Time
	Queries  int64
	Failures int64
}

// Querier is a person or service account that ran queries.
type Querier struct {
	// Principal is the user ID, or "anonymous".
	Principal   string
	DisplayName string
	Queries     int64
}

// UserCounts break the user base down by state.
type UserCounts struct {
	Total           int64
	Active          int64
	Disabled        int64
	Invited         int64
	ServiceAccounts int64
	// ActiveInPeriod signed in within the period.
	ActiveInPeriod int64
	// NeverSignedIn are active people who never signed in.
	NeverSignedIn int64
}

// ContentKindCount counts content items of one kind.
type ContentKindCount struct {
	Kind  string
	Count int64
	Stale int64
}

// StaleItem is a content item nobody has changed for a long time.
type StaleItem struct {
	ID        uuid.UUID
	Kind      string
	Name      string
	UpdatedAt time.Time
	UpdatedBy string
}

// Usage is the usage analytics report.
type Usage struct {
	Since     time.Time
	Until     time.Time
	Days      int
	StaleDays int
	Users     UserCounts
	// Queries per UTC day, oldest first, with days without queries included.
	Daily             []DayCount
	TotalQueries      int64
	TotalFailures     int64
	DistinctQueriers  int64
	TopQueriers       []Querier
	Content           []ContentKindCount
	StaleItems        []StaleItem
	StaleItemsTotal   int64
	StaleItemsOmitted int64
}

// Usage reports activity over the last days days and content untouched for
// staleDays days. Zero values select the defaults.
func (s *Service) Usage(ctx context.Context, days, staleDays int) (*Usage, error) {
	if days <= 0 {
		days = DefaultUsageDays
	}
	if staleDays <= 0 {
		staleDays = DefaultStaleDays
	}
	days, staleDays = min(days, MaxUsageDays), min(staleDays, MaxStaleDays)
	now := s.now().UTC()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	since := today.AddDate(0, 0, -(days - 1))
	u := &Usage{Since: since, Until: now, Days: days, StaleDays: staleDays}

	err := s.db.QueryRow(ctx, `
SELECT count(*),
       count(*) FILTER (WHERE kind = 'user' AND status = 'active'),
       count(*) FILTER (WHERE kind = 'user' AND status = 'disabled'),
       count(*) FILTER (WHERE kind = 'user' AND status = 'invited'),
       count(*) FILTER (WHERE kind = 'service_account'),
       count(*) FILTER (WHERE kind = 'user' AND last_login_at >= $1),
       count(*) FILTER (WHERE kind = 'user' AND status = 'active' AND last_login_at IS NULL)
FROM users`, since).Scan(&u.Users.Total, &u.Users.Active, &u.Users.Disabled, &u.Users.Invited,
		&u.Users.ServiceAccounts, &u.Users.ActiveInPeriod, &u.Users.NeverSignedIn)
	if err != nil {
		return nil, fmt.Errorf("governance: count users: %w", err)
	}

	rows, err := s.db.Query(ctx, `
SELECT d::date, coalesce(c.n, 0), coalesce(c.failed, 0)
FROM generate_series($1::timestamptz, $2::timestamptz, interval '1 day') AS d
LEFT JOIN (
    SELECT (started_at AT TIME ZONE 'UTC')::date AS day, count(*) AS n,
           count(*) FILTER (WHERE status <> 'success') AS failed
    FROM query_history WHERE started_at >= $1
    GROUP BY 1
) c ON c.day = d::date
ORDER BY d`, since, today)
	if err != nil {
		return nil, fmt.Errorf("governance: queries per day: %w", err)
	}
	for rows.Next() {
		var dc DayCount
		if err := rows.Scan(&dc.Day, &dc.Queries, &dc.Failures); err != nil {
			rows.Close()
			return nil, fmt.Errorf("governance: scan day: %w", err)
		}
		dc.Day = time.Date(dc.Day.Year(), dc.Day.Month(), dc.Day.Day(), 0, 0, 0, 0, time.UTC)
		u.TotalQueries += dc.Queries
		u.TotalFailures += dc.Failures
		u.Daily = append(u.Daily, dc)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("governance: queries per day: %w", err)
	}

	if err := s.db.QueryRow(ctx,
		`SELECT count(DISTINCT principal) FROM query_history WHERE started_at >= $1`, since).Scan(&u.DistinctQueriers); err != nil {
		return nil, fmt.Errorf("governance: distinct queriers: %w", err)
	}
	rows, err = s.db.Query(ctx, `
SELECT q.principal, coalesce(us.display_name, ''), q.n
FROM (SELECT principal, count(*) AS n FROM query_history WHERE started_at >= $1
      GROUP BY principal ORDER BY n DESC, principal LIMIT $2) q
LEFT JOIN users us ON us.id::text = q.principal
ORDER BY q.n DESC, q.principal`, since, topQueriersLimit)
	if err != nil {
		return nil, fmt.Errorf("governance: top queriers: %w", err)
	}
	for rows.Next() {
		var q Querier
		if err := rows.Scan(&q.Principal, &q.DisplayName, &q.Queries); err != nil {
			rows.Close()
			return nil, fmt.Errorf("governance: scan querier: %w", err)
		}
		u.TopQueriers = append(u.TopQueriers, q)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("governance: top queriers: %w", err)
	}

	staleBefore := now.AddDate(0, 0, -staleDays)
	rows, err = s.db.Query(ctx, `
SELECT kind, count(*), count(*) FILTER (WHERE updated_at < $1)
FROM content_items GROUP BY kind ORDER BY kind`, staleBefore)
	if err != nil {
		return nil, fmt.Errorf("governance: content kinds: %w", err)
	}
	for rows.Next() {
		var k ContentKindCount
		if err := rows.Scan(&k.Kind, &k.Count, &k.Stale); err != nil {
			rows.Close()
			return nil, fmt.Errorf("governance: scan kind: %w", err)
		}
		u.StaleItemsTotal += k.Stale
		u.Content = append(u.Content, k)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("governance: content kinds: %w", err)
	}

	rows, err = s.db.Query(ctx, `
SELECT id, kind, name, updated_at, updated_by FROM content_items
WHERE updated_at < $1 ORDER BY updated_at, id LIMIT $2`, staleBefore, staleListLimit)
	if err != nil {
		return nil, fmt.Errorf("governance: stale content: %w", err)
	}
	for rows.Next() {
		var it StaleItem
		if err := rows.Scan(&it.ID, &it.Kind, &it.Name, &it.UpdatedAt, &it.UpdatedBy); err != nil {
			rows.Close()
			return nil, fmt.Errorf("governance: scan stale item: %w", err)
		}
		u.StaleItems = append(u.StaleItems, it)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("governance: stale content: %w", err)
	}
	u.StaleItemsOmitted = max(0, u.StaleItemsTotal-int64(len(u.StaleItems)))
	return u, nil
}
