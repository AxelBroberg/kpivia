// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package audit

import (
	"context"
	"crypto/rand"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/AxelBroberg/kpivia/internal/audit/queries"
)

// Store records events in PostgreSQL. Appends are serialised by a row lock
// on the chain head, held until the recording transaction ends.
type Store struct {
	pool *pgxpool.Pool
	now  func() time.Time
}

var (
	_ Recorder   = (*Store)(nil)
	_ TxRecorder = (*Store)(nil)
)

// NewStore returns a Store that writes to pool.
func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool, now: time.Now}
}

// Record appends e in its own transaction.
func (s *Store) Record(ctx context.Context, e Event) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		return s.RecordTx(ctx, tx, e)
	})
}

// RecordTx appends e within tx, so that the event commits or rolls back
// together with the change it describes. It locks the chain head until tx
// ends: keep such transactions short.
func (s *Store) RecordTx(ctx context.Context, tx pgx.Tx, e Event) error {
	if err := fillFromContext(ctx, &e, s.now); err != nil {
		return fmt.Errorf("audit: %w", err)
	}
	if err := e.Validate(); err != nil {
		return err
	}
	details, err := encodeDetails(e.Details)
	if err != nil {
		return err
	}
	p := personal{ActorName: e.Actor.Name, ClientIP: e.Client.IP, UserAgent: e.Client.UserAgent}
	digest := ""
	if !p.empty() {
		p.Salt = make([]byte, 16)
		_, _ = rand.Read(p.Salt) // never fails (Go 1.24+)
		digest = p.digest()
	}

	q := queries.New(tx)
	head, err := q.LockChainHead(ctx)
	if err != nil {
		return fmt.Errorf("audit: lock chain head: %w", err)
	}
	r := record{
		Seq:            head.Seq + 1,
		ID:             e.ID,
		OccurredAt:     e.OccurredAt,
		ActorType:      string(e.Actor.Type),
		ActorID:        e.Actor.ID,
		Action:         e.Action,
		TargetType:     e.Target.Type,
		TargetID:       e.Target.ID,
		Outcome:        string(e.Outcome),
		RequestID:      e.RequestID,
		TraceID:        e.TraceID,
		Details:        details,
		PersonalDigest: digest,
		PrevHash:       head.Hash,
	}
	r.Hash = r.computeHash(r.PrevHash)

	if err := q.InsertEvent(ctx, queries.InsertEventParams{
		Seq: r.Seq, ID: r.ID, OccurredAt: r.OccurredAt,
		ActorType: r.ActorType, ActorID: r.ActorID, Action: r.Action,
		TargetType: r.TargetType, TargetID: r.TargetID, Outcome: r.Outcome,
		RequestID: r.RequestID, TraceID: r.TraceID, Details: r.Details,
		PersonalDigest: r.PersonalDigest, PrevHash: r.PrevHash, Hash: r.Hash,
	}); err != nil {
		return fmt.Errorf("audit: insert event: %w", err)
	}
	if digest != "" {
		if err := q.InsertPersonal(ctx, queries.InsertPersonalParams{
			Seq: r.Seq, Salt: p.Salt, ActorName: p.ActorName, ClientIp: p.ClientIP, UserAgent: p.UserAgent,
		}); err != nil {
			return fmt.Errorf("audit: insert personal data: %w", err)
		}
	}
	if err := q.AdvanceChainHead(ctx, queries.AdvanceChainHeadParams{Seq: r.Seq, Hash: r.Hash}); err != nil {
		return fmt.Errorf("audit: advance chain head: %w", err)
	}
	return nil
}
