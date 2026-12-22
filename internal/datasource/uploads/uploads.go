// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Package uploads loads CSV, Excel and Parquet files into data sources of
// the uploads kind (see internal/datasource/connectors/uploads for the
// storage layout and how they are queried).
//
// A load stages the file inside the source's directory, then, holding a
// per-source Postgres advisory lock, writes a copy of the live DuckDB file
// with the table created, replaced or appended to, swaps it in, records
// the table and bumps the data source's version. DuckDB infers column
// types. The loading engine only reads from the staging directory: other
// file access, extensions and configuration changes are disabled.
//
// Tables can expire (retention); a daily job drops expired tables.
package uploads

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/AxelBroberg/kpivia/internal/audit"
	"github.com/AxelBroberg/kpivia/internal/datasource"
	conn "github.com/AxelBroberg/kpivia/internal/datasource/connectors/uploads"
	"github.com/AxelBroberg/kpivia/internal/datasource/sources"
	"github.com/AxelBroberg/kpivia/internal/datasource/uploads/queries"
)

// Errors.
var (
	// ErrInvalid wraps validation errors; the message is for the client.
	ErrInvalid = errors.New("invalid upload")
	// ErrNotUploads: the data source is not of the uploads kind.
	ErrNotUploads = errors.New("data source does not accept uploads")
	// ErrExists: mode create, but the table exists.
	ErrExists = errors.New("table already exists")
	// ErrNotFound: the table does not exist.
	ErrNotFound = errors.New("table not found")
	// ErrTooLarge: the file exceeds the size limit.
	ErrTooLarge = errors.New("file too large")
	// ErrUnavailable: this binary has no DuckDB (built without cgo).
	ErrUnavailable = errors.New("uploads need DuckDB, which this build of Kpivia lacks (built without cgo)")
)

// Format is a file format.
type Format string

// Formats.
const (
	FormatCSV     Format = "csv"
	FormatParquet Format = "parquet"
	FormatXLSX    Format = "xlsx"
)

// DetectFormat picks the format from the file name's extension.
func DetectFormat(fileName string) (Format, error) {
	switch strings.ToLower(filepath.Ext(fileName)) {
	case ".csv", ".tsv", ".txt":
		return FormatCSV, nil
	case ".parquet":
		return FormatParquet, nil
	case ".xlsx":
		return FormatXLSX, nil
	}
	return "", fmt.Errorf("%w: unsupported file type; upload .csv, .tsv, .txt, .xlsx or .parquet", ErrInvalid)
}

// Mode says what a load does to an existing table.
type Mode string

// Modes.
const (
	// ModeCreate creates the table; it must not exist.
	ModeCreate Mode = "create"
	// ModeReplace creates the table or replaces its contents and columns.
	ModeReplace Mode = "replace"
	// ModeAppend adds rows to an existing table, matching columns by name.
	ModeAppend Mode = "append"
)

var tableName = regexp.MustCompile(`^[a-z_][a-z0-9_]{0,62}$`)

// MaxRetentionDays bounds LoadInput.RetentionDays.
const MaxRetentionDays = 3650

// Deps are the service's collaborators.
type Deps struct {
	DB      *pgxpool.Pool
	Sources *sources.Service
	// DataDir is the server's data directory (KPIVIA_DATA_DIR).
	DataDir string
	// MaxBytes bounds an uploaded file.
	MaxBytes int64
	// MemoryLimit is DuckDB's memory_limit while loading, such as "1GB".
	MemoryLimit string
	Audit       audit.Recorder
	// Actor identifies the caller for audit events.
	Actor func(context.Context) audit.Actor
	// Changed runs after a source's tables changed (cache invalidation,
	// schema sync). Optional.
	Changed func(ctx context.Context, id uuid.UUID)
	Logger  *slog.Logger
}

// Service loads files. It is safe for concurrent use.
type Service struct {
	deps Deps
	q    *queries.Queries
}

// New returns the service.
func New(deps Deps) *Service {
	if deps.Logger == nil {
		deps.Logger = slog.Default()
	}
	if deps.Audit == nil {
		deps.Audit = audit.Nop{}
	}
	if deps.MaxBytes <= 0 {
		deps.MaxBytes = 1 << 30
	}
	if deps.MemoryLimit == "" {
		deps.MemoryLimit = "1GB"
	}
	return &Service{deps: deps, q: queries.New(deps.DB)}
}

