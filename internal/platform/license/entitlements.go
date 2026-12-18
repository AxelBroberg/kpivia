// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package license

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"
)

// Feature names a capability that a commercial edition unlocks.
//
// Only features that are not yet released may be gated. Everything that
// exists in a release stays available in Community: dashboards, the SQL
// editor, charts, schedules, alerts, MFA and passkeys, OIDC SSO, local
// accounts, RBAC, encryption, the audit log and the GDPR toolkit. When a new
// paid feature is built, add a constant here with the plan that includes it,
// call Require in its handler (or declare x-kpivia-feature on its operation
// in api/openapi.yaml) and add it to the catalogue below.
type Feature string

// Features. These two are the tier markers: capabilities reserved for the
// Business and Enterprise editions respectively, before they get an
// identifier of their own. No released feature is gated by either.
const (
	FeatureBusiness   Feature = "business_features"
	FeatureEnterprise Feature = "enterprise_features"
)

// catalogue maps every feature to the lowest plan that includes it.
var catalogue = map[Feature]Plan{
	FeatureBusiness:   PlanBusiness,
	FeatureEnterprise: PlanEnterprise,
}

// ParseFeature returns the feature with the given identifier.
func ParseFeature(s string) (Feature, bool) {
	f := Feature(s)
	_, ok := catalogue[f]
	return f, ok
}

// Features lists every known feature, sorted.
func Features() []Feature {
	out := make([]Feature, 0, len(catalogue))
	for f := range catalogue {
		out = append(out, f)
	}
	slices.Sort(out)
	return out
}

// MinPlan is the lowest plan that includes f; Enterprise for unknown
// features, so that they are never granted by accident.
func (f Feature) MinPlan() Plan {
	if p, ok := catalogue[f]; ok {
		return p
	}
	return PlanEnterprise
}

func planRank(p Plan) int {
	switch p {
	case PlanBusiness:
		return 1
	case PlanEnterprise:
		return 2
	}
	return 0
}

// GracePeriod is how long paid features keep working after a license has
// expired. After it they are off; data and Community features are untouched.
const GracePeriod = 30 * 24 * time.Hour

// Status says where the installation stands.
type Status string

// Statuses.
const (
	// StatusCommunity: no license key is configured.
	StatusCommunity Status = "community"
	// StatusActive: a valid license; paid features are on.
	StatusActive Status = "active"
	// StatusGrace: the license has expired less than GracePeriod ago; paid
	// features are still on.
	StatusGrace Status = "grace"
	// StatusExpired: expired beyond the grace period; paid features are off.
	StatusExpired Status = "expired"
	// StatusNotYetValid: the license starts in the future; paid features are off.
	StatusNotYetValid Status = "not_yet_valid"
	// StatusInvalid: the key is not genuine, is damaged or belongs to
	// another installation; paid features are off.
	StatusInvalid Status = "invalid"
)

// Manager holds the verified license of this installation. The key is
// verified when it is set; the effect of time (grace, expiry) is computed on
// each call. The key can be replaced while the server runs (Replace). It is
// safe for concurrent use. A nil *Manager behaves as Community.
type Manager struct {
	keys       Keyring
	instanceID string
	now        func() time.Time

	mu     sync.RWMutex
	claims *Claims
	err    error
	// token is the verified key, kept only to sign usage reports. Never
	// logged or returned.
	token string
}

// ErrKeyRejected is matched (errors.Is) by the error Check returns for a key
// that cannot be installed.
var ErrKeyRejected = errors.New("license: key rejected")

// KeyError says why a key was rejected.
type KeyError struct {
	// Reason is "malformed", "unknown_key", "bad_signature",
	// "invalid_claims", "other_instance" or "expired".
	Reason string
}

func (e *KeyError) Error() string { return "license: key rejected: " + e.Reason }

// Is makes errors.Is(err, ErrKeyRejected) true.
func (e *KeyError) Is(target error) bool { return target == ErrKeyRejected }

// NewManager verifies token (empty means Community) against keys. now is the
// clock; nil uses time.Now. The result is never nil.
func NewManager(token string, keys Keyring, instanceID string, now func() time.Time) *Manager {
	if now == nil {
		now = time.Now
	}
	m := &Manager{keys: keys, instanceID: instanceID, now: now}
	m.Replace(token)
	return m
}

// evaluate verifies token. A genuine key that has expired or has not started
// is returned with its claims (time decides what it grants, see Snapshot).
func (m *Manager) evaluate(token string) (claims *Claims, key string, err error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return nil, "", nil
	}
	c, err := Verify(token, m.keys, Options{Now: m.now(), InstanceID: m.instanceID})
	switch {
	case err == nil, errors.Is(err, ErrExpired), errors.Is(err, ErrNotYetValid):
		return c, token, nil
	}
	return nil, "", err
}

// Replace verifies token and makes it the license of this installation, at
// once and without a restart. Empty means Community. A key that does not
// verify is remembered as invalid (Snapshot says why), like at startup. Use
// Check first to refuse bad keys.
func (m *Manager) Replace(token string) {
	c, key, err := m.evaluate(token)
	m.mu.Lock()
	defer m.mu.Unlock()
	m.claims, m.token, m.err = c, key, err
}

