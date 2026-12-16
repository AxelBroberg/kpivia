// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Package updatecheck tells administrators that a newer Kpivia release
// exists. Once a day it reads the latest GitHub release (an unauthenticated
// GET that carries no instance data, only a User-Agent with this build's
// version) and keeps the answer in memory. KPIVIA_UPDATE_CHECK=false turns it
// off for air-gapped and privacy-sensitive installations.
//
// A release counts as a security release when its notes contain a line that
// starts with "Security:" or a heading named "Security" (release-please's
// "Security Fixes" section also counts); the banner then says so.
package updatecheck

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Interval is how often the check runs.
const Interval = 24 * time.Hour

const (
	maxBody  = 1 << 20
	maxNotes = 4000
)

// Status is what the last check found.
type Status struct {
	// Enabled is false when the check is switched off.
	Enabled bool
	// Current is the running version.
	Current string
	// Latest is the newest released version without a leading "v"; empty
	// before the first successful check.
	Latest          string
	UpdateAvailable bool
	Security        bool
	ReleaseURL      string
	Notes           string
	PublishedAt     time.Time
	// CheckedAt is the last successful check; zero if none yet.
	CheckedAt time.Time
	// Error describes the last failed attempt; empty when it succeeded.
	Error string
}

// Checker runs the check and holds its result.
type Checker struct {
	enabled bool
	url     string
	current string
	client  *http.Client
	logger  *slog.Logger
	now     func() time.Time

	mu     sync.RWMutex
	status Status
}

// New returns a Checker for the running version current. A "dev" build never
// reports an update.
func New(enabled bool, url, current string, logger *slog.Logger) *Checker {
	return &Checker{
		enabled: enabled, url: url, current: strings.TrimPrefix(current, "v"),
		client: &http.Client{Timeout: 15 * time.Second},
		logger: logger, now: time.Now,
		status: Status{Enabled: enabled, Current: strings.TrimPrefix(current, "v")},
	}
}

// Status returns the result of the last check.
func (c *Checker) Status() Status {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.status
}

// Run checks at start and then every Interval until ctx ends. It returns nil
// at once when the check is off.
func (c *Checker) Run(ctx context.Context) error {
	if !c.enabled {
		return nil
	}
	t := time.NewTimer(30 * time.Second) // let the server settle first
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-t.C:
		}
		c.Check(ctx)
		t.Reset(Interval)
	}
}

type release struct {
	TagName     string    `json:"tag_name"`
	HTMLURL     string    `json:"html_url"`
	Body        string    `json:"body"`
	Prerelease  bool      `json:"prerelease"`
	Draft       bool      `json:"draft"`
	PublishedAt time.Time `json:"published_at"`
}

// Check fetches the latest release once and stores the outcome.
func (c *Checker) Check(ctx context.Context) {
	rel, err := c.fetch(ctx)
	c.mu.Lock()
	defer c.mu.Unlock()
	if err != nil {
		c.status.Error = err.Error()
		c.logger.Warn("update check failed", "error", err)
		return
	}
	latest := strings.TrimPrefix(rel.TagName, "v")
	notes := rel.Body
	if len(notes) > maxNotes {
		notes = notes[:maxNotes]
	}
	c.status = Status{
		Enabled: true, Current: c.current, Latest: latest,
		UpdateAvailable: Newer(latest, c.current),
		Security:        isSecurity(rel.Body),
		ReleaseURL:      safeURL(rel.HTMLURL), Notes: notes,
		PublishedAt: rel.PublishedAt, CheckedAt: c.now(),
	}
}

func (c *Checker) fetch(ctx context.Context) (release, error) {
	var rel release
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.url, nil)
	if err != nil {
		return rel, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "kpivia/"+c.current)
	resp, err := c.client.Do(req)
	if err != nil {
		return rel, errors.New("release server unreachable")
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return rel, fmt.Errorf("release server answered %d", resp.StatusCode)
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxBody)).Decode(&rel); err != nil {
		return rel, errors.New("unreadable release response")
	}
	if rel.Draft || rel.Prerelease || rel.TagName == "" {
		return rel, errors.New("no stable release found")
	}
	return rel, nil
}

// safeURL keeps only https links, since the web UI renders it as a link.
func safeURL(u string) string {
	if strings.HasPrefix(u, "https://") {
		return u
	}
	return ""
}

var securityRe = regexp.MustCompile(`(?im)^\s*(#{1,6}\s*security\b|security:)`)

func isSecurity(notes string) bool { return securityRe.MatchString(notes) }

// Newer reports whether version a is newer than b (both MAJOR.MINOR.PATCH,
// optional "v" prefix and "-pre" suffix, which sorts before the release).
// Anything unparsable, including "dev", is never newer.
func Newer(a, b string) bool {
	pa, ok1 := parse(a)
	pb, ok2 := parse(b)
	if !ok1 || !ok2 {
		return false
	}
	for i := range 3 {
		if pa.n[i] != pb.n[i] {
			return pa.n[i] > pb.n[i]
		}
	}
	return !pa.pre && pb.pre
}

type ver struct {
	n   [3]int
	pre bool
}

func parse(s string) (ver, bool) {
	s = strings.TrimPrefix(s, "v")
	s, _, _ = strings.Cut(s, "+")
	s, pre, hasPre := strings.Cut(s, "-")
	_ = pre
	parts := strings.Split(s, ".")
	if len(parts) != 3 {
		return ver{}, false
	}
	v := ver{pre: hasPre}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return ver{}, false
		}
		v.n[i] = n
	}
	return v, true
}
