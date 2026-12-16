// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/AxelBroberg/kpivia/internal/audit"
	"github.com/AxelBroberg/kpivia/internal/crypto"
	"github.com/AxelBroberg/kpivia/internal/extract/store/queries"
	"github.com/AxelBroberg/kpivia/internal/platform/logging"
)

// Errors returned by the store.
var (
	// ErrUnavailable means this build has no DuckDB (cgo disabled).
	ErrUnavailable = errors.New("extracts require a cgo build with DuckDB; queries run live")
	// ErrQuota means a refresh does not fit the global or per-extract quota.
	ErrQuota = errors.New("extract quota exceeded")
	// ErrDiskFull means the free-disk guard refused the refresh.
	ErrDiskFull = errors.New("not enough free disk space for the extract")
	// ErrNotFound means the extract has no promoted generation, or the
	// generation does not exist or was destroyed.
	ErrNotFound = errors.New("extract generation not found")
	// ErrGone means a generation's key was destroyed or it was destroyed.
	ErrGone = errors.New("extract generation was destroyed")
)

// Encryption modes (KPIVIA_EXTRACTS_ENCRYPTION).
const (
	// EncryptionRequired is DuckDB native encryption using OpenSSL (httpfs).
	EncryptionRequired = "required"
	// EncryptionMbedTLS is native encryption with DuckDB's built-in mbedTLS,
	// which DuckDB does not consider hardened against side channels.
	EncryptionMbedTLS = "mbedtls"
	// EncryptionVolume leaves files unencrypted: the administrator accepts
	// volume-level encryption. Erasure is by file deletion only.
	EncryptionVolume = "volume"
)

// Alias is the name under which a generation is attached in the DuckDB
// instance handed to writers and readers: tables are Alias.<name>.
const Alias = "extract"

// Config configures a Manager.
type Config struct {
	// Dir is the extracts directory (absolute). It is created with mode 0700.
	Dir string
	// QuotaBytes bounds all live generations together; MaxExtractBytes bounds
	// one extract's generations together (serving, staging and in grace).
	QuotaBytes, MaxExtractBytes int64
	// MemoryLimitMB and Threads limit every DuckDB instance.
	MemoryLimitMB, Threads int
	// MinFreeBytes must remain free on the disk after a reservation.
	MinFreeBytes int64
	// Grace keeps retired generations readable for queries still using them.
	Grace time.Duration
	// StagingTimeout abandons staging generations nobody promoted.
	StagingTimeout time.Duration
	// Encryption is one of the Encryption constants; empty means required.
	Encryption string
	// ExtensionDir is where DuckDB finds bundled extensions (httpfs). Nothing
	// is ever downloaded at runtime.
	ExtensionDir string
}

// Generation describes one generation.
type Generation struct {
	ID         uuid.UUID
	ExtractID  uuid.UUID
	State      string
	Encryption string
	SizeBytes  int64
	RowCount   int64
	CreatedAt  time.Time
	PromotedAt time.Time
	// Columns are the source columns the generation holds; empty when not
	// recorded.
	Columns []string
	// DefinitionHash fingerprints what the generation was built from.
	DefinitionHash string
	// FullRefresh is false for a generation built by extending its predecessor.
	FullRefresh bool
}

func fromRow(r queries.ExtractGeneration) Generation {
	g := Generation{ID: r.ID, ExtractID: r.ExtractID, State: r.State, Encryption: r.Encryption, SizeBytes: r.SizeBytes, RowCount: r.RowCount, CreatedAt: r.CreatedAt, Columns: r.StoredColumns, DefinitionHash: r.DefinitionHash, FullRefresh: r.FullRefresh}
	if r.PromotedAt.Valid {
		g.PromotedAt = r.PromotedAt.Time
	}
	return g
}

// Usage reports quota consumption.
type Usage struct {
	TotalBytes, QuotaBytes int64
}

// Manager creates, promotes, opens and destroys generations. It is safe for
// concurrent use and across processes sharing the database and directory.
type Manager struct {
	cfg   Config
	pool  *pgxpool.Pool
	q     *queries.Queries
	keys  *crypto.Service
	audit audit.TxRecorder
	root  *os.Root
	now   func() time.Time
	free  func(dir string) (int64, error)
}