// MaxBytes is the upload size limit.
func (s *Service) MaxBytes() int64 { return s.deps.MaxBytes }

// Staged is an uploaded file waiting in the source's staging directory.
// Remove it when done.
type Staged struct {
	SourceID uuid.UUID
	FileName string
	Format   Format
	Size     int64
	dir      string // the source's directory
	path     string // the staged file, ready for DuckDB (CSV for Excel)
	extra    []string
}

// Remove deletes the staged files.
func (st *Staged) Remove() {
	for _, p := range append([]string{st.path}, st.extra...) {
		if p != "" {
			_ = os.Remove(p)
		}
	}
}

func (st *Staged) stagingDir() string { return filepath.Join(st.dir, conn.StagingDir) }

// sourceDir returns the directory of an uploads data source.
func (s *Service) sourceDir(ctx context.Context, id uuid.UUID) (string, error) {
	src, err := s.deps.Sources.Get(ctx, id)
	if err != nil {
		return "", err
	}
	if src.Kind != conn.Kind {
		return "", ErrNotUploads
	}
	return conn.Dir(s.deps.DataDir, src.Database)
}

// Stage copies an uploaded file into the source's staging directory.
// Excel workbooks are converted to CSV (first sheet).
func (s *Service) Stage(ctx context.Context, id uuid.UUID, fileName string, r io.Reader) (*Staged, error) {
	if !available {
		return nil, ErrUnavailable
	}
	format, err := DetectFormat(fileName)
	if err != nil {
		return nil, err
	}
	dir, err := s.sourceDir(ctx, id)
	if err != nil {
		return nil, err
	}
	staging := filepath.Join(dir, conn.StagingDir)
	if err := os.MkdirAll(staging, 0o700); err != nil {
		return nil, err
	}
	ext := string(format)
	f, err := os.CreateTemp(staging, "upload-*."+ext)
	if err != nil {
		return nil, err
	}
	st := &Staged{SourceID: id, FileName: cleanFileName(fileName), Format: format, dir: dir, path: f.Name()}
	n, err := io.Copy(f, io.LimitReader(r, s.deps.MaxBytes+1))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil && n > s.deps.MaxBytes {
		err = s.tooLarge()
	}
	if err == nil && n == 0 {
		err = fmt.Errorf("%w: the file is empty", ErrInvalid)
	}
	if err != nil {
		st.Remove()
		return nil, err
	}
	st.Size = n
	if format == FormatXLSX {
		csvPath := strings.TrimSuffix(st.path, ".xlsx") + ".csv"
		st.extra = append(st.extra, st.path)
		if err := xlsxToCSV(st.path, csvPath, s.deps.MaxBytes); err != nil {
			_ = os.Remove(csvPath)
			st.Remove()
			return nil, err
		}
		st.path = csvPath
	}
	return st, nil
}

