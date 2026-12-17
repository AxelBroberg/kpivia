// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package branding

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/AxelBroberg/kpivia/internal/audit"
)

// Limits.
const (
	MaxProductName = 60
	MaxEmailHeader = 500
	MaxEmailFooter = 1000
	MaxLogoBytes   = 256 << 10
	cacheTTL       = 30 * time.Second
)

// Fonts are the font presets. The web app defines the stacks for each key;
// "" is the default.
var Fonts = []string{"", "system", "humanist", "serif", "mono"}

// ErrInvalid wraps validation failures; its message is safe to show.
var ErrInvalid = errors.New("invalid branding")

var colorRE = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// Settings are the branding settings. The zero value means the defaults.
type Settings struct {
	// ProductName replaces "Kpivia" in the interface header, the page title
	// and emails.
	ProductName string
	// PrimaryColor is #rrggbb; PrimaryColorDark is the variant used in the
	// dark theme (empty derives one from PrimaryColor).
	PrimaryColor     string
	PrimaryColorDark string
	Font             string
	// EmailHeader and EmailFooter are plain text put before and after every
	// email's body.
	EmailHeader string
	EmailFooter string
}

// Public is what anyone may read.
type Public struct {
	Settings
	// LogoVersion is 0 without a logo; it changes whenever the logo does.
	LogoVersion int
	UpdatedAt   time.Time
}

// Logo is the stored logo image.
type Logo struct {
	Data        []byte
	ContentType string
	Version     int
}

// Service reads and changes the branding.
type Service struct {
	db    *pgxpool.Pool
	audit audit.Recorder
	actor func(context.Context) audit.Actor

	mu      sync.Mutex
	cached  *Public
	cachedT time.Time
	now     func() time.Time
}

// New returns a Service.
func New(db *pgxpool.Pool, rec audit.Recorder, actor func(context.Context) audit.Actor) *Service {
	return &Service{db: db, audit: rec, actor: actor, now: time.Now}
}

func invalid(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalid, fmt.Sprintf(format, args...))
}

// Normalise validates s and returns it with colours in lowercase and text
// trimmed.
func Normalise(s Settings) (Settings, error) {
	s.ProductName = strings.TrimSpace(s.ProductName)
	s.EmailHeader = strings.TrimSpace(s.EmailHeader)
	s.EmailFooter = strings.TrimSpace(s.EmailFooter)
	if utf8.RuneCountInString(s.ProductName) > MaxProductName {
		return s, invalid("the product name may have at most %d characters", MaxProductName)
	}
	if utf8.RuneCountInString(s.EmailHeader) > MaxEmailHeader {
		return s, invalid("the email header may have at most %d characters", MaxEmailHeader)
	}
	if utf8.RuneCountInString(s.EmailFooter) > MaxEmailFooter {
		return s, invalid("the email footer may have at most %d characters", MaxEmailFooter)
	}
	// The name lands in email subjects and headers: no line breaks or other
	// control characters.
	if strings.IndexFunc(s.ProductName, unicode.IsControl) >= 0 {
		return s, invalid("the product name must not contain control characters")
	}
	for _, t := range []string{s.EmailHeader, s.EmailFooter} {
		if strings.IndexFunc(t, func(r rune) bool { return unicode.IsControl(r) && r != '\n' && r != '\t' }) >= 0 {
			return s, invalid("email text must not contain control characters")
		}
	}
	for _, c := range []*string{&s.PrimaryColor, &s.PrimaryColorDark} {
		*c = strings.ToLower(strings.TrimSpace(*c))
		if *c != "" && !colorRE.MatchString(*c) {
			return s, invalid("colours are written as #rrggbb")
		}
	}
	found := false
	for _, f := range Fonts {
		if f == s.Font {
			found = true
		}
	}
	if !found {
		return s, invalid("unknown font %q", s.Font)
	}
	return s, nil
}

const selectPublic = `SELECT product_name, primary_colour, primary_colour_dark, font, email_header, email_footer, logo_version, updated_at FROM branding`

// Get returns the branding, with defaults when none was saved. Reads are
// cached for a few seconds (and refreshed on change), as every page load and
// every email asks.
func (s *Service) Get(ctx context.Context) (Public, error) {
	s.mu.Lock()
	if s.cached != nil && s.now().Sub(s.cachedT) < cacheTTL {
		p := *s.cached
		s.mu.Unlock()
		return p, nil
	}
	s.mu.Unlock()
	var p Public
	err := s.db.QueryRow(ctx, selectPublic).Scan(&p.ProductName, &p.PrimaryColor, &p.PrimaryColorDark,
		&p.Font, &p.EmailHeader, &p.EmailFooter, &p.LogoVersion, &p.UpdatedAt)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return Public{}, fmt.Errorf("branding: read: %w", err)
	}
	s.mu.Lock()
	s.cached, s.cachedT = &p, s.now()
	s.mu.Unlock()
	return p, nil
}

func (s *Service) invalidate() {
	s.mu.Lock()
	s.cached = nil
	s.mu.Unlock()
}

