// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package authz

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/AxelBroberg/kpivia/internal/audit"
	"github.com/AxelBroberg/kpivia/internal/authz/queries"
)

// Service errors.
var (
	ErrNotFound = errors.New("not found")
	ErrConflict = errors.New("already exists")
	ErrInvalid  = errors.New("invalid input")
	// ErrLastAdmin prevents removing the last user who holds Admin.
	ErrLastAdmin = errors.New("at least one user must keep the admin role")
)

// PrincipalType says whether a principal is a user or a group.
type PrincipalType string

// Principal types.
const (
	PrincipalUser  PrincipalType = "user"
	PrincipalGroup PrincipalType = "group"
)

// Principal receives roles and grants.
type Principal struct {
	Type PrincipalType
	ID   uuid.UUID
}

// UserPrincipal returns the principal for a user or service account.
func UserPrincipal(id uuid.UUID) Principal { return Principal{Type: PrincipalUser, ID: id} }

// GroupPrincipal returns the principal for a group.
func GroupPrincipal(id uuid.UUID) Principal { return Principal{Type: PrincipalGroup, ID: id} }

func (p Principal) valid() bool {
	return (p.Type == PrincipalUser || p.Type == PrincipalGroup) && p.ID != uuid.Nil
}

// Service changes roles, groups and grants. Every change is audited in the
// same transaction, with the actor taken from the context's subject.
type Service struct {
	pool    *pgxpool.Pool
	subject SubjectFunc
	audit   audit.TxRecorder
}

// NewService returns a Service.
func NewService(pool *pgxpool.Pool, subject SubjectFunc, recorder audit.TxRecorder) *Service {
	return &Service{pool: pool, subject: subject, audit: recorder}
}

// Role is a built-in or custom role.
type Role struct {
	ID          uuid.UUID
	Key         string
	Name        string
	Description string
	BuiltIn     bool
	Permissions []Permission
}

// ListRoles returns all roles, built-in first.
func (s *Service) ListRoles(ctx context.Context) ([]Role, error) {
	rows, err := queries.New(s.pool).ListRoles(ctx)
	if err != nil {
		return nil, fmt.Errorf("authz: list roles: %w", err)
	}
	out := make([]Role, 0, len(rows))
	for _, r := range rows {
		out = append(out, toRole(r))
	}
	return out, nil
}

func toRole(r queries.Role) Role {
	role := Role{ID: r.ID, Key: r.Key, Name: r.Name, Description: r.Description, BuiltIn: r.BuiltIn}
	if r.BuiltIn {
		role.Permissions = BuiltInPermissions(r.Key)
	} else {
		for _, p := range r.Permissions {
			role.Permissions = append(role.Permissions, Permission(p))
		}
	}
	return role
}

var roleKeyRE = regexp.MustCompile(`^[a-z][a-z0-9_]{1,62}$`)

// RoleInput describes a custom role.
type RoleInput struct {
	Key         string
	Name        string
	Description string
	Permissions []Permission
}

func (in RoleInput) validate() error {
	if !roleKeyRE.MatchString(in.Key) {
		return fmt.Errorf("%w: role key must be 2 to 63 lowercase letters, digits or underscores", ErrInvalid)
	}
	if strings.TrimSpace(in.Name) == "" || len(in.Name) > 200 || len(in.Description) > 2000 {
		return fmt.Errorf("%w: role name must be 1 to 200 characters", ErrInvalid)
	}
	for _, p := range in.Permissions {
		if !Valid(p) {
			return fmt.Errorf("%w: unknown permission %q", ErrInvalid, p)
		}
	}
	return nil
}

func permStrings(ps []Permission) []string {
	out := make([]string, 0, len(ps))
	for _, p := range ps {
		out = append(out, string(p))
	}
	return out
}

