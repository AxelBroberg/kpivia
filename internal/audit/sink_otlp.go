// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package audit

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"

	"go.opentelemetry.io/otel/attribute"
	otellog "go.opentelemetry.io/otel/log"
	sdklog "go.opentelemetry.io/otel/sdk/log"
	"go.opentelemetry.io/otel/sdk/resource"
	"go.opentelemetry.io/otel/trace"
)

// OTLPSink sends events as OpenTelemetry log records: the body is the
// event's JSON, the event name is the action, and key fields are
// attributes (kpivia.audit.*) for filtering in the collector. Delivery is
// synchronous, so a batch counts as sent only once the exporter accepted it.
type OTLPSink struct {
	mu        sync.Mutex
	exporter  sdklog.Exporter
	provider  *sdklog.LoggerProvider
	logger    otellog.Logger
	collected *collector
}

// collector captures records emitted through the provider, so that they
// carry the resource and scope, and hands them to the exporter directly.
type collector struct{ records []sdklog.Record }

func (c *collector) OnEmit(_ context.Context, r *sdklog.Record) error {
	c.records = append(c.records, r.Clone())
	return nil
}
func (*collector) Enabled(context.Context, sdklog.EnabledParameters) bool { return true }
func (*collector) Shutdown(context.Context) error                         { return nil }
func (*collector) ForceFlush(context.Context) error                       { return nil }

// NewOTLPSink wraps exp; res describes this process.
func NewOTLPSink(exp sdklog.Exporter, res *resource.Resource) *OTLPSink {
	c := &collector{}
	p := sdklog.NewLoggerProvider(sdklog.WithProcessor(c), sdklog.WithResource(res))
	return &OTLPSink{
		exporter:  exp,
		provider:  p,
		logger:    p.Logger("github.com/AxelBroberg/kpivia/internal/audit"),
		collected: c,
	}
}

// Name implements Sink.
func (*OTLPSink) Name() string { return "otlp" }

// Send implements Sink.
func (s *OTLPSink) Send(ctx context.Context, events []Exported) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.collected.records = s.collected.records[:0]
	for _, e := range events {
		body, err := json.Marshal(e)
		if err != nil {
			return err
		}
		var r otellog.Record
		r.SetTimestamp(e.OccurredAt)
		r.SetObservedTimestamp(e.OccurredAt)
		r.SetEventName(e.Action)
		r.SetBody(attribute.StringValue(string(body)))
		sev, text := otellog.SeverityInfo, "INFO"
		if e.Outcome != string(Success) {
			sev, text = otellog.SeverityWarn, "WARN"
		}
		r.SetSeverity(sev)
		r.SetSeverityText(text)
		r.AddAttributes(
			attribute.Int64("kpivia.audit.seq", e.Seq),
			attribute.String("kpivia.audit.action", e.Action),
			attribute.String("kpivia.audit.outcome", e.Outcome),
			attribute.String("kpivia.audit.actor.type", e.Actor.Type),
			attribute.String("kpivia.audit.actor.id", e.Actor.ID),
			attribute.String("kpivia.audit.hash", e.Hash),
		)
		// Correlate with the request's trace without making the export
		// itself part of it.
		emitCtx := context.Background()
		if tid, err := trace.TraceIDFromHex(e.TraceID); err == nil {
			emitCtx = trace.ContextWithSpanContext(emitCtx, trace.NewSpanContext(trace.SpanContextConfig{TraceID: tid, SpanID: trace.SpanID{1}}))
		}
		s.logger.Emit(emitCtx, r)
	}
	if err := s.exporter.Export(ctx, s.collected.records); err != nil {
		return fmt.Errorf("otlp: %w", err)
	}
	return nil
}

// Close implements Sink.
func (s *OTLPSink) Close() error {
	ctx := context.Background()
	return errors.Join(s.provider.Shutdown(ctx), s.exporter.Shutdown(ctx))
}
