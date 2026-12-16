// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Package dataapp runs the approval flows of data apps (ADR-0024): requests
// that point at a row of an input table, the actions people take on them, the
// append-only trail of those actions and the outbound webhooks they trigger.
//
// The app definition (content kind "app") says which actions exist, who sees
// them and who approves; this package enforces it on the server. Nothing here
// reads or writes row values: requests hold ids, so the row and column
// policies of ADR-0007 and the grants of ADR-0021 stay with the input tables.
package dataapp
