// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Package insight computes automatic insights over semantic-layer metrics:
// driver analysis (why a metric moved between two periods), anomaly
// detection on metric time series and the content of metric digests.
//
// # Permission safety
//
// Nothing in this package reads data on its own. Every number comes from an
// Executor, which the caller builds around a semantic query compiled for one
// subject with that subject's row and column policies (ADR-0007) and data
// source grants. A result therefore never exceeds what the subject could
// query themselves. Callers that act for someone else (scheduled digests and
// detection jobs) must create the Executor for that person, never for the
// job owner or an administrator.
//
// # Exactness
//
// Decompositions use exact rational arithmetic on the values the database
// returned, so the contributions of a decomposition add up to the total
// change with no rounding residue. Floating point only appears when a result
// is rendered.
package insight
