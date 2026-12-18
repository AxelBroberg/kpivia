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

	"github.com/AxelBroberg/kpivia/internal/audit"
	"github.com/AxelBroberg/kpivia/internal/auth"
	"github.com/AxelBroberg/kpivia/internal/authz"
	"github.com/AxelBroberg/kpivia/internal/scim/queries"
)

// GroupRef is a group a person belongs to.
type GroupRef struct {
	ID   uuid.UUID
	Name string
}

// User is a person as SCIM sees them.
type User struct {
	ID          uuid.UUID
	UserName    string
	DisplayName string
	ExternalID  string
	Active      bool
	Created     time.Time
	Modified    time.Time
	Groups      []GroupRef
}

// userRow is what the user queries return.
type userRow struct {
	ID          uuid.UUID
	Email       string
	DisplayName string
	Status      string
	CreatedAt   time.Time
	UpdatedAt   time.Time
	ExternalID  *string
	Managed     bool
}

func toUser(r userRow) User {
	u := User{
		ID: r.ID, UserName: r.Email, DisplayName: r.DisplayName, Active: r.Status != string(auth.StatusDisabled),
		Created: r.CreatedAt, Modified: r.UpdatedAt,
	}
	if r.ExternalID != nil {
		u.ExternalID = *r.ExternalID
	}
	return u
}

func fromGetUser(r queries.GetUserRow) userRow {
	return userRow{r.ID, r.Email, r.DisplayName, r.Status, r.CreatedAt, r.UpdatedAt, r.ExternalID, r.Managed}
}

// ListQuery selects a page of resources. Start is 1-based; Count may be 0.
type ListQuery struct {
	Filter Filter
	Start  int
	Count  int
}

// userMap is the view of a person that filters are evaluated against
// (attribute names lower-cased).
func userMap(u User) map[string]any {
	m := map[string]any{
		"id": u.ID.String(), "username": u.UserName, "displayname": u.DisplayName, "active": u.Active,
		"name":   map[string]any{"formatted": u.DisplayName},
		"emails": []any{map[string]any{"value": u.UserName, "type": "work", "primary": true}},
	}
	if u.ExternalID != "" {
		m["externalid"] = u.ExternalID
	}
	return m
}

// GetUser returns one person. Service accounts and unknown ids are 404.
func (s *Service) GetUser(ctx context.Context, id uuid.UUID) (User, error) {
	r, err := s.q.GetUser(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, errNotFound("User")
	}
	if err != nil {
		return User{}, err
	}
	us := []User{toUser(fromGetUser(r))}
	if err := s.addGroups(ctx, us); err != nil {
		return User{}, err
	}
	return us[0], nil
}

func (s *Service) addGroups(ctx context.Context, us []User) error {
	if len(us) == 0 {
		return nil
	}
	ids := make([]uuid.UUID, len(us))
	idx := make(map[uuid.UUID]int, len(us))
	for i, u := range us {
		ids[i], idx[u.ID] = u.ID, i
	}
	rows, err := s.q.ListMemberships(ctx, ids)
	if err != nil {
		return err
	}
	for _, r := range rows {
		i := idx[r.UserID]
		us[i].Groups = append(us[i].Groups, GroupRef{ID: r.GroupID, Name: r.Name})
	}
	return nil
}

// ListUsers returns a page of people and the total number of matches.
func (s *Service) ListUsers(ctx context.Context, lq ListQuery) ([]User, int, error) {
	skip, limit := lq.Start-1, lq.Count
	params := queries.FindUsersParams{Skip: clampInt32(skip), MaxRows: clampInt32(limit)}
	inGo := false
	if lq.Filter != nil {
		attr, val, ok := simpleEq(lq.Filter)
		switch {
		case ok && attr == "username":
			email, err := auth.NormaliseEmail(val)
			if err != nil {
				return []User{}, 0, nil // no person has an address like that
			}
			params.Email = &email
		case ok && attr == "externalid":
			params.ExternalID = &val
		case ok && attr == "id":
			id, err := uuid.Parse(val)
			if err != nil {
				return []User{}, 0, nil
			}
			params.ID = &id
		default:
			inGo = true
		}
	}
	if inGo {
		params.Skip, params.MaxRows = 0, maxScan+1
	}
	rows, err := s.q.FindUsers(ctx, params)
	if err != nil {
		return nil, 0, err
	}
	total := 0
	if len(rows) > 0 {
		total = int(rows[0].Total)
	} else if !inGo && (skip > 0 || limit == 0) {
		// No row carries the total: the page is empty or past the end.
		n, err := s.q.CountUsers(ctx, queries.CountUsersParams{Email: params.Email, ExternalID: params.ExternalID, ID: params.ID})
		if err != nil {
			return nil, 0, err
		}
		total = int(n)
	}
	users := make([]User, 0, len(rows))
	for _, r := range rows {
		users = append(users, toUser(userRow{r.ID, r.Email, r.DisplayName, r.Status, r.CreatedAt, r.UpdatedAt, r.ExternalID, r.Managed}))
	}
	if inGo {
		if total > maxScan {
			return nil, 0, &Error{Status: 400, ScimType: "tooMany", Detail: "The filter matches too many resources to evaluate; filter by userName, externalId or id."}
		}
		kept := users[:0]
		for _, u := range users {
			if lq.Filter.Match(userMap(u)) {
				kept = append(kept, u)
			}
		}
		users, total = kept, len(kept)
		lo := min(skip, len(users))
		hi := min(lo+limit, len(users))
		users = users[lo:hi]
	}
	if err := s.addGroups(ctx, users); err != nil {
		return nil, 0, err
	}
	return users, total, nil
}

