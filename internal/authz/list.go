// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package authz

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/AxelBroberg/kpivia/internal/authz/queries"
)

// GroupSummary is a group with its member count.
type GroupSummary struct {
	Group
	MemberCount int64
}

// ListGroups returns all groups by name.
func (s *Service) ListGroups(ctx context.Context) ([]GroupSummary, error) {
	rows, err := queries.New(s.pool).ListGroups(ctx)
	if err != nil {
		return nil, fmt.Errorf("authz: list groups: %w", err)
	}
	out := make([]GroupSummary, 0, len(rows))
	for _, r := range rows {
		out = append(out, GroupSummary{Group{r.ID, r.Name, r.Description}, r.MemberCount})
	}
	return out, nil
}

// ListGroupMembers returns the user IDs in a group.
func (s *Service) ListGroupMembers(ctx context.Context, groupID uuid.UUID) ([]uuid.UUID, error) {
	q := queries.New(s.pool)
	ok, err := q.GroupExists(ctx, groupID)
	if err != nil {
		return nil, fmt.Errorf("authz: list members: %w", err)
	}
	if !ok {
		return nil, fmt.Errorf("%w: group", ErrNotFound)
	}
	return q.ListGroupMembers(ctx, groupID)
}

// ListRoleAssignments returns the users and groups that hold a role.
func (s *Service) ListRoleAssignments(ctx context.Context, roleKey string) ([]Principal, error) {
	q := queries.New(s.pool)
	role, err := q.GetRoleByKey(ctx, roleKey)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("%w: role %q", ErrNotFound, roleKey)
	}
	if err != nil {
		return nil, err
	}
	rows, err := q.ListRoleAssignments(ctx, role.ID)
	if err != nil {
		return nil, err
	}
	out := make([]Principal, 0, len(rows))
	for _, r := range rows {
		out = append(out, Principal{Type: PrincipalType(r.PrincipalType), ID: r.PrincipalID})
	}
	return out, nil
}

// DirectoryGroup is the limited view of a group for the share dialog.
type DirectoryGroup struct {
	ID   uuid.UUID
	Name string
}

// SearchGroups finds groups whose name contains q (case-insensitive).
func (s *Service) SearchGroups(ctx context.Context, q string, limit int) ([]DirectoryGroup, error) {
	pattern := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(q)
	rows, err := queries.New(s.pool).SearchGroups(ctx, queries.SearchGroupsParams{Pattern: pattern, MaxRows: int32(limit)}) //nolint:gosec // limit is capped by the caller
	if err != nil {
		return nil, err
	}
	out := make([]DirectoryGroup, len(rows))
	for i, r := range rows {
		out[i] = DirectoryGroup{ID: r.ID, Name: r.Name}
	}
	return out, nil
}
