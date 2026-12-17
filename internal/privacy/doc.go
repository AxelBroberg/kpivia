// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Package privacy supports the operator's GDPR duties: an inventory of the
// personal data Kpivia stores, a data export for one person (Art. 15 and 20),
// erasure (Art. 17) and drafts of the record of processing activities (RoPA,
// Art. 30) and a data protection impact assessment (DPIA, Art. 35).
//
// Erasure deletes the account and everything that hangs off it, and removes
// the personal data (name, IP address, user agent) of the person's audit
// events. The events themselves stay, committed to by the hash chain through a
// salted digest, so `kpivia audit verify` still passes (see internal/audit).
// Content they authored stays with the organisation, with only their former
// user ID as author, which no longer resolves to a person.
package privacy
