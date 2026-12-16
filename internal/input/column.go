// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package input

import (
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// Column types.
const (
	TypeText      = "text"
	TypeInteger   = "integer"
	TypeNumber    = "number"
	TypeBoolean   = "boolean"
	TypeDate      = "date"
	TypeTimestamp = "timestamp"
	TypeEnum      = "enum"
)

// Limits.
const (
	MaxColumns      = 100
	MaxTextLen      = 10000
	MaxRowBytes     = 64 << 10
	MaxOptions      = 200
	MaxPatternLen   = 500
	maxSafeInteger  = 1 << 53
	dateLayout      = "2006-01-02"
	maxNameLen      = 200
	maxDescription  = 2000
	maxLabelLen     = 200
	maxOptionLength = 200
)

var (
	nameRE = regexp.MustCompile(`^[a-z][a-z0-9_]{0,62}$`)
	types  = []string{TypeText, TypeInteger, TypeNumber, TypeBoolean, TypeDate, TypeTimestamp, TypeEnum}
)

// Column defines one typed column and its validation rules.
type Column struct {
	// Name is the key in a row's data: lower case letters, digits and
	// underscores. It never changes.
	Name  string `json:"name"`
	Label string `json:"label,omitempty"`
	Type  string `json:"type"`
	// Required values must be present and not null.
	Required bool `json:"required,omitempty"`
	// Unique values may appear in one row of the table only.
	Unique bool `json:"unique,omitempty"`
	// Personal marks personal data: erasure removes these values from rows
	// and history.
	Personal bool `json:"personal,omitempty"`
	// Restricted columns are visible and writable only to people who manage
	// the table (for example an approved flag).
	Restricted bool `json:"restricted,omitempty"`
	// Min and Max bound integers and numbers.
	Min *float64 `json:"min,omitempty"`
	Max *float64 `json:"max,omitempty"`
	// MinLength and MaxLength bound text, counted in characters.
	MinLength *int `json:"minLength,omitempty"`
	MaxLength *int `json:"maxLength,omitempty"`
	// Pattern is an RE2 regular expression a text value must match entirely.
	Pattern string `json:"pattern,omitempty"`
	// Options are the allowed values of an enum.
	Options []string `json:"options,omitempty"`
}

// ValidateColumns checks a table's column definitions.
func ValidateColumns(cols []Column) error {
	if len(cols) == 0 || len(cols) > MaxColumns {
		return invalidf("a table needs between 1 and %d columns", MaxColumns)
	}
	seen := map[string]bool{}
	for i := range cols {
		c := &cols[i]
		if !nameRE.MatchString(c.Name) {
			return invalidf("column name %q must be lower case letters, digits and underscores, starting with a letter", c.Name)
		}
		if seen[c.Name] {
			return invalidf("column %q appears twice", c.Name)
		}
		seen[c.Name] = true
		if utf8.RuneCountInString(c.Label) > maxLabelLen {
			return invalidf("column %q: label is too long", c.Name)
		}
		if !slices.Contains(types, c.Type) {
			return invalidf("column %q: unknown type %q", c.Name, c.Type)
		}
		if err := c.checkRules(); err != nil {
			return invalidf("column %q: %v", c.Name, err)
		}
	}
	return nil
}

func (c *Column) checkRules() error {
	numeric := c.Type == TypeInteger || c.Type == TypeNumber
	text := c.Type == TypeText
	if (c.Min != nil || c.Max != nil) && !numeric {
		return fmt.Errorf("min and max apply to numbers only")
	}
	if (c.MinLength != nil || c.MaxLength != nil || c.Pattern != "") && !text {
		return fmt.Errorf("length and pattern rules apply to text only")
	}
	if len(c.Options) > 0 && c.Type != TypeEnum {
		return fmt.Errorf("options apply to enums only")
	}
	for _, f := range []*float64{c.Min, c.Max} {
		if f != nil && (math.IsNaN(*f) || math.IsInf(*f, 0)) {
			return fmt.Errorf("min and max must be finite")
		}
	}
	if c.Min != nil && c.Max != nil && *c.Min > *c.Max {
		return fmt.Errorf("min is greater than max")
	}
	for _, n := range []*int{c.MinLength, c.MaxLength} {
		if n != nil && (*n < 0 || *n > MaxTextLen) {
			return fmt.Errorf("length rules must be between 0 and %d", MaxTextLen)
		}
	}
	if c.MinLength != nil && c.MaxLength != nil && *c.MinLength > *c.MaxLength {
		return fmt.Errorf("minLength is greater than maxLength")
	}
	if c.Pattern != "" {
		if len(c.Pattern) > MaxPatternLen {
			return fmt.Errorf("pattern is too long")
		}
		if _, err := compilePattern(c.Pattern); err != nil {
			return fmt.Errorf("pattern is not a valid regular expression")
		}
	}
	if c.Type == TypeEnum {
		if len(c.Options) == 0 || len(c.Options) > MaxOptions {
			return fmt.Errorf("an enum needs between 1 and %d options", MaxOptions)
		}
		seen := map[string]bool{}
		for _, o := range c.Options {
			if o == "" || utf8.RuneCountInString(o) > maxOptionLength || seen[o] {
				return fmt.Errorf("options must be unique, not empty and at most %d characters", maxOptionLength)
			}
			seen[o] = true
		}
	}
	return nil
}

// compilePattern anchors the expression so it must match the whole value.
func compilePattern(p string) (*regexp.Regexp, error) {
	return regexp.Compile(`^(?:` + p + `)$`)
}

// Normalise validates a row's values against the columns and returns them in
// canonical form (numbers as JSON numbers, timestamps in UTC). Unknown
// columns are rejected. Columns absent from values are left absent: callers
// that replace a whole row pass every column. When partial is false, required
// columns must be present.
func Normalise(cols []Column, values map[string]any, partial bool) (map[string]any, error) {
	byName := make(map[string]*Column, len(cols))
	for i := range cols {
		byName[cols[i].Name] = &cols[i]
	}
	out := make(map[string]any, len(values))
	for name, v := range values {
		c, ok := byName[name]
		if !ok {
			return nil, invalidf("unknown column %q", name)
		}
		if v == nil {
			if c.Required {
				return nil, invalidf("column %q is required", name)
			}
			continue
		}
		nv, err := c.normalise(v)
		if err != nil {
			return nil, invalidf("column %q: %v", name, err)
		}
		out[name] = nv
	}
	if !partial {
		for i := range cols {
			if cols[i].Required {
				if _, ok := out[cols[i].Name]; !ok {
					return nil, invalidf("column %q is required", cols[i].Name)
				}
			}
		}
	}
	b, _ := json.Marshal(out)
	if len(b) > MaxRowBytes {
		return nil, invalidf("a row may hold at most %d bytes", MaxRowBytes)
	}
	return out, nil
}

func (c *Column) normalise(v any) (any, error) {
	switch c.Type {
	case TypeText:
		s, ok := v.(string)
		if !ok {
			return nil, fmt.Errorf("must be text")
		}
		n := utf8.RuneCountInString(s)
		maxLen := MaxTextLen
		if c.MaxLength != nil {
			maxLen = *c.MaxLength
		}
		if !utf8.ValidString(s) || strings.ContainsRune(s, 0) {
			return nil, fmt.Errorf("must be valid text")
		}
		if n > maxLen || (c.MinLength != nil && n < *c.MinLength) {
			return nil, fmt.Errorf("has the wrong length")
		}
		if c.Pattern != "" {
			re, err := compilePattern(c.Pattern)
			if err != nil || !re.MatchString(s) {
				return nil, fmt.Errorf("does not match the required pattern")
			}
		}
		return s, nil
	case TypeInteger, TypeNumber:
		f, err := toFloat(v)
		if err != nil {
			return nil, err
		}
		if c.Type == TypeInteger {
			if f != math.Trunc(f) || math.Abs(f) > maxSafeInteger {
				return nil, fmt.Errorf("must be a whole number")
			}
		}
		if (c.Min != nil && f < *c.Min) || (c.Max != nil && f > *c.Max) {
			return nil, fmt.Errorf("is outside the allowed range")
		}
		if c.Type == TypeInteger {
			return int64(f), nil
		}
		return f, nil
	case TypeBoolean:
		b, ok := v.(bool)
		if !ok {
			return nil, fmt.Errorf("must be true or false")
		}
		return b, nil
	case TypeDate:
		s, ok := v.(string)
		if !ok {
			return nil, fmt.Errorf("must be a date (YYYY-MM-DD)")
		}
		t, err := time.Parse(dateLayout, s)
		if err != nil {
			return nil, fmt.Errorf("must be a date (YYYY-MM-DD)")
		}
		return t.Format(dateLayout), nil
	case TypeTimestamp:
		s, ok := v.(string)
		if !ok {
			return nil, fmt.Errorf("must be a timestamp (RFC 3339)")
		}
		t, err := time.Parse(time.RFC3339Nano, s)
		if err != nil {
			return nil, fmt.Errorf("must be a timestamp (RFC 3339)")
		}
		return t.UTC().Format(time.RFC3339Nano), nil
	case TypeEnum:
		s, ok := v.(string)
		if !ok || !slices.Contains(c.Options, s) {
			return nil, fmt.Errorf("must be one of the allowed options")
		}
		return s, nil
	}
	return nil, fmt.Errorf("unknown type")
}

func toFloat(v any) (float64, error) {
	var f float64
	switch n := v.(type) {
	case float64:
		f = n
	case float32:
		f = float64(n)
	case int:
		f = float64(n)
	case int32:
		f = float64(n)
	case int64:
		f = float64(n)
	case json.Number:
		x, err := n.Float64()
		if err != nil {
			return 0, fmt.Errorf("must be a number")
		}
		f = x
	default:
		return 0, fmt.Errorf("must be a number")
	}
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return 0, fmt.Errorf("must be a finite number")
	}
	return f, nil
}
