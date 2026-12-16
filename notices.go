// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Package kpivia holds files from the repository root that the binary ships.
package kpivia

import _ "embed"

// ThirdPartyNotices is THIRD_PARTY_NOTICES.md: the licence text of the
// software that Kpivia includes. Regenerate it with
// scripts/gen-third-party-notices.sh.
//
//go:embed THIRD_PARTY_NOTICES.md
var ThirdPartyNotices string
