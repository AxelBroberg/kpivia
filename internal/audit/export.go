// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package audit

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/AxelBroberg/kpivia/internal/audit/queries"
)

// Exported is the JSON form of an event used by every export: JSONL, the
// webhook, syslog and OTLP. It carries the chain fields, so a SIEM can
// check the chain and keep an independent copy of its head.
type Exported struct {
	Seq            int64           `json:"seq"`
	ID             string          `json:"id"`
	OccurredAt     time.Time       `json:"occurredAt"`
	Actor          ExportedActor   `json:"actor"`
	Action         string          `json:"action"`
	Target         *ExportedTarget `json:"target,omitempty"`
	Outcome        string          `json:"outcome"`
	RequestID      string          `json:"requestId,omitempty"`
	TraceID        string          `json:"traceId,omitempty"`
	Details        json.RawMessage `json:"details"`
	Client         *ExportedClient `json:"client,omitempty"`
	PersonalDigest string          `json:"personalDigest,omitempty"`
	PrevHash       string          `json:"prevHash"`
	Hash           string          `json:"hash"`
}

// ExportedActor is the actor of an exported event.
type ExportedActor struct {
	Type string `json:"type"`
	ID   string `json:"id,omitempty"`
	Name string `json:"name,omitempty"`
}

// ExportedTarget is the target of an exported event.
type ExportedTarget struct {
	Type string `json:"type"`
	ID   string `json:"id,omitempty"`
}

// ExportedClient is the network client of an exported event.
type ExportedClient struct {
	IP        string `json:"ip,omitempty"`
	UserAgent string `json:"userAgent,omitempty"`
}

func toExported(r queries.ListEventsAfterRow, withPersonal bool) Exported {
	e := Exported{
		Seq:            r.Seq,
		ID:             r.ID.String(),
		OccurredAt:     r.OccurredAt.UTC(),
		Actor:          ExportedActor{Type: r.ActorType, ID: r.ActorID},
		Action:         r.Action,
		Outcome:        r.Outcome,
		RequestID:      r.RequestID,
		TraceID:        r.TraceID,
		Details:        json.RawMessage(r.Details),
		PersonalDigest: r.PersonalDigest,
		PrevHash:       hex.EncodeToString(r.PrevHash),
		Hash:           hex.EncodeToString(r.Hash),
	}
	if r.TargetType != "" {
		e.Target = &ExportedTarget{Type: r.TargetType, ID: r.TargetID}
	}
	if withPersonal {
		e.Actor.Name = deref(r.ActorName)
		if c := (ExportedClient{IP: deref(r.ClientIp), UserAgent: deref(r.UserAgent)}); c != (ExportedClient{}) {
			e.Client = &c
		}
	}
	return e
}

// ReadEvents returns up to limit events with seq in (afterSeq, toSeq], or
// after afterSeq when toSeq is 0, in order.
func ReadEvents(ctx context.Context, db queries.DBTX, afterSeq, toSeq int64, limit int, withPersonal bool) ([]Exported, error) {
	rows, err := queries.New(db).ListEventsAfter(ctx, queries.ListEventsAfterParams{
		AfterSeq: afterSeq, ToSeq: toSeq, MaxEvents: int32(min(max(limit, 1), 10000)), // #nosec G115 -- bounded
	})
	if err != nil {
		return nil, fmt.Errorf("audit: read events: %w", err)
	}
	out := make([]Exported, 0, len(rows))
	for _, r := range rows {
		out = append(out, toExported(r, withPersonal))
	}
	return out, nil
}

// WriteJSONL writes events with seq in (afterSeq, toSeq] (toSeq 0: all) to
// w as JSON Lines, one event per line, reading in batches.
func WriteJSONL(ctx context.Context, pool *pgxpool.Pool, w io.Writer, afterSeq, toSeq int64, withPersonal bool) (int64, error) {
	enc := json.NewEncoder(w)
	var n int64
	for {
		batch, err := ReadEvents(ctx, pool, afterSeq, toSeq, 1000, withPersonal)
		if err != nil {
			return n, err
		}
		for _, e := range batch {
			if err := enc.Encode(e); err != nil {
				return n, err
			}
			n++
			afterSeq = e.Seq
		}
		if len(batch) < 1000 {
			return n, nil
		}
	}
}

