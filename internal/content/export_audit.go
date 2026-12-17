// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package content

import (
	"context"

	"github.com/google/uuid"

	"github.com/AxelBroberg/kpivia/internal/audit"
)

// RecordExport audits that the caller exported an item (for example a document
// as PDF). Details name the format and part exported, never data. An error
// means the event was not recorded; callers should then not hand out the file.
func (s *Service) RecordExport(ctx context.Context, kind string, id uuid.UUID, details map[string]any) error {
	return s.deps.Audit.Record(ctx, audit.Event{
		Actor: s.deps.Actor(ctx), Action: "content.export",
		Target: audit.Target{Type: kind, ID: id.String()}, Outcome: audit.Success, Details: details,
	})
}
