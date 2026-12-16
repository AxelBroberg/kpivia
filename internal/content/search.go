// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package content

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"

	"github.com/AxelBroberg/kpivia/internal/authz"
	"github.com/AxelBroberg/kpivia/internal/content/queries"
)

// Scoper tells the service whose grants apply to search; *authz.Authorizer
// implements it.
type Scoper interface {
	Scope(ctx context.Context) (authz.Scope, error)
}

// TypeCollection is the search result type of collections; items use their
// kind.
const TypeCollection = "collection"

// Limits of a search.
const (
	DefaultSearchLimit = 20
	MaxSearchLimit     = 50
	maxSearchTerms     = 8
	maxTermLen         = 64
	maxQueryLen        = 200
)

// SearchParams selects what to search for.
type SearchParams struct {
	// Query is free text; an empty query lists the most recently changed
	// content.
	Query string
	// Types limits results to "collection" and/or item kinds; empty means all.
	Types []string
	Limit int
}

// SearchResult is one hit.
type SearchResult struct {
	Type           string
	ID             uuid.UUID
	Name           string
	Description    string
	CollectionID   *uuid.UUID
	CollectionName string
	UpdatedAt      time.Time
}

// Search finds collections and content items by name and description, best
// match first. Matching is by word prefix (full-text search) and by similarity
// (trigrams), so partial words and small typos still find things. Only what
// the subject may view is returned: the permission filter is part of the SQL
// statement, so nothing else is read, ranked or counted.
func (s *Service) Search(ctx context.Context, p SearchParams) ([]SearchResult, error) {
	if s.deps.Scoper == nil {
		return nil, fmt.Errorf("content: search needs a Scoper")
	}
	if len([]rune(p.Query)) > maxQueryLen {
		return nil, fmt.Errorf("%w: query is longer than %d characters", ErrInvalid, maxQueryLen)
	}
	limit := p.Limit
	if limit <= 0 {
		limit = DefaultSearchLimit
	}
	limit = min(limit, MaxSearchLimit)
	for _, t := range p.Types {
		if t != TypeCollection {
			if _, ok := s.deps.Validators[t]; !ok {
				return nil, fmt.Errorf("%w: unknown type %q", ErrInvalid, t)
			}
		}
	}
	tsq, term := tsQuery(p.Query)
	if strings.TrimSpace(p.Query) != "" && tsq == "" {
		return []SearchResult{}, nil // only punctuation
	}
	scope, err := s.deps.Scoper.Scope(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := s.q.SearchContent(ctx, queries.SearchContentParams{
		UserID: scope.UserID, SeeAll: scope.All, Tsquery: tsq, Term: term,
		Types: append([]string{}, p.Types...), RowLimit: int32(limit), // #nosec G115 -- capped above
	})
	if err != nil {
		return nil, err
	}
	out := make([]SearchResult, 0, len(rows))
	for _, r := range rows {
		res := SearchResult{Type: r.Type, ID: r.ID, Name: r.Name, Description: r.Description,
			CollectionName: r.CollectionName, UpdatedAt: r.UpdatedAt}
		if r.CollectionID != uuid.Nil {
			id := r.CollectionID
			res.CollectionID = &id
		}
		out = append(out, res)
	}
	return out, nil
}

// tsQuery turns free text into a to_tsquery expression matching every word by
// prefix ("rev gro" becomes "rev:* & gro:*") and the plain term for trigram
// matching. Only letters and digits survive, so the expression cannot carry
// tsquery operators. Both are empty for an empty query.
func tsQuery(q string) (tsq, term string) {
	words := strings.FieldsFunc(strings.ToLower(q), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	if len(words) > maxSearchTerms {
		words = words[:maxSearchTerms]
	}
	parts := make([]string, 0, len(words))
	for _, w := range words {
		if r := []rune(w); len(r) > maxTermLen {
			w = string(r[:maxTermLen])
		}
		parts = append(parts, w+":*")
	}
	return strings.Join(parts, " & "), strings.Join(words, " ")
}
