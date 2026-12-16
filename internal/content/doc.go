// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Package content stores the things users create and organise: collections
// (nested folders) and content items such as saved questions, and later
// dashboards. Every item belongs to a collection (or sits at the root), has an
// owner, and keeps a numbered version history with diff and restore.
//
// # Access
//
// Collections and items are authorised with internal/authz resource grants
// (resource types "collection" and the item kind, for example "question"). A
// grant on a collection applies to everything below it, including items. The
// creator of a collection or item receives manage on it. Items at the root
// are visible to their owner and admins only (through grants), so access is
// denied by default. Callers also need the instance-wide permissions
// content.read or content.create, which the API layer enforces.
//
// Existence is not disclosed: reading something the subject cannot view
// returns ErrNotFound, while changing something they can view but not edit
// returns authz.ErrDenied (and is audited by authz).
//
// # Versions
//
// Every change of an item's name, description or definition stores a new
// version in the same transaction. Restoring an earlier version creates a new
// version with its content, so history is never rewritten. Moving an item
// does not create a version. Updates carry the version they were based on and
// fail with ErrConflict when someone saved in between.
//
// # Definitions
//
// A definition is a JSON object whose shape depends on the item kind;
// Validators check it on save. For questions it describes a query and how to
// show it, never stored results: viewers run the query with their own data
// permissions.
package content
