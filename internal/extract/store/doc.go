// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Package store keeps extract generations: immutable DuckDB files holding a
// copy of source data (ADR-0010).
//
// Lifecycle of a generation:
//
//	Begin    reserves quota, checks free disk, creates an encrypted file, and
//	         returns a Staging that the refresh pipeline writes into
//	Promote  moves the serving pointer to the generation, atomically, and
//	         retires the previously promoted one
//	Open     opens a promoted (or recently retired) generation read-only
//	Sweep    destroys retired generations after the grace period: first the
//	         wrapped data key (cryptographic erasure), then the files
//
// Readers only ever see promoted generations, which are never modified. Every
// generation has its own random data key, wrapped by internal/crypto, which
// is also DuckDB's native encryption key for the file. The directory is owned
// by the server process (0700) and opened through os.Root so that no path can
// escape it. The store holds unfiltered source rows: row and column policies
// are applied by the semantic compiler when it queries a generation (ADR-0007).
//
// Extracts need the cgo build with DuckDB; without it every operation that
// touches a file returns ErrUnavailable and callers fall back to live queries.
package store