// New prepares the directory and verifies that the configured encryption
// works, failing closed otherwise. It returns ErrUnavailable without cgo.
func New(cfg Config, pool *pgxpool.Pool, keys *crypto.Service, rec audit.TxRecorder) (*Manager, error) {
	if !available {
		return nil, ErrUnavailable
	}
	if cfg.Encryption == "" {
		cfg.Encryption = EncryptionRequired
	}
	if cfg.Dir == "" || !filepath.IsAbs(cfg.Dir) {
		return nil, errors.New("extract store: directory must be an absolute path")
	}
	if cfg.StagingTimeout <= 0 {
		cfg.StagingTimeout = 24 * time.Hour
	}
	if err := os.MkdirAll(cfg.Dir, 0o700); err != nil {
		return nil, fmt.Errorf("extract store: create directory: %w", err)
	}
	if err := os.Chmod(cfg.Dir, 0o700); err != nil { // #nosec G302 -- a directory needs the execute bit
		return nil, fmt.Errorf("extract store: restrict directory: %w", err)
	}
	root, err := os.OpenRoot(cfg.Dir)
	if err != nil {
		return nil, fmt.Errorf("extract store: open directory: %w", err)
	}
	m := &Manager{cfg: cfg, pool: pool, q: queries.New(pool), keys: keys, audit: rec, root: root, now: time.Now, free: freeBytes}
	if err := m.selfCheck(context.Background()); err != nil {
		_ = root.Close()
		return nil, err
	}
	return m, nil
}

// CheckEncryption verifies, without a database, that the configured encryption
// mode works in this build: it writes and reads an encrypted scratch database
// in a temporary directory. `kpivia extracts check` runs it, for example as
// an image smoke test.
func CheckEncryption(ctx context.Context, cfg Config) error {
	if !available {
		return ErrUnavailable
	}
	if cfg.Encryption == "" {
		cfg.Encryption = EncryptionRequired
	}
	dir, err := os.MkdirTemp("", "kpivia-extract-check-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	if cfg.MemoryLimitMB <= 0 {
		cfg.MemoryLimitMB = 256
	}
	if cfg.Threads <= 0 {
		cfg.Threads = 1
	}
	return (&Manager{cfg: cfg, root: root}).selfCheck(ctx)
}

// Close releases the directory handle.
func (m *Manager) Close() error { return m.root.Close() }

// Usage returns the bytes held by live generations (reservations of staging
// generations included) against the global quota.
func (m *Manager) Usage(ctx context.Context) (Usage, error) {
	n, err := m.q.UsageTotal(ctx)
	return Usage{TotalBytes: n, QuotaBytes: m.cfg.QuotaBytes}, err
}

func (m *Manager) path(file string) string { return filepath.Join(m.root.Name(), file) }

// Staging is a generation being built. Write tables into Alias.<name> through
// DB, then call Promote. Always call Abort (or Promote) to release resources.
type Staging struct {
	Gen Generation
	// DB is a DuckDB instance with the generation attached read-write as Alias.
	DB *sql.DB

	m    *Manager
	file string
	key  []byte
	done func()
	cols []string
	hash string
	// full is false for a generation extended from its predecessor.
	full bool
}

// Begin reserves estimateBytes of quota for a new generation of extractID and
// creates its encrypted file. It refuses, before any data moves, when the
// reservation does not fit the quotas or the free-disk guard.
func (m *Manager) Begin(ctx context.Context, extractID uuid.UUID, estimateBytes int64) (*Staging, error) {
	return m.begin(ctx, extractID, estimateBytes, nil)
}

// PrevAlias is the alias under which BeginFrom attaches the generation it
// extends, read-only.
const PrevAlias = "prev"

// BeginFrom is Begin for a generation that extends another: the serving
// generation is also attached read-only as PrevAlias, so the new one can be
// built from it without moving the data through the application.
func (m *Manager) BeginFrom(ctx context.Context, extractID uuid.UUID, estimateBytes int64, prev uuid.UUID) (*Staging, error) {
	return m.begin(ctx, extractID, estimateBytes, &prev)
}

