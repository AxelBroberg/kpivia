// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package auth

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/AxelBroberg/kpivia/internal/audit"
	"github.com/AxelBroberg/kpivia/internal/auth/queries"
)

const (
	settingSSOEnforce   = "sso.enforce"
	settingSSOBreakGlas = "sso.break_glass_emails"
	// maxBreakGlass bounds the break-glass list.
	maxBreakGlass = 20
)

// SSOSettings is the instance's single sign-on policy.
type SSOSettings struct {
	// Enforce refuses password (and passkey) sign-in, except for the
	// addresses in BreakGlassEmails.
	Enforce bool
	// BreakGlassEmails are local accounts that may still sign in with a
	// password while SSO is enforced, so that a broken identity provider
	// cannot lock everybody out. Normalised, sorted, without duplicates.
	BreakGlassEmails []string
}

type ssoCache struct {
	mu  sync.Mutex
	val SSOSettings
	at  time.Time
	ok  bool
}

// SSOSettings returns the single sign-on policy (default: not enforced).
func (s *Service) SSOSettings(ctx context.Context) (SSOSettings, error) {
	s.sso.mu.Lock()
	defer s.sso.mu.Unlock()
	if s.sso.ok && time.Since(s.sso.at) < policyTTL {
		return cloneSSO(s.sso.val), nil
	}
	var out SSOSettings
	v, err := s.q.GetAuthSetting(ctx, settingSSOEnforce)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
	case err != nil:
		return SSOSettings{}, err
	default:
		out.Enforce = v == "true"
	}
	v, err = s.q.GetAuthSetting(ctx, settingSSOBreakGlas)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
	case err != nil:
		return SSOSettings{}, err
	default:
		// A malformed value (edited by hand) means an empty list.
		_ = json.Unmarshal([]byte(v), &out.BreakGlassEmails)
	}
	s.sso.val, s.sso.at, s.sso.ok = out, time.Now(), true
	return cloneSSO(out), nil
}

func cloneSSO(v SSOSettings) SSOSettings {
	v.BreakGlassEmails = slices.Clone(v.BreakGlassEmails)
	if v.BreakGlassEmails == nil {
		v.BreakGlassEmails = []string{}
	}
	return v
}

// SetSSOSettings changes the policy. The caller must hold settings.manage
// (checked by the API layer), and must have checked that SSO works before
// enforcing it.
func (s *Service) SetSSOSettings(ctx context.Context, in SSOSettings) (SSOSettings, error) {
	pr, ok := PrincipalFrom(ctx)
	if !ok {
		return SSOSettings{}, ErrUnauthenticated
	}
	if len(in.BreakGlassEmails) > maxBreakGlass {
		return SSOSettings{}, ErrInvalidSSOSettings
	}
	emails := make([]string, 0, len(in.BreakGlassEmails))
	for _, e := range in.BreakGlassEmails {
		n, err := NormaliseEmail(e)
		if err != nil {
			return SSOSettings{}, ErrInvalidSSOSettings
		}
		if !slices.Contains(emails, n) {
			emails = append(emails, n)
		}
	}
	slices.Sort(emails)
	old, err := s.SSOSettings(ctx)
	if err != nil {
		return SSOSettings{}, err
	}
	raw, err := json.Marshal(emails)
	if err != nil {
		return SSOSettings{}, err
	}
	enforce := "false"
	if in.Enforce {
		enforce = "true"
	}
	err = s.inTx(ctx, func(tx pgx.Tx, q *queries.Queries) error {
		if err := q.SetAuthSetting(ctx, queries.SetAuthSettingParams{Key: settingSSOEnforce, Value: enforce, UpdatedBy: &pr.User.ID}); err != nil {
			return err
		}
		if err := q.SetAuthSetting(ctx, queries.SetAuthSettingParams{Key: settingSSOBreakGlas, Value: string(raw), UpdatedBy: &pr.User.ID}); err != nil {
			return err
		}
		// Addresses are personal data and stay out of the audit log.
		return s.record(ctx, tx, audit.Event{
			Actor: principalActor(pr), Action: "auth.settings.update", Target: audit.Target{Type: "setting", ID: settingSSOEnforce},
			Outcome: audit.Success, Details: map[string]any{
				"setting": settingSSOEnforce, "enforce_from": old.Enforce, "enforce_to": in.Enforce,
				"break_glass_from": len(old.BreakGlassEmails), "break_glass_to": len(emails),
			},
		})
	})
	if err != nil {
		return SSOSettings{}, err
	}
	out := SSOSettings{Enforce: in.Enforce, BreakGlassEmails: emails}
	s.sso.mu.Lock()
	s.sso.val, s.sso.at, s.sso.ok = out, time.Now(), true
	s.sso.mu.Unlock()
	return cloneSSO(out), nil
}

// passwordBlocked reports whether password sign-in is refused for email
// because SSO is enforced, and whether email is on the break-glass list
// (then the sign-in goes ahead, and is audited as such).
func passwordBlocked(set SSOSettings, email string) (blocked, breakGlass bool) {
	if !set.Enforce {
		return false, false
	}
	norm, err := NormaliseEmail(email)
	if err == nil && slices.Contains(set.BreakGlassEmails, norm) {
		return false, true
	}
	return true, false
}
