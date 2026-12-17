// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Package authz decides who may do what (docs/security-compliance.md §3).
//
// Two kinds of checks exist, and both deny by default:
//
//   - Permissions are instance-wide capabilities such as "users.manage" or
//     "query.sql". Users get them from roles, assigned directly or through
//     groups. Built-in roles (Viewer, Analyst, Editor, Admin, Auditor) take
//     their permissions from this package; custom roles store theirs. Every
//     API operation declares the permission it needs (x-kpivia-permission in
//     api/openapi.yaml), and internal/api enforces it before the handler
//     runs; Require does the same for service code.
//   - Resource levels (view, edit, manage) control single objects such as a
//     collection or data source. Grants go to users or groups; the highest
//     level over the resource and its ancestors applies. Admins have manage
//     on everything. Check them in the service layer with RequireResource,
//     not only in handlers.
//
// The authenticated subject comes from a SubjectFunc supplied by the
// identity module (auth.CurrentUser). Authorizer caches a subject's roles
// per request when the context went through Middleware. Denials of
// authenticated subjects are audited.
package authz

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"sync"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/AxelBroberg/kpivia/internal/audit"
	"github.com/AxelBroberg/kpivia/internal/authz/queries"
	"github.com/AxelBroberg/kpivia/internal/platform/database"
)

// Errors returned by checks. Handlers map ErrUnauthenticated to 401 and
// ErrDenied to 403.
var (
	ErrUnauthenticated = errors.New("authentication required")
	ErrDenied          = errors.New("permission denied")
)

// SubjectKind distinguishes people from machine identities.
type SubjectKind string

// Subject kinds.
const (
	KindUser           SubjectKind = "user"
	KindServiceAccount SubjectKind = "service_account"
)

// Subject is the authenticated caller.
type Subject struct {
	// UserID is the user or service account ID; roles and grants attach to it.
	UserID uuid.UUID
	Kind   SubjectKind
	// Scopes, when non-nil, restricts the subject to these permissions, for
	// example an API token's scopes. It never adds permissions.
	Scopes []Permission
}

// SubjectFunc returns the authenticated subject of a request context.
type SubjectFunc func(ctx context.Context) (Subject, bool)

// NoSubject is a SubjectFunc for servers without authentication: nobody is
// signed in, so only public operations are allowed.
func NoSubject(context.Context) (Subject, bool) { return Subject{}, false }

// Resource identifies one object for RequireResource.
type Resource struct {
	// Type is the kind of object, for example "collection".
	Type string
	ID   uuid.UUID
	// Ancestors are the IDs of containing objects of the same type (for
	// example parent collections); their grants apply too.
	Ancestors []uuid.UUID
}

// Checker is what modules depend on to authorise actions.
type Checker interface {
	// Require returns nil if the subject in ctx holds p.
	Require(ctx context.Context, p Permission) error
	// RequireResource returns nil if the subject in ctx holds at least
	// level on r.
	RequireResource(ctx context.Context, level Level, r Resource) error
	// Filter returns the IDs among ids, all of resourceType, on which the
	// subject in ctx holds at least level.
	Filter(ctx context.Context, level Level, resourceType string, ids []uuid.UUID) ([]uuid.UUID, error)
}

// Authorizer evaluates permissions against the database.
type Authorizer struct {
	pool    *pgxpool.Pool
	subject SubjectFunc
	audit   audit.Recorder
}

var _ Checker = (*Authorizer)(nil)

// NewAuthorizer returns an Authorizer. subject identifies the caller;
// recorder receives denial events.
func NewAuthorizer(pool *pgxpool.Pool, subject SubjectFunc, recorder audit.Recorder) *Authorizer {
	return &Authorizer{pool: pool, subject: subject, audit: recorder}
}

// grants is a subject's evaluated roles.
type grants struct {
	admin bool
	perms map[Permission]bool
}

type cacheKey struct{}

type cache struct {
	mu      sync.Mutex
	userID  uuid.UUID
	grants  *grants
	present bool
}

// Middleware lets an Authorizer cache the subject's roles for the duration
// of one request.
func Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), cacheKey{}, &cache{})))
	})
}

