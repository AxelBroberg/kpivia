// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package api

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/AxelBroberg/kpivia/internal/api/gen"
	"github.com/AxelBroberg/kpivia/internal/auth"
	"github.com/AxelBroberg/kpivia/internal/authz"
)

// Limits of the directory search used by the share dialog.
const (
	directoryMinQuery = 2
	directoryMaxQuery = 100
	directoryLimit    = 20
	// A person typing a name makes a few searches a second at most.
	directoryPerMinute = 60
	directoryBurst     = 15
)

// directoryLimiter is a small per-caller token bucket kept in memory; each
// replica limits independently.
type directoryLimiter struct {
	mu      sync.Mutex
	buckets map[string]*directoryBucket
}

type directoryBucket struct {
	tokens float64
	last   time.Time
}

func (l *directoryLimiter) allow(key string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.buckets == nil {
		l.buckets = map[string]*directoryBucket{}
	}
	if len(l.buckets) > 10000 {
		for k, b := range l.buckets {
			if now.Sub(b.last) > time.Minute {
				delete(l.buckets, k)
			}
		}
	}
	b, ok := l.buckets[key]
	if !ok {
		b = &directoryBucket{tokens: directoryBurst, last: now}
		l.buckets[key] = b
	}
	b.tokens = min(directoryBurst, b.tokens+now.Sub(b.last).Seconds()*directoryPerMinute/60)
	b.last = now
	if b.tokens < 1 {
		return false
	}
	b.tokens--
	return true
}

// hasPermission reports whether the caller holds p, without auditing a
// denial. Without that capability the answer is no (the safe side).
func (s *Server) hasPermission(ctx context.Context, p authz.Permission) bool {
	h, ok := s.deps.Authz.(interface {
		Has(context.Context, authz.Permission) (bool, error)
	})
	if !ok {
		return false
	}
	has, err := h.Has(ctx, p)
	return err == nil && has
}

// SearchDirectory implements gen.StrictServerInterface.
func (s *Server) SearchDirectory(ctx context.Context, req gen.SearchDirectoryRequestObject) (gen.SearchDirectoryResponseObject, error) {
	q := strings.TrimSpace(req.Params.Q)
	if n := utf8.RuneCountInString(q); n < directoryMinQuery || n > directoryMaxQuery {
		return nil, clientError(http.StatusBadRequest, "Search needs at least 2 characters.")
	}
	caller, ok := auth.CurrentUser(ctx)
	if !ok {
		return nil, authz.ErrUnauthenticated
	}
	if !s.directoryLimit.allow(caller.ID.String(), time.Now()) {
		return nil, clientError(http.StatusTooManyRequests, "Too many searches. Wait a moment and try again.")
	}
	want := func(t gen.SearchDirectoryParamsType) bool {
		return req.Params.Type == nil || *req.Params.Type == t
	}
	out := gen.SearchDirectory200JSONResponse{Items: []gen.DirectoryEntry{}}
	if want(gen.SearchDirectoryParamsTypeUser) {
		if s.deps.Auth == nil {
			return nil, errUnavailable
		}
		withEmail := s.hasPermission(ctx, authz.UsersRead)
		users, err := s.deps.Auth.SearchUsers(ctx, q, directoryLimit, withEmail)
		if err != nil {
			return nil, err
		}
		for _, u := range users {
			e := gen.DirectoryEntry{Type: gen.DirectoryEntryTypeUser, Id: u.ID, DisplayName: u.DisplayName}
			if u.Email != "" {
				email := u.Email
				e.Email = &email
			}
			out.Items = append(out.Items, e)
		}
	}
	if want(gen.SearchDirectoryParamsTypeGroup) {
		svc, err := s.access()
		if err != nil {
			return nil, err
		}
		groups, err := svc.SearchGroups(ctx, q, directoryLimit)
		if err != nil {
			return nil, err
		}
		for _, g := range groups {
			out.Items = append(out.Items, gen.DirectoryEntry{Type: gen.DirectoryEntryTypeGroup, Id: g.ID, DisplayName: g.Name})
		}
	}
	return out, nil
}