// CreateRole adds a custom role.
func (s *Service) CreateRole(ctx context.Context, in RoleInput) (Role, error) {
	if err := in.validate(); err != nil {
		return Role{}, err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return Role{}, err
	}
	err = s.tx(ctx, func(tx pgx.Tx) error {
		err := queries.New(tx).CreateRole(ctx, queries.CreateRoleParams{
			ID: id, Key: in.Key, Name: in.Name, Description: in.Description, Permissions: permStrings(in.Permissions),
		})
		if isUniqueViolation(err) {
			return fmt.Errorf("%w: role %q", ErrConflict, in.Key)
		}
		if err != nil {
			return err
		}
		return s.record(ctx, tx, "role.create", audit.Target{Type: "role", ID: in.Key},
			map[string]any{"permissions": permStrings(in.Permissions)})
	})
	if err != nil {
		return Role{}, err
	}
	return Role{ID: id, Key: in.Key, Name: in.Name, Description: in.Description, Permissions: in.Permissions}, nil
}

// UpdateRole replaces a custom role's name, description and permissions.
// Built-in roles cannot be changed.
func (s *Service) UpdateRole(ctx context.Context, in RoleInput) error {
	if err := in.validate(); err != nil {
		return err
	}
	return s.guarded(ctx, "role", in.Key, func(tx pgx.Tx) error {
		if err := s.requireCovers(ctx, tx, permSet(in.Permissions)); err != nil {
			return err
		}
		n, err := queries.New(tx).UpdateCustomRole(ctx, queries.UpdateCustomRoleParams{
			Key: in.Key, Name: in.Name, Description: in.Description, Permissions: permStrings(in.Permissions),
		})
		if err != nil {
			return err
		}
		if n == 0 {
			return fmt.Errorf("%w: custom role %q", ErrNotFound, in.Key)
		}
		return s.record(ctx, tx, "role.update", audit.Target{Type: "role", ID: in.Key},
			map[string]any{"permissions": permStrings(in.Permissions)})
	})
}

// DeleteRole removes a custom role and its assignments.
func (s *Service) DeleteRole(ctx context.Context, key string) error {
	return s.tx(ctx, func(tx pgx.Tx) error {
		n, err := queries.New(tx).DeleteCustomRole(ctx, key)
		if err != nil {
			return err
		}
		if n == 0 {
			return fmt.Errorf("%w: custom role %q", ErrNotFound, key)
		}
		return s.record(ctx, tx, "role.delete", audit.Target{Type: "role", ID: key}, nil)
	})
}

// AssignRole gives a principal a role. Assigning a role twice is a no-op.
func (s *Service) AssignRole(ctx context.Context, roleKey string, p Principal) error {
	return s.guarded(ctx, string(p.Type), p.ID.String(), func(tx pgx.Tx) error { return s.AssignRoleTx(ctx, tx, roleKey, p) })
}

// AssignRoleTx is AssignRole within tx, for example to make the first user
// an admin in the transaction that creates them.
func (s *Service) AssignRoleTx(ctx context.Context, tx pgx.Tx, roleKey string, p Principal) error {
	if !p.valid() {
		return fmt.Errorf("%w: principal", ErrInvalid)
	}
	q := queries.New(tx)
	role, err := q.GetRoleByKey(ctx, roleKey)
	if errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("%w: role %q", ErrNotFound, roleKey)
	}
	if err != nil {
		return err
	}
	if err := s.requireCovers(ctx, tx, permSet(toRole(role).Permissions)); err != nil {
		return err
	}
	n, err := q.AssignRole(ctx, queries.AssignRoleParams{RoleID: role.ID, PrincipalType: string(p.Type), PrincipalID: p.ID})
	if isForeignKeyViolation(err) {
		return fmt.Errorf("%w: %s", ErrNotFound, p.Type)
	}
	if err != nil || n == 0 {
		return err
	}
	return s.record(ctx, tx, "role.assign", audit.Target{Type: string(p.Type), ID: p.ID.String()},
		map[string]any{"role": roleKey})
}

// UnassignRole removes a role from a principal. It refuses to remove the
// last admin.
func (s *Service) UnassignRole(ctx context.Context, roleKey string, p Principal) error {
	return s.guarded(ctx, string(p.Type), p.ID.String(), func(tx pgx.Tx) error {
		q := queries.New(tx)
		role, err := q.GetRoleByKey(ctx, roleKey)
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("%w: role %q", ErrNotFound, roleKey)
		}
		if err != nil {
			return err
		}
		if err := s.requireCovers(ctx, tx, permSet(toRole(role).Permissions)); err != nil {
			return err
		}
		err = keepingAnAdmin(ctx, q, func() error {
			n, err := q.UnassignRole(ctx, queries.UnassignRoleParams{RoleID: role.ID, PrincipalType: string(p.Type), PrincipalID: p.ID})
			if err == nil && n == 0 {
				err = fmt.Errorf("%w: assignment", ErrNotFound)
			}
			return err
		})
		if err != nil {
			return err
		}
		return s.record(ctx, tx, "role.unassign", audit.Target{Type: string(p.Type), ID: p.ID.String()},
			map[string]any{"role": roleKey})
	})
}

