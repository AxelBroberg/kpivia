// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package privacy

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Export is everything Kpivia holds about one person, as JSON (Art. 15 and
// 20). Secrets (password hash, token hashes, authenticator secrets) are left
// out: they are not personal data the person could use and would weaken
// security if leaked.
type Export struct {
	GeneratedAt time.Time        `json:"generatedAt"`
	Format      string           `json:"format"`
	Account     map[string]any   `json:"account"`
	Attributes  []map[string]any `json:"attributes"`
	Roles       []map[string]any `json:"roles"`
	Groups      []map[string]any `json:"groups"`
	Grants      []map[string]any `json:"resourceGrants"`
	Sessions    []map[string]any `json:"sessions"`
	APITokens   []map[string]any `json:"apiTokens"`
	Passkeys    []map[string]any `json:"passkeys"`
	MFA         map[string]any   `json:"secondFactor"`
	Identities  []map[string]any `json:"singleSignOn"`
	Content     []map[string]any `json:"contentCreated"`
	Queries     []map[string]any `json:"queryHistory"`
	Audit       []map[string]any `json:"auditEvents"`
	Recipients  []map[string]any `json:"deliveryRecipients"`
	// Truncated names lists that were cut at the row limit.
	Truncated []string `json:"truncated,omitempty"`
}

func (s *Service) list(ctx context.Context, sql string, args ...any) ([]map[string]any, error) {
	rows, err := s.db.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, pgx.RowToMap)
	if err != nil {
		return nil, err
	}
	if out == nil {
		out = []map[string]any{}
	}
	return out, nil
}

