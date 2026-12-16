// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package scim

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/AxelBroberg/kpivia/internal/authz"
	"github.com/AxelBroberg/kpivia/internal/scim/queries"
)

// Member is a person in a group.
type Member struct {
	ID      uuid.UUID
	Display string
}

// Group is a group created through SCIM.
type Group struct {
	ID          uuid.UUID
	DisplayName string
	ExternalID  string
	Created     time.Time
	Modified    time.Time
	Members     []Member
}

func groupMap(g Group) map[string]any {
	ms := make([]any, len(g.Members))
	for i, m := range g.Members {
		ms[i] = map[string]any{"value": m.ID.String(), "display": m.Display}
	}
	out := map[string]any{"id": g.ID.String(), "displayname": g.DisplayName, "members": ms}
	if g.ExternalID != "" {
		out["externalid"] = g.ExternalID
	}
	return out
}

type groupRow struct {
	ID         uuid.UUID
	Name       string
	ExternalID *string
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

func toGroup(r groupRow) Group {
	g := Group{ID: r.ID, DisplayName: r.Name, Created: r.CreatedAt, Modified: r.UpdatedAt}
	if r.ExternalID != nil {
		g.ExternalID = *r.ExternalID
	}
	return g
}

func (s *Service) addMembers(ctx context.Context, gs []Group) error {
	if len(gs) == 0 {
		return nil
	}
	ids := make([]uuid.UUID, len(gs))
	idx := make(map[uuid.UUID]int, len(gs))
	for i, g := range gs {
		ids[i], idx[g.ID] = g.ID, i
	}
	rows, err := s.q.ListGroupMembers(ctx, ids)
	if err != nil {
		return err
	}
	for _, r := range rows {
		i := idx[r.GroupID]
		gs[i].Members = append(gs[i].Members, Member{ID: r.UserID, Display: r.DisplayName})
	}
	return nil
}

// GetGroup returns one group; groups not created through SCIM are 404.
func (s *Service) GetGroup(ctx context.Context, id uuid.UUID) (Group, error) {
	r, err := s.q.GetGroup(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Group{}, errNotFound("Group")
	}
	if err != nil {
		return Group{}, err
	}
	gs := []Group{toGroup(groupRow{r.ID, r.Name, r.ExternalID, r.CreatedAt, r.UpdatedAt})}
	if err := s.addMembers(ctx, gs); err != nil {
		return Group{}, err
	}
	return gs[0], nil
}

// ListGroups returns a page of SCIM groups and the number of matches.
func (s *Service) ListGroups(ctx context.Context, lq ListQuery) ([]Group, int, error) {
	skip, limit := lq.Start-1, lq.Count
	params := queries.FindGroupsParams{Skip: clampInt32(skip), MaxRows: clampInt32(limit)}
	inGo := false
	if lq.Filter != nil {
		attr, val, ok := simpleEq(lq.Filter)
		switch {
		case ok && attr == "displayname":
			params.Name = &val
		case ok && attr == "externalid":
			params.ExternalID = &val
		case ok && attr == "id":
			id, err := uuid.Parse(val)
			if err != nil {
				return []Group{}, 0, nil
			}
			params.ID = &id
		default:
			inGo = true
		}
	}
	if inGo {
		params.Skip, params.MaxRows = 0, maxScan+1
	}
	rows, err := s.q.FindGroups(ctx, params)
	if err != nil {
		return nil, 0, err
	}
	total := 0
	if len(rows) > 0 {
		total = int(rows[0].Total)
	} else if !inGo && (skip > 0 || limit == 0) {
		n, err := s.q.CountGroups(ctx, queries.CountGroupsParams{Name: params.Name, ExternalID: params.ExternalID, ID: params.ID})
		if err != nil {
			return nil, 0, err
		}
		total = int(n)
	}
	groups := make([]Group, 0, len(rows))
	for _, r := range rows {
		groups = append(groups, toGroup(groupRow{r.ID, r.Name, r.ExternalID, r.CreatedAt, r.UpdatedAt}))
	}
	if err := s.addMembers(ctx, groups); err != nil {
		return nil, 0, err
	}
	if inGo {
		if total > maxScan {
			return nil, 0, &Error{Status: 400, ScimType: "tooMany", Detail: "The filter matches too many resources to evaluate; filter by displayName, externalId or id."}
		}
		kept := groups[:0]
		for _, g := range groups {
			if lq.Filter.Match(groupMap(g)) {
				kept = append(kept, g)
			}
		}
		groups, total = kept, len(kept)
		lo := min(skip, len(groups))
		hi := min(lo+limit, len(groups))
		groups = groups[lo:hi]
	}
	return groups, total, nil
}

func mapGroupError(err error) error {
	switch {
	case errors.Is(err, authz.ErrConflict):
		return errConflict("A group with this displayName already exists.")
	case errors.Is(err, authz.ErrInvalid):
		return errInvalid("The displayName must be 1 to 200 characters.")
	case errors.Is(err, authz.ErrNotFound):
		return errNotFound("Group")
	case errors.Is(err, authz.ErrLastAdmin):
		return errForbidden("The change would leave the instance without an active administrator.")
	}
	return err
}

// memberIDs parses the members of a request: each must be a user id.
func memberIDs(ms []member) ([]uuid.UUID, error) {
	ids := make([]uuid.UUID, 0, len(ms))
	seen := map[uuid.UUID]bool{}
	for _, m := range ms {
		id, err := uuid.Parse(m.value)
		if err != nil {
			return nil, errInvalid("Member " + truncate(m.value) + " is not a user id.")
		}
		if !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	return ids, nil
}

// requirePeople checks that every id is a person (not a service account).
func (s *Service) requirePeople(ctx context.Context, ids []uuid.UUID) error {
	if len(ids) == 0 {
		return nil
	}
	n, err := s.q.CountPeople(ctx, ids)
	if err != nil {
		return err
	}
	if int(n) != len(ids) {
		return errInvalid("A member is not a known user.")
	}
	return nil
}

func truncate(s string) string {
	if len(s) > 40 {
		return s[:40] + "..."
	}
	return s
}

// CreateGroup creates a group with source "scim".
func (s *Service) CreateGroup(ctx context.Context, c groupChange) (Group, error) {
	if c.displayName == nil || strings.TrimSpace(*c.displayName) == "" {
		return Group{}, errInvalid("displayName is required.")
	}
	ext := ""
	if c.externalID != nil {
		ext = *c.externalID
	}
	ids, err := memberIDs(c.members)
	if err != nil {
		return Group{}, err
	}
	if err := s.requirePeople(ctx, ids); err != nil {
		return Group{}, err
	}
	g, err := s.d.Groups.CreateGroupFrom(ctx, authz.GroupInput{Name: *c.displayName, Source: authz.SourceSCIM, ExternalID: ext})
	if err != nil {
		if isUniqueViolation(err) {
			return Group{}, errConflict("A group with this externalId already exists.")
		}
		return Group{}, mapGroupError(err)
	}
	if len(ids) > 0 {
		if err := s.d.Groups.ChangeGroupMembers(ctx, g.ID, ids, nil); err != nil {
			_ = s.d.Groups.DeleteGroup(ctx, g.ID) // do not leave a half-made group behind
			return Group{}, mapGroupError(err)
		}
	}
	return s.GetGroup(ctx, g.ID)
}

// ChangeGroup applies a PATCH or PUT to a group. start holds the state the
// operations are applied to: the group's current name, external id and
// members for PATCH, or an empty state for PUT; apply mutates it.
func (s *Service) ChangeGroup(ctx context.Context, id uuid.UUID, replace bool, apply func(*groupChange) error) (Group, error) {
	cur, err := s.GetGroup(ctx, id)
	if err != nil {
		return Group{}, err
	}
	st := &groupChange{displayName: &cur.DisplayName, externalID: &cur.ExternalID}
	if replace {
		// PUT replaces every attribute that the client did not send with
		// "nothing": members default to none.
		st.displayName, st.externalID = nil, nil
	} else {
		for _, m := range cur.Members {
			st.members = append(st.members, member{value: m.ID.String(), display: m.Display})
		}
	}
	if err := apply(st); err != nil {
		return Group{}, err
	}
	name, ext := cur.DisplayName, cur.ExternalID
	if st.displayName != nil {
		name = *st.displayName
	}
	if st.externalID != nil {
		ext = *st.externalID
	} else if replace {
		ext = ""
	}
	if strings.TrimSpace(name) == "" {
		return Group{}, errInvalid("displayName is required.")
	}
	want, err := memberIDs(st.members)
	if err != nil {
		return Group{}, err
	}
	have := map[uuid.UUID]bool{}
	for _, m := range cur.Members {
		have[m.ID] = true
	}
	wanted := map[uuid.UUID]bool{}
	var add, remove []uuid.UUID
	for _, w := range want {
		wanted[w] = true
		if !have[w] {
			add = append(add, w)
		}
	}
	for _, m := range cur.Members {
		if !wanted[m.ID] {
			remove = append(remove, m.ID)
		}
	}
	if err := s.requirePeople(ctx, add); err != nil {
		return Group{}, err
	}
	if len(add) > 0 {
		set, err := s.Settings(ctx)
		if err != nil {
			return Group{}, err
		}
		if !set.AllowAdminGroups {
			priv, err := s.d.Groups.GroupIsPrivileged(ctx, id)
			if err != nil {
				return Group{}, err
			}
			if priv {
				return Group{}, errForbidden("This group carries administrative permissions; allow that in the SCIM settings to add members through SCIM.")
			}
		}
	}
	if name != cur.DisplayName || ext != cur.ExternalID {
		if err := s.d.Groups.UpdateGroup(ctx, id, name, ext); err != nil {
			if isUniqueViolation(err) {
				return Group{}, errConflict("A group with this externalId already exists.")
			}
			return Group{}, mapGroupError(err)
		}
	}
	if len(add)+len(remove) > 0 {
		if err := s.d.Groups.ChangeGroupMembers(ctx, id, add, remove); err != nil {
			return Group{}, mapGroupError(err)
		}
	}
	return s.GetGroup(ctx, id)
}

// DeleteGroup deletes a group created through SCIM with its memberships and
// role assignments. Groups are not people: unlike people they are removed.
func (s *Service) DeleteGroup(ctx context.Context, id uuid.UUID) error {
	if _, err := s.GetGroup(ctx, id); err != nil {
		return err
	}
	return mapGroupError(s.d.Groups.DeleteGroup(ctx, id))
}
