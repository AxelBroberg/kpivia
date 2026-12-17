// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package governance

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/AxelBroberg/kpivia/internal/audit"
)

// Flags raised by the access review for a reviewer's attention.
const (
	// FlagNeverSignedIn: an active person has never signed in.
	FlagNeverSignedIn = "never_signed_in"
	// FlagInactive: no sign-in within the inactivity threshold.
	FlagInactive = "inactive"
	// FlagNoRoles: an active account has no role, directly or by group.
	FlagNoRoles = "no_roles"
	// FlagDisabledWithAccess: a disabled account still holds roles or grants.
	FlagDisabledWithAccess = "disabled_with_access"
	// FlagAdminWithoutMFA: an administrator has no second factor.
	FlagAdminWithoutMFA = "admin_without_mfa"
)

// AccessEntry is one account in the access review.
type AccessEntry struct {
	UserID      uuid.UUID
	Email       string
	DisplayName string
	// Kind is "user" or "service_account".
	Kind        string
	Status      string
	LastLoginAt *time.Time
	CreatedAt   time.Time
	// MFA is true when a TOTP secret is confirmed or a passkey is registered.
	MFA bool
	// Roles are the roles assigned to the account directly.
	Roles []string
	// Groups are the groups the account belongs to.
	Groups []string
	// GroupRoles are the roles granted through groups.
	GroupRoles []string
	// ResourceGrants counts the grants on single resources (dashboards,
	// collections, data sources ...), direct or through groups.
	ResourceGrants int64
	Flags          []string
}

// EffectiveRoles returns the direct and group roles together, sorted.
func (e AccessEntry) EffectiveRoles() []string {
	all := slices.Concat(e.Roles, e.GroupRoles)
	slices.Sort(all)
	return slices.Compact(all)
}

// AccessReview lists every account with what it can reach, for periodic
// review (ISO 27001 Annex A 5.18).
type AccessReview struct {
	GeneratedAt time.Time
	// InactiveDays is the threshold behind FlagInactive.
	InactiveDays int
	Entries      []AccessEntry
	// Flagged counts entries with at least one flag.
	Flagged int
}

// AccessReview builds the report. inactiveDays <= 0 selects the default.
func (s *Service) AccessReview(ctx context.Context, inactiveDays int) (*AccessReview, error) {
	if inactiveDays <= 0 {
		inactiveDays = DefaultInactive
	}
	now := s.now().UTC()
	rep := &AccessReview{GeneratedAt: now, InactiveDays: inactiveDays}

	rows, err := s.db.Query(ctx, `
SELECT u.id, u.email, u.display_name, u.kind, u.status, u.last_login_at, u.created_at,
       EXISTS (SELECT 1 FROM user_totp t WHERE t.user_id = u.id AND t.confirmed_at IS NOT NULL)
         OR EXISTS (SELECT 1 FROM user_passkeys p WHERE p.user_id = u.id),
       coalesce((SELECT array_agg(DISTINCT r.key ORDER BY r.key) FROM role_assignments ra
                 JOIN roles r ON r.id = ra.role_id
                 WHERE ra.principal_type = 'user' AND ra.principal_id = u.id), '{}'),
       coalesce((SELECT array_agg(DISTINCT g.name ORDER BY g.name) FROM group_members gm
                 JOIN groups g ON g.id = gm.group_id WHERE gm.user_id = u.id), '{}'),
       coalesce((SELECT array_agg(DISTINCT r.key ORDER BY r.key) FROM group_members gm
                 JOIN role_assignments ra ON ra.principal_type = 'group' AND ra.principal_id = gm.group_id
                 JOIN roles r ON r.id = ra.role_id WHERE gm.user_id = u.id), '{}'),
       (SELECT count(*) FROM resource_grants rg
         WHERE (rg.principal_type = 'user' AND rg.principal_id = u.id)
            OR (rg.principal_type = 'group' AND rg.principal_id IN
                (SELECT gm.group_id FROM group_members gm WHERE gm.user_id = u.id)))
FROM users u
ORDER BY u.kind, lower(u.email)
LIMIT $1`, maxAccessReviewed)
	if err != nil {
		return nil, fmt.Errorf("governance: access review: %w", err)
	}
	defer rows.Close()
	cutoff := now.AddDate(0, 0, -inactiveDays)
	for rows.Next() {
		var e AccessEntry
		if err := rows.Scan(&e.UserID, &e.Email, &e.DisplayName, &e.Kind, &e.Status, &e.LastLoginAt, &e.CreatedAt,
			&e.MFA, &e.Roles, &e.Groups, &e.GroupRoles, &e.ResourceGrants); err != nil {
			return nil, fmt.Errorf("governance: scan access review: %w", err)
		}
		e.Flags = flags(e, cutoff)
		if len(e.Flags) > 0 {
			rep.Flagged++
		}
		rep.Entries = append(rep.Entries, e)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("governance: access review: %w", err)
	}
	return rep, nil
}

func flags(e AccessEntry, inactiveBefore time.Time) []string {
	out := []string{}
	roles := e.EffectiveRoles()
	switch e.Status {
	case "active":
		if e.Kind == "user" {
			switch {
			case e.LastLoginAt == nil:
				out = append(out, FlagNeverSignedIn)
			case e.LastLoginAt.Before(inactiveBefore):
				out = append(out, FlagInactive)
			}
		}
		if len(roles) == 0 {
			out = append(out, FlagNoRoles)
		}
		if e.Kind == "user" && !e.MFA && slices.Contains(roles, "admin") {
			out = append(out, FlagAdminWithoutMFA)
		}
	case "disabled":
		if len(roles) > 0 || e.ResourceGrants > 0 {
			out = append(out, FlagDisabledWithAccess)
		}
	}
	return out
}

// CSV renders the review as CSV, one account per row. Cells that a
// spreadsheet would read as formulas are neutralised.
func (r *AccessReview) CSV() ([]byte, error) {
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	header := []string{"email", "name", "kind", "status", "last_sign_in", "mfa", "roles", "groups", "roles_via_groups", "resource_grants", "flags"}
	if err := w.Write(header); err != nil {
		return nil, err
	}
	for _, e := range r.Entries {
		last := ""
		if e.LastLoginAt != nil {
			last = e.LastLoginAt.UTC().Format(time.RFC3339)
		}
		mfa := "no"
		if e.MFA {
			mfa = "yes"
		}
		row := []string{e.Email, e.DisplayName, e.Kind, e.Status, last, mfa,
			strings.Join(e.Roles, "; "), strings.Join(e.Groups, "; "), strings.Join(e.GroupRoles, "; "),
			fmt.Sprint(e.ResourceGrants), strings.Join(e.Flags, "; ")}
		for i := range row {
			row[i] = csvSafe(row[i])
		}
		if err := w.Write(row); err != nil {
			return nil, err
		}
	}
	w.Flush()
	return buf.Bytes(), w.Error()
}

func csvSafe(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}

// RecordExport audits that the caller downloaded the access review. An error
// means the event was not recorded; callers should then not hand out the file.
func (s *Service) RecordExport(ctx context.Context, entries int) error {
	return s.audit.Record(ctx, audit.Event{
		Actor: s.actor(ctx), Action: "governance.access_review.export",
		Target: audit.Target{Type: "access_review"}, Outcome: audit.Success,
		Details: map[string]any{"entries": entries},
	})
}