// Export gathers the data held about a user and audits the export.
func (s *Service) Export(ctx context.Context, id uuid.UUID) (*Export, error) {
	e := &Export{GeneratedAt: s.now().UTC(), Format: "kpivia-personal-data-export/1"}
	rows, err := s.list(ctx, `
SELECT id::text AS id, kind, email, display_name AS "displayName", status, format_region AS "formatRegion",
       password_changed_at AS "passwordChangedAt", last_login_at AS "lastLoginAt",
       created_at AS "createdAt", updated_at AS "updatedAt"
FROM users WHERE id = $1`, id)
	if err != nil {
		return nil, fmt.Errorf("privacy: export account: %w", err)
	}
	if len(rows) == 0 {
		return nil, ErrNotFound
	}
	e.Account = rows[0]
	email, _ := e.Account["email"].(string)
	idText := id.String()

	type q struct {
		dst  *[]map[string]any
		name string
		sql  string
		args []any
	}
	lim := maxExportRows + 1
	jobs := []q{
		{&e.Attributes, "attributes", `SELECT key, "values", updated_at AS "updatedAt" FROM user_attributes WHERE user_id = $1 ORDER BY key`, []any{id}},
		{&e.Roles, "roles", `SELECT r.key AS role, r.name, 'direct' AS "via", ra.created_at AS "since"
FROM role_assignments ra JOIN roles r ON r.id = ra.role_id WHERE ra.principal_type = 'user' AND ra.principal_id = $1
UNION ALL
SELECT r.key, r.name, 'group: ' || g.name, ra.created_at
FROM group_members gm JOIN groups g ON g.id = gm.group_id
JOIN role_assignments ra ON ra.principal_type = 'group' AND ra.principal_id = g.id
JOIN roles r ON r.id = ra.role_id WHERE gm.user_id = $1 ORDER BY 1, 3`, []any{id}},
		{&e.Groups, "groups", `SELECT g.name, gm.created_at AS "since" FROM group_members gm JOIN groups g ON g.id = gm.group_id WHERE gm.user_id = $1 ORDER BY g.name`, []any{id}},
		{&e.Grants, "resourceGrants", `SELECT resource_type AS "resourceType", resource_id::text AS "resourceId", level, created_at AS "createdAt"
FROM resource_grants WHERE principal_type = 'user' AND principal_id = $1 ORDER BY created_at`, []any{id}},
		{&e.Sessions, "sessions", `SELECT auth_method AS "method", host(ip) AS ip, user_agent AS "userAgent", created_at AS "createdAt",
       last_seen_at AS "lastSeenAt", expires_at AS "expiresAt" FROM sessions WHERE user_id = $1 ORDER BY created_at DESC LIMIT ` + fmt.Sprint(lim), []any{id}},
		{&e.APITokens, "apiTokens", `SELECT name, prefix, kind, scopes, created_at AS "createdAt", expires_at AS "expiresAt",
       last_used_at AS "lastUsedAt", host(last_used_ip) AS "lastUsedIp", revoked_at AS "revokedAt"
FROM api_tokens WHERE user_id = $1 ORDER BY created_at DESC LIMIT ` + fmt.Sprint(lim), []any{id}},
		{&e.Passkeys, "passkeys", `SELECT name, created_at AS "createdAt", last_used_at AS "lastUsedAt" FROM user_passkeys WHERE user_id = $1 ORDER BY created_at`, []any{id}},
		{&e.Identities, "singleSignOn", `SELECT i.provider_id::text AS "providerId", i.subject, i.created_at AS "createdAt", i.last_login_at AS "lastLoginAt"
FROM sso_identities i WHERE i.user_id = $1 ORDER BY i.created_at`, []any{id}},
		{&e.Content, "contentCreated", `SELECT id::text AS id, kind, name, created_at AS "createdAt", updated_at AS "updatedAt",
       (created_by = $1) AS "createdByYou", (updated_by = $1) AS "lastEditedByYou"
FROM content_items WHERE created_by = $1 OR updated_by = $1 ORDER BY created_at DESC LIMIT ` + fmt.Sprint(lim), []any{idText}},
		{&e.Queries, "queryHistory", `SELECT started_at AS "startedAt", status, row_count AS "rowCount", duration_ms AS "durationMs", sql_text AS "sql"
FROM query_history WHERE principal = $1 ORDER BY started_at DESC LIMIT ` + fmt.Sprint(lim), []any{idText}},
		{&e.Audit, "auditEvents", `SELECT e.occurred_at AS "occurredAt", e.action, e.target_type AS "targetType", e.target_id AS "targetId",
       e.outcome, p.actor_name AS "actorName", p.client_ip AS "clientIp", p.user_agent AS "userAgent"
FROM audit_events e LEFT JOIN audit_event_personal p ON p.seq = e.seq
WHERE e.actor_id = $1 ORDER BY e.seq DESC LIMIT ` + fmt.Sprint(lim), []any{idText}},
		{&e.Recipients, "deliveryRecipients", `SELECT 'report' AS "kind", s.name AS "item", r.kind AS "recipientKind"
FROM report_recipients r JOIN report_subscriptions s ON s.id = r.subscription_id
WHERE r.user_id = $1 OR lower(r.email) = lower($2)
UNION ALL SELECT 'alert', a.name, r.kind FROM alert_recipients r JOIN alerts a ON a.id = r.alert_id
WHERE r.user_id = $1 OR lower(r.email) = lower($2)`, []any{id, email}},
	}
	for _, j := range jobs {
		rows, err := s.list(ctx, j.sql, j.args...)
		if err != nil {
			return nil, fmt.Errorf("privacy: export %s: %w", j.name, err)
		}
		if len(rows) > maxExportRows {
			rows = rows[:maxExportRows]
			e.Truncated = append(e.Truncated, j.name)
		}
		*j.dst = rows
	}

	var totp bool
	var recovery int64
	if err := s.db.QueryRow(ctx, `
SELECT EXISTS (SELECT 1 FROM user_totp WHERE user_id = $1 AND confirmed_at IS NOT NULL),
       (SELECT count(*) FROM user_recovery_codes WHERE user_id = $1 AND used_at IS NULL)`, id).Scan(&totp, &recovery); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("privacy: export second factor: %w", err)
	}
	e.MFA = map[string]any{"authenticatorApp": totp, "recoveryCodesRemaining": recovery}

	if err := s.record(ctx, nil, "privacy.export", id, map[string]any{"rows": exportRows(e)}); err != nil {
		return nil, err
	}
	return e, nil
}

func exportRows(e *Export) int {
	n := 0
	for _, l := range [][]map[string]any{e.Attributes, e.Roles, e.Groups, e.Grants, e.Sessions, e.APITokens,
		e.Passkeys, e.Identities, e.Content, e.Queries, e.Audit, e.Recipients} {
		n += len(l)
	}
	return n
}