func (m *Manager) begin(ctx context.Context, extractID uuid.UUID, estimateBytes int64, from *uuid.UUID) (*Staging, error) {
	if estimateBytes < 0 {
		estimateBytes = 0
	}
	id, err := uuid.NewV7()
	if err != nil {
		return nil, err
	}
	file := id.String() + ".duckdb"
	key, wrapped, err := m.newKey(ctx, id)
	if err != nil {
		return nil, err
	}
	var row queries.ExtractGeneration
	err = m.inTx(ctx, func(tx pgx.Tx, q *queries.Queries) error {
		if err := q.LockExtractQuota(ctx); err != nil {
			return err
		}
		total, err := q.UsageTotal(ctx)
		if err != nil {
			return err
		}
		per, err := q.UsageByExtract(ctx, extractID)
		if err != nil {
			return err
		}
		switch {
		case total+estimateBytes > m.cfg.QuotaBytes:
			return fmt.Errorf("%w: %d bytes in use of %d", ErrQuota, total, m.cfg.QuotaBytes)
		case per+estimateBytes > m.cfg.MaxExtractBytes:
			return fmt.Errorf("%w: this extract may use %d bytes", ErrQuota, m.cfg.MaxExtractBytes)
		}
		free, err := m.free(m.root.Name())
		if err != nil {
			return fmt.Errorf("check free disk: %w", err)
		}
		if free-estimateBytes < m.cfg.MinFreeBytes {
			return ErrDiskFull
		}
		row, err = q.InsertGeneration(ctx, queries.InsertGenerationParams{ID: id, ExtractID: extractID, FileName: file, Encryption: m.mode(), WrappedKey: wrapped, SizeBytes: estimateBytes, CreatedAt: m.now()})
		if err != nil {
			return err
		}
		return m.record(ctx, tx, "extract.generation.create", row, nil)
	})
	if err != nil {
		_ = m.root.Remove(file)
		return nil, err
	}
	files := []attachment{{file: file, key: key, alias: Alias}}
	var prevKey []byte
	if from != nil {
		pr, perr := m.q.GetGeneration(ctx, *from)
		if perr == nil && pr.ExtractID != extractID {
			perr = ErrNotFound
		}
		if perr == nil && (pr.State != "promoted" || (pr.Encryption != EncryptionVolume && pr.WrappedKey == nil)) {
			perr = ErrGone
		}
		if perr == nil && pr.Encryption != EncryptionVolume {
			prevKey, perr = m.keys.Decrypt(ctx, pr.WrappedKey, aad(pr.ID))
		}
		if perr != nil {
			_ = m.abandon(ctx, id)
			clear(key)
			return nil, perr
		}
		files = append(files, attachment{file: pr.FileName, key: prevKey, alias: PrevAlias, readOnly: true})
	}
	db, done, err := m.openInstance(ctx, files)
	clear(prevKey)
	if err == nil {
		err = m.secureFile(file)
	}
	if err != nil {
		if done != nil {
			done()
		}
		_ = m.abandon(ctx, id)
		return nil, err
	}
	return &Staging{Gen: fromRow(row), DB: db, m: m, file: file, key: key, done: done}, nil
}

// Size returns the current size of the generation file in bytes (checkpoint
// first for an exact value; the write-ahead log is included).
func (s *Staging) Size() (int64, error) { return s.m.fileSize(s.file) }

// SetColumns records the source columns the generation holds. Call it before
// Promote.
func (s *Staging) SetColumns(cols []string) { s.cols = slices.Clone(cols) }

// SetMeta records what the generation was built from and whether it is a full
// load. Call it before Promote.
func (s *Staging) SetMeta(definitionHash string, full bool) { s.hash, s.full = definitionHash, full }

func (s *Staging) columns() []string {
	if s.cols == nil {
		return []string{}
	}
	return s.cols
}

