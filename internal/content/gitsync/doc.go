// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Package gitsync moves content (collections, questions, dashboards and
// analyses) between the database and a directory of YAML files, so it can be
// kept in git (ADR-0023, extending ADR-0012).
//
// The package has no knowledge of git or of users: the operator runs the
// commands and the changes are made, and audited, as the system. Definitions
// keep their meaning across installations: references to semantic models and
// data sources are written by name, and items keep their IDs, so a dashboard
// still points at the same questions after a push to another installation.
package gitsync
