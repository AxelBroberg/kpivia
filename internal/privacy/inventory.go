// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package privacy

import (
	"context"
	"fmt"
)

// Category is a kind of personal data Kpivia stores.
type Category struct {
	// Key is a stable identifier.
	Key string
	// Name says what the data is.
	Name string
	// Subjects are whose data it is.
	Subjects string
	// Fields lists the personal data items.
	Fields []string
	// Where names the tables that hold it.
	Where []string
	// Purpose is why it is processed.
	Purpose string
	// LegalBasis is a suggestion; the operator decides (Art. 6).
	LegalBasis string
	// Retention says how long it is kept by default.
	Retention string
	// Export says whether the data export includes it.
	Export bool
	// Erasure says what happens to it when a person is erased.
	Erasure string
	// CountSQL counts the records; empty when there is no table to count.
	CountSQL string
}

// categories is the inventory. Keep it in step with the schema: the tests
// check that every table named here exists.
var categories = []Category{
	{
		Key: "account", Name: "Account", Subjects: "Users and service accounts",
		Fields:     []string{"email address", "display name", "password hash", "last sign-in", "number format region", "status"},
		Where:      []string{"users"},
		Purpose:    "Signing people in and showing who they are.",
		LegalBasis: "Contract or legitimate interest of the operator",
		Retention:  "Until the account is deleted or the person is erased.",
		Export:     true, Erasure: "Deleted.",
		CountSQL: `SELECT count(*) FROM users`,
	},
	{
		Key: "sessions", Name: "Sessions and API tokens", Subjects: "Users",
		Fields:     []string{"IP address", "browser user agent", "sign-in method", "token names and last use"},
		Where:      []string{"sessions", "api_tokens"},
		Purpose:    "Keeping people signed in, listing and revoking their sessions, security.",
		LegalBasis: "Legitimate interest (security)",
		Retention:  "Sessions until they expire (idle and absolute timeouts); tokens until they expire or are revoked.",
		Export:     true, Erasure: "Deleted with the account.",
		CountSQL: `SELECT (SELECT count(*) FROM sessions) + (SELECT count(*) FROM api_tokens)`,
	},
	{
		Key: "credentials", Name: "Second factors", Subjects: "Users",
		Fields:     []string{"authenticator secret", "passkey credentials and names", "recovery code hashes"},
		Where:      []string{"user_totp", "user_passkeys", "user_recovery_codes"},
		Purpose:    "Two-step verification.",
		LegalBasis: "Legitimate interest (security)",
		Retention:  "Until removed by the person or an administrator.",
		Export:     true, Erasure: "Deleted with the account.",
		CountSQL: `SELECT (SELECT count(*) FROM user_totp) + (SELECT count(*) FROM user_passkeys)`,
	},
	{
		Key: "access", Name: "Groups, roles and attributes", Subjects: "Users",
		Fields:     []string{"group memberships", "role assignments", "grants on content", "user attributes used by data policies"},
		Where:      []string{"group_members", "role_assignments", "resource_grants", "user_attributes"},
		Purpose:    "Deciding who may see which content and rows.",
		LegalBasis: "Contract or legitimate interest of the operator",
		Retention:  "Until changed or the account is deleted.",
		Export:     true, Erasure: "Deleted.",
		CountSQL: `SELECT (SELECT count(*) FROM group_members) + (SELECT count(*) FROM user_attributes)`,
	},
	{
		Key: "identity", Name: "Single sign-on and provisioning links", Subjects: "Users",
		Fields:     []string{"identity provider subject", "SCIM external ID"},
		Where:      []string{"sso_identities", "scim_users"},
		Purpose:    "Recognising the same person at the identity provider.",
		LegalBasis: "Contract or legitimate interest of the operator",
		Retention:  "Until the account is deleted.",
		Export:     true, Erasure: "Deleted with the account.",
		CountSQL: `SELECT (SELECT count(*) FROM sso_identities) + (SELECT count(*) FROM scim_users)`,
	},
	{
		Key: "delivery", Name: "Report, alert and follow recipients", Subjects: "Users and external recipients",
		Fields:     []string{"email address", "subscriptions, alerts and follows a person owns"},
		Where:      []string{"report_subscriptions", "report_recipients", "alert_recipients", "follow_recipients"},
		Purpose:    "Sending the reports, alerts and digests a person asked for.",
		LegalBasis: "Consent or legitimate interest of the operator",
		Retention:  "Until the subscription is removed or the account is deleted.",
		Export:     true, Erasure: "Owned items are deleted with the account; recipient rows with the person's email address are deleted.",
		CountSQL: `SELECT (SELECT count(*) FROM report_recipients) + (SELECT count(*) FROM alert_recipients) + (SELECT count(*) FROM follow_recipients)`,
	},
	{
		Key: "queries", Name: "Query history", Subjects: "Users",
		Fields:     []string{"who ran a query", "SQL text (may contain personal data typed into filters)", "time"},
		Where:      []string{"query_history"},
		Purpose:    "Showing people their own history, troubleshooting, performance.",
		LegalBasis: "Legitimate interest of the operator",
		Retention:  "Until the person is erased.",
		Export:     true, Erasure: "Deleted.",
		CountSQL: `SELECT count(*) FROM query_history`,
	},
	{
		Key: "authorship", Name: "Content authorship", Subjects: "Users",
		Fields:     []string{"user ID of the author and last editor of dashboards, questions, documents and collections"},
		Where:      []string{"content_items", "content_versions", "collections"},
		Purpose:    "Showing who made a change and keeping version history.",
		LegalBasis: "Legitimate interest of the operator",
		Retention:  "As long as the content exists.",
		Export:     true, Erasure: "Kept. Only the former user ID remains, which no longer identifies anyone.",
		CountSQL: `SELECT count(*) FROM content_items`,
	},
	{
		Key: "input", Name: "Input table edits and data app requests", Subjects: "Users",
		Fields:     []string{"user ID of who changed a row or decided a request", "values people typed into input tables"},
		Where:      []string{"input_row_history", "app_requests"},
		Purpose:    "Change history and approvals for governed input.",
		LegalBasis: "Legitimate interest of the operator",
		Retention:  "Per input table (retention setting) and as long as the table exists.",
		Export:     false, Erasure: "Kept with the former user ID only. Values typed by people are business data of the table, see its retention.",
		CountSQL: `SELECT count(*) FROM input_row_history`,
	},
	{
		Key: "audit", Name: "Audit log", Subjects: "Users, service accounts and anyone who tried to sign in",
		Fields:     []string{"actor ID", "actor name or email", "client IP address", "user agent", "what was done to what"},
		Where:      []string{"audit_events", "audit_event_personal"},
		Purpose:    "Security, accountability and compliance evidence (ISO 27001, SOC 2).",
		LegalBasis: "Legitimate interest or legal obligation",
		Retention:  "Personal parts are removed after the pseudonymisation period; events are deleted after the audit retention period.",
		Export:     true, Erasure: "Name, IP address and user agent of the person's events are removed (pseudonymised). The events and the hash chain stay valid.",
		CountSQL: `SELECT count(*) FROM audit_events`,
	},
}

// CategoryCount is a Category with the number of stored records.
type CategoryCount struct {
	Category
	// Records is the number of rows counted, or -1 when not counted.
	Records int64
}

// RetentionSetting is one effective retention or expiry setting, shown next
// to the inventory so that operators see how long data lives.
type RetentionSetting struct {
	Name string
	// Value is human readable, for example "365 days" or "kept forever".
	Value string
	// Setting is the environment variable that changes it.
	Setting string
}

// Inventory lists the personal data categories with live record counts.
func (s *Service) Inventory(ctx context.Context) ([]CategoryCount, error) {
	out := make([]CategoryCount, 0, len(categories))
	for _, c := range categories {
		cc := CategoryCount{Category: c, Records: -1}
		if c.CountSQL != "" {
			if err := s.db.QueryRow(ctx, c.CountSQL).Scan(&cc.Records); err != nil {
				return nil, fmt.Errorf("privacy: count %s: %w", c.Key, err)
			}
		}
		out = append(out, cc)
	}
	return out, nil
}

// Categories returns the static inventory (without counts).
func Categories() []Category { return append([]Category(nil), categories...) }