// Promote closes the staging instance, records the file size and row count,
// verifies the quota against the actual size and atomically makes the
// generation the serving one. The previously promoted generation is retired
// and destroyed after the grace period. On error the staging generation is
// abandoned.
func (s *Staging) Promote(ctx context.Context, rowCount int64) (Generation, error) {
	if _, err := s.DB.ExecContext(ctx, "CHECKPOINT "+Alias); err != nil {
		_ = s.Abort(ctx)
		return Generation{}, fmt.Errorf("checkpoint extract: %w", err)
	}
	s.done()
	size, err := s.m.fileSize(s.file)
	if err != nil {
		_ = s.m.abandon(ctx, s.Gen.ID)
		return Generation{}, err
	}
	var out Generation
	err = s.m.inTx(ctx, func(tx pgx.Tx, q *queries.Queries) error {
		if err := q.LockExtractQuota(ctx); err != nil {
			return err
		}
		cur, err := q.GetGenerationForUpdate(ctx, s.Gen.ID)
		if err != nil {
			return err
		}
		if cur.State != "staging" {
			return fmt.Errorf("extract generation %s is %s, not staging", cur.ID, cur.State)
		}
		now := s.m.now()
		retired, err := q.RetirePromoted(ctx, queries.RetirePromotedParams{ExtractID: cur.ExtractID, Now: now, DestroyAfter: now.Add(s.m.cfg.Grace)})
		if err != nil {
			return err
		}
		for _, r := range retired {
			if err := s.m.record(ctx, tx, "extract.generation.retire", r, nil); err != nil {
				return err
			}
		}
		// The reservation is replaced by the real size; check the result.
		total, err := q.UsageTotal(ctx)
		if err != nil {
			return err
		}
		if total-cur.SizeBytes+size > s.m.cfg.QuotaBytes {
			return fmt.Errorf("%w: extract needs %d bytes", ErrQuota, size)
		}
		row, err := q.PromoteGeneration(ctx, queries.PromoteGenerationParams{ID: cur.ID, Now: now, SizeBytes: size, RowCount: rowCount, StoredColumns: s.columns(), DefinitionHash: s.hash, FullRefresh: s.full})
		if err != nil {
			return err
		}
		out = fromRow(row)
		return s.m.record(ctx, tx, "extract.generation.promote", row, map[string]any{"size_bytes": size, "row_count": rowCount})
	})
	clear(s.key)
	if err != nil {
		_ = s.m.abandon(ctx, s.Gen.ID)
		return Generation{}, err
	}
	return out, nil
}

// Abort discards the staging generation: it is retired for immediate
// destruction by the next Sweep (or by this call, best effort).
func (s *Staging) Abort(ctx context.Context) error {
	s.done()
	clear(s.key)
	return s.m.abandon(ctx, s.Gen.ID)
}

func (m *Manager) abandon(ctx context.Context, id uuid.UUID) error {
	var row queries.ExtractGeneration
	err := m.inTx(ctx, func(tx pgx.Tx, q *queries.Queries) error {
		r, err := q.AbandonStaging(ctx, queries.AbandonStagingParams{ID: id, Now: m.now()})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		row = r
		return m.record(ctx, tx, "extract.generation.abort", r, nil)
	})
	if err != nil {
		return err
	}
	if row.ID != uuid.Nil {
		return m.destroy(ctx, row)
	}
	return nil
}

// Reader is a read-only view of one generation.
type Reader struct {
	Gen Generation
	// DB has the generation attached read-only as Alias.
	DB   *sql.DB
	done func()
}

// Close releases the DuckDB instance.
func (r *Reader) Close() { r.done() }