// Update saves the settings; the logo is left alone.
func (s *Service) Update(ctx context.Context, in Settings) (Public, error) {
	in, err := Normalise(in)
	if err != nil {
		return Public{}, err
	}
	actor := s.actor(ctx)
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return Public{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	_, err = tx.Exec(ctx, `
INSERT INTO branding (singleton, product_name, primary_colour, primary_colour_dark, font, email_header, email_footer, updated_by)
VALUES (true, $1, $2, $3, $4, $5, $6, $7)
ON CONFLICT (singleton) DO UPDATE SET product_name = $1, primary_colour = $2, primary_colour_dark = $3,
  font = $4, email_header = $5, email_footer = $6, updated_by = $7, updated_at = now()`,
		in.ProductName, in.PrimaryColor, in.PrimaryColorDark, in.Font, in.EmailHeader, in.EmailFooter, actorUser(actor))
	if err != nil {
		return Public{}, fmt.Errorf("branding: save: %w", err)
	}
	if err := s.record(ctx, tx, "branding.update", map[string]any{
		"productName": in.ProductName != "", "colour": in.PrimaryColor != "", "font": in.Font,
		"emailHeader": in.EmailHeader != "", "emailFooter": in.EmailFooter != "",
	}); err != nil {
		return Public{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Public{}, err
	}
	s.invalidate()
	return s.Get(ctx)
}

// SetLogo stores a logo image after checking that it is what its type says.
func (s *Service) SetLogo(ctx context.Context, data []byte) (Public, error) {
	ct, err := DetectLogo(data)
	if err != nil {
		return Public{}, err
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return Public{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	_, err = tx.Exec(ctx, `
INSERT INTO branding (singleton, logo, logo_type, logo_version, updated_by) VALUES (true, $1, $2, 1, $3)
ON CONFLICT (singleton) DO UPDATE SET logo = $1, logo_type = $2, logo_version = branding.logo_version + 1,
  updated_by = $3, updated_at = now()`, data, ct, actorUser(s.actor(ctx)))
	if err != nil {
		return Public{}, fmt.Errorf("branding: save logo: %w", err)
	}
	if err := s.record(ctx, tx, "branding.logo.update", map[string]any{"type": ct, "bytes": len(data)}); err != nil {
		return Public{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Public{}, err
	}
	s.invalidate()
	return s.Get(ctx)
}

// DeleteLogo removes the logo.
func (s *Service) DeleteLogo(ctx context.Context) (Public, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return Public{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	_, err = tx.Exec(ctx, `UPDATE branding SET logo = NULL, logo_type = '', logo_version = 0, updated_by = $1, updated_at = now()`,
		actorUser(s.actor(ctx)))
	if err != nil {
		return Public{}, fmt.Errorf("branding: delete logo: %w", err)
	}
	if err := s.record(ctx, tx, "branding.logo.delete", nil); err != nil {
		return Public{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Public{}, err
	}
	s.invalidate()
	return s.Get(ctx)
}

// Logo returns the stored logo; ok is false without one.
func (s *Service) Logo(ctx context.Context) (Logo, bool, error) {
	var l Logo
	err := s.db.QueryRow(ctx, `SELECT logo, logo_type, logo_version FROM branding WHERE logo IS NOT NULL`).
		Scan(&l.Data, &l.ContentType, &l.Version)
	if errors.Is(err, pgx.ErrNoRows) {
		return Logo{}, false, nil
	}
	if err != nil {
		return Logo{}, false, fmt.Errorf("branding: read logo: %w", err)
	}
	return l, true, nil
}

func (s *Service) record(ctx context.Context, tx pgx.Tx, action string, details map[string]any) error {
	ev := audit.Event{Actor: s.actor(ctx), Action: action, Target: audit.Target{Type: "branding"}, Outcome: audit.Success, Details: details}
	if rec, ok := s.audit.(audit.TxRecorder); ok {
		return rec.RecordTx(ctx, tx, ev)
	}
	return s.audit.Record(ctx, ev)
}

func actorUser(a audit.Actor) *uuid.UUID {
	if a.Type != audit.ActorUser {
		return nil
	}
	id, err := uuid.Parse(a.ID)
	if err != nil {
		return nil
	}
	return &id
}

// DetectLogo returns the content type of a logo image, or an ErrInvalid when
// it is not a PNG, JPEG, WebP or (script-free) SVG within the size limit. The
// type comes from the bytes, never from the client.
func DetectLogo(data []byte) (string, error) {
	if len(data) == 0 {
		return "", invalid("the logo is empty")
	}
	if len(data) > MaxLogoBytes {
		return "", invalid("the logo may be at most %d KiB", MaxLogoBytes>>10)
	}
	switch {
	case bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")):
		return "image/png", nil
	case bytes.HasPrefix(data, []byte("\xff\xd8\xff")):
		return "image/jpeg", nil
	case len(data) > 12 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WEBP":
		return "image/webp", nil
	}
	if isSVG(data) {
		return "image/svg+xml", nil
	}
	return "", invalid("the logo must be a PNG, JPEG, WebP or SVG image")
}

var svgDanger = regexp.MustCompile(`(?i)<\s*(script|foreignobject|iframe|embed|object|link|style|animate|set)\b|\bon[a-z]+\s*=|javascript:|data:text|<!entity|<!doctype[^>]*\[`)

var svgStart = regexp.MustCompile(`(?s)\A\s*(<\?xml[^>]*\?>\s*)?(<!--.*?-->\s*)*<svg[\s>]`)

// isSVG accepts a document whose root element is <svg> and that carries
// nothing active. Logos are also served with a sandboxing CSP and only ever
// shown through <img>, where scripts do not run; this is a second layer.
func isSVG(data []byte) bool {
	text := strings.TrimPrefix(string(data), "\ufeff")
	return utf8.ValidString(text) && svgStart.MatchString(text) && !svgDanger.MatchString(text)
}

// LogoHeaders are the headers an HTTP response with a logo needs.
func LogoHeaders(h http.Header, l Logo) {
	h.Set("Content-Type", l.ContentType)
	h.Set("X-Content-Type-Options", "nosniff")
	// Even opened on its own, an SVG logo may run nothing.
	h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; sandbox")
	h.Set("Cache-Control", "public, max-age=3600")
}
