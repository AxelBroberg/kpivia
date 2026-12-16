// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Package audit records security-relevant events in a tamper-evident,
// append-only log (docs/security-compliance.md §5).
//
// Modules depend on the small Recorder interface and call Record for every
// authentication event, permission change, data source change, content
// change, query, export and settings change:
//
//	err := rec.Record(ctx, audit.Event{
//		Actor:   audit.Actor{Type: audit.ActorUser, ID: userID.String(), Name: email},
//		Action:  "auth.login",
//		Target:  audit.Target{Type: "user", ID: userID.String()},
//		Outcome: audit.Success,
//	})
//
// Record fills the event ID (UUIDv7), timestamp, request ID, trace ID and
// client address and user agent (see Middleware) from the context when the
// caller leaves them empty. Store is the PostgreSQL implementation; Nop
// discards events and exists for tests and tools that run without a
// database. When the event must commit atomically with a change, use
// Store.RecordTx inside the same transaction.
//
// # Integrity
//
// Events form a hash chain: every event stores
// hash = SHA-256(prev_hash || canonical(event)), with 32 zero bytes before the
// first event. The canonical encoding (format v1, see canonical) covers every
// stored field except created_at and the personal data. The chain head
// (last sequence number and hash) sits in its own row and is updated in the
// same transaction. Verify recomputes the chain and reports edited, deleted,
// inserted or reordered events and a truncated tail. Triggers and grants
// make the table append-only (migrations/20261215194500_audit_log.sql).
//
// # Personal data
//
// The actor's display name, the client IP address and the user agent are
// personal data. They are stored apart from the event, and the event commits
// to them with SHA-256 over a random salt and the values (personal_digest).
// Deleting the personal row pseudonymises the event without breaking the
// chain; the salt makes the digest useless for guessing the deleted values.
// Do not put personal data, secrets, tokens or query parameters in Details.
package audit

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Recorder records audit events. Implementations must be safe for
// concurrent use. An error means the event was not recorded; callers of
// security-relevant operations should fail the operation rather than
// continue unaudited.
type Recorder interface {
	Record(ctx context.Context, e Event) error
}

// TxRecorder records events inside a caller's transaction, so that the
// event commits or rolls back with the change it describes. Store
// implements it.
type TxRecorder interface {
	RecordTx(ctx context.Context, tx pgx.Tx, e Event) error
}

// Nop is a Recorder that validates events and discards them.
type Nop struct{}

// Record implements Recorder.
func (Nop) Record(_ context.Context, e Event) error { return e.Validate() }

// RecordTx implements TxRecorder.
func (Nop) RecordTx(_ context.Context, _ pgx.Tx, e Event) error { return e.Validate() }

// ActorType classifies who performed an action.
type ActorType string

// Actor types.
const (
	ActorUser           ActorType = "user"
	ActorServiceAccount ActorType = "service_account"
	ActorAPIToken       ActorType = "api_token"
	// ActorSystem is Kpivia itself, for example a scheduled job.
	ActorSystem ActorType = "system"
	// ActorAnonymous is an unauthenticated caller, for example a failed login.
	ActorAnonymous ActorType = "anonymous"
)

// Actor is who performed the action.
type Actor struct {
	Type ActorType
	// ID identifies the actor (a user or service account UUID). Empty for
	// ActorSystem and ActorAnonymous.
	ID string
	// Name is a human-readable name or email. It is personal data, stored
	// apart from the event and removed on pseudonymisation.
	Name string
}

// Target is the object the action was performed on.
type Target struct {
	// Type is the kind of object, for example "user", "group", "role",
	// "data_source", "dashboard" or "setting".
	Type string
	// ID identifies the object, typically its UUID. It must not be personal
	// data such as an email address.
	ID string
}

// Outcome is the result of the action.
type Outcome string

// Outcomes.
const (
	Success Outcome = "success"
	Failure Outcome = "failure"
	// Denied means an authorisation check refused the action.
	Denied Outcome = "denied"
)

// Client describes the network client that made the request. Both fields
// are personal data.
type Client struct {
	IP        string
	UserAgent string
}

// Event is one audit record.
type Event struct {
	// ID is a UUIDv7; Record assigns one when zero.
	ID uuid.UUID
	// OccurredAt defaults to the current time. It is stored in UTC with
	// microsecond precision.
	OccurredAt time.Time
	Actor      Actor
	// Action names what happened as lowercase dotted words, for example
	// "auth.login", "auth.mfa.enrol", "role.grant" or "query.execute".
	Action  string
	Target  Target
	Outcome Outcome
	// Details holds extra non-personal context, encoded as a JSON object.
	// Keep it small (MaxDetailsBytes) and free of secrets and personal data.
	Details map[string]any
	// RequestID and TraceID default to the values in the context.
	RequestID string
	TraceID   string
	// Client defaults to the value stored by Middleware.
	Client Client
}

// Limits on field sizes.
const (
	MaxDetailsBytes = 16 << 10
	maxFieldLen     = 256
	maxUserAgentLen = 512
)

var actionRE = regexp.MustCompile(`^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)+$`)

// ErrInvalidEvent wraps validation failures.
var ErrInvalidEvent = errors.New("invalid audit event")

// Validate checks that the event is well-formed.
func (e Event) Validate() error {
	invalid := func(format string, args ...any) error {
		return fmt.Errorf("%w: %s", ErrInvalidEvent, fmt.Sprintf(format, args...))
	}
	if !actionRE.MatchString(e.Action) || len(e.Action) > maxFieldLen {
		return invalid("action %q must be lowercase dotted words like \"auth.login\"", e.Action)
	}
	switch e.Actor.Type {
	case ActorUser, ActorServiceAccount, ActorAPIToken:
		if e.Actor.ID == "" {
			return invalid("actor type %q needs an ID", e.Actor.Type)
		}
	case ActorSystem, ActorAnonymous:
	default:
		return invalid("unknown actor type %q", e.Actor.Type)
	}
	switch e.Outcome {
	case Success, Failure, Denied:
	default:
		return invalid("unknown outcome %q", e.Outcome)
	}
	if e.Target.ID != "" && e.Target.Type == "" {
		return invalid("target ID without type")
	}
	for name, v := range map[string]string{
		"actor ID": e.Actor.ID, "actor name": e.Actor.Name, "target type": e.Target.Type,
		"target ID": e.Target.ID, "request ID": e.RequestID, "trace ID": e.TraceID, "client IP": e.Client.IP,
	} {
		if len(v) > maxFieldLen {
			return invalid("%s longer than %d bytes", name, maxFieldLen)
		}
		if !utf8.ValidString(v) || strings.ContainsRune(v, 0) {
			return invalid("%s is not valid UTF-8 text", name)
		}
	}
	if _, err := encodeDetails(e.Details); err != nil {
		return invalid("%v", err)
	}
	return nil
}
