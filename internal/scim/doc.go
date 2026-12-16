// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Package scim implements the server side of SCIM 2.0 (RFC 7643 and RFC 7644)
// so that an identity provider such as Microsoft Entra ID can provision
// people and groups into Kpivia.
//
// The protocol is served by hand-written handlers under /scim/v2 (see
// docs/adr/0019-scim-provisioning.md for why it is not generated from
// api/openapi.yaml). Requests authenticate with one dedicated bearer token
// that an administrator creates in the admin console; the token has no
// other power, is stored as a SHA-256 hash and is compared in constant time.
//
// What SCIM may and may not do:
//
//   - People are created without a password and activated; they sign in
//     through single sign-on. Deleting a person deactivates them (sessions
//     and API tokens are revoked); nothing is ever hard deleted.
//   - Service accounts are invisible. People who hold privileged roles are
//     not adopted, and the last active administrator cannot be disabled.
//   - Only groups created through SCIM can be read or changed; roles are
//     never assigned through SCIM, and putting people into a group that
//     carries privileged permissions needs an explicit setting.
package scim
