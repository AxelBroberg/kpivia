// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/lock"

	"github.com/AxelBroberg/kpivia/internal/platform/config"
	"github.com/AxelBroberg/kpivia/migrations"
)

// MigrationLockID is the PostgreSQL advisory lock key that serialises
// migrations across replicas and `kpivia migrate` invocations.
// It is the ASCII bytes of "kpiviamg".
const MigrationLockID int64 = 0x6b70697669616d67

// MigrationTable records applied migrations.
const MigrationTable = "goose_db_version"

// MigrationStatus describes one migration.
type MigrationStatus struct {
	Version   int64
	Name      string // file name
	Applied   bool
	AppliedAt time.Time // zero when pending
}

// MigrationResult describes one migration that was applied or rolled back.
type MigrationResult struct {
	Version  int64
	Name     string
	Duration time.Duration
}

// Migrator applies the embedded migrations.
type Migrator struct {
	db       *sql.DB
	provider *goose.Provider
	ownsDB   bool
}

// MigratorOption customises a Migrator; intended for tests.
type MigratorOption func(*migratorOptions)

type migratorOptions struct {
	fsys         fs.FS
	lockInterval time.Duration
}

// WithMigrationsFS replaces the embedded migrations.
func WithMigrationsFS(fsys fs.FS) MigratorOption {
	return func(o *migratorOptions) { o.fsys = fsys }
}

// NewMigrator opens a dedicated connection from cc (see MigrationConnConfig)
// and prepares the embedded migrations. Close releases it.
func NewMigrator(cc *pgx.ConnConfig, logger *slog.Logger, opts ...MigratorOption) (*Migrator, error) {
	db := stdlib.OpenDB(*cc)
	m, err := newMigrator(db, logger, opts...)
	if err != nil {
		_ = db.Close()
		return nil, err
	}
	m.ownsDB = true
	return m, nil
}

// NewPoolMigrator uses connections from an existing pool, for example to
// check for pending migrations with the application role. Close does not
// close the pool.
func NewPoolMigrator(pool *pgxpool.Pool, logger *slog.Logger, opts ...MigratorOption) (*Migrator, error) {
	return newMigrator(stdlib.OpenDBFromPool(pool), logger, opts...)
}

func newMigrator(db *sql.DB, logger *slog.Logger, opts ...MigratorOption) (*Migrator, error) {
	o := migratorOptions{fsys: migrations.FS, lockInterval: 2 * time.Second}
	for _, opt := range opts {
		opt(&o)
	}
	// Wait up to 30 minutes for another replica's migrations to finish.
	locker, err := lock.NewPostgresSessionLocker(
		lock.WithLockID(MigrationLockID),
		lock.WithLockTimeout(uint64(o.lockInterval.Seconds()), uint64((30*time.Minute)/o.lockInterval)), // #nosec G115 -- positive constants
	)
	if err != nil {
		return nil, err
	}
	p, err := goose.NewProvider(goose.DialectPostgres, db, o.fsys,
		goose.WithTableName(MigrationTable),
		goose.WithSessionLocker(locker),
		goose.WithDisableGlobalRegistry(true),
		goose.WithSlog(logger),
	)
	if err != nil {
		return nil, fmt.Errorf("load migrations: %w", err)
	}
	return &Migrator{db: db, provider: p}, nil
}

// Ping checks that the database answers.
func (m *Migrator) Ping(ctx context.Context) error { return m.db.PingContext(ctx) }

// Close releases the migrator's connection.
func (m *Migrator) Close() error {
	if m.ownsDB {
		return m.db.Close()
	}
	return nil
}

// Up applies all pending migrations, holding the advisory lock.
func (m *Migrator) Up(ctx context.Context) ([]MigrationResult, error) {
	res, err := m.provider.Up(ctx)
	return results(res), migrationError(err)
}

// Down rolls back the most recently applied migration.
func (m *Migrator) Down(ctx context.Context) ([]MigrationResult, error) {
	res, err := m.provider.Down(ctx)
	if res == nil {
		return nil, migrationError(err)
	}
	return results([]*goose.MigrationResult{res}), migrationError(err)
}

// Status lists every known migration and whether it has been applied.
func (m *Migrator) Status(ctx context.Context) ([]MigrationStatus, error) {
	st, err := m.provider.Status(ctx)
	if err != nil {
		return nil, migrationError(err)
	}
	out := make([]MigrationStatus, 0, len(st))
	for _, s := range st {
		out = append(out, MigrationStatus{
			Version:   s.Source.Version,
			Name:      baseName(s.Source.Path),
			Applied:   s.State == goose.StateApplied,
			AppliedAt: s.AppliedAt,
		})
	}
	return out, nil
}

// Pending reports whether migrations remain to be applied.
func (m *Migrator) Pending(ctx context.Context) (bool, error) {
	ok, err := m.provider.HasPending(ctx)
	return ok, migrationError(err)
}

// Versions returns the database's current version and the latest embedded one.
func (m *Migrator) Versions(ctx context.Context) (current, target int64, err error) {
	current, target, err = m.provider.GetVersions(ctx)
	return current, target, migrationError(err)
}

func results(in []*goose.MigrationResult) []MigrationResult {
	out := make([]MigrationResult, 0, len(in))
	for _, r := range in {
		out = append(out, MigrationResult{Version: r.Source.Version, Name: baseName(r.Source.Path), Duration: r.Duration})
	}
	return out
}

func migrationError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, goose.ErrNoNextVersion):
		return nil
	default:
		return fmt.Errorf("migrations: %w", err)
	}
}

func baseName(p string) string {
	for i := len(p) - 1; i >= 0; i-- {
		if p[i] == '/' {
			return p[i+1:]
		}
	}
	return p
}

// EnsureSchema prepares the schema when serve starts. With autoMigrate it
// applies pending migrations through a migrator built from cfg (which may use
// the separate migration role); otherwise it fails if the schema is behind
// the binary, so that a replica never runs against an outdated schema.
func EnsureSchema(ctx context.Context, cfg config.Database, pool *pgxpool.Pool, logger *slog.Logger) error {
	if cfg.AutoMigrate {
		cc, err := MigrationConnConfig(cfg)
		if err != nil {
			return err
		}
		m, err := NewMigrator(cc, logger)
		if err != nil {
			return err
		}
		defer func() { _ = m.Close() }()
		res, err := m.Up(ctx)
		if err != nil {
			return err
		}
		logger.InfoContext(ctx, "database migrations applied", "count", len(res))
		return nil
	}

	m, err := NewPoolMigrator(pool, logger)
	if err != nil {
		return err
	}
	defer func() { _ = m.Close() }()
	pending, err := m.Pending(ctx)
	if err != nil {
		return fmt.Errorf("check database schema version: %w "+
			"(run `kpivia migrate up` or set KPIVIA_DATABASE_AUTO_MIGRATE=true)", err)
	}
	if pending {
		return errors.New("database schema is out of date: run `kpivia migrate up` " +
			"or set KPIVIA_DATABASE_AUTO_MIGRATE=true")
	}
	return nil
}
