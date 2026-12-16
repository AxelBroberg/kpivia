// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Package catalog keeps the data source catalogue: the tables, columns and
// keys that schema sync reads from each source, with semantic types and
// personal-data (PII) flags inferred from names and types. Admins can
// override both; overrides survive later syncs.
//
// Syncs run as background jobs (internal/platform/jobs): one when a source
// is created or changed, on request, and daily for every source.
package catalog

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/AxelBroberg/kpivia/internal/audit"
	"github.com/AxelBroberg/kpivia/internal/datasource"
	"github.com/AxelBroberg/kpivia/internal/datasource/catalog/queries"
	"github.com/AxelBroberg/kpivia/internal/datasource/sources"
	"github.com/AxelBroberg/kpivia/internal/platform/jobs"
	"github.com/AxelBroberg/kpivia/internal/platform/logging"
)

// Errors.
var (
	ErrNotFound = errors.New("not found")
	ErrInvalid  = errors.New("invalid catalogue change")
)

// Sources opens stored data sources; *sources.Service implements it.
type Sources interface {
	Open(ctx context.Context, id uuid.UUID) (*datasource.Source, func(), error)
}

// Deps are the service's dependencies.
type Deps struct {
	DB      *pgxpool.Pool
	Sources Sources
	Jobs    *jobs.Client
	Audit   audit.Recorder
	// Actor identifies who requests a sync or changes an override.
	Actor  func(ctx context.Context) audit.Actor
	Logger *slog.Logger
}

// Service reads and maintains the catalogue.
type Service struct{ deps Deps }

// New returns the service.
func New(deps Deps) *Service {
	if deps.Audit == nil {
		deps.Audit = audit.Nop{}
	}
	if deps.Actor == nil {
		deps.Actor = func(context.Context) audit.Actor { return audit.Actor{Type: audit.ActorAnonymous} }
	}
	if deps.Logger == nil {
		deps.Logger = slog.Default()
	}
	return &Service{deps: deps}
}

// UseJobs sets the job client, which is created after Register added the
// workers.
func (s *Service) UseJobs(c *jobs.Client) { s.deps.Jobs = c }

// Sync statuses.
const (
	StatusQueued    = "queued"
	StatusRunning   = "running"
	StatusSucceeded = "succeeded"
	StatusFailed    = "failed"
)

// SyncStatus is the state of a source's most recent sync.
type SyncStatus struct {
	Status      string
	Error       string
	TableCount  int
	RequestedAt time.Time
	StartedAt   *time.Time
	FinishedAt  *time.Time
}

// Catalog is a source's catalogue.
type Catalog struct {
	Sync   *SyncStatus // nil if never synced
	Tables []Table
}

// Table is a catalogued table or view.
type Table struct {
	ID          uuid.UUID
	Schema      string
	Name        string
	Kind        datasource.TableKind
	Comment     string
	RowEstimate int64
	PrimaryKey  []string
	ForeignKeys []datasource.ForeignKey
	SyncedAt    time.Time
	Columns     []Column
}

// Column is a catalogued column. SemanticType and PII are the effective
// values: the admin's override if set, else the inferred one.
type Column struct {
	ID                   uuid.UUID
	DataSourceID         uuid.UUID
	Name                 string
	Position             int
	DatabaseType         string
	Type                 datasource.Type
	Nullable             bool
	Comment              string
	SemanticType         SemanticType
	PII                  bool
	InferredSemanticType SemanticType
	InferredPII          bool
	Overridden           bool
}

// SyncArgs is the job that syncs one source. It carries only the ID.
type SyncArgs struct {
	DataSourceID uuid.UUID `json:"dataSourceId"`
}

// Kind implements river.JobArgs.
func (SyncArgs) Kind() string { return "catalog.sync" }

// InsertOpts collapses duplicate pending syncs of a source and limits
// retries: a source that is down is retried by the daily sync.
func (SyncArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{
		MaxAttempts: 3,
		UniqueOpts: river.UniqueOpts{ByArgs: true, ByState: []rivertype.JobState{
			rivertype.JobStateAvailable, rivertype.JobStatePending, rivertype.JobStateScheduled,
			rivertype.JobStateRetryable, rivertype.JobStateRunning,
		}},
	}
}

// SyncAllArgs is the daily job that queues a sync of every source.
type SyncAllArgs struct{}

// Kind implements river.JobArgs.
func (SyncAllArgs) Kind() string { return "catalog.sync_all" }

