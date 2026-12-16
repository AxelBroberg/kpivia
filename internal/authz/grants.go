// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package authz

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"github.com/AxelBroberg/kpivia/internal/authz/queries"
)

// Filter returns the IDs among ids, all of resourceType and without
// ancestors, on which the subject in ctx holds at least level, in the
// given order. Admins without token scopes see everything. Unlike
// RequireResource it records no denials: hiding objects from a list is not
// an access attempt.
func (a *Authorizer) Filter(ctx context.Context, level Level, resourceType string, ids []uuid.UUID) ([]uuid.UUID, error) {
	s, ok := a.subject(ctx)
	if !ok {
		return nil, ErrUnauthenticated
	}
	if level <= LevelNone || level > LevelManage || resourceType == "" {
		return nil, fmt.Errorf("%w: invalid filter", ErrInvalid)
	}
	if len(ids) == 0 {
		return []uuid.UUID{}, nil
	}
	g, err := a.load(ctx, s)
	if err != nil {
		return nil, err
	}
	if g.admin && s.Scopes == nil {
		return ids, nil
	}
	rows, err := queries.New(a.pool).ListVisibleResources(ctx, queries.ListVisibleResourcesParams{
		ResourceType: resourceType, ResourceIds: ids, UserID: s.UserID,
	})
	if err != nil {
		return nil, fmt.Errorf("authz: load grants: %w", err)
	}
	best := make(map[uuid.UUID]Level, len(rows))
	for _, r := range rows {
		if l, ok := ParseLevel(r.Level); ok && l > best[r.ResourceID] {
			best[r.ResourceID] = l
		}
	}
	out := make([]uuid.UUID, 0, len(best))
	for _, id := range ids {
		if best[id] >= level {
			out = append(out, id)
		}
	}
	return out, nil
}

// ResourceGrant is one principal's level on a resource.
type ResourceGrant struct {
	Principal Principal
	Level     Level
}

// ListGrants returns who holds which level on r itself (not inherited from
// ancestors).
func (s *Service) ListGrants(ctx context.Context, r Resource) ([]ResourceGrant, error) {
	rows, err := queries.New(s.pool).ListResourceGrants(ctx, queries.ListResourceGrantsParams{
		ResourceType: r.Type, ResourceID: r.ID,
	})
	if err != nil {
		return nil, err
	}
	out := make([]ResourceGrant, 0, len(rows))
	for _, row := range rows {
		l, ok := ParseLevel(row.Level)
		if !ok {
			continue
		}
		out = append(out, ResourceGrant{Principal: Principal{Type: PrincipalType(row.PrincipalType), ID: row.PrincipalID}, Level: l})
	}
	return out, nil
}

// GrantCreator gives the subject in ctx level on r, for objects they just
// created. Without a subject (system actions) it does nothing.
func (s *Service) GrantCreator(ctx context.Context, r Resource, level Level) error {
	sub, ok := s.subject(ctx)
	if !ok || sub.UserID == uuid.Nil {
		return nil
	}
	return s.Grant(ctx, r, UserPrincipal(sub.UserID), level)
}

// RemoveResource deletes every grant on r, for objects being deleted.
func (s *Service) RemoveResource(ctx context.Context, r Resource) error {
	return queries.New(s.pool).DeleteResourceGrants(ctx, queries.DeleteResourceGrantsParams{
		ResourceType: r.Type, ResourceID: r.ID,
	})
}
