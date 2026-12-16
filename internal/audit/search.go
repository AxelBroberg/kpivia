// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package audit

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/AxelBroberg/kpivia/internal/audit/queries"
)

// Filter selects events for Search. Empty fields match everything.
type Filter struct {
	// AfterSeq returns events with a higher sequence number (paging).
	AfterSeq int64
	// Action matches exactly, or as a prefix when it ends in a dot.
	Action     string
	ActorID    string
	TargetType string
	TargetID   string
	Outcome    Outcome
	// Since and Until bound OccurredAt (Since inclusive, Until exclusive).
	Since, Until time.Time
	// Limit is the page size, 1 to 500 (default 100).
	Limit int
}

// Search returns a page of events in sequence order, with personal data
// where it has not been pseudonymised.
func Search(ctx context.Context, db queries.DBTX, f Filter) ([]Exported, error) {
	limit := f.Limit
	if limit <= 0 {
		limit = 100
	}
	limit = min(limit, 500)
	ts := func(t time.Time) pgtype.Timestamptz { return pgtype.Timestamptz{Time: t, Valid: !t.IsZero()} }
	rows, err := queries.New(db).SearchEvents(ctx, queries.SearchEventsParams{
		AfterSeq: max(f.AfterSeq, 0), Action: f.Action, ActorID: f.ActorID,
		TargetType: f.TargetType, TargetID: f.TargetID, Outcome: string(f.Outcome),
		Since: ts(f.Since), Until: ts(f.Until), MaxEvents: int32(limit), // #nosec G115 -- bounded above
	})
	if err != nil {
		return nil, fmt.Errorf("audit: search: %w", err)
	}
	out := make([]Exported, 0, len(rows))
	for _, r := range rows {
		out = append(out, toExported(queries.ListEventsAfterRow(r), true))
	}
	return out, nil
}