// SyncInterval is how often every source is synced.
const SyncInterval = 24 * time.Hour

// syncTimeout bounds one sync job attempt.
const syncTimeout = 15 * time.Minute

// Register adds the sync workers and the daily sync to reg.
func Register(reg *jobs.Registry, s *Service) {
	jobs.Register(reg, &syncWorker{svc: s})
	jobs.Register(reg, &syncAllWorker{svc: s})
	reg.Periodic(SyncInterval, func() river.JobArgs { return SyncAllArgs{} }, false)
}

type syncWorker struct {
	river.WorkerDefaults[SyncArgs]
	svc *Service
}

func (w *syncWorker) Timeout(*river.Job[SyncArgs]) time.Duration { return syncTimeout }

func (w *syncWorker) Work(ctx context.Context, j *river.Job[SyncArgs]) error {
	return w.svc.Sync(ctx, j.Args.DataSourceID)
}

type syncAllWorker struct {
	river.WorkerDefaults[SyncAllArgs]
	svc *Service
}

func (w *syncAllWorker) Work(ctx context.Context, _ *river.Job[SyncAllArgs]) error {
	ids, err := queries.New(w.svc.deps.DB).ListSourceIDs(ctx)
	if err != nil {
		return err
	}
	for _, id := range ids {
		if _, err := w.svc.enqueue(ctx, id); err != nil {
			return err
		}
	}
	return nil
}

// RequestSync queues a sync of the source and records who asked.
func (s *Service) RequestSync(ctx context.Context, id uuid.UUID) (SyncStatus, error) {
	if s.deps.Jobs == nil {
		return SyncStatus{}, errors.New("catalog: background jobs are not configured")
	}
	row, err := s.enqueue(ctx, id)
	if err != nil {
		return SyncStatus{}, err
	}
	s.record(ctx, "datasource.sync.request", id, audit.Success, nil)
	return syncStatus(row), nil
}

func (s *Service) enqueue(ctx context.Context, id uuid.UUID) (queries.CatalogSync, error) {
	var row queries.CatalogSync
	err := pgx.BeginFunc(ctx, s.deps.DB, func(tx pgx.Tx) error {
		var err error
		row, err = queries.New(tx).RequestSync(ctx, id)
		if err != nil {
			return mapDBError(err)
		}
		_, err = s.deps.Jobs.InsertTx(ctx, tx, SyncArgs{DataSourceID: id}, nil)
		return err
	})
	return row, err
}

// Sync reads the source's schema and replaces its catalogue, keeping
// admin overrides. A source deleted in the meantime is skipped.
func (s *Service) Sync(ctx context.Context, id uuid.UUID) error {
	q := queries.New(s.deps.DB)
	if err := q.StartSync(ctx, id); err != nil {
		if errors.Is(mapDBError(err), ErrNotFound) {
			return nil
		}
		return err
	}
	tables, err := s.introspect(ctx, id)
	if err != nil {
		if errors.Is(err, sources.ErrNotFound) {
			return nil
		}
		msg := truncate("schema sync failed: "+err.Error(), 2000)
		if ferr := q.FinishSync(context.WithoutCancel(ctx), queries.FinishSyncParams{
			DataSourceID: id, Status: StatusFailed, Error: msg,
		}); ferr != nil {
			return errors.Join(err, ferr)
		}
		s.record(ctx, "datasource.sync", id, audit.Failure, nil)
		return err
	}
	err = pgx.BeginFunc(ctx, s.deps.DB, func(tx pgx.Tx) error { return s.store(ctx, tx, id, tables) })
	if err != nil {
		return err
	}
	s.record(ctx, "datasource.sync", id, audit.Success, map[string]any{"tables": len(tables)})
	logging.FromContext(ctx).InfoContext(ctx, "schema sync finished", "data_source_id", id.String(), "tables", len(tables))
	return nil
}

func (s *Service) introspect(ctx context.Context, id uuid.UUID) ([]datasource.Table, error) {
	src, release, err := s.deps.Sources.Open(ctx, id)
	if err != nil {
		return nil, err
	}
	defer release()
	sch, err := src.Introspect(ctx, datasource.Scope{})
	if err != nil {
		return nil, err
	}
	return sch.Tables, nil
}

