// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package authz

import (
	"context"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/AxelBroberg/kpivia/internal/audit"
	"github.com/AxelBroberg/kpivia/internal/authz/queries"
)

// Limits on user attributes.
const (
	MaxAttributes      = 50
	MaxAttributeValues = 100
	maxValueLength     = 200
)

var attributeKeyPattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,62}$`)

// PolicyContext is what row-level data policies need to know about a user.
type PolicyContext struct {
	// Groups are the names of the user's groups.
	Groups []string
	// Attributes are the user's attributes, for example "region": ["EU"].
	Attributes map[string][]string
	// Unrestricted is true for administrators acting without a scoped
	// token; data policies do not apply to them.
	Unrestricted bool
}

// PolicyContext returns the groups, attributes and administrator status of
// a user. If ctx carries a scoped subject for the same user (an API token),
// the user is never unrestricted.
func (s *Service) PolicyContext(ctx context.Context, userID uuid.UUID) (PolicyContext, error) {
	q := queries.New(s.pool)
	groups, err := q.ListUserGroupNames(ctx, userID)
	if err != nil {
		return PolicyContext{}, fmt.Errorf("authz: policy context: %w", err)
	}
	attrs, err := q.ListUserAttributes(ctx, userID)
	if err != nil {
		return PolicyContext{}, fmt.Errorf("authz: policy context: %w", err)
	}
	roles, err := q.ListSubjectRoles(ctx, userID)
	if err != nil {
		return PolicyContext{}, fmt.Errorf("authz: policy context: %w", err)
	}
	pc := PolicyContext{Groups: groups, Attributes: make(map[string][]string, len(attrs))}
	if pc.Groups == nil {
		pc.Groups = []string{}
	}
	for _, a := range attrs {
		pc.Attributes[a.Key] = a.Values
	}
	for _, r := range roles {
		if r.BuiltIn && r.Key == RoleAdmin {
			pc.Unrestricted = true
		}
	}
	if sub, ok := s.subject(ctx); ok && sub.UserID == userID && sub.Scopes != nil {
		pc.Unrestricted = false
	}
	return pc, nil
}

// UserAttributes returns a user's attributes; ErrNotFound if the user does
// not exist.
func (s *Service) UserAttributes(ctx context.Context, userID uuid.UUID) (map[string][]string, error) {
	q := queries.New(s.pool)
	ok, err := q.UserExists(ctx, userID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("%w: user", ErrNotFound)
	}
	rows, err := q.ListUserAttributes(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := make(map[string][]string, len(rows))
	for _, r := range rows {
		out[r.Key] = r.Values
	}
	return out, nil
}

// SetUserAttributes replaces all attributes of a user. The audit event
// names the keys only: values can be personal data.
func (s *Service) SetUserAttributes(ctx context.Context, userID uuid.UUID, attrs map[string][]string) error {
	if err := validateAttributes(attrs); err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := queries.New(tx)
		ok, err := q.UserExists(ctx, userID)
		if err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("%w: user", ErrNotFound)
		}
		if err := q.DeleteUserAttributes(ctx, userID); err != nil {
			return err
		}
		keys := slices.Sorted(maps.Keys(attrs))
		for _, k := range keys {
			if err := q.InsertUserAttribute(ctx, queries.InsertUserAttributeParams{UserID: userID, Key: k, Values: attrs[k]}); err != nil {
				return err
			}
		}
		return s.record(ctx, tx, "user.attributes.set", audit.Target{Type: "user", ID: userID.String()},
			map[string]any{"keys": keys})
	})
}

func validateAttributes(attrs map[string][]string) error {
	if len(attrs) > MaxAttributes {
		return fmt.Errorf("%w: at most %d attributes", ErrInvalid, MaxAttributes)
	}
	for k, vs := range attrs {
		if !attributeKeyPattern.MatchString(k) {
			return fmt.Errorf("%w: attribute key %q must be 1 to 63 lowercase letters, digits or underscores", ErrInvalid, k)
		}
		if len(vs) == 0 || len(vs) > MaxAttributeValues {
			return fmt.Errorf("%w: attribute %q needs 1 to %d values", ErrInvalid, k, MaxAttributeValues)
		}
		for _, v := range vs {
			if v == "" || len(v) > maxValueLength || !utf8.ValidString(v) || strings.ContainsRune(v, 0) {
				return fmt.Errorf("%w: values of attribute %q must be 1 to %d bytes of UTF-8", ErrInvalid, k, maxValueLength)
			}
		}
	}
	return nil
}

// RoleKeys returns the keys of the roles a user holds, directly or through
// groups. Data apps use it to decide who may see an action or approve.
func (s *Service) RoleKeys(ctx context.Context, userID uuid.UUID) ([]string, error) {
	rows, err := queries.New(s.pool).ListSubjectRoles(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("authz: role keys: %w", err)
	}
	keys := make([]string, 0, len(rows))
	for _, r := range rows {
		keys = append(keys, r.Key)
	}
	return keys, nil
}