// keepingAnAdmin runs change and fails with ErrLastAdmin if it removed the
// last user holding Admin. A fresh instance without admins is not blocked.
// Callers hold the role_assignments lock (see tx), so two concurrent
// removals cannot both pass.
func keepingAnAdmin(ctx context.Context, q *queries.Queries, change func() error) error {
	before, err := q.CountAdminUsers(ctx)
	if err != nil {
		return err
	}
	if err := change(); err != nil {
		return err
	}
	after, err := q.CountAdminUsers(ctx)
	if err != nil {
		return err
	}
	if before > 0 && after == 0 {
		return ErrLastAdmin
	}
	return nil
}

// Group is a set of users that receives roles and grants together.
type Group struct {
	ID          uuid.UUID
	Name        string
	Description string
}

// Group sources: who owns a group's definition and membership.
const (
	// SourceLocal groups are created and changed by administrators.
	SourceLocal = "local"
	// SourceSCIM groups are created and changed by the identity provider
	// through internal/scim.
	SourceSCIM = "scim"
)

// GroupInput describes a group to create.
type GroupInput struct {
	Name        string
	Description string
	// Source is SourceLocal (the default) or SourceSCIM.
	Source string
	// ExternalID is the identity provider's id of a SourceSCIM group.
	ExternalID string
}

// CreateGroup adds a group. Names are unique, ignoring case.
func (s *Service) CreateGroup(ctx context.Context, name, description string) (Group, error) {
	return s.CreateGroupFrom(ctx, GroupInput{Name: name, Description: description})
}

// CreateGroupFrom adds a group with a source.
func (s *Service) CreateGroupFrom(ctx context.Context, in GroupInput) (Group, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" || len(name) > 200 || len(in.Description) > 2000 || len(in.ExternalID) > 512 {
		return Group{}, fmt.Errorf("%w: group name must be 1 to 200 characters", ErrInvalid)
	}
	source := in.Source
	if source == "" {
		source = SourceLocal
	}
	if source != SourceLocal && source != SourceSCIM {
		return Group{}, fmt.Errorf("%w: group source", ErrInvalid)
	}
	var ext *string
	if in.ExternalID != "" {
		ext = &in.ExternalID
	}
	id, err := uuid.NewV7()
	if err != nil {
		return Group{}, err
	}
	err = s.tx(ctx, func(tx pgx.Tx) error {
		err := queries.New(tx).CreateGroup(ctx, queries.CreateGroupParams{
			ID: id, Name: name, Description: in.Description, Source: source, ExternalID: ext,
		})
		if isUniqueViolation(err) {
			return fmt.Errorf("%w: group name", ErrConflict)
		}
		if err != nil {
			return err
		}
		var details map[string]any
		if source != SourceLocal {
			details = map[string]any{"source": source}
		}
		return s.record(ctx, tx, "group.create", audit.Target{Type: "group", ID: id.String()}, details)
	})
	if err != nil {
		return Group{}, err
	}
	return Group{ID: id, Name: name, Description: in.Description}, nil
}

// UpdateGroup renames a group and sets its external id (empty clears it).
func (s *Service) UpdateGroup(ctx context.Context, id uuid.UUID, name, externalID string) error {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 200 || len(externalID) > 512 {
		return fmt.Errorf("%w: group name must be 1 to 200 characters", ErrInvalid)
	}
	var ext *string
	if externalID != "" {
		ext = &externalID
	}
	return s.tx(ctx, func(tx pgx.Tx) error {
		n, err := queries.New(tx).UpdateGroup(ctx, queries.UpdateGroupParams{ID: id, Name: name, ExternalID: ext})
		if isUniqueViolation(err) {
			return fmt.Errorf("%w: group name", ErrConflict)
		}
		if err != nil {
			return err
		}
		if n == 0 {
			return fmt.Errorf("%w: group", ErrNotFound)
		}
		return s.record(ctx, tx, "group.update", audit.Target{Type: "group", ID: id.String()}, nil)
	})
}

