// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package authz

import (
	"slices"
	"testing"
)

func TestBuiltInRoles(t *testing.T) {
	t.Parallel()
	for role, perms := range builtIn {
		for _, p := range perms {
			if !Valid(p) {
				t.Errorf("%s: unknown permission %q", role, p)
			}
		}
	}
	// Each content role includes the one before it.
	chain := []string{RoleViewer, RoleAnalyst, RoleEditor, RoleAdmin}
	for i := 1; i < len(chain); i++ {
		for _, p := range builtIn[chain[i-1]] {
			if !slices.Contains(builtIn[chain[i]], p) {
				t.Errorf("%s lacks %s from %s", chain[i], p, chain[i-1])
			}
		}
	}
	if !slices.Equal(BuiltInPermissions(RoleAdmin), All()) {
		t.Error("admin must hold every permission")
	}
	// Separation of duties: the auditor reads, never changes.
	for _, p := range builtIn[RoleAuditor] {
		if p != AuditRead && p != UsersRead && p != GovernanceRead {
			t.Errorf("auditor holds %s", p)
		}
	}
	for _, role := range []string{RoleViewer, RoleAnalyst, RoleEditor} {
		for _, p := range []Permission{AuditRead, GovernanceRead, UsersManage, RolesManage, SettingsManage, DataSourcesManage} {
			if slices.Contains(builtIn[role], p) {
				t.Errorf("%s must not hold %s", role, p)
			}
		}
	}
	if !slices.Contains(builtIn[RoleAnalyst], UploadsWrite) || slices.Contains(builtIn[RoleViewer], UploadsWrite) {
		t.Error("uploads.write belongs to analyst and above, not viewer")
	}
	if slices.Contains(builtIn[RoleAnalyst], QuerySQL) {
		t.Error("analyst must not run native SQL")
	}
}

func TestPermissionsDescribed(t *testing.T) {
	t.Parallel()
	for _, p := range All() {
		if Description(p) == "" {
			t.Errorf("%s has no description", p)
		}
	}
	if Valid(Public) || Valid(Authenticated) || Valid("users.delete_everything") {
		t.Error("pseudo or unknown permissions reported valid")
	}
	if BuiltInPermissions("nope") != nil {
		t.Error("unknown role has permissions")
	}
}

func TestLevels(t *testing.T) {
	t.Parallel()
	for _, l := range []Level{LevelView, LevelEdit, LevelManage} {
		got, ok := ParseLevel(l.String())
		if !ok || got != l {
			t.Errorf("round trip %s = %v, %v", l, got, ok)
		}
	}
	for _, s := range []string{"none", "", "admin", "VIEW"} {
		if _, ok := ParseLevel(s); ok {
			t.Errorf("ParseLevel(%q) ok", s)
		}
	}
	if LevelView >= LevelEdit || LevelEdit >= LevelManage || Level(9).String() != "invalid" {
		t.Error("level order or String wrong")
	}
}
