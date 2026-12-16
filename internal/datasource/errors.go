// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package datasource

import "errors"

// Errors returned by the SDK and by connectors. Connectors wrap engine
// errors with these where they apply so that the API can map them to
// problem types without knowing the engine.
var (
	// ErrUnknownKind: no connector is registered for the kind.
	ErrUnknownKind = errors.New("datasource: unknown connector kind")
	// ErrInvalidConfig: the configuration is incomplete or inconsistent.
	ErrInvalidConfig = errors.New("datasource: invalid configuration")
	// ErrBusy: the source's concurrency limit was reached and the query
	// waited longer than the queue timeout.
	ErrBusy = errors.New("datasource: too many concurrent queries")
	// ErrTimeout: the statement timeout expired.
	ErrTimeout = errors.New("datasource: statement timeout")
	// ErrClosed: the connection was closed.
	ErrClosed = errors.New("datasource: connection closed")
	// ErrEgressDenied: the egress policy forbids the destination.
	ErrEgressDenied = errors.New("datasource: destination not allowed by egress policy")
)
