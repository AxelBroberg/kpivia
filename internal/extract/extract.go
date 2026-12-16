// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package extract

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/AxelBroberg/kpivia/internal/audit"
	"github.com/AxelBroberg/kpivia/internal/authz"
	"github.com/AxelBroberg/kpivia/internal/extract/queries"
	"github.com/AxelBroberg/kpivia/internal/schedule"
)

// Errors returned by the service.
var (
	ErrNotFound = errors.New("extract not found")
	ErrConflict = errors.New("extract conflict")
	ErrInvalid  = errors.New("invalid extract")
)

// DataSourceResource is the authz resource type of data sources.
const DataSourceResource = "datasource"

// Limits.
const (
	MaxNameLen    = 200
	MaxColumns    = 500
	MaxFilterLen  = 4000
	MinStaleness  = time.Minute
	MaxStaleness  = 365 * 24 * time.Hour
	maxKeyColumns = 20
)

// Source kinds, strategies, statuses and modes.
const (
	SourceTable = "table"
	SourceModel = "model"

	StrategyFull   = "full"
	StrategyAppend = "append"
	StrategyUpsert = "upsert"

	StatusIdle       = "idle"
	StatusQueued     = "queued"
	StatusRefreshing = "refreshing"
	StatusFailed     = "failed"

	ModeLive    = "live"
	ModeExtract = "extract"
	ModeAuto    = "auto"

	ScopeDataSource = "data_source"
	ScopeModel      = "model"
)