// cleanFileName keeps the base name only, for display.
func cleanFileName(name string) string {
	name = filepath.Base(strings.ReplaceAll(name, `\`, "/"))
	name = strings.ToValidUTF8(name, "")
	if len(name) > 255 {
		name = name[:255]
	}
	return name
}

// Column is an inferred column.
type Column struct {
	Name string
	Type string
}

// Preview is what a staged file would load as.
type Preview struct {
	Format  Format
	Columns []Column
	// Rows are the first rows as text (nil for NULL).
	Rows [][]*string
}

// PreviewRows is the number of rows a preview shows.
const PreviewRows = 20

// Preview infers columns and reads the first rows of a staged file.
func (s *Service) Preview(ctx context.Context, st *Staged) (*Preview, error) {
	return preview(ctx, st, s.deps.MemoryLimit)
}

// LoadInput describes a load.
type LoadInput struct {
	Table string
	Mode  Mode
	// RetentionDays drops the table this many days after the load; 0 keeps
	// it.
	RetentionDays int
}

// Table is an uploaded table.
type Table struct {
	SourceID  uuid.UUID
	Name      string
	FileName  string
	Format    Format
	Rows      int64
	CreatedBy string
	CreatedAt time.Time
	UpdatedAt time.Time
	ExpiresAt *time.Time
}

func (in LoadInput) validate() error {
	switch {
	case !tableName.MatchString(in.Table):
		return fmt.Errorf("%w: table names use lowercase letters, digits and underscores, start with a letter or underscore and have at most 63 characters", ErrInvalid)
	case in.Mode != ModeCreate && in.Mode != ModeReplace && in.Mode != ModeAppend:
		return fmt.Errorf("%w: mode must be create, replace or append", ErrInvalid)
	case in.RetentionDays < 0 || in.RetentionDays > MaxRetentionDays:
		return fmt.Errorf("%w: retentionDays must be between 0 and %d", ErrInvalid, MaxRetentionDays)
	}
	return nil
}

// Load writes a staged file into a table.
func (s *Service) Load(ctx context.Context, st *Staged, in LoadInput) (Table, error) {
	if err := in.validate(); err != nil {
		return Table{}, err
	}
	var rows int64
	var t Table
	err := s.change(ctx, st.SourceID, "upload.load", map[string]any{
		"table": in.Table, "mode": string(in.Mode), "format": string(st.Format), "bytes": st.Size,
	}, func(path string) error {
		n, err := load(ctx, path, st, in, s.deps.MemoryLimit)
		rows = n
		return err
	}, func(tx pgx.Tx) error {
		var expires *time.Time
		if in.RetentionDays > 0 {
			e := time.Now().Add(time.Duration(in.RetentionDays) * 24 * time.Hour).UTC()
			expires = &e
		}
		row, err := queries.New(tx).UpsertTable(ctx, queries.UpsertTableParams{
			DataSourceID: st.SourceID, TableName: in.Table, FileName: st.FileName, Format: string(st.Format),
			RowCount: rows, CreatedBy: actorKey(s.actor(ctx)), ExpiresAt: expires,
		})
		t = tableOf(row)
		return err
	})
	return t, err
}

// Drop deletes a table.
func (s *Service) Drop(ctx context.Context, id uuid.UUID, table string) error {
	if !tableName.MatchString(table) {
		return ErrNotFound
	}
	return s.change(ctx, id, "upload.drop", map[string]any{"table": table}, func(path string) error {
		return drop(ctx, path, table, s.deps.MemoryLimit)
	}, func(tx pgx.Tx) error {
		_, err := queries.New(tx).DeleteTable(ctx, queries.DeleteTableParams{DataSourceID: id, TableName: table})
		return err
	})
}

// List returns a source's uploaded tables.
func (s *Service) List(ctx context.Context, id uuid.UUID) ([]Table, error) {
	if _, err := s.sourceDir(ctx, id); err != nil {
		return nil, err
	}
	rows, err := s.q.ListTables(ctx, id)
	if err != nil {
		return nil, err
	}
	out := make([]Table, len(rows))
	for i, r := range rows {
		out[i] = tableOf(r)
	}
	return out, nil
}

// Expire drops every table past its retention and returns how many.
func (s *Service) Expire(ctx context.Context) (int, error) {
	ctx = context.WithValue(ctx, systemKey{}, true) // retention acts as the system
	rows, err := s.q.ListExpired(ctx)
	if err != nil {
		return 0, err
	}
	var n int
	var errs []error
	for _, r := range rows {
		err := s.Drop(ctx, r.DataSourceID, r.TableName)
		switch {
		case err == nil, errors.Is(err, ErrNotFound):
			n++
		case errors.Is(err, sources.ErrNotFound):
		default:
			errs = append(errs, err)
		}
	}
	errs = append(errs, s.expirePending(ctx))
	return n, errors.Join(errs...)
}

func tableOf(r queries.UploadTable) Table {
	return Table{
		SourceID: r.DataSourceID, Name: r.TableName, FileName: r.FileName, Format: Format(r.Format),
		Rows: r.RowCount, CreatedBy: r.CreatedBy, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt, ExpiresAt: r.ExpiresAt,
	}
}

type systemKey struct{}

func (s *Service) actor(ctx context.Context) audit.Actor {
	if ctx.Value(systemKey{}) != nil || s.deps.Actor == nil {
		return audit.Actor{Type: audit.ActorSystem}
	}
	return s.deps.Actor(ctx)
}

func actorKey(a audit.Actor) string {
	if a.ID != "" {
		return a.ID
	}
	return string(a.Type)
}

// change runs one locked write to a source: write receives the path of a
// new database file (a copy of the live one,
// if any) to modify; record updates the metadata in the same transaction
// that bumps the source's version. The new file goes live before commit.
func (s *Service) change(ctx context.Context, id uuid.UUID, action string, details map[string]any,
	write func(path string) error, record func(pgx.Tx) error,
) (err error) {
	if !available {
		return ErrUnavailable
	}
	dir, err := s.sourceDir(ctx, id)
	if err != nil {
		return err
	}
	defer func() {
		outcome := audit.Success
		if err != nil {
			outcome = audit.Failure
		}
		if aerr := s.deps.Audit.Record(context.WithoutCancel(ctx), audit.Event{
			Actor: s.actor(ctx), Action: action, Target: audit.Target{Type: "datasource", ID: id.String()},
			Outcome: outcome, Details: details,
		}); aerr != nil && err == nil {
			err = aerr
		}
	}()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tx, err := s.deps.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	if err := queries.New(tx).LockSource(ctx, id.String()); err != nil {
		return err
	}
	cur, err := conn.Current(dir)
	if err != nil {
		return err
	}
	name, err := newDataFile()
	if err != nil {
		return err
	}
	path := filepath.Join(dir, name)
	if cur != "" {
		if err := copyFile(filepath.Join(dir, cur), path); err != nil {
			_ = os.Remove(path)
			return err
		}
	}
	if err := write(path); err != nil {
		_ = os.Remove(path)
		_ = os.Remove(path + ".wal")
		return err
	}
	if err := record(tx); err != nil {
		_ = os.Remove(path)
		return err
	}
	if err := s.deps.Sources.Touch(ctx, tx, id); err != nil {
		_ = os.Remove(path)
		return err
	}
	if err := setCurrent(dir, name); err != nil {
		_ = os.Remove(path)
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	removeStale(dir, name)
	if s.deps.Changed != nil {
		s.deps.Changed(context.WithoutCancel(ctx), id)
	}
	return nil
}

func newDataFile() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return "data-" + hex.EncodeToString(b[:]) + ".duckdb", nil
}

func copyFile(from, to string) error {
	in, err := os.Open(from) // #nosec G304 -- inside the source's directory, name checked by conn.Current
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	out, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600) // #nosec G304 -- generated name
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	if err := out.Sync(); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}

// setCurrent points CURRENT at name atomically.
func setCurrent(dir, name string) error {
	tmp, err := os.CreateTemp(dir, ".current-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	if _, err := tmp.WriteString(name + "\n"); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), filepath.Join(dir, conn.CurrentName))
}

// removeStale deletes database files other than the live one. Readers that
// still have an old file open keep reading it until they reopen.
func removeStale(dir, live string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		n := e.Name()
		base := strings.TrimSuffix(n, ".wal")
		if base != live && conn.IsDataFile(base) {
			_ = os.Remove(filepath.Join(dir, n))
		}
	}
}

// quote returns a SQL string literal.
func quote(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

// ident returns a quoted identifier; names are validated already.
func ident(s string) string {
	// Rebuild the name from a fixed alphabet so that nothing but known
	// characters can reach the SQL text; identifiers cannot be bound as
	// parameters. Names outside the alphabet were refused earlier.
	const alphabet = "_0123456789abcdefghijklmnopqrstuvwxyz"
	var b strings.Builder
	b.WriteByte('"')
	for i := 0; i < len(s); i++ {
		if j := strings.IndexByte(alphabet, s[i]); j >= 0 {
			b.WriteByte(alphabet[j])
		}
	}
	b.WriteByte('"')
	return b.String()
}

// reader returns the table function reading a staged file.
func reader(st *Staged) string {
	if st.Format == FormatParquet {
		return "read_parquet(" + quote(st.path) + ")"
	}
	return "read_csv(" + quote(st.path) + ", sample_size = 20480)"
}

// commaReader reads a CSV file whose decimals use a comma.
func commaReader(st *Staged) string {
	return "read_csv(" + quote(st.path) + ", sample_size = 20480, decimal_separator = ',')"
}

// IsUploads reports whether kind is the uploads connector.
func IsUploads(kind datasource.Kind) bool { return kind == conn.Kind }

// DefaultFolder returns a fresh folder name for a new uploads source that
// names none, so that two sources never share their files.
func DefaultFolder() string { return "uploads/" + uuid.Must(uuid.NewV7()).String() }
