// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package datasource

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"sync"
	"time"

	"github.com/apache/arrow-go/v18/arrow"

	"github.com/AxelBroberg/kpivia/internal/datasource/netguard"
)

// OpenOptions are the server-side settings used when opening a Source.
type OpenOptions struct {
	// Egress is the network policy for outbound connections.
	Egress netguard.Policy
	// Logger defaults to slog.Default().
	Logger *slog.Logger
	// DataDir is passed to the connector as Env.DataDir.
	DataDir string
	// Dialer replaces the egress-checking dialer; tests only.
	Dialer Dialer
}

// Source is an open data source with its safety limits applied. Use it
// rather than Conn directly: it enforces the concurrency limit, the
// statement timeout and the row limit regardless of connector.
type Source struct {
	info   Info
	conn   Conn
	limits Limits
	slots  chan struct{}
	closer io.Closer // SSH tunnel, if any

	closeOnce sync.Once
	closeErr  error
}

// Open validates cfg, builds the dialer (egress policy, then SSH tunnel)
// and opens a connection with the connector.
func Open(ctx context.Context, c Connector, cfg Config, opts OpenOptions) (*Source, error) {
	info := c.Info()
	if err := cfg.Validate(info.Capabilities.Network); err != nil {
		return nil, err
	}
	if err := checkOptions(info, cfg.Options); err != nil {
		return nil, err
	}
	if cfg.SSH != nil && !info.Capabilities.SSHTunnel {
		return nil, fmt.Errorf("%w: connector %q does not support SSH tunnels", ErrInvalidConfig, info.Kind)
	}
	cfg.Limits = cfg.Limits.WithDefaults()
	logger := opts.Logger
	if logger == nil {
		logger = slog.Default()
	}
	var dialer Dialer = &netguard.Dialer{Policy: opts.Egress, Timeout: cfg.Limits.ConnectTimeout}
	if opts.Dialer != nil {
		dialer = opts.Dialer
	}
	var closer io.Closer
	if cfg.SSH != nil {
		sd, err := newSSHDialer(*cfg.SSH, dialer, cfg.Limits.ConnectTimeout)
		if err != nil {
			return nil, fmt.Errorf("%w: %w", ErrInvalidConfig, err)
		}
		dialer, closer = sd, sd
	}
	env := Env{
		Dialer:  egressError{dialer},
		Logger:  logger.With(slog.String("connector", string(info.Kind))),
		DataDir: opts.DataDir,
	}
	conn, err := c.Open(ctx, cfg, env)
	if err != nil {
		if closer != nil {
			_ = closer.Close()
		}
		return nil, err
	}
	return &Source{
		info:   info,
		conn:   conn,
		limits: cfg.Limits,
		slots:  make(chan struct{}, cfg.Limits.MaxConcurrentQueries),
		closer: closer,
	}, nil
}

func checkOptions(info Info, options map[string]string) error {
	for k := range options {
		known := false
		for _, o := range info.Options {
			if o.Key == k {
				known = true
				break
			}
		}
		if !known {
			return fmt.Errorf("%w: unknown option %q for connector %q", ErrInvalidConfig, k, info.Kind)
		}
	}
	return nil
}

// egressError maps netguard denials onto ErrEgressDenied.
type egressError struct{ Dialer }

func (e egressError) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	c, err := e.Dialer.DialContext(ctx, network, address)
	if errors.Is(err, netguard.ErrDenied) {
		return nil, fmt.Errorf("%w: %w", ErrEgressDenied, err)
	}
	return c, err
}

// Info describes the source's connector.
func (s *Source) Info() Info { return s.info }

// Limits returns the effective limits.
func (s *Source) Limits() Limits { return s.limits }

// Ping tests the connection within the connect timeout.
func (s *Source) Ping(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, s.limits.ConnectTimeout)
	defer cancel()
	return mapTimeout(ctx, s.conn.Ping(ctx))
}