// ChangeGroupMembers adds and removes members of a group in one
// transaction (adding a member twice and removing a non-member are no-ops).
// It refuses, changing nothing, if that would leave no active admin. Every
// actual change is audited.
func (s *Service) ChangeGroupMembers(ctx context.Context, groupID uuid.UUID, add, remove []uuid.UUID) error {
	return s.guarded(ctx, "group", groupID.String(), func(tx pgx.Tx) error {
		q := queries.New(tx)
		if err := s.requireGroupCovers(ctx, tx, groupID); err != nil {
			return err
		}
		changed := false
		err := keepingAnAdmin(ctx, q, func() error {
			for _, u := range remove {
				n, err := q.RemoveGroupMember(ctx, queries.RemoveGroupMemberParams{GroupID: groupID, UserID: u})
				if err != nil {
					return err
				}
				if n == 0 {
					continue
				}
				changed = true
				if err := s.record(ctx, tx, "group.member.remove", audit.Target{Type: "group", ID: groupID.String()},
					map[string]any{"user": u.String()}); err != nil {
					return err
				}
			}
			for _, u := range add {
				n, err := q.AddGroupMember(ctx, queries.AddGroupMemberParams{GroupID: groupID, UserID: u})
				if isForeignKeyViolation(err) {
					return fmt.Errorf("%w: group or user", ErrNotFound)
				}
				if err != nil {
					return err
				}
				if n == 0 {
					continue
				}
				changed = true
				if err := s.record(ctx, tx, "group.member.add", audit.Target{Type: "group", ID: groupID.String()},
					map[string]any{"user": u.String()}); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil || !changed {
			return err
		}
		return q.TouchGroup(ctx, groupID)
	})
}

// GroupIsPrivileged reports whether the group holds a role that carries
// privileged permissions (administration; see PrivilegedPermissions). The
// identity provider may not put people into such groups unless an
// administrator allowed it.
func (s *Service) GroupIsPrivileged(ctx context.Context, groupID uuid.UUID) (bool, error) {
	perms, err := groupPerms(ctx, queries.New(s.pool), groupID)
	if err != nil {
		return false, err
	}
	return privileged(perms), nil
}

// groupPerms returns the permissions of the roles assigned to a group.
func groupPerms(ctx context.Context, q *queries.Queries, groupID uuid.UUID) (map[Permission]bool, error) {
	rows, err := q.ListPrincipalRoles(ctx, queries.ListPrincipalRolesParams{
		PrincipalType: string(PrincipalGroup), PrincipalID: groupID,
	})
	if err != nil {
		return nil, err
	}
	out := map[Permission]bool{}
	for _, r := range rows {
		if r.BuiltIn {
			for _, p := range BuiltInPermissions(r.Key) {
				out[p] = true
			}
			continue
		}
		for _, p := range r.Permissions {
			if Valid(Permission(p)) {
				out[Permission(p)] = true
			}
		}
	}
	return out, nil
}

func permSet(ps []Permission) map[Permission]bool {
	out := make(map[Permission]bool, len(ps))
	for _, p := range ps {
		out[p] = true
	}
	return out
}

// requireCovers applies the superset rule (see Authorizer.RequireCovers) to
// the subject in ctx and a target with the permissions target: granting,
// changing or removing privileged access needs every one of those
// permissions, or Admin. Changes without a subject (first-run setup, SCIM,
// single sign-on) are not checked here; those paths have their own rules.
func (s *Service) requireCovers(ctx context.Context, db queries.DBTX, target map[Permission]bool) error {
	sub, ok := s.subject(ctx)
	if !ok || !privileged(target) {
		return nil
	}
	actor, err := loadGrants(ctx, db, sub.UserID)
	if err != nil {
		return err
	}
	if !covers(sub, actor, target) {
		return ErrInsufficientPrivilege
	}
	return nil
}

// requireGroupCovers applies the superset rule to a group's members: adding
// or removing people changes who holds the group's roles.
func (s *Service) requireGroupCovers(ctx context.Context, tx pgx.Tx, groupID uuid.UUID) error {
	if _, ok := s.subject(ctx); !ok {
		return nil
	}
	perms, err := groupPerms(ctx, queries.New(tx), groupID)
	if err != nil {
		return err
	}
	return s.requireCovers(ctx, tx, perms)
}

// guarded runs fn like tx and, if it refused with ErrInsufficientPrivilege,
// audits the denial outside the rolled-back transaction.
func (s *Service) guarded(ctx context.Context, targetType, targetID string, fn func(pgx.Tx) error) error {
	err := s.tx(ctx, fn)
	if !errors.Is(err, ErrInsufficientPrivilege) {
		return err
	}
	sub, _ := s.subject(ctx)
	actor := audit.Actor{Type: audit.ActorUser, ID: sub.UserID.String()}
	if sub.Kind == KindServiceAccount {
		actor.Type = audit.ActorServiceAccount
	}
	if rerr := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		return s.audit.RecordTx(ctx, tx, audit.Event{
			Actor: actor, Action: "authz.deny", Target: audit.Target{Type: targetType, ID: targetID},
			Outcome: audit.Denied, Details: map[string]any{"reason": "target holds permissions the caller lacks"},
		})
	}); rerr != nil {
		return fmt.Errorf("authz: record denial: %w", rerr)
	}
	return err
}

// WithAdminGuard runs fn in a transaction that holds the role-assignment
// lock and fails with ErrLastAdmin, rolling fn's changes back, if fn left
// the instance without an active admin. Use it for changes that can disable
// or demote a user outside this package.
func (s *Service) WithAdminGuard(ctx context.Context, fn func(tx pgx.Tx) error) error {
	return s.tx(ctx, func(tx pgx.Tx) error {
		return keepingAnAdmin(ctx, queries.New(tx), func() error { return fn(tx) })
	})
}

// DeleteGroup removes a group with its memberships, role assignments and
// grants. It refuses if that would leave no admin.
func (s *Service) DeleteGroup(ctx context.Context, id uuid.UUID) error {
	return s.tx(ctx, func(tx pgx.Tx) error {
		q := queries.New(tx)
		err := keepingAnAdmin(ctx, q, func() error {
			if err := deletePrincipalRows(ctx, q, GroupPrincipal(id)); err != nil {
				return err
			}
			n, err := q.DeleteGroup(ctx, id)
			if err == nil && n == 0 {
				err = fmt.Errorf("%w: group", ErrNotFound)
			}
			return err
		})
		if err != nil {
			return err
		}
		return s.record(ctx, tx, "group.delete", audit.Target{Type: "group", ID: id.String()}, nil)
	})
}

// AddGroupMember adds a user to a group; adding twice is a no-op.
func (s *Service) AddGroupMember(ctx context.Context, groupID, userID uuid.UUID) error {
	return s.guarded(ctx, "group", groupID.String(), func(tx pgx.Tx) error {
		if err := s.requireGroupCovers(ctx, tx, groupID); err != nil {
			return err
		}
		n, err := queries.New(tx).AddGroupMember(ctx, queries.AddGroupMemberParams{GroupID: groupID, UserID: userID})
		if isForeignKeyViolation(err) {
			return fmt.Errorf("%w: group or user", ErrNotFound)
		}
		if err != nil || n == 0 {
			return err
		}
		return s.record(ctx, tx, "group.member.add", audit.Target{Type: "group", ID: groupID.String()},
			map[string]any{"user": userID.String()})
	})
}

// RemoveGroupMember removes a user from a group. It refuses if that would
// leave no admin.
func (s *Service) RemoveGroupMember(ctx context.Context, groupID, userID uuid.UUID) error {
	return s.guarded(ctx, "group", groupID.String(), func(tx pgx.Tx) error {
		q := queries.New(tx)
		if err := s.requireGroupCovers(ctx, tx, groupID); err != nil {
			return err
		}
		err := keepingAnAdmin(ctx, q, func() error {
			n, err := q.RemoveGroupMember(ctx, queries.RemoveGroupMemberParams{GroupID: groupID, UserID: userID})
			if err == nil && n == 0 {
				err = fmt.Errorf("%w: membership", ErrNotFound)
			}
			return err
		})
		if err != nil {
			return err
		}
		return s.record(ctx, tx, "group.member.remove", audit.Target{Type: "group", ID: groupID.String()},
			map[string]any{"user": userID.String()})
	})
}

// RemoveUser deletes a user's memberships, role assignments and grants,
// within the transaction that deletes the user. It refuses if that would
// leave no admin.
func (s *Service) RemoveUser(ctx context.Context, tx pgx.Tx, userID uuid.UUID) error {
	q := queries.New(tx)
	if _, err := tx.Exec(ctx, "LOCK TABLE role_assignments IN EXCLUSIVE MODE"); err != nil {
		return err
	}
	return keepingAnAdmin(ctx, q, func() error {
		if err := q.DeleteUserMemberships(ctx, userID); err != nil {
			return err
		}
		return deletePrincipalRows(ctx, q, UserPrincipal(userID))
	})
}

func deletePrincipalRows(ctx context.Context, q *queries.Queries, p Principal) error {
	if err := q.DeletePrincipalAssignments(ctx, queries.DeletePrincipalAssignmentsParams{
		PrincipalType: string(p.Type), PrincipalID: p.ID,
	}); err != nil {
		return err
	}
	return q.DeletePrincipalGrants(ctx, queries.DeletePrincipalGrantsParams{
		PrincipalType: string(p.Type), PrincipalID: p.ID,
	})
}

var resourceTypeRE = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

// Grant gives a principal a level on a resource, replacing any level it
// had there. Use LevelNone to revoke.
func (s *Service) Grant(ctx context.Context, r Resource, p Principal, level Level) error {
	if !resourceTypeRE.MatchString(r.Type) || r.ID == uuid.Nil || !p.valid() || level < LevelNone || level > LevelManage {
		return fmt.Errorf("%w: grant", ErrInvalid)
	}
	return s.tx(ctx, func(tx pgx.Tx) error {
		q := queries.New(tx)
		target := audit.Target{Type: r.Type, ID: r.ID.String()}
		details := map[string]any{"principalType": string(p.Type), "principal": p.ID.String(), "level": level.String()}
		if level == LevelNone {
			n, err := q.DeleteGrant(ctx, queries.DeleteGrantParams{
				ResourceType: r.Type, ResourceID: r.ID, PrincipalType: string(p.Type), PrincipalID: p.ID,
			})
			if err != nil || n == 0 {
				return err
			}
			return s.record(ctx, tx, "grant.revoke", target, details)
		}
		if err := q.PutGrant(ctx, queries.PutGrantParams{
			ResourceType: r.Type, ResourceID: r.ID, PrincipalType: string(p.Type), PrincipalID: p.ID, Level: level.String(),
		}); isForeignKeyViolation(err) {
			return fmt.Errorf("%w: %s", ErrNotFound, p.Type)
		} else if err != nil {
			return err
		}
		return s.record(ctx, tx, "grant.set", target, details)
	})
}

// tx runs fn in a transaction. Role assignment changes take an exclusive
// lock first, which keeps the last-admin check race-free.
func (s *Service) tx(ctx context.Context, fn func(pgx.Tx) error) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "LOCK TABLE role_assignments IN EXCLUSIVE MODE"); err != nil {
			return err
		}
		return fn(tx)
	})
}

// record audits a change made by the context's subject (or the system when
// there is none, for example during first-run set-up).
func (s *Service) record(ctx context.Context, tx pgx.Tx, action string, target audit.Target, details map[string]any) error {
	actor := audit.Actor{Type: audit.ActorSystem}
	if a, ok := audit.ActorFromContext(ctx); ok {
		actor = a
	} else if sub, ok := s.subject(ctx); ok {
		actor = audit.Actor{Type: audit.ActorUser, ID: sub.UserID.String()}
		if sub.Kind == KindServiceAccount {
			actor.Type = audit.ActorServiceAccount
		}
	}
	return s.audit.RecordTx(ctx, tx, audit.Event{
		Actor: actor, Action: action, Target: target, Outcome: audit.Success, Details: details,
	})
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

func isForeignKeyViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23503"
}