func (s *Service) store(ctx context.Context, tx pgx.Tx, id uuid.UUID, tables []datasource.Table) error {
	q := queries.New(tx)
	now := time.Now().UTC()
	keep := make([]uuid.UUID, 0, len(tables))
	for _, t := range tables {
		fks, err := json.Marshal(foreignKeysJSON(t.ForeignKeys))
		if err != nil {
			return err
		}
		pk := t.PrimaryKey
		if pk == nil {
			pk = []string{}
		}
		tid, err := q.UpsertTable(ctx, queries.UpsertTableParams{
			ID: uuid.Must(uuid.NewV7()), DataSourceID: id, SchemaName: t.Schema, TableName: t.Name,
			Kind: string(t.Kind), Comment: t.Comment, RowEstimate: t.RowEstimate, PrimaryKey: pk,
			ForeignKeys: fks, SyncedAt: now,
		})
		if err != nil {
			return fmt.Errorf("store table %s.%s: %w", t.Schema, t.Name, err)
		}
		keep = append(keep, tid)
		names := make([]string, 0, len(t.Columns))
		for _, c := range t.Columns {
			sem, pii := Classify(t.Name, c.Name, c.Type)
			err := q.UpsertColumn(ctx, queries.UpsertColumnParams{
				ID: uuid.Must(uuid.NewV7()), TableID: tid, Name: c.Name, Position: int32(min(c.Position, 1<<30)), // #nosec G115 -- clamped
				DatabaseType: c.DatabaseType, Type: string(c.Type), Nullable: c.Nullable, Comment: c.Comment,
				SemanticType: string(sem), Pii: pii,
			})
			if err != nil {
				return fmt.Errorf("store column %s.%s.%s: %w", t.Schema, t.Name, c.Name, err)
			}
			names = append(names, c.Name)
		}
		if err := q.DeleteStaleColumns(ctx, queries.DeleteStaleColumnsParams{TableID: tid, Keep: names}); err != nil {
			return err
		}
	}
	if _, err := q.DeleteStaleTables(ctx, queries.DeleteStaleTablesParams{DataSourceID: id, Keep: keep}); err != nil {
		return err
	}
	return q.FinishSync(ctx, queries.FinishSyncParams{
		DataSourceID: id, Status: StatusSucceeded, TableCount: int32(min(len(tables), 1<<30)), // #nosec G115 -- clamped
	})
}

type fkJSON struct {
	Name              string   `json:"name"`
	Columns           []string `json:"columns"`
	ReferencedSchema  string   `json:"referencedSchema"`
	ReferencedTable   string   `json:"referencedTable"`
	ReferencedColumns []string `json:"referencedColumns"`
}

func foreignKeysJSON(fks []datasource.ForeignKey) []fkJSON {
	out := make([]fkJSON, 0, len(fks))
	for _, fk := range fks {
		out = append(out, fkJSON(fk))
	}
	return out
}

// SyncState returns the latest schema sync of a source without loading its
// tables, or nil when it never ran.
func (s *Service) SyncState(ctx context.Context, id uuid.UUID) (*SyncStatus, error) {
	sync, err := queries.New(s.deps.DB).GetSync(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil //nolint:nilnil // no sync yet is not an error
	}
	if err != nil {
		return nil, err
	}
	st := syncStatus(sync)
	return &st, nil
}

// Get returns the source's catalogue.
func (s *Service) Get(ctx context.Context, id uuid.UUID) (Catalog, error) {
	q := queries.New(s.deps.DB)
	var c Catalog
	sync, err := q.GetSync(ctx, id)
	switch {
	case err == nil:
		st := syncStatus(sync)
		c.Sync = &st
	case !errors.Is(err, pgx.ErrNoRows):
		return Catalog{}, err
	}
	tables, err := q.ListTables(ctx, id)
	if err != nil {
		return Catalog{}, err
	}
	cols, err := q.ListColumns(ctx, id)
	if err != nil {
		return Catalog{}, err
	}
	byTable := map[uuid.UUID][]Column{}
	for _, col := range cols {
		byTable[col.TableID] = append(byTable[col.TableID], column(col, id))
	}
	c.Tables = make([]Table, 0, len(tables))
	for _, t := range tables {
		var fks []fkJSON
		if err := json.Unmarshal(t.ForeignKeys, &fks); err != nil {
			return Catalog{}, fmt.Errorf("catalog: foreign keys of %s: %w", t.TableName, err)
		}
		out := Table{
			ID: t.ID, Schema: t.SchemaName, Name: t.TableName, Kind: datasource.TableKind(t.Kind),
			Comment: t.Comment, RowEstimate: t.RowEstimate, PrimaryKey: t.PrimaryKey, SyncedAt: t.SyncedAt,
			Columns: byTable[t.ID],
		}
		for _, fk := range fks {
			out.ForeignKeys = append(out.ForeignKeys, datasource.ForeignKey(fk))
		}
		c.Tables = append(c.Tables, out)
	}
	return c, nil
}

