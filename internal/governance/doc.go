// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Package governance reports on how Kpivia is used and who can reach what:
// usage analytics, stale content, and the access review report that supports
// ISO 27001 Annex A 5.18 (access rights).
//
// Reports are read-only views over tables owned by other modules (users,
// authz, content, query history). They are computed on demand; nothing is
// stored. Exporting the access review is audited.
package governance