// OpenPromoted opens the generation currently serving extractID.
func (m *Manager) OpenPromoted(ctx context.Context, extractID uuid.UUID) (*Reader, error) {
	row, err := m.q.GetPromoted(ctx, extractID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return m.openRow(ctx, row)
}

// Open opens a promoted generation, or a retired one still in its grace
// period, so a query that started against a generation can finish.
func (m *Manager) Open(ctx context.Context, id uuid.UUID) (*Reader, error) {
	row, err := m.q.GetGeneration(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return m.openRow(ctx, row)
}

func (m *Manager) openRow(ctx context.Context, row queries.ExtractGeneration) (*Reader, error) {
	if row.State == "staging" {
		return nil, ErrNotFound // readers never see a half-built file
	}
	if row.State == "destroyed" || (row.Encryption != EncryptionVolume && row.WrappedKey == nil) {
		return nil, ErrGone
	}
	var key []byte
	if row.Encryption != EncryptionVolume {
		var err error
		if key, err = m.keys.Decrypt(ctx, row.WrappedKey, aad(row.ID)); err != nil {
			return nil, fmt.Errorf("unwrap extract key: %w", err)
		}
		defer clear(key)
	}
	db, done, err := m.openInstance(ctx, []attachment{{file: row.FileName, key: key, alias: Alias, readOnly: true}})
	if err != nil {
		return nil, err
	}
	return &Reader{Gen: fromRow(row), DB: db, done: done}, nil
}

// Retire retires the promoted generation of an extract (for example when the
// extract is deleted or purged); it is destroyed after the grace period.
func (m *Manager) Retire(ctx context.Context, extractID uuid.UUID) error {
	return m.inTx(ctx, func(tx pgx.Tx, q *queries.Queries) error {
		now := m.now()
		rows, err := q.RetirePromoted(ctx, queries.RetirePromotedParams{ExtractID: extractID, Now: now, DestroyAfter: now.Add(m.cfg.Grace)})
		if err != nil {
			return err
		}
		for _, r := range rows {
			if err := m.record(ctx, tx, "extract.generation.retire", r, nil); err != nil {
				return err
			}
		}
		return nil
	})
}

// Purge destroys every generation of an extract immediately, without grace:
// keys first, then files. Use it for erasure and for deleting an extract.
func (m *Manager) Purge(ctx context.Context, extractID uuid.UUID) error {
	var rows []queries.ExtractGeneration
	err := m.inTx(ctx, func(_ pgx.Tx, q *queries.Queries) error {
		now := m.now()
		if _, err := q.RetirePromoted(ctx, queries.RetirePromotedParams{ExtractID: extractID, Now: now, DestroyAfter: now}); err != nil {
			return err
		}
		all, err := q.ListGenerations(ctx, extractID)
		if err != nil {
			return err
		}
		rows = all
		return nil
	})
	if err != nil {
		return err
	}
	var errs []error
	for _, r := range rows {
		if r.State == "staging" {
			// A refresh is building it: abandon so it cannot be promoted.
			a, err := m.q.AbandonStaging(ctx, queries.AbandonStagingParams{ID: r.ID, Now: m.now()})
			if err != nil {
				errs = append(errs, err)
				continue
			}
			r = a
		}
		errs = append(errs, m.destroy(ctx, r))
	}
	return errors.Join(errs...)
}

// DestroyRetired destroys the retired generations of an extract now, without
// waiting for the grace period. Use it once a newer generation serves, when
// the old data must go (erasure). Queries still reading a retired generation
// fail.
func (m *Manager) DestroyRetired(ctx context.Context, extractID uuid.UUID) (int, error) {
	rows, err := m.q.RetireRetiredNow(ctx, queries.RetireRetiredNowParams{ExtractID: extractID, Now: m.now()})
	if err != nil {
		return 0, err
	}
	var errs []error
	n := 0
	for _, r := range rows {
		if err := m.destroy(ctx, r); err != nil {
			errs = append(errs, err)
			continue
		}
		n++
	}
	return n, errors.Join(errs...)
}

// Sweep destroys retired generations whose grace period has passed, abandons
// staging generations nobody promoted and removes orphaned files. It returns
// the number of generations destroyed. Run it periodically from a job.
func (m *Manager) Sweep(ctx context.Context) (int, error) {
	now := m.now()
	stale, err := m.q.ListStaleStaging(ctx, now.Add(-m.cfg.StagingTimeout))
	if err != nil {
		return 0, err
	}
	var errs []error
	for _, r := range stale {
		errs = append(errs, m.abandon(ctx, r.ID))
	}
	due, err := m.q.ListDestroyable(ctx, queries.ListDestroyableParams{DestroyAfter: pgtype.Timestamptz{Time: now, Valid: true}, Limit: 200})
	if err != nil {
		return 0, errors.Join(append(errs, err)...)
	}
	n := 0
	for _, r := range due {
		if err := m.destroy(ctx, r); err != nil {
			errs = append(errs, err)
			continue
		}
		n++
	}
	errs = append(errs, m.removeOrphans(ctx))
	return n, errors.Join(errs...)
}

// destroy erases a generation: it deletes the wrapped key first (after that
// the file is unreadable noise), then the files, then marks the row.
func (m *Manager) destroy(ctx context.Context, r queries.ExtractGeneration) error {
	if err := m.q.DestroyKey(ctx, r.ID); err != nil {
		return fmt.Errorf("destroy extract key: %w", err)
	}
	for _, name := range []string{r.FileName, r.FileName + ".wal"} {
		if err := m.root.Remove(name); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("remove extract file: %w", err)
		}
	}
	return m.inTx(ctx, func(tx pgx.Tx, q *queries.Queries) error {
		if err := q.MarkDestroyed(ctx, queries.MarkDestroyedParams{ID: r.ID, DestroyedAt: pgtype.Timestamptz{Time: m.now(), Valid: true}}); err != nil {
			return err
		}
		return m.record(ctx, tx, "extract.generation.destroy", r, nil)
	})
}

// removeOrphans deletes files in the directory that no live generation owns
// (left by a crash between creating a file and recording it).
func (m *Manager) removeOrphans(ctx context.Context) error {
	live, err := m.q.ListLiveFiles(ctx)
	if err != nil {
		return err
	}
	keep := map[string]bool{}
	for _, l := range live {
		keep[l.FileName] = true
		keep[l.FileName+".wal"] = true
	}
	dir, err := m.root.Open(".")
	if err != nil {
		return err
	}
	defer dir.Close()
	entries, err := dir.ReadDir(-1)
	if err != nil {
		return err
	}
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || keep[name] || !strings.Contains(name, ".duckdb") {
			continue
		}
		info, err := e.Info()
		if err != nil || m.now().Sub(info.ModTime()) < m.cfg.StagingTimeout {
			continue // young files may belong to a Begin in progress
		}
		if err := m.root.Remove(name); err != nil && !errors.Is(err, os.ErrNotExist) {
			logging.FromContext(ctx).Warn("remove orphaned extract file", "file", name, "error", err)
		}
	}
	return nil
}

