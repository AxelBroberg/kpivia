// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Package health implements liveness and readiness reporting.
//
// Liveness (/healthz) only says that the process serves HTTP. Readiness
// (/readyz) runs every registered Check; modules that the server cannot work
// without (for example the metadata database) register one at start-up:
//
//	registry.Register("database", func(ctx context.Context) error {
//		return pool.Ping(ctx)
//	})
package health

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"
)

// Check reports whether a dependency is ready. It must honour ctx
// cancellation and return nil when the dependency is usable.
type Check func(ctx context.Context) error

// Status is the outcome of a check or of all checks.
type Status string

// Possible statuses.
const (
	StatusOK          Status = "ok"
	StatusUnavailable Status = "unavailable"
)

// Result is the outcome of one named check.
type Result struct {
	Name   string
	Status Status
}

// Report is the outcome of a readiness evaluation.
type Report struct {
	Status Status
	Checks []Result
}

// DefaultTimeout bounds each check when the registry has no other timeout.
const DefaultTimeout = 2 * time.Second

// Registry holds readiness checks. It is safe for concurrent use.
type Registry struct {
	logger  *slog.Logger
	timeout time.Duration

	mu     sync.RWMutex
	names  []string
	checks map[string]Check
}

// NewRegistry returns an empty registry. Check failures are logged to logger
// and never exposed to clients. A timeout <= 0 selects DefaultTimeout.
func NewRegistry(logger *slog.Logger, timeout time.Duration) *Registry {
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	return &Registry{logger: logger, timeout: timeout, checks: make(map[string]Check)}
}

// Register adds a named check. It panics if name is empty or already
// registered, because that is a programming error found at start-up.
func (r *Registry) Register(name string, c Check) {
	if name == "" || c == nil {
		panic("health: Register requires a name and a check")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, dup := r.checks[name]; dup {
		panic(fmt.Sprintf("health: check %q registered twice", name))
	}
	r.names = append(r.names, name)
	r.checks[name] = c
}

// Run executes all checks concurrently, each bounded by the registry timeout,
// and returns the results in registration order. The overall status is OK
// only if every check passes; with no checks registered it is OK.
func (r *Registry) Run(ctx context.Context) Report {
	r.mu.RLock()
	names := append([]string(nil), r.names...)
	checks := make([]Check, len(names))
	for i, n := range names {
		checks[i] = r.checks[n]
	}
	r.mu.RUnlock()

	results := make([]Result, len(names))
	var wg sync.WaitGroup
	for i := range names {
		wg.Go(func() {
			results[i] = Result{Name: names[i], Status: r.runOne(ctx, names[i], checks[i])}
		})
	}
	wg.Wait()

	report := Report{Status: StatusOK, Checks: results}
	for _, res := range results {
		if res.Status != StatusOK {
			report.Status = StatusUnavailable
		}
	}
	return report
}

func (r *Registry) runOne(ctx context.Context, name string, c Check) (status Status) {
	ctx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()
	defer func() {
		if p := recover(); p != nil {
			r.logger.ErrorContext(ctx, "readiness check panicked", "check", name, "panic", p)
			status = StatusUnavailable
		}
	}()
	if err := c(ctx); err != nil {
		r.logger.WarnContext(ctx, "readiness check failed", "check", name, "error", err)
		return StatusUnavailable
	}
	return StatusOK
}