// Override sets or clears (nil) the semantic type and PII flag an admin
// chose for a column.
type Override struct {
	SemanticType *string
	PII          *bool
}

var semanticTypePattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,49}$`)

// SetOverride changes a column's overrides.
func (s *Service) SetOverride(ctx context.Context, columnID uuid.UUID, o Override) (Column, error) {
	if o.SemanticType != nil {
		v := strings.TrimSpace(*o.SemanticType)
		if v != "" && !semanticTypePattern.MatchString(v) {
			return Column{}, fmt.Errorf("%w: semantic type must be lower-case letters, digits and underscores", ErrInvalid)
		}
		o.SemanticType = &v
	}
	var out Column
	err := pgx.BeginFunc(ctx, s.deps.DB, func(tx pgx.Tx) error {
		q := queries.New(tx)
		cur, err := q.GetColumn(ctx, columnID)
		if err != nil {
			return mapDBError(err)
		}
		row, err := q.SetColumnOverride(ctx, queries.SetColumnOverrideParams{
			ID: columnID, SemanticTypeOverride: o.SemanticType, PiiOverride: o.PII,
		})
		if err != nil {
			return err
		}
		out = column(row, cur.DataSourceID)
		details := map[string]any{
			"columnId": columnID.String(), "semanticType": string(out.SemanticType), "pii": out.PII,
			"overridden": out.Overridden,
		}
		return s.recordTx(ctx, tx, "catalog.column.update", cur.DataSourceID, details)
	})
	return out, err
}

func column(c queries.CatalogColumn, dataSourceID uuid.UUID) Column {
	out := Column{
		ID: c.ID, DataSourceID: dataSourceID, Name: c.Name, Position: int(c.Position), DatabaseType: c.DatabaseType,
		Type: datasource.Type(c.Type), Nullable: c.Nullable, Comment: c.Comment,
		SemanticType: SemanticType(c.SemanticType), PII: c.Pii,
		InferredSemanticType: SemanticType(c.SemanticType), InferredPII: c.Pii,
	}
	if c.SemanticTypeOverride != nil {
		out.SemanticType, out.Overridden = SemanticType(*c.SemanticTypeOverride), true
	}
	if c.PiiOverride != nil {
		out.PII, out.Overridden = *c.PiiOverride, true
	}
	return out
}

func syncStatus(r queries.CatalogSync) SyncStatus {
	return SyncStatus{
		Status: r.Status, Error: r.Error, TableCount: int(r.TableCount), RequestedAt: r.RequestedAt,
		StartedAt: r.StartedAt, FinishedAt: r.FinishedAt,
	}
}

func (s *Service) event(ctx context.Context, action string, id uuid.UUID, outcome audit.Outcome, details map[string]any) audit.Event {
	actor := s.deps.Actor(ctx)
	if action == "datasource.sync" {
		// Syncs run in background jobs, on behalf of the system.
		actor = audit.Actor{Type: audit.ActorSystem}
	}
	return audit.Event{
		Actor: actor, Action: action,
		Target: audit.Target{Type: "datasource", ID: id.String()}, Outcome: outcome, Details: details,
	}
}

func (s *Service) record(ctx context.Context, action string, id uuid.UUID, outcome audit.Outcome, details map[string]any) {
	if err := s.deps.Audit.Record(context.WithoutCancel(ctx), s.event(ctx, action, id, outcome, details)); err != nil {
		s.deps.Logger.ErrorContext(ctx, "audit catalogue event", slog.String("action", action), slog.Any("error", err))
	}
}

func (s *Service) recordTx(ctx context.Context, tx pgx.Tx, action string, id uuid.UUID, details map[string]any) error {
	e := s.event(ctx, action, id, audit.Success, details)
	if r, ok := s.deps.Audit.(audit.TxRecorder); ok {
		return r.RecordTx(ctx, tx, e)
	}
	return s.deps.Audit.Record(ctx, e)
}

func mapDBError(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	var pe interface{ SQLState() string }
	if errors.As(err, &pe) && pe.SQLState() == "23503" { // foreign_key_violation: source deleted
		return ErrNotFound
	}
	return err
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return strings.ToValidUTF8(s, "")
	}
	return strings.ToValidUTF8(s[:n], "")
}
