// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package authz

import (
	"maps"
	"slices"
)

// Permission is an instance-wide capability, named "<area>.<verb>". API
// operations declare the one they need in api/openapi.yaml
// (x-kpivia-permission).
type Permission string

// Pseudo-permissions for API operations that need no role.
const (
	// Public operations need no authentication (health probes, sign-in).
	Public Permission = "public"
	// Authenticated operations need a signed-in subject but no role
	// permission (for example reading one's own profile).
	Authenticated Permission = "authenticated"
)

// Permissions. Add new ones here, to the role table below and to
// docs/security-compliance.md when they change who can do what.
const (
	UsersRead         Permission = "users.read"
	UsersManage       Permission = "users.manage"
	GroupsManage      Permission = "groups.manage"
	RolesManage       Permission = "roles.manage"
	TokensManage      Permission = "tokens.manage"
	SettingsManage    Permission = "settings.manage"
	AuditRead         Permission = "audit.read"
	PrivacyManage     Permission = "privacy.manage"
	GovernanceRead    Permission = "governance.read"
	DataSourcesRead   Permission = "datasources.read"
	DataSourcesManage Permission = "datasources.manage"
	QueryBuilder      Permission = "query.builder"
	QuerySQL          Permission = "query.sql"
	ModelsManage      Permission = "models.manage"
	PoliciesManage    Permission = "policies.manage"
	ContentRead       Permission = "content.read"
	ContentCreate     Permission = "content.create"
	ContentShare      Permission = "content.share"
	ExportDownload    Permission = "export.download"
	SchedulesManage   Permission = "schedules.manage"
	SchedulesAdmin    Permission = "schedules.admin"
	ExtractsRead      Permission = "extracts.read"
	ExtractsManage    Permission = "extracts.manage"
	InputRead         Permission = "input.read"
	InputWrite        Permission = "input.write"
	InputManage       Permission = "input.manage"
	UploadsWrite      Permission = "uploads.write"
	WorkspacesManage  Permission = "workspaces.manage"
)

var descriptions = map[Permission]string{
	WorkspacesManage:  "Manage workspaces and see across all of them. Holders are not confined to one workspace.",
	UsersRead:         "List users and their groups and roles.",
	UsersManage:       "Invite, edit, disable and delete users.",
	GroupsManage:      "Create groups and manage their members.",
	RolesManage:       "Create custom roles and assign roles to users and groups.",
	TokensManage:      "Manage service accounts and API tokens of others.",
	SettingsManage:    "Change instance settings such as SSO and MFA policy.",
	AuditRead:         "Read and export the audit log.",
	PrivacyManage:     "See the personal data inventory, export a person's data and erase people (GDPR).",
	GovernanceRead:    "See usage analytics and download the access review report.",
	DataSourcesRead:   "See data sources and their schemas.",
	DataSourcesManage: "Add, change and remove data sources.",
	QueryBuilder:      "Run queries with the visual query builder.",
	QuerySQL:          "Run native SQL queries.",
	ModelsManage:      "Create and edit semantic models and metrics.",
	PoliciesManage:    "Define row- and column-level data policies (who sees which rows and columns).",
	ContentRead:       "Open dashboards and questions (subject to collection grants).",
	ContentCreate:     "Create dashboards, questions and collections.",
	ContentShare:      "Share content you manage with users and groups, and look them up by name.",
	ExportDownload:    "Download query results and export dashboards.",
	SchedulesManage:   "Create and manage your own report subscriptions, alerts and metric follows.",
	SchedulesAdmin:    "Manage everyone's subscriptions and alerts, delivery channels, and send-as-owner delivery.",
	ExtractsRead:      "See extracts and how fresh they are (subject to access to the data source).",
	ExtractsManage:    "Create, change, pause, refresh and delete extracts of data sources you manage.",
	InputRead:         "See input tables and read their rows (subject to grants on each table).",
	InputWrite:        "Add, change and delete rows of input tables you may edit.",
	UploadsWrite:      "Upload, preview and delete files in uploads data sources you may edit.",
	InputManage:       "Create input tables and change their columns, access and retention.",
}

// All returns every permission (excluding Public and Authenticated) in a
// stable order.
func All() []Permission { return slices.Sorted(maps.Keys(descriptions)) }

// Valid reports whether p is a known permission.
func Valid(p Permission) bool {
	_, ok := descriptions[p]
	return ok
}

// Description returns a one-line explanation of p.
func Description(p Permission) string { return descriptions[p] }

// Built-in role keys.
const (
	RoleViewer  = "viewer"
	RoleAnalyst = "analyst"
	RoleEditor  = "editor"
	RoleAdmin   = "admin"
	RoleAuditor = "auditor"
)

// builtIn maps built-in roles to their permissions. Each role builds on the
// one before it, except Auditor, which is separate: it can read the audit
// log and the user list but change nothing (separation of duties).
var builtIn = func() map[string][]Permission {
	viewer := []Permission{ContentRead, InputRead}
	analyst := append(slices.Clone(viewer), QueryBuilder, ContentCreate, ExportDownload, DataSourcesRead, SchedulesManage, ExtractsRead, InputWrite, UploadsWrite)
	editor := append(slices.Clone(analyst), QuerySQL, ModelsManage, ContentShare, InputManage)
	return map[string][]Permission{
		RoleViewer:  viewer,
		RoleAnalyst: analyst,
		RoleEditor:  editor,
		RoleAdmin:   All(),
		RoleAuditor: {AuditRead, UsersRead, GovernanceRead},
	}
}()

// BuiltInPermissions returns the permissions of a built-in role, or nil.
func BuiltInPermissions(role string) []Permission { return slices.Clone(builtIn[role]) }

// Level is an access level on a single resource. Higher levels include the
// lower ones.
type Level int

// Levels.
const (
	LevelNone Level = iota
	// LevelView allows reading the resource.
	LevelView
	// LevelEdit allows changing it.
	LevelEdit
	// LevelManage allows changing it, deleting it and sharing it.
	LevelManage
)

var levelNames = []string{"none", "view", "edit", "manage"}

func (l Level) String() string {
	if l < 0 || int(l) >= len(levelNames) {
		return "invalid"
	}
	return levelNames[l]
}

// ParseLevel parses "view", "edit" or "manage".
func ParseLevel(s string) (Level, bool) {
	i := slices.Index(levelNames, s)
	if i <= 0 {
		return LevelNone, false
	}
	return Level(i), true
}