// Introspect reads the schema within the statement timeout.
func (s *Source) Introspect(ctx context.Context, scope Scope) (*Schema, error) {
	release, err := s.acquire(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	ctx, cancel := context.WithTimeout(ctx, s.limits.StatementTimeout)
	defer cancel()
	sch, err := s.conn.Introspect(ctx, scope)
	if err != nil {
		return nil, mapTimeout(ctx, err)
	}
	if sch.IntrospectedAt.IsZero() {
		sch.IntrospectedAt = time.Now().UTC()
	}
	return sch, nil
}

// Query runs q once a concurrency slot is free, with the statement timeout
// covering execution and streaming, and the row limit capped at the
// source's MaxRows. Closing the stream releases the slot.
func (s *Source) Query(ctx context.Context, q Query) (ResultStream, error) {
	release, err := s.acquire(ctx)
	if err != nil {
		return nil, err
	}
	timeout := s.limits.StatementTimeout
	if q.Bulk {
		if q.Timeout > 0 {
			timeout = q.Timeout
		}
	} else if q.MaxRows <= 0 || q.MaxRows > s.limits.MaxRows {
		q.MaxRows = s.limits.MaxRows
	}
	if q.BatchSize <= 0 {
		q.BatchSize = DefaultBatchSize
	}
	qctx, cancel := context.WithTimeout(ctx, timeout)
	rs, err := s.conn.Query(qctx, q)
	if err != nil {
		err = mapTimeout(qctx, err)
		cancel()
		release()
		return nil, err
	}
	return &limitedStream{ResultStream: rs, ctx: qctx, cancel: cancel, release: release}, nil
}

func (s *Source) acquire(ctx context.Context) (func(), error) {
	select {
	case s.slots <- struct{}{}:
		return s.releaseFunc(), nil
	default:
	}
	t := time.NewTimer(s.limits.QueueTimeout)
	defer t.Stop()
	select {
	case s.slots <- struct{}{}:
		return s.releaseFunc(), nil
	case <-t.C:
		return nil, ErrBusy
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (s *Source) releaseFunc() func() {
	var once sync.Once
	return func() { once.Do(func() { <-s.slots }) }
}

// Close closes the connection and any SSH tunnel.
func (s *Source) Close() error {
	s.closeOnce.Do(func() {
		err := s.conn.Close()
		if s.closer != nil {
			err = errors.Join(err, s.closer.Close())
		}
		s.closeErr = err
	})
	return s.closeErr
}

// mapTimeout reports a deadline hit by our own timeout as ErrTimeout.
func mapTimeout(ctx context.Context, err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, ErrTimeout) {
		return err
	}
	// Drivers that turn the deadline into a socket deadline (ClickHouse)
	// can fail with an I/O timeout a moment before ctx reports it.
	deadline, ok := ctx.Deadline()
	if errors.Is(ctx.Err(), context.DeadlineExceeded) || (ok && !time.Now().Before(deadline)) {
		return fmt.Errorf("%w: %w", ErrTimeout, err)
	}
	return err
}

type limitedStream struct {
	ResultStream
	ctx     context.Context
	cancel  context.CancelFunc
	release func()
	once    sync.Once
	err     error
	done    bool // Next returned false: the statement has ended
}

func (l *limitedStream) Next() bool {
	if l.ResultStream.Next() {
		return true
	}
	l.done = true
	return false
}

func (l *limitedStream) Err() error { return mapTimeout(l.ctx, l.ResultStream.Err()) }

func (l *limitedStream) RecordBatch() arrow.RecordBatch { return l.ResultStream.RecordBatch() }

func (l *limitedStream) Close() error {
	l.once.Do(func() {
		if l.done {
			// The statement has ended: close normally, so drivers can
			// return a clean connection to the pool.
			l.err = l.ResultStream.Close()
			l.cancel()
		} else {
			// Cancel first so an unfinished query stops at the source
			// instead of being drained; the resulting cancellation errors
			// are expected.
			l.cancel()
			l.err = l.ResultStream.Close()
			if errors.Is(l.err, context.Canceled) {
				l.err = nil
			}
		}
		l.release()
	})
	return l.err
}