// Sink receives exported events, in order, at least once.
type Sink interface {
	// Name identifies the sink's cursor; changing it restarts the export
	// from the first event.
	Name() string
	// Send delivers a batch. It returns an error unless every event was
	// accepted; the batch is then retried.
	Send(ctx context.Context, events []Exported) error
	Close() error
}

// ExporterOptions configures an Exporter.
type ExporterOptions struct {
	// Interval between polls when a sink is caught up.
	Interval time.Duration
	// BatchSize is the most events sent at once.
	BatchSize int
	// Personal includes actor names, client IPs and user agents.
	Personal bool
	// SendTimeout bounds one delivery.
	SendTimeout time.Duration
}

// Exporter forwards the audit log to sinks such as a SIEM. Each sink has a
// cursor in the database; one replica at a time exports to a sink, and a
// failed batch is retried with backoff, so delivery is ordered and at least
// once.
type Exporter struct {
	pool   *pgxpool.Pool
	sinks  []Sink
	opts   ExporterOptions
	logger *slog.Logger
}

// NewExporter returns an Exporter. Run starts it.
func NewExporter(pool *pgxpool.Pool, logger *slog.Logger, opts ExporterOptions, sinks ...Sink) *Exporter {
	if opts.Interval <= 0 {
		opts.Interval = 5 * time.Second
	}
	if opts.BatchSize <= 0 {
		opts.BatchSize = 500
	}
	if opts.SendTimeout <= 0 {
		opts.SendTimeout = 30 * time.Second
	}
	return &Exporter{pool: pool, sinks: sinks, opts: opts, logger: logger}
}

// Run exports until ctx is cancelled, then closes the sinks.
func (x *Exporter) Run(ctx context.Context) error {
	var wg sync.WaitGroup
	for _, s := range x.sinks {
		wg.Go(func() { x.runSink(ctx, s) })
	}
	wg.Wait()
	var errs []error
	for _, s := range x.sinks {
		errs = append(errs, s.Close())
	}
	return errors.Join(errs...)
}

func (x *Exporter) runSink(ctx context.Context, s Sink) {
	log := x.logger.With("sink", s.Name())
	backoff := time.Duration(0)
	for {
		n, err := x.ExportOnce(ctx, s)
		var wait time.Duration
		switch {
		case ctx.Err() != nil:
			return
		case err != nil:
			backoff = min(max(2*backoff, time.Second), 5*time.Minute)
			wait = backoff
			log.WarnContext(ctx, "audit export failed, retrying", "error", err, "retry_in", wait)
		case n == x.opts.BatchSize:
			backoff = 0 // more waiting: continue at once
		default:
			backoff = 0
			wait = x.opts.Interval
		}
		if wait > 0 {
			select {
			case <-ctx.Done():
				return
			case <-time.After(wait):
			}
		}
	}
}

// ExportOnce sends the next batch to s and returns how many events it
// delivered. It returns 0 without error when s is caught up or another
// replica holds its cursor.
func (x *Exporter) ExportOnce(ctx context.Context, s Sink) (int, error) {
	q := queries.New(x.pool)
	if err := q.EnsureExportCursor(ctx, s.Name()); err != nil {
		return 0, fmt.Errorf("audit export cursor: %w", err)
	}
	sent := 0
	err := pgx.BeginFunc(ctx, x.pool, func(tx pgx.Tx) error {
		qtx := queries.New(tx)
		seq, err := qtx.LockExportCursor(ctx, s.Name())
		if errors.Is(err, pgx.ErrNoRows) {
			return nil // another replica is exporting
		}
		if err != nil {
			return err
		}
		batch, err := ReadEvents(ctx, tx, seq, 0, x.opts.BatchSize, x.opts.Personal)
		if err != nil || len(batch) == 0 {
			return err
		}
		sctx, cancel := context.WithTimeout(ctx, x.opts.SendTimeout)
		defer cancel()
		if err := s.Send(sctx, batch); err != nil {
			return fmt.Errorf("send %d events from seq %d: %w", len(batch), batch[0].Seq, err)
		}
		sent = len(batch)
		return qtx.AdvanceExportCursor(ctx, queries.AdvanceExportCursorParams{Sink: s.Name(), Seq: batch[len(batch)-1].Seq})
	})
	if err != nil {
		return 0, err
	}
	return sent, nil
}
