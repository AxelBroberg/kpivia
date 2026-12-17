// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Package ai is the optional AI assistant (ADR-0030, docs/architecture.md
// §5.6). It is off unless an administrator configures a provider.
//
// # Privacy
//
// The assistant works through the semantic layer. What leaves the server is
// the person's question and a catalogue of field names, labels and
// descriptions of the models they may query; never a data row, a filter
// value from the database, a connection detail or a field tagged as personal
// data. Every prompt is recorded in the audit log before it is sent and
// every response after it arrives; if the audit log cannot take the event,
// nothing is sent.
//
// # Safety of the output
//
// A language model's reply is untrusted input. The assistant never executes
// or forwards it: it parses the reply as a semantic query, rebuilds a new
// query from the parts it accepts (fields that are in the catalogue, known
// filter operators, scalar values, a capped limit) and rejects the rest. The
// result is a query like any other, which the caller runs through the normal
// semantic endpoints, so data source grants and row and column policies
// still decide what comes back. The assistant never produces SQL.
package ai
