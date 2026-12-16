// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Package datasource is Kpivia's connector SDK: the contract every data
// source connector implements, the registry that maps connector kinds to
// implementations, and Source, which wraps an open connection with the
// per-source safety limits (bounded pool, statement timeout, maximum rows,
// maximum concurrent queries).
//
// # Writing a connector
//
// A connector lives in internal/datasource/connectors/<kind> and implements
// Connector. Open receives a validated Config and an Env whose Dialer must be
// used for every outbound network connection, so that the SSRF policy
// (netguard) and SSH tunnels apply uniformly. Connectors built on
// database/sql can use package sqlexec, which streams rows as Arrow record
// batches and enforces row limits.
//
// Every connector must:
//
//   - stream results as Arrow record batches (ResultStream) and stop at the
//     row limit, reporting truncation;
//   - honour context cancellation by stopping the query at the source, not
//     only by abandoning the client side;
//   - open connections read-only where the engine supports it, and say so in
//     Capabilities.ReadOnly;
//   - bind query arguments, never interpolate them;
//   - never log credentials or query arguments;
//   - pass the conformance suite in package conformance.
//
// Values crossing the API are described by the logical Type, which maps
// one-to-one onto Arrow data types (see ArrowType).
package datasource