var identRE = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_$ .-]{0,199}$`)
var hhmmRE = regexp.MustCompile(`^([01][0-9]|2[0-3]):[0-5][0-9]$`)

// StrategyConfig holds the settings of incremental strategies (issue #136).
type StrategyConfig struct {
	// WatermarkColumn is a monotonic column (an id or a modification time).
	WatermarkColumn string `json:"watermarkColumn,omitempty"`
	// KeyColumns identify a row for upserts.
	KeyColumns []string `json:"keyColumns,omitempty"`
	// LookbackSeconds re-reads rows newer than the watermark minus this much,
	// to catch late-arriving updates.
	LookbackSeconds int `json:"lookbackSeconds,omitempty"`
	// FullRefreshEverySeconds forces a full refresh periodically, which is
	// what makes deletes at the source disappear. 0 means never.
	FullRefreshEverySeconds int `json:"fullRefreshEverySeconds,omitempty"`
}

// Input is a definition as the caller specifies it.
type Input struct {
	Name         string
	DataSourceID uuid.UUID
	SourceKind   string
	SourceSchema string
	SourceTable  string
	ModelID      *uuid.UUID
	Columns      []string
	Filter       string
	Strategy     string
	StrategyCfg  StrategyConfig
	Cron         string
	Timezone     string
	WindowStart  string
	WindowEnd    string
	MaxStaleness time.Duration
	MaxRows      int64
	MaxBytes     int64
	IdleDays     int
	Enabled      bool
	// Version is the version the caller edited (updates only).
	Version int
}

// Serving describes the generation currently serving an extract.
type Serving struct {
	GenerationID uuid.UUID
	SizeBytes    int64
	RowCount     int64
	RefreshedAt  time.Time
}

// Extract is a stored definition with its operational state.
type Extract struct {
	ID           uuid.UUID
	Input        Input
	Version      int
	Status       string
	LastError    string
	StoredBytes  int64
	Serving      *Serving
	LastRefresh  *time.Time
	NextRefresh  *time.Time
	RequestedAt  *time.Time
	LastUsedAt   *time.Time
	CreatedAt    time.Time
	UpdatedAt    time.Time
	DataSourceID uuid.UUID
	// ProgressRows is the rows loaded so far by a running refresh.
	ProgressRows        int64
	ConsecutiveFailures int
	RefreshStartedAt    *time.Time
	CancelRequested     bool
}

// GenerationInfo describes one generation for the management UI.
type GenerationInfo struct {
	ID         uuid.UUID
	State      string
	SizeBytes  int64
	RowCount   int64
	CreatedAt  time.Time
	PromotedAt *time.Time
	RetiredAt  *time.Time
}

// Purger destroys the generations of an extract (internal/extract/store).
type Purger interface {
	Purge(ctx context.Context, extractID uuid.UUID) error
}

// Deps are the service's dependencies.
type Deps struct {
	DB      *pgxpool.Pool
	Checker authz.Checker
	Subject authz.SubjectFunc
	Audit   audit.Recorder
	// Purger destroys generations when an extract is deleted; nil when
	// extracts are not enabled (there are then no generations).
	Purger Purger
	// Enabled reports whether extract storage is configured on this server.
	Enabled bool
	// Encryption is the configured mode (KPIVIA_EXTRACTS_ENCRYPTION).
	Encryption string
	// Usage returns bytes in use and the global quota; nil when disabled.
	Usage func(ctx context.Context) (used, quota int64, err error)
	Now   func() time.Time
}

// Service manages extract definitions.
type Service struct {
	deps Deps
	q    *queries.Queries
	jobs Enqueuer
}

// UseJobs sets the job client, created after the workers were registered.
func (s *Service) UseJobs(j Enqueuer) { s.jobs = j }

// New returns a Service.
func New(d Deps) *Service {
	if d.Now == nil {
		d.Now = time.Now
	}
	return &Service{deps: d, q: queries.New(d.DB)}
}

// Settings describes the server's extract capabilities.
type Settings struct {
	Enabled    bool
	Encryption string
	QuotaBytes int64
	UsedBytes  int64
}

// Settings returns whether extracts are available and how much quota is used.
func (s *Service) Settings(ctx context.Context) (Settings, error) {
	st := Settings{Enabled: s.deps.Enabled, Encryption: s.deps.Encryption}
	if st.Encryption == "" {
		st.Encryption = "required"
	}
	if s.deps.Enabled && s.deps.Usage != nil {
		used, quota, err := s.deps.Usage(ctx)
		if err != nil {
			return Settings{}, err
		}
		st.UsedBytes, st.QuotaBytes = used, quota
	}
	return st, nil
}

// StorageEnabled reports whether extract storage is configured.
func (s *Service) StorageEnabled() bool { return s.deps.Enabled }

func (s *Service) actor(ctx context.Context) (audit.Actor, *uuid.UUID) {
	if s.deps.Subject != nil {
		if sub, ok := s.deps.Subject(ctx); ok {
			id := sub.UserID
			return audit.Actor{Type: audit.ActorUser, ID: id.String()}, &id
		}
	}
	return audit.Actor{Type: audit.ActorAnonymous}, nil
}

func (s *Service) record(ctx context.Context, tx pgx.Tx, action string, id uuid.UUID, details map[string]any) error {
	actor, _ := s.actor(ctx)
	e := audit.Event{Actor: actor, Action: action, Target: audit.Target{Type: "extract", ID: id.String()}, Outcome: audit.Success, Details: details}
	if r, ok := s.deps.Audit.(audit.TxRecorder); ok && tx != nil {
		return r.RecordTx(ctx, tx, e)
	}
	return s.deps.Audit.Record(ctx, e)
}

func (s *Service) inTx(ctx context.Context, fn func(pgx.Tx, *queries.Queries) error) error {
	tx, err := s.deps.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := fn(tx, s.q.WithTx(tx)); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func ts(t *time.Time) pgtype.Timestamptz {
	if t == nil {
		return pgtype.Timestamptz{}
	}
	return pgtype.Timestamptz{Time: *t, Valid: true}
}

func ptrTime(t pgtype.Timestamptz) *time.Time {
	if !t.Valid {
		return nil
	}
	v := t.Time.UTC()
	return &v
}

func fromRow(r queries.ExtractDefinition) Extract {
	var cfg StrategyConfig
	_ = json.Unmarshal(r.StrategyConfig, &cfg)
	return Extract{
		ID: r.ID, DataSourceID: r.DataSourceID, Version: int(r.Version), Status: r.Status, LastError: r.LastError,
		LastRefresh: ptrTime(r.LastRefreshAt), NextRefresh: ptrTime(r.NextRefreshAt), RequestedAt: ptrTime(r.RefreshRequestedAt),
		LastUsedAt: ptrTime(r.LastUsedAt), CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
		ProgressRows: r.ProgressRows, ConsecutiveFailures: int(r.ConsecutiveFailures), RefreshStartedAt: ptrTime(r.RefreshStartedAt), CancelRequested: r.CancelRequested,
		Input: Input{
			Name: r.Name, DataSourceID: r.DataSourceID, SourceKind: r.SourceKind, SourceSchema: r.SourceSchema, SourceTable: r.SourceTable,
			ModelID: r.ModelID, Columns: r.Columns, Filter: r.Filter, Strategy: r.Strategy, StrategyCfg: cfg, Cron: r.Cron, Timezone: r.Timezone,
			WindowStart: r.WindowStart, WindowEnd: r.WindowEnd, MaxStaleness: time.Duration(r.MaxStalenessSeconds) * time.Second,
			MaxRows: r.MaxRows, MaxBytes: r.MaxBytes, IdleDays: int(r.IdleRetentionDays), Enabled: r.Enabled, Version: int(r.Version),
		},
	}
}

func invalid(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalid, fmt.Sprintf(format, args...))
}

// validate normalises in and returns the first refresh time.
func (s *Service) validate(ctx context.Context, in *Input) (*time.Time, error) {
	in.Name = strings.TrimSpace(in.Name)
	if n := len([]rune(in.Name)); n < 1 || n > MaxNameLen {
		return nil, invalid("name must have 1 to %d characters", MaxNameLen)
	}
	switch in.SourceKind {
	case SourceTable:
		in.ModelID = nil
		in.SourceTable = strings.TrimSpace(in.SourceTable)
		in.SourceSchema = strings.TrimSpace(in.SourceSchema)
		if !identRE.MatchString(in.SourceTable) || (in.SourceSchema != "" && !identRE.MatchString(in.SourceSchema)) {
			return nil, invalid("table and schema must be plain names")
		}
	case SourceModel:
		if in.ModelID == nil {
			return nil, invalid("a model extract needs modelId")
		}
		in.SourceSchema, in.SourceTable = "", ""
		name, err := s.q.ModelDataSource(ctx, *in.ModelID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, invalid("the model does not exist")
		}
		if err != nil {
			return nil, err
		}
		id, err := s.q.DataSourceIDByName(ctx, name)
		if err != nil {
			return nil, invalid("the model's data source does not exist")
		}
		in.DataSourceID = id // a model extract always reads the model's own source
	default:
		return nil, invalid("source kind must be table or model")
	}
	ok, err := s.q.DataSourceExists(ctx, in.DataSourceID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, invalid("the data source does not exist")
	}
	if len(in.Columns) > MaxColumns {
		return nil, invalid("at most %d columns", MaxColumns)
	}
	for _, c := range in.Columns {
		if !identRE.MatchString(c) {
			return nil, invalid("column %q is not a plain name", c)
		}
	}
	if in.Columns == nil {
		in.Columns = []string{}
	}
	if len(in.Filter) > MaxFilterLen {
		return nil, invalid("filter is longer than %d characters", MaxFilterLen)
	}
	if in.Filter != "" && in.SourceKind != SourceTable {
		return nil, invalid("a filter applies to table extracts; filter a model through its own definition")
	}
	cfg := &in.StrategyCfg
	switch in.Strategy {
	case StrategyFull:
		in.StrategyCfg = StrategyConfig{}
	case StrategyAppend, StrategyUpsert:
		if in.SourceKind != SourceTable {
			return nil, invalid("incremental refresh needs a table extract")
		}
		if !identRE.MatchString(cfg.WatermarkColumn) {
			return nil, invalid("incremental refresh needs a watermark column")
		}
		if in.Strategy == StrategyUpsert {
			if len(cfg.KeyColumns) == 0 || len(cfg.KeyColumns) > maxKeyColumns {
				return nil, invalid("upsert needs 1 to %d key columns", maxKeyColumns)
			}
			for _, k := range cfg.KeyColumns {
				if !identRE.MatchString(k) {
					return nil, invalid("key column %q is not a plain name", k)
				}
			}
		} else {
			cfg.KeyColumns, cfg.LookbackSeconds = nil, 0
		}
		if cfg.LookbackSeconds < 0 || cfg.LookbackSeconds > 365*86400 || cfg.FullRefreshEverySeconds < 0 || cfg.FullRefreshEverySeconds > 365*86400 {
			return nil, invalid("lookback and full refresh interval must be between 0 and a year")
		}
	default:
		return nil, invalid("strategy must be full, append or upsert")
	}
	if (in.WindowStart == "") != (in.WindowEnd == "") || (in.WindowStart != "" && (!hhmmRE.MatchString(in.WindowStart) || !hhmmRE.MatchString(in.WindowEnd))) {
		return nil, invalid("the maintenance window needs a start and an end as HH:MM")
	}
	if in.MaxStaleness < MinStaleness || in.MaxStaleness > MaxStaleness {
		return nil, invalid("maximum staleness must be between 1 minute and 365 days")
	}
	if in.MaxRows < 0 || in.MaxBytes < 0 || in.IdleDays < 0 || in.IdleDays > 3650 {
		return nil, invalid("limits must not be negative; idle retention is at most 3650 days")
	}
	next, err := schedule.Next(in.Cron, in.Timezone, s.deps.Now())
	if err != nil {
		return nil, invalid("%s", strings.TrimPrefix(err.Error(), "invalid subscription: "))
	}
	if !in.Enabled {
		return nil, nil
	}
	return &next, nil
}

func (s *Service) requireManage(ctx context.Context, dataSource uuid.UUID) error {
	if err := s.deps.Checker.Require(ctx, authz.ExtractsManage); err != nil {
		return err
	}
	return s.deps.Checker.RequireResource(ctx, authz.LevelManage, authz.Resource{Type: DataSourceResource, ID: dataSource})
}

func (s *Service) requireRead(ctx context.Context, dataSource uuid.UUID) error {
	if err := s.deps.Checker.Require(ctx, authz.ExtractsRead); err != nil {
		return err
	}
	return s.deps.Checker.RequireResource(ctx, authz.LevelView, authz.Resource{Type: DataSourceResource, ID: dataSource})
}

func versionSnapshot(r queries.ExtractDefinition) json.RawMessage {
	b, _ := json.Marshal(map[string]any{
		"name": r.Name, "dataSourceId": r.DataSourceID, "sourceKind": r.SourceKind, "sourceSchema": r.SourceSchema,
		"sourceTable": r.SourceTable, "modelId": r.ModelID, "columns": r.Columns, "filter": r.Filter,
		"strategy": r.Strategy, "strategyConfig": r.StrategyConfig, "cron": r.Cron, "timezone": r.Timezone,
		"windowStart": r.WindowStart, "windowEnd": r.WindowEnd, "maxStalenessSeconds": r.MaxStalenessSeconds,
		"maxRows": r.MaxRows, "maxBytes": r.MaxBytes, "idleRetentionDays": r.IdleRetentionDays, "enabled": r.Enabled,
	})
	return b
}

func (s *Service) newID() (uuid.UUID, error) { return uuid.NewV7() }

// Create stores a new extract definition.
func (s *Service) Create(ctx context.Context, in Input) (Extract, error) {
	next, err := s.validate(ctx, &in)
	if err != nil {
		return Extract{}, err
	}
	if err := s.requireManage(ctx, in.DataSourceID); err != nil {
		return Extract{}, err
	}
	id, err := s.newID()
	if err != nil {
		return Extract{}, err
	}
	cfg, _ := json.Marshal(in.StrategyCfg)
	_, by := s.actor(ctx)
	var row queries.ExtractDefinition
	err = s.inTx(ctx, func(tx pgx.Tx, q *queries.Queries) error {
		var err error
		row, err = q.InsertDefinition(ctx, queries.InsertDefinitionParams{
			ID: id, Name: in.Name, DataSourceID: in.DataSourceID, SourceKind: in.SourceKind, SourceSchema: in.SourceSchema,
			SourceTable: in.SourceTable, ModelID: in.ModelID, Columns: in.Columns, Filter: in.Filter, Strategy: in.Strategy,
			StrategyConfig: cfg, Cron: in.Cron, Timezone: in.Timezone, WindowStart: in.WindowStart, WindowEnd: in.WindowEnd,
			MaxStalenessSeconds: int32(in.MaxStaleness / time.Second), MaxRows: in.MaxRows, MaxBytes: in.MaxBytes, // #nosec G115 -- validated range
			IdleRetentionDays: int32(in.IdleDays), Enabled: in.Enabled, NextRefreshAt: ts(next), CreatedBy: by, // #nosec G115 -- validated range
		})
		if err != nil {
			return err
		}
		if err := q.InsertDefinitionVersion(ctx, queries.InsertDefinitionVersionParams{ExtractID: id, Version: row.Version, Definition: versionSnapshot(row), ChangedBy: by}); err != nil {
			return err
		}
		return s.record(ctx, tx, "extract.create", id, map[string]any{"data_source_id": in.DataSourceID.String(), "source_kind": in.SourceKind, "strategy": in.Strategy})
	})
	if err != nil {
		return Extract{}, mapDB(err)
	}
	return s.hydrate(ctx, row)
}

// Update replaces a definition; Input.Version must be the version edited.
func (s *Service) Update(ctx context.Context, id uuid.UUID, in Input) (Extract, error) {
	cur, err := s.q.GetDefinition(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Extract{}, ErrNotFound
	}
	if err != nil {
		return Extract{}, err
	}
	if err := s.requireManage(ctx, cur.DataSourceID); err != nil {
		return Extract{}, err
	}
	next, err := s.validate(ctx, &in)
	if err != nil {
		return Extract{}, err
	}
	if in.DataSourceID != cur.DataSourceID {
		// Moving an extract to another source also needs manage rights there.
		if err := s.requireManage(ctx, in.DataSourceID); err != nil {
			return Extract{}, err
		}
	}
	cfg, _ := json.Marshal(in.StrategyCfg)
	_, by := s.actor(ctx)
	var row queries.ExtractDefinition
	err = s.inTx(ctx, func(tx pgx.Tx, q *queries.Queries) error {
		locked, err := q.GetDefinitionForUpdate(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if int(locked.Version) != in.Version {
			return fmt.Errorf("%w: the extract changed (version %d); reload and try again", ErrConflict, locked.Version)
		}
		row, err = q.UpdateDefinition(ctx, queries.UpdateDefinitionParams{
			ID: id, Name: in.Name, SourceKind: in.SourceKind, SourceSchema: in.SourceSchema, SourceTable: in.SourceTable, ModelID: in.ModelID,
			Columns: in.Columns, Filter: in.Filter, Strategy: in.Strategy, StrategyConfig: cfg, Cron: in.Cron, Timezone: in.Timezone,
			WindowStart: in.WindowStart, WindowEnd: in.WindowEnd, MaxStalenessSeconds: int32(in.MaxStaleness / time.Second), // #nosec G115 -- validated range
			MaxRows: in.MaxRows, MaxBytes: in.MaxBytes, IdleRetentionDays: int32(in.IdleDays), Enabled: in.Enabled, NextRefreshAt: ts(next), // #nosec G115 -- validated range
		})
		if err != nil {
			return err
		}
		if err := q.InsertDefinitionVersion(ctx, queries.InsertDefinitionVersionParams{ExtractID: id, Version: row.Version, Definition: versionSnapshot(row), ChangedBy: by}); err != nil {
			return err
		}
		return s.record(ctx, tx, "extract.update", id, map[string]any{"version": row.Version})
	})
	if err != nil {
		return Extract{}, mapDB(err)
	}
	return s.hydrate(ctx, row)
}

// SetEnabled pauses or resumes scheduled refreshes.
func (s *Service) SetEnabled(ctx context.Context, id uuid.UUID, enabled bool) (Extract, error) {
	cur, err := s.q.GetDefinition(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Extract{}, ErrNotFound
	}
	if err != nil {
		return Extract{}, err
	}
	if err := s.requireManage(ctx, cur.DataSourceID); err != nil {
		return Extract{}, err
	}
	var next *time.Time
	if enabled {
		n, err := schedule.Next(cur.Cron, cur.Timezone, s.deps.Now())
		if err != nil {
			return Extract{}, invalid("%s", err)
		}
		next = &n
	}
	_, by := s.actor(ctx)
	var row queries.ExtractDefinition
	err = s.inTx(ctx, func(tx pgx.Tx, q *queries.Queries) error {
		var err error
		if row, err = q.SetEnabled(ctx, queries.SetEnabledParams{ID: id, Enabled: enabled, NextRefreshAt: ts(next)}); err != nil {
			return err
		}
		if err := q.InsertDefinitionVersion(ctx, queries.InsertDefinitionVersionParams{ExtractID: id, Version: row.Version, Definition: versionSnapshot(row), ChangedBy: by}); err != nil {
			return err
		}
		action := "extract.pause"
		if enabled {
			action = "extract.resume"
		}
		return s.record(ctx, tx, action, id, nil)
	})
	if err != nil {
		return Extract{}, mapDB(err)
	}
	return s.hydrate(ctx, row)
}

// RequestRefresh queues an immediate refresh for the pipeline to pick up. It
// returns ErrConflict when one is already queued or running.
func (s *Service) RequestRefresh(ctx context.Context, id uuid.UUID) (Extract, error) {
	cur, err := s.q.GetDefinition(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Extract{}, ErrNotFound
	}
	if err != nil {
		return Extract{}, err
	}
	if err := s.requireManage(ctx, cur.DataSourceID); err != nil {
		return Extract{}, err
	}
	if !s.deps.Enabled {
		return Extract{}, invalid("extract storage is not configured (KPIVIA_EXTRACTS_DIR)")
	}
	var row queries.ExtractDefinition
	err = s.inTx(ctx, func(tx pgx.Tx, q *queries.Queries) error {
		var err error
		if row, err = q.RequestRefresh(ctx, id); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return fmt.Errorf("%w: a refresh is already queued or running", ErrConflict)
			}
			return err
		}
		if s.jobs != nil {
			if _, err := s.jobs.InsertTx(ctx, tx, RefreshArgs{ExtractID: id}, nil); err != nil {
				return err
			}
		}
		return s.record(ctx, tx, "extract.refresh.request", id, nil)
	})
	if err != nil {
		return Extract{}, mapDB(err)
	}
	return s.hydrate(ctx, row)
}

// CancelRefresh asks a running refresh to stop. The refresh notices within a
// few seconds, discards its staging generation and leaves the serving one.
func (s *Service) CancelRefresh(ctx context.Context, id uuid.UUID) (Extract, error) {
	cur, err := s.q.GetDefinition(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Extract{}, ErrNotFound
	}
	if err != nil {
		return Extract{}, err
	}
	if err := s.requireManage(ctx, cur.DataSourceID); err != nil {
		return Extract{}, err
	}
	var row queries.ExtractDefinition
	err = s.inTx(ctx, func(tx pgx.Tx, q *queries.Queries) error {
		var err error
		if row, err = q.RequestCancel(ctx, id); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return fmt.Errorf("%w: no refresh is running", ErrConflict)
			}
			return err
		}
		return s.record(ctx, tx, "extract.refresh.cancel.request", id, nil)
	})
	if err != nil {
		return Extract{}, mapDB(err)
	}
	return s.hydrate(ctx, row)
}

// Delete removes an extract and destroys its generations (keys first).
func (s *Service) Delete(ctx context.Context, id uuid.UUID) error {
	cur, err := s.q.GetDefinition(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if err := s.requireManage(ctx, cur.DataSourceID); err != nil {
		return err
	}
	if s.deps.Purger != nil {
		if err := s.deps.Purger.Purge(ctx, id); err != nil {
			return fmt.Errorf("destroy extract generations: %w", err)
		}
	}
	return s.inTx(ctx, func(tx pgx.Tx, q *queries.Queries) error {
		n, err := q.DeleteDefinition(ctx, id)
		if err != nil {
			return err
		}
		if n == 0 {
			return ErrNotFound
		}
		return s.record(ctx, tx, "extract.delete", id, map[string]any{"data_source_id": cur.DataSourceID.String()})
	})
}

// Get returns one extract the caller may read.
func (s *Service) Get(ctx context.Context, id uuid.UUID) (Extract, error) {
	row, err := s.q.GetDefinition(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Extract{}, ErrNotFound
	}
	if err != nil {
		return Extract{}, err
	}
	if err := s.requireRead(ctx, row.DataSourceID); err != nil {
		if errors.Is(err, authz.ErrDenied) {
			return Extract{}, ErrNotFound // do not reveal extracts of sources the caller cannot see
		}
		return Extract{}, err
	}
	return s.hydrate(ctx, row)
}

// List returns the extracts on data sources the caller may view,
// optionally only those of dataSourceID.
func (s *Service) List(ctx context.Context, dataSourceID *uuid.UUID) ([]Extract, error) {
	if err := s.deps.Checker.Require(ctx, authz.ExtractsRead); err != nil {
		return nil, err
	}
	rows, err := s.q.ListDefinitions(ctx, dataSourceID)
	if err != nil {
		return nil, err
	}
	ids := make([]uuid.UUID, 0, len(rows))
	for _, r := range rows {
		ids = append(ids, r.DataSourceID)
	}
	visible, err := s.deps.Checker.Filter(ctx, authz.LevelView, DataSourceResource, ids)
	if err != nil {
		return nil, err
	}
	serving, stored, err := s.stats(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Extract, 0, len(rows))
	for _, r := range rows {
		if !slices.Contains(visible, r.DataSourceID) {
			continue
		}
		e := fromRow(r)
		e.Serving, e.StoredBytes = serving[r.ID], stored[r.ID]
		out = append(out, e)
	}
	return out, nil
}

// ListAll returns every extract without checking access. It is for work done
// for the instance, such as lineage signals; do not show its result to a user
// as it is.
func (s *Service) ListAll(ctx context.Context) ([]Extract, error) {
	rows, err := s.q.ListDefinitions(ctx, nil)
	if err != nil {
		return nil, err
	}
	serving, stored, err := s.stats(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Extract, len(rows))
	for i, r := range rows {
		out[i] = fromRow(r)
		out[i].Serving, out[i].StoredBytes = serving[r.ID], stored[r.ID]
	}
	return out, nil
}

// ModeOf returns the mode of a scope without checking access (live when none
// was set); see ListAll.
func (s *Service) ModeOf(ctx context.Context, kind string, id uuid.UUID) (string, error) {
	m, err := s.q.GetMode(ctx, queries.GetModeParams{ScopeKind: kind, ScopeID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return ModeLive, nil
	}
	if err != nil {
		return "", err
	}
	return m.Mode, nil
}

// Generations lists the live generations of an extract the caller may read.
func (s *Service) Generations(ctx context.Context, id uuid.UUID) ([]GenerationInfo, error) {
	if _, err := s.Get(ctx, id); err != nil {
		return nil, err
	}
	rows, err := s.q.ListGenerationSummaries(ctx, id)
	if err != nil {
		return nil, err
	}
	out := make([]GenerationInfo, len(rows))
	for i, r := range rows {
		out[i] = GenerationInfo{ID: r.ID, State: r.State, SizeBytes: r.SizeBytes, RowCount: r.RowCount, CreatedAt: r.CreatedAt, PromotedAt: ptrTime(r.PromotedAt), RetiredAt: ptrTime(r.RetiredAt)}
	}
	return out, nil
}

// Versions returns an extract's change history, newest first.
func (s *Service) Versions(ctx context.Context, id uuid.UUID) ([]queries.ExtractDefinitionVersion, error) {
	if _, err := s.Get(ctx, id); err != nil {
		return nil, err
	}
	return s.q.ListDefinitionVersions(ctx, id)
}

func (s *Service) stats(ctx context.Context) (map[uuid.UUID]*Serving, map[uuid.UUID]int64, error) {
	sv, err := s.q.ServingSummaries(ctx)
	if err != nil {
		return nil, nil, err
	}
	st, err := s.q.StoredBytes(ctx)
	if err != nil {
		return nil, nil, err
	}
	serving := map[uuid.UUID]*Serving{}
	for _, r := range sv {
		serving[r.ExtractID] = &Serving{GenerationID: r.GenerationID, SizeBytes: r.SizeBytes, RowCount: r.RowCount, RefreshedAt: r.PromotedAt.Time.UTC()}
	}
	stored := map[uuid.UUID]int64{}
	for _, r := range st {
		stored[r.ExtractID] = r.TotalBytes
	}
	return serving, stored, nil
}

func (s *Service) hydrate(ctx context.Context, r queries.ExtractDefinition) (Extract, error) {
	serving, stored, err := s.stats(ctx)
	if err != nil {
		return Extract{}, err
	}
	e := fromRow(r)
	e.Serving, e.StoredBytes = serving[r.ID], stored[r.ID]
	return e, nil
}

// Mode is the extract mode of a data source or model.
type Mode struct {
	ScopeKind string
	ScopeID   uuid.UUID
	Mode      string
}

// GetMode returns the mode of a scope (live when none was set).
func (s *Service) GetMode(ctx context.Context, kind string, id uuid.UUID) (Mode, error) {
	ds, err := s.scopeDataSource(ctx, kind, id)
	if err != nil {
		return Mode{}, err
	}
	if err := s.requireRead(ctx, ds); err != nil {
		if errors.Is(err, authz.ErrDenied) {
			return Mode{}, ErrNotFound
		}
		return Mode{}, err
	}
	m, err := s.q.GetMode(ctx, queries.GetModeParams{ScopeKind: kind, ScopeID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return Mode{ScopeKind: kind, ScopeID: id, Mode: ModeLive}, nil
	}
	if err != nil {
		return Mode{}, err
	}
	return Mode{ScopeKind: m.ScopeKind, ScopeID: m.ScopeID, Mode: m.Mode}, nil
}

// SetMode sets the mode of a data source or model.
func (s *Service) SetMode(ctx context.Context, kind string, id uuid.UUID, mode string) (Mode, error) {
	switch mode {
	case ModeLive, ModeExtract, ModeAuto:
	default:
		return Mode{}, invalid("mode must be live, extract or auto")
	}
	ds, err := s.scopeDataSource(ctx, kind, id)
	if err != nil {
		return Mode{}, err
	}
	if err := s.requireManage(ctx, ds); err != nil {
		return Mode{}, err
	}
	if mode != ModeLive && !s.deps.Enabled {
		return Mode{}, invalid("extract storage is not configured (KPIVIA_EXTRACTS_DIR)")
	}
	err = s.inTx(ctx, func(tx pgx.Tx, q *queries.Queries) error {
		if _, err := q.UpsertMode(ctx, queries.UpsertModeParams{ScopeKind: kind, ScopeID: id, Mode: mode}); err != nil {
			return err
		}
		return s.record(ctx, tx, "extract.mode.set", id, map[string]any{"scope": kind, "mode": mode})
	})
	if err != nil {
		return Mode{}, err
	}
	return Mode{ScopeKind: kind, ScopeID: id, Mode: mode}, nil
}

// scopeDataSource returns the data source a mode scope belongs to.
func (s *Service) scopeDataSource(ctx context.Context, kind string, id uuid.UUID) (uuid.UUID, error) {
	switch kind {
	case ScopeDataSource:
		ok, err := s.q.DataSourceExists(ctx, id)
		if err != nil {
			return uuid.Nil, err
		}
		if !ok {
			return uuid.Nil, ErrNotFound
		}
		return id, nil
	case ScopeModel:
		name, err := s.q.ModelDataSource(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return uuid.Nil, ErrNotFound
		}
		if err != nil {
			return uuid.Nil, err
		}
		ds, err := s.q.DataSourceIDByName(ctx, name)
		if err != nil {
			return uuid.Nil, ErrNotFound
		}
		return ds, nil
	}
	return uuid.Nil, invalid("scope must be data_source or model")
}

func mapDB(err error) error {
	var pg interface{ SQLState() string }
	if errors.As(err, &pg) && pg.SQLState() == "23505" {
		return fmt.Errorf("%w: an extract with this name already exists on the data source", ErrConflict)
	}
	return err
}
