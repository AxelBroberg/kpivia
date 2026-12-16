// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package audit

import (
	"context"
	"net"
	"net/http"
	"time"

	"github.com/google/uuid"

	"go.opentelemetry.io/otel/trace"

	"github.com/AxelBroberg/kpivia/internal/platform/requestid"
)

type clientKey struct{}

// WithClient returns a copy of ctx that carries the request's client.
func WithClient(ctx context.Context, c Client) context.Context {
	return context.WithValue(ctx, clientKey{}, c)
}

// ClientFromContext returns the client stored by WithClient or Middleware.
func ClientFromContext(ctx context.Context) Client {
	c, _ := ctx.Value(clientKey{}).(Client)
	return c
}

type actorKey struct{}

// WithActor returns a copy of ctx whose audit events are attributed to a,
// for requests that are authenticated by something other than a user
// principal (the SCIM bearer token).
func WithActor(ctx context.Context, a Actor) context.Context {
	return context.WithValue(ctx, actorKey{}, a)
}

// ActorFromContext returns the actor stored by WithActor.
func ActorFromContext(ctx context.Context) (Actor, bool) {
	a, ok := ctx.Value(actorKey{}).(Actor)
	return a, ok
}

// Middleware stores the client's address and user agent in the request
// context for Record. The address is the TCP peer: behind a reverse proxy it
// is the proxy's, until trusted-proxy handling sets a different one with
// WithClient further in.
func Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ip := r.RemoteAddr
		if host, _, err := net.SplitHostPort(ip); err == nil {
			ip = host
		}
		c := Client{IP: truncate(ip, maxFieldLen), UserAgent: truncate(r.UserAgent(), maxUserAgentLen)}
		next.ServeHTTP(w, r.WithContext(WithClient(r.Context(), c)))
	})
}

// fillFromContext completes e with values from ctx and defaults.
func fillFromContext(ctx context.Context, e *Event, now func() time.Time) error {
	if e.ID == uuid.Nil {
		id, err := uuid.NewV7()
		if err != nil {
			return err
		}
		e.ID = id
	}
	if e.OccurredAt.IsZero() {
		e.OccurredAt = now()
	}
	e.OccurredAt = normaliseTime(e.OccurredAt)
	if e.RequestID == "" {
		e.RequestID = requestid.FromContext(ctx)
	}
	if e.TraceID == "" {
		if sc := trace.SpanContextFromContext(ctx); sc.HasTraceID() {
			e.TraceID = sc.TraceID().String()
		}
	}
	if e.Client == (Client{}) {
		e.Client = ClientFromContext(ctx)
	}
	e.Client.UserAgent = truncate(e.Client.UserAgent, maxUserAgentLen)
	return nil
}