func normaliseUserName(s string) (string, error) {
	email, err := auth.NormaliseEmail(s)
	if err != nil {
		return "", errInvalid("The userName must be the person's email address.")
	}
	return email, nil
}

func mapAuthError(err error) error {
	switch {
	case errors.Is(err, auth.ErrEmailTaken):
		return errConflict("A user with this userName already exists.")
	case errors.Is(err, auth.ErrSeatLimit):
		return errForbidden("The seats of the Kpivia license are used up, so no new person can be activated.")
	case errors.Is(err, auth.ErrInvalidEmail):
		return errInvalid("The userName must be the person's email address.")
	case errors.Is(err, auth.ErrInvalidName):
		return errInvalid("The display name must be 1 to 200 characters without control characters.")
	case errors.Is(err, auth.ErrNotFound):
		return errNotFound("User")
	case errors.Is(err, authz.ErrLastAdmin):
		return errForbidden("The last active administrator cannot be deactivated.")
	}
	return err
}

// CreateUser provisions a person: active, without a password, so that they
// sign in through single sign-on. Nobody becomes an administrator this way.
func (s *Service) CreateUser(ctx context.Context, c userChange) (User, error) {
	if c.userName == nil || strings.TrimSpace(*c.userName) == "" {
		return User{}, errInvalid("userName is required.")
	}
	email, err := normaliseUserName(*c.userName)
	if err != nil {
		return User{}, err
	}
	name, ok := c.displayNameOf()
	if !ok {
		name = auth.NormalisedName("", email)
	}
	var id uuid.UUID
	err = pgx.BeginFunc(ctx, s.d.DB, func(tx pgx.Tx) error {
		u, err := s.d.Users.ProvisionExternalUser(ctx, tx, email, name)
		if err != nil {
			return mapAuthError(err)
		}
		id = u.ID
		q := s.q.WithTx(tx)
		if err := q.EnsureScimUser(ctx, id); err != nil {
			return err
		}
		if c.externalID != nil && *c.externalID != "" {
			if err := q.SetUserExternalID(ctx, queries.SetUserExternalIDParams{UserID: id, ExternalID: c.externalID}); err != nil {
				return externalIDError(err)
			}
		}
		if c.active != nil && !*c.active {
			if _, err := s.d.Users.UpdateExternalUser(ctx, tx, id, auth.ExternalUserUpdate{Active: c.active}); err != nil {
				return mapAuthError(err)
			}
		}
		return s.d.Audit.RecordTx(ctx, tx, audit.Event{
			Actor: actorFrom(ctx), Action: "scim.user.create", Target: audit.Target{Type: "user", ID: id.String()}, Outcome: audit.Success,
		})
	})
	if err != nil {
		return User{}, err
	}
	return s.GetUser(ctx, id)
}

func externalIDError(err error) error {
	if isUniqueViolation(err) {
		return errConflict("A resource with this externalId already exists.")
	}
	return err
}

func actorFrom(ctx context.Context) audit.Actor {
	if a, ok := audit.ActorFromContext(ctx); ok {
		return a
	}
	return audit.Actor{Type: audit.ActorSystem}
}

// ChangeUser applies a change to a person (PATCH, PUT and DELETE). The
// first change to a person who was not provisioned through SCIM adopts
// them, unless they hold privileged permissions: the identity provider must
// not be able to take over an administrator's account. Disabling a person
// also ends their sessions and revokes their API tokens, and never leaves
// the instance without an active administrator.
func (s *Service) ChangeUser(ctx context.Context, id uuid.UUID, c userChange) (User, error) {
	cur, err := s.q.GetUser(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, errNotFound("User")
	}
	if err != nil {
		return User{}, err
	}
	upd := auth.ExternalUserUpdate{Active: c.active}
	emailChange := false
	if c.userName != nil {
		email, err := normaliseUserName(*c.userName)
		if err != nil {
			return User{}, err
		}
		if email != cur.Email {
			upd.Email, emailChange = &email, true
		}
	}
	if name, ok := c.displayNameOf(); ok {
		upd.DisplayName = &name
	}
	if !cur.Managed || emailChange {
		priv, err := s.d.Privileged(ctx, id)
		if err != nil {
			return User{}, err
		}
		if priv {
			return User{}, errForbidden("Accounts with administrative permissions cannot be adopted or renamed through SCIM.")
		}
	}
	run := func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		if !cur.Managed {
			if err := q.EnsureScimUser(ctx, id); err != nil {
				return err
			}
			if err := s.d.Audit.RecordTx(ctx, tx, audit.Event{
				Actor: actorFrom(ctx), Action: "scim.user.adopt", Target: audit.Target{Type: "user", ID: id.String()}, Outcome: audit.Success,
			}); err != nil {
				return err
			}
		}
		if c.externalID != nil {
			var ext *string
			if *c.externalID != "" {
				ext = c.externalID
			}
			if err := q.SetUserExternalID(ctx, queries.SetUserExternalIDParams{UserID: id, ExternalID: ext}); err != nil {
				return externalIDError(err)
			}
		}
		_, err := s.d.Users.UpdateExternalUser(ctx, tx, id, upd)
		return mapAuthError(err)
	}
	if c.active != nil && !*c.active {
		err = s.d.Groups.WithAdminGuard(ctx, run)
	} else {
		err = pgx.BeginFunc(ctx, s.d.DB, run)
	}
	if err != nil {
		return User{}, mapAuthError(err)
	}
	return s.GetUser(ctx, id)
}