// load returns the subject's grants, from the request cache if possible.
func (a *Authorizer) load(ctx context.Context, s Subject) (*grants, error) {
	c, _ := ctx.Value(cacheKey{}).(*cache)
	if c != nil {
		c.mu.Lock()
		defer c.mu.Unlock()
		if c.present && c.userID == s.UserID {
			return c.grants, nil
		}
	}
	g, err := loadGrants(ctx, a.pool, s.UserID)
	if err != nil {
		return nil, err
	}
	if c != nil {
		c.userID, c.grants, c.present = s.UserID, g, true
	}
	return g, nil
}

// loadGrants evaluates the roles of a user, service account or any other
// principal that holds roles through groups.
func loadGrants(ctx context.Context, db queries.DBTX, userID uuid.UUID) (*grants, error) {
	rows, err := queries.New(db).ListSubjectRoles(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("authz: load roles: %w", err)
	}
	g := &grants{perms: map[Permission]bool{}}
	for _, r := range rows {
		perms := r.Permissions
		if r.BuiltIn {
			perms = nil
			for _, p := range builtIn[r.Key] {
				perms = append(perms, string(p))
			}
			g.admin = g.admin || r.Key == RoleAdmin
		}
		for _, p := range perms {
			if Valid(Permission(p)) {
				g.perms[Permission(p)] = true
			}
		}
	}
	return g, nil
}

func (s Subject) scoped(p Permission) bool { return s.Scopes == nil || slices.Contains(s.Scopes, p) }

// Require implements Checker.
func (a *Authorizer) Require(ctx context.Context, p Permission) error {
	s, ok := a.subject(ctx)
	if !ok {
		return ErrUnauthenticated
	}
	if p == Authenticated {
		return nil
	}
	if !Valid(p) {
		// Deny unknown permissions, including Public: a public operation
		// never reaches Require.
		return a.deny(ctx, s, "permission", string(p), "unknown permission")
	}
	g, err := a.load(ctx, s)
	if err != nil {
		return err
	}
	if !g.perms[p] || !s.scoped(p) || instanceWide(ctx, p) {
		return a.deny(ctx, s, "permission", string(p), "")
	}
	return nil
}

// RequireResource implements Checker.
func (a *Authorizer) RequireResource(ctx context.Context, level Level, r Resource) error {
	s, ok := a.subject(ctx)
	if !ok {
		return ErrUnauthenticated
	}
	if level <= LevelNone || level > LevelManage || r.Type == "" {
		return a.deny(ctx, s, r.Type, r.ID.String(), "invalid check")
	}
	g, err := a.load(ctx, s)
	if err != nil {
		return err
	}
	if g.admin && s.Scopes == nil {
		return nil
	}
	have, err := a.resourceLevel(ctx, s.UserID, r)
	if err != nil {
		return err
	}
	if have < level {
		return a.deny(ctx, s, r.Type, r.ID.String(), "level "+level.String())
	}
	return nil
}

// resourceLevel returns the highest level the user holds on r.
func (a *Authorizer) resourceLevel(ctx context.Context, userID uuid.UUID, r Resource) (Level, error) {
	ids := append([]uuid.UUID{r.ID}, r.Ancestors...)
	levels, err := queries.New(a.pool).ListResourceLevels(ctx, queries.ListResourceLevelsParams{
		ResourceType: r.Type, ResourceIds: ids, UserID: userID,
	})
	if err != nil {
		return LevelNone, fmt.Errorf("authz: load grants: %w", err)
	}
	best := LevelNone
	for _, s := range levels {
		if l, ok := ParseLevel(s); ok && l > best {
			best = l
		}
	}
	return best, nil
}

// deny records the denial and returns ErrDenied.
func (a *Authorizer) deny(ctx context.Context, s Subject, targetType, targetID, reason string) error {
	actor := audit.ActorUser
	if s.Kind == KindServiceAccount {
		actor = audit.ActorServiceAccount
	}
	details := map[string]any{}
	if reason != "" {
		details["reason"] = reason
	}
	t := audit.Target{Type: "permission", ID: targetID}
	if targetType != "permission" {
		t = audit.Target{Type: targetType, ID: targetID}
	}
	if t.Type == "" {
		t = audit.Target{}
	}
	err := a.audit.Record(ctx, audit.Event{
		Actor:   audit.Actor{Type: actor, ID: s.UserID.String()},
		Action:  "authz.deny",
		Target:  t,
		Outcome: audit.Denied,
		Details: details,
	})
	if err != nil {
		return fmt.Errorf("authz: record denial: %w", err)
	}
	return ErrDenied
}