// Check reports what token would grant, without installing it. It returns a
// *KeyError for a key that is not genuine, belongs to another installation or
// has expired beyond the grace period.
func (m *Manager) Check(token string) (Snapshot, error) {
	c, key, err := m.evaluate(token)
	if err != nil {
		return Snapshot{}, &KeyError{Reason: reason(err)}
	}
	if key == "" {
		return Snapshot{}, &KeyError{Reason: "malformed"}
	}
	tmp := &Manager{keys: m.keys, instanceID: m.instanceID, now: m.now, claims: c, token: key}
	s := tmp.Snapshot()
	if s.Status == StatusExpired {
		return Snapshot{}, &KeyError{Reason: "expired"}
	}
	return s, nil
}

// Snapshot is the license state at one moment, for the API and for logs. It
// never contains the key.
type Snapshot struct {
	Status Status
	// Plan is the effective edition: Community unless the license is active
	// or in grace.
	Plan Plan
	// Reason is a stable code for StatusInvalid: "malformed", "unknown_key",
	// "bad_signature", "invalid_claims" or "other_instance".
	Reason      string
	LicenseID   string
	Company     string
	Seats       int
	ViewerSeats int
	NotBefore   time.Time
	Expires     time.Time
	// GraceEnds is when paid features switch off, for a license that has
	// expired or is about to.
	GraceEnds time.Time
	// Features are the features granted now, sorted.
	Features []Feature
}

// Snapshot computes the current state.
func (m *Manager) Snapshot() Snapshot {
	if m == nil {
		return Snapshot{Status: StatusCommunity, Plan: PlanCommunity}
	}
	return m.snapshotAt(m.now())
}

func (m *Manager) snapshotAt(now time.Time) Snapshot {
	m.mu.RLock()
	defer m.mu.RUnlock()
	s := Snapshot{Status: StatusCommunity, Plan: PlanCommunity}
	if m.err != nil {
		s.Status = StatusInvalid
		s.Reason = reason(m.err)
		return s
	}
	if m.claims == nil {
		return s
	}
	c := m.claims
	s.LicenseID, s.Company, s.Seats, s.ViewerSeats = c.ID, c.Company, c.Seats, c.ViewerSeats
	s.NotBefore, s.Expires = c.NotBeforeTime(), c.ExpiresTime()
	s.GraceEnds = s.Expires.Add(GracePeriod)
	switch {
	case now.Before(s.NotBefore.Add(-ClockSkew)):
		s.Status = StatusNotYetValid
		return s
	case now.After(s.GraceEnds):
		s.Status = StatusExpired
		return s
	case now.After(s.Expires.Add(ClockSkew)):
		s.Status = StatusGrace
	default:
		s.Status = StatusActive
	}
	s.Plan = c.Plan
	for f, min := range catalogue {
		if planRank(c.Plan) >= planRank(min) {
			s.Features = append(s.Features, f)
		}
	}
	for _, name := range c.Features {
		if f, ok := ParseFeature(name); ok && !slices.Contains(s.Features, f) {
			s.Features = append(s.Features, f)
		}
	}
	slices.Sort(s.Features)
	return s
}

func reason(err error) string {
	switch {
	case errors.Is(err, ErrUnknownKey):
		return "unknown_key"
	case errors.Is(err, ErrBadSignature):
		return "bad_signature"
	case errors.Is(err, ErrInvalidClaims):
		return "invalid_claims"
	case errors.Is(err, ErrInstanceMismatch):
		return "other_instance"
	}
	return "malformed"
}

// Has reports whether the feature is on.
func (s Snapshot) Has(f Feature) bool { return slices.Contains(s.Features, f) }

// Has reports whether the feature is on now.
func (m *Manager) Has(f Feature) bool { return m.Snapshot().Has(f) }

// ErrFeatureLocked is matched (errors.Is) by the error Require returns.
var ErrFeatureLocked = errors.New("license: feature not included in this edition")

// LockedError says which feature is locked and which plan includes it.
type LockedError struct {
	Feature      Feature
	RequiredPlan Plan
	// Status is the license status at the time, so that a client can tell
	// "never licensed" from "expired".
	Status Status
}

func (e *LockedError) Error() string {
	return fmt.Sprintf("license: feature %q needs the %s edition", e.Feature, e.RequiredPlan)
}

// Is makes errors.Is(err, ErrFeatureLocked) true.
func (e *LockedError) Is(target error) bool { return target == ErrFeatureLocked }

type ctxKey struct{}

// WithManager returns a context that carries m for Require.
func WithManager(ctx context.Context, m *Manager) context.Context {
	return context.WithValue(ctx, ctxKey{}, m)
}

// ManagerFrom returns the manager in ctx, or a Community manager (nil)
// when there is none: no license means locked.
func ManagerFrom(ctx context.Context) *Manager {
	m, _ := ctx.Value(ctxKey{}).(*Manager)
	return m
}

// Require returns nil when the feature is on for the installation that
// serves ctx and a *LockedError otherwise. Call it first in the handler of a
// paid feature; the API layer turns the error into a problem+json response.
func Require(ctx context.Context, f Feature) error {
	s := ManagerFrom(ctx).Snapshot()
	if s.Has(f) {
		return nil
	}
	return &LockedError{Feature: f, RequiredPlan: f.MinPlan(), Status: s.Status}
}
