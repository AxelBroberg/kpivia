// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Package licenseadmin lets an administrator upload, replace and remove the
// license key while the server runs, and keeps the audit trail of the license:
// changes, expiry warnings and (with internal/seats) seat overage.
//
// A key set through KPIVIA_LICENSE_KEY or KPIVIA_LICENSE_FILE is managed by the
// environment and cannot be changed here. An uploaded key is stored encrypted
// (internal/crypto) and verified offline like any other: nothing is sent
// anywhere.
package licenseadmin

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/AxelBroberg/kpivia/internal/audit"
	"github.com/AxelBroberg/kpivia/internal/platform/license"
)

// Source says where the active key comes from.
type Source string

// Sources.
const (
	SourceNone        Source = "none"
	SourceEnvironment Source = "environment"
	SourceUploaded    Source = "uploaded"
)

// Errors.
var (
	// ErrManagedByEnvironment: the key comes from KPIVIA_LICENSE_KEY or
	// KPIVIA_LICENSE_FILE and cannot be changed in the UI.
	ErrManagedByEnvironment = errors.New("licenseadmin: the license key is set by the environment")
	// ErrNoEncryption: uploading needs the encryption keys, because the key is
	// stored encrypted.
	ErrNoEncryption = errors.New("licenseadmin: encryption is not configured")
	// ErrNoUploadedKey: there is no uploaded key to remove.
	ErrNoUploadedKey = errors.New("licenseadmin: no uploaded license key")
)

// keyRowID is the id of the only license_key row.
var keyRowID = uuid.MustParse("00000000-0000-7000-8000-0000000000a1")

// aad binds the ciphertext to its purpose.
var aad = []byte("kpivia:license_key")

// Cipher encrypts the stored key (internal/crypto.Service).
type Cipher interface {
	Encrypt(ctx context.Context, plaintext, aad []byte) ([]byte, error)
	Decrypt(ctx context.Context, ciphertext, aad []byte) ([]byte, error)
}

// Deps are the dependencies of Service.
type Deps struct {
	DB      *pgxpool.Pool
	License *license.Manager
	// Cipher is nil without encryption keys: uploads are then refused.
	Cipher Cipher
	Audit  audit.TxRecorder
	// Actor names who acts in ctx for audit events.
	Actor func(context.Context) audit.Actor
	// EnvManaged is true when the key comes from the environment.
	EnvManaged bool
	// InstanceID returns the id of this installation ("" if unknown).
	InstanceID func(context.Context) string
	Logger     *slog.Logger
	// Now is the clock; nil uses time.Now.
	Now func() time.Time
}

// Service manages the license key.
type Service struct {
	Deps
	// loaded is the license id of the uploaded key currently installed.
	loaded atomic.Pointer[string]
}

// New returns a Service and registers its metrics.
func New(d Deps) *Service {
	if d.Now == nil {
		d.Now = time.Now
	}
	if d.Logger == nil {
		d.Logger = slog.Default()
	}
	if d.Actor == nil {
		d.Actor = func(context.Context) audit.Actor { return audit.Actor{Type: audit.ActorSystem} }
	}
	s := &Service{Deps: d}
	observeFrom(s)
	return s
}

// View is what the admin page shows.
type View struct {
	Snapshot   license.Snapshot
	InstanceID string
	Source     Source
	// CanReplace: an administrator may upload, replace or remove the key.
	CanReplace bool
}

// View returns the current license state.
func (s *Service) View(ctx context.Context) View {
	v := View{Snapshot: s.License.Snapshot(), Source: SourceNone, CanReplace: !s.EnvManaged}
	switch {
	case s.EnvManaged && v.Snapshot.Status != license.StatusCommunity:
		v.Source = SourceEnvironment
	case !s.EnvManaged && s.loaded.Load() != nil:
		v.Source = SourceUploaded
	}
	if s.InstanceID != nil {
		v.InstanceID = s.InstanceID(ctx)
	}
	return v
}

// Load installs the uploaded key from the database, if any and if the
// environment does not set one. Call it at startup; a stored key that no
// longer verifies is logged and ignored (the server runs as Community).
func (s *Service) Load(ctx context.Context) error {
	if s.EnvManaged || s.DB == nil {
		return nil
	}
	var (
		ct []byte
		id string
	)
	err := s.DB.QueryRow(ctx, `SELECT token, license_id FROM license_key WHERE id = $1`, keyRowID).Scan(&ct, &id)
	if errors.Is(err, pgx.ErrNoRows) {
		if s.loaded.Swap(nil) != nil {
			s.License.Replace("") // removed on another replica
		}
		return nil
	}
	if err != nil {
		return fmt.Errorf("licenseadmin: read key: %w", err)
	}
	if cur := s.loaded.Load(); cur != nil && *cur == id {
		return nil
	}
	if s.Cipher == nil {
		s.Logger.WarnContext(ctx, "license: an uploaded key exists but encryption is not configured; running as Community")
		return nil
	}
	pt, err := s.Cipher.Decrypt(ctx, ct, aad)
	if err != nil {
		return fmt.Errorf("licenseadmin: decrypt key: %w", err)
	}
	s.License.Replace(string(pt))
	s.loaded.Store(&id)
	snap := s.License.Snapshot()
	s.Logger.InfoContext(ctx, "license: loaded uploaded key", "status", string(snap.Status), "plan", string(snap.Plan), "license_id", snap.LicenseID)
	return nil
}

