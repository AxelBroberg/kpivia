package authz

import (
	"context"
	"errors"
	"fmt"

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