func (m *Manager) mode() string {
	switch m.cfg.Encryption {
	case EncryptionVolume:
		return "volume"
	case EncryptionMbedTLS:
		return "mbedtls"
	default:
		return "native"
	}
}

// newKey creates a data key for a generation and returns it hex encoded (the
// form DuckDB takes) together with its wrapped form. With volume encryption
// there is no key.
func (m *Manager) newKey(ctx context.Context, id uuid.UUID) (key, wrapped []byte, err error) {
	if m.cfg.Encryption == EncryptionVolume {
		return nil, nil, nil
	}
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return nil, nil, fmt.Errorf("generate extract key: %w", err)
	}
	defer clear(raw)
	key = []byte(hex.EncodeToString(raw))
	wrapped, err = m.keys.Encrypt(ctx, key, aad(id))
	if err != nil {
		return nil, nil, fmt.Errorf("wrap extract key: %w", err)
	}
	return key, wrapped, nil
}

// aad binds a wrapped key to its generation so it cannot be moved to another.
func aad(id uuid.UUID) []byte { return []byte("kpivia-extract-key-v1:" + id.String()) }

// secureFile restricts a file DuckDB created to the server process. The
// directory is 0700 as well, so the window before this call is not reachable
// by other users.
func (m *Manager) secureFile(name string) error {
	if err := m.root.Chmod(name, 0o600); err != nil {
		return fmt.Errorf("restrict extract file: %w", err)
	}
	return nil
}

func (m *Manager) fileSize(name string) (int64, error) {
	var total int64
	for _, n := range []string{name, name + ".wal"} {
		fi, err := m.root.Stat(n)
		if errors.Is(err, os.ErrNotExist) && n != name {
			continue
		}
		if err != nil {
			return 0, fmt.Errorf("stat extract file: %w", err)
		}
		total += fi.Size()
	}
	return total, nil
}

func (m *Manager) inTx(ctx context.Context, fn func(pgx.Tx, *queries.Queries) error) error {
	tx, err := m.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := fn(tx, m.q.WithTx(tx)); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// record audits a lifecycle change inside the transaction that makes it.
// Details never contain file names, keys or data.
func (m *Manager) record(ctx context.Context, tx pgx.Tx, action string, r queries.ExtractGeneration, details map[string]any) error {
	if details == nil {
		details = map[string]any{}
	}
	details["extract_id"] = r.ExtractID.String()
	details["encryption"] = r.Encryption
	return m.audit.RecordTx(ctx, tx, audit.Event{
		Actor:   audit.Actor{Type: audit.ActorSystem},
		Action:  action,
		Target:  audit.Target{Type: "extract_generation", ID: r.ID.String()},
		Outcome: audit.Success,
		Details: details,
	})
}

// SetClock replaces the clock; for tests.
func (m *Manager) SetClock(now func() time.Time) { m.now = now }

// Promoted returns the generation currently serving extractID, without
// opening it.
func (m *Manager) Promoted(ctx context.Context, extractID uuid.UUID) (Generation, error) {
	row, err := m.q.GetPromoted(ctx, extractID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Generation{}, ErrNotFound
	}
	if err != nil {
		return Generation{}, err
	}
	return fromRow(row), nil
}

// LastFullRefresh returns when the newest full load of extractID started, or
// false when it never had one.
func (m *Manager) LastFullRefresh(ctx context.Context, extractID uuid.UUID) (time.Time, bool, error) {
	at, err := m.q.LastFullRefresh(ctx, extractID)
	if errors.Is(err, pgx.ErrNoRows) {
		return time.Time{}, false, nil
	}
	if err != nil {
		return time.Time{}, false, err
	}
	return at, true, nil
}