// Has reports whether the subject in ctx holds p, without auditing a denial.
// For choices that shape a response (for example whether to include emails),
// not for authorising an operation: use Require for that.
func (a *Authorizer) Has(ctx context.Context, p Permission) (bool, error) {
	s, ok := a.subject(ctx)
	if !ok {
		return false, nil
	}
	g, err := a.load(ctx, s)
	if err != nil {
		return false, err
	}
	return g.perms[p] && s.scoped(p) && !instanceWide(ctx, p), nil
}

// instanceWide reports whether p changes settings shared by every workspace
// and ctx is confined to one workspace. Confined callers never hold such
// permissions; platform administrators are not confined and keep them.
func instanceWide(ctx context.Context, p Permission) bool {
	if p != SettingsManage {
		return false
	}
	_, confined := database.WorkspaceFrom(ctx)
	return confined
}

// PrivilegedPermissions are the permissions that make a user "privileged"
// for the MFA policy and for the superset rule (RequireCovers): whoever
// holds one can create access for others or take over other accounts.
// GroupsManage is included because adding people to a group that carries
// roles grants those roles.
func PrivilegedPermissions() []Permission {
	return []Permission{UsersManage, GroupsManage, RolesManage, SettingsManage, TokensManage}
}

// ErrInsufficientPrivilege is returned when the caller tries to act on an
// account, group or role that holds permissions the caller lacks (the
// superset rule). Handlers map it to 403 with code insufficient_privilege.
var ErrInsufficientPrivilege = errors.New("the target holds permissions you do not hold")

// privileged reports whether the permission set contains a privileged one.
func privileged(perms map[Permission]bool) bool {
	return slices.ContainsFunc(PrivilegedPermissions(), func(p Permission) bool { return perms[p] })
}

// covers reports whether the actor may act on a target holding target:
// non-privileged targets are always covered; privileged ones only if the
// actor is an unscoped Admin or holds (within its scopes) every permission
// of the target.
func covers(s Subject, actor *grants, target map[Permission]bool) bool {
	if !privileged(target) {
		return true
	}
	if actor.admin && s.Scopes == nil {
		return true
	}
	for p := range target {
		if !actor.perms[p] || !s.scoped(p) {
			return false
		}
	}
	return true
}

// RequireCovers returns nil if the subject in ctx may act on the user or
// service account target: it holds no privileged permissions, or the
// subject is an Admin or holds every permission the target holds. Use it
// before resetting passwords or MFA, disabling, revoking sessions or
// minting tokens for another account, so that users.manage or tokens.manage
// cannot be used to take over a more powerful account. A refusal is audited
// and is ErrInsufficientPrivilege.
func (a *Authorizer) RequireCovers(ctx context.Context, target uuid.UUID) error {
	s, ok := a.subject(ctx)
	if !ok {
		return ErrUnauthenticated
	}
	actor, err := a.load(ctx, s)
	if err != nil {
		return err
	}
	tg, err := loadGrants(ctx, a.pool, target)
	if err != nil {
		return err
	}
	if covers(s, actor, tg.perms) {
		return nil
	}
	if err := a.deny(ctx, s, "user", target.String(), "target holds permissions the caller lacks"); err != nil && !errors.Is(err, ErrDenied) {
		return err
	}
	return ErrInsufficientPrivilege
}

// HoldsAny reports whether the user holds at least one of perms through a
// role (directly or through a group). Token scopes are not considered.
func (a *Authorizer) HoldsAny(ctx context.Context, userID uuid.UUID, perms ...Permission) (bool, error) {
	g, err := a.load(ctx, Subject{UserID: userID, Kind: KindUser})
	if err != nil {
		return false, err
	}
	return slices.ContainsFunc(perms, func(p Permission) bool { return g.perms[p] }), nil
}
