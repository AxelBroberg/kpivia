// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package sources

import (
	"context"
	"errors"
	"sync"

	"github.com/google/uuid"

	"github.com/AxelBroberg/kpivia/internal/datasource"
	"github.com/AxelBroberg/kpivia/internal/datasource/sources/queries"
)

// pools keeps one open Source per data source and version. A Source that
// is replaced (the data source changed) or dropped (deleted) is closed once
// its last user releases it.
type pools struct {
	open func(context.Context, queries.DataSource) (*datasource.Source, error)

	mu      sync.Mutex
	entries map[uuid.UUID]*entry
	closed  bool
}

type entry struct {
	version int32
	src     *datasource.Source
	refs    int
	retired bool
	ready   chan struct{} // closed once src or err is set
	err     error
}

func newPools(open func(context.Context, queries.DataSource) (*datasource.Source, error)) *pools {
	return &pools{open: open, entries: map[uuid.UUID]*entry{}}
}

var errClosed = errors.New("data source service closed")

func (p *pools) acquire(ctx context.Context, row queries.DataSource) (*datasource.Source, func(), error) {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return nil, nil, errClosed
	}
	e := p.entries[row.ID]
	if e != nil && e.version != row.Version {
		p.retireLocked(row.ID, e)
		e = nil
	}
	if e == nil {
		e = &entry{version: row.Version, ready: make(chan struct{})}
		p.entries[row.ID] = e
		e.refs++
		p.mu.Unlock()
		src, err := p.open(ctx, row)
		p.mu.Lock()
		e.src, e.err = src, err
		close(e.ready)
		if err != nil {
			e.refs--
			if p.entries[row.ID] == e {
				delete(p.entries, row.ID)
			}
			p.mu.Unlock()
			return nil, nil, err
		}
		p.mu.Unlock()
		return src, p.releaser(e), nil
	}
	e.refs++
	p.mu.Unlock()
	select {
	case <-e.ready:
	case <-ctx.Done():
		p.release(e)
		return nil, nil, ctx.Err()
	}
	if e.err != nil {
		p.release(e)
		return nil, nil, e.err
	}
	return e.src, p.releaser(e), nil
}

func (p *pools) releaser(e *entry) func() {
	var once sync.Once
	return func() { once.Do(func() { p.release(e) }) }
}

func (p *pools) release(e *entry) {
	p.mu.Lock()
	e.refs--
	closeNow := e.retired && e.refs == 0 && e.src != nil
	p.mu.Unlock()
	if closeNow {
		_ = e.src.Close()
	}
}

// retireLocked removes e; it is closed when unused.
func (p *pools) retireLocked(id uuid.UUID, e *entry) {
	delete(p.entries, id)
	e.retired = true
	if e.refs == 0 && e.src != nil {
		go func() { _ = e.src.Close() }()
	}
}

func (p *pools) drop(id uuid.UUID) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if e := p.entries[id]; e != nil {
		p.retireLocked(id, e)
	}
}

func (p *pools) closeAll() error {
	p.mu.Lock()
	p.closed = true
	entries := p.entries
	p.entries = map[uuid.UUID]*entry{}
	p.mu.Unlock()
	var errs []error
	for _, e := range entries {
		<-e.ready
		if e.src != nil {
			errs = append(errs, e.src.Close())
		}
	}
	return errors.Join(errs...)
}