// Install verifies key offline, stores it encrypted and activates it without
// a restart, replacing any earlier uploaded key. A rejected key (*license.KeyError)
// changes nothing and is audited as a failure. The key is never logged.
func (s *Service) Install(ctx context.Context, key string) (View, error) {
	if s.EnvManaged {
		return View{}, ErrManagedByEnvironment
	}
	if s.Cipher == nil {
		return View{}, ErrNoEncryption
	}
	key = strings.TrimSpace(key)
	before := s.License.Snapshot()
	snap, err := s.License.Check(key)
	if err != nil {
		var ke *license.KeyError
		reason := "invalid"
		if errors.As(err, &ke) {
			reason = ke.Reason
		}
		if rerr := s.record(ctx, nil, audit.Event{
			Actor: s.Actor(ctx), Action: "license.change", Target: audit.Target{Type: "license"}, Outcome: audit.Failure,
			Details: map[string]any{"reason": reason},
		}); rerr != nil {
			return View{}, rerr
		}
		return View{}, err
	}
	ct, err := s.Cipher.Encrypt(ctx, []byte(key), aad)
	if err != nil {
		return View{}, fmt.Errorf("licenseadmin: encrypt key: %w", err)
	}
	var by *uuid.UUID
	if a := s.Actor(ctx); a.Type == audit.ActorUser {
		if id, perr := uuid.Parse(a.ID); perr == nil {
			by = &id
		}
	}
	err = pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `
INSERT INTO license_key (id, token, license_id, updated_by, updated_at) VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (id) DO UPDATE SET token = EXCLUDED.token, license_id = EXCLUDED.license_id,
    updated_by = EXCLUDED.updated_by, updated_at = EXCLUDED.updated_at`,
			keyRowID, ct, snap.LicenseID, by, s.Now()); err != nil {
			return err
		}
		return s.record(ctx, tx, audit.Event{
			Actor: s.Actor(ctx), Action: "license.change", Target: audit.Target{Type: "license", ID: snap.LicenseID}, Outcome: audit.Success,
			Details: map[string]any{
				"previous_license_id": before.LicenseID, "previous_plan": string(before.Plan),
				"plan": string(snap.Plan), "status": string(snap.Status), "seats": snap.Seats, "viewer_seats": snap.ViewerSeats,
				"expires": snap.Expires.UTC().Format(time.RFC3339),
			},
		})
	})
	if err != nil {
		return View{}, fmt.Errorf("licenseadmin: store key: %w", err)
	}
	s.License.Replace(key)
	id := snap.LicenseID
	s.loaded.Store(&id)
	return s.View(ctx), nil
}

// Remove deletes the uploaded key; the installation returns to Community.
func (s *Service) Remove(ctx context.Context) (View, error) {
	if s.EnvManaged {
		return View{}, ErrManagedByEnvironment
	}
	before := s.License.Snapshot()
	err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `DELETE FROM license_key WHERE id = $1`, keyRowID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNoUploadedKey
		}
		return s.record(ctx, tx, audit.Event{
			Actor: s.Actor(ctx), Action: "license.remove", Target: audit.Target{Type: "license", ID: before.LicenseID}, Outcome: audit.Success,
			Details: map[string]any{"previous_plan": string(before.Plan)},
		})
	})
	if err != nil {
		return View{}, err
	}
	s.License.Replace("")
	s.loaded.Store(nil)
	return s.View(ctx), nil
}

func (s *Service) record(ctx context.Context, tx pgx.Tx, e audit.Event) error {
	if tx != nil {
		return s.Audit.RecordTx(ctx, tx, e)
	}
	return pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error { return s.Audit.RecordTx(ctx, tx, e) })
}

// LogText returns err's text without line breaks, for log entries: errors
// that passed through the database or a cipher must not forge log lines.
func LogText(err error) string {
	if err == nil {
		return ""
	}
	return strings.ReplaceAll(strings.ReplaceAll(err.Error(), "\n", " "), "\r", " ")
}
