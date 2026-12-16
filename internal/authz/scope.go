// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package authz

import (
	"context"

	"github.com/google/uuid"
)

// Scope tells modules whose SQL filters by permission itself (for example
// search) whose grants to apply.
type Scope struct {
	// UserID is the subject; their own and their groups' resource grants
	// apply.
	UserID uuid.UUID
	// All is set when the subject sees every resource: an admin whose
	// credentials carry no token scopes, as in RequireResource.
	All bool
}

// Scope returns the subject's Scope. It returns ErrUnauthenticated without a
// subject.
func (a *Authorizer) Scope(ctx context.Context) (Scope, error) {
	s, ok := a.subject(ctx)
	if !ok {
		return Scope{}, ErrUnauthenticated
	}
	g, err := a.load(ctx, s)
	if err != nil {
		return Scope{}, err
	}
	return Scope{UserID: s.UserID, All: g.admin && s.Scopes == nil}, nil
}
