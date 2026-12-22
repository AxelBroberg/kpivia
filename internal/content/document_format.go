// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package content

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"strings"
)

// Limits of a block's format (ADR-0029). The shape mirrors the part of the
// shared viz format model (web/src/viz/settings.ts and format.ts) that a
// block's Format panel edits; unknown keys are refused so the model cannot
// drift unnoticed.
const (
	MaxBlockFormatSize    = 16 << 10 // bytes of the block's format object
	MaxBlockFormatColumns = 64       // columns with a number or style entry
	MaxBlockRules         = 20
	MaxBlockSeriesColors  = 32
	maxFormatText         = 200
	maxFormatAffix        = 16
	maxFormatPattern      = 100
	maxColumnWidth        = 2000
	maxRowHeight          = 400
)

var (
	currencyISO = regexp.MustCompile(`^[A-Z]{3}$`)
	numberStyle = map[string]bool{"number": true, "currency": true, "percent": true, "compact": true, "duration": true}
	dateGrain   = map[string]bool{
		"year": true, "quarter": true, "month": true, "week": true,
		"day": true, "hour": true, "minute": true, "second": true,
	}
	ruleOperators = map[string]bool{">": true, ">=": true, "<": true, "<=": true, "=": true, "!=": true, "between": true, "isNull": true}
	ruleStatuses  = map[string]bool{"good": true, "warning": true, "serious": true, "critical": true}
)

// blockFormatOptions is the viz FormatOptions of one column.
type blockFormatOptions struct {
	Style          string `json:"style"`
	Currency       string `json:"currency"`
	Decimals       *int   `json:"decimals"`
	Prefix         string `json:"prefix"`
	Suffix         string `json:"suffix"`
	PercentIsWhole bool   `json:"percentIsWhole"`
	Thousands      *bool  `json:"thousands"`
	DateGranular   string `json:"dateGranularity"`
	TimeZone       string `json:"timeZone"`
	Pattern        string `json:"pattern"`
	NullText       string `json:"nullText"`
}

type blockColumnStyle struct {
	Align  string `json:"align"`
	Wrap   bool   `json:"wrap"`
	Width  *int   `json:"width"`
	Bold   bool   `json:"bold"`
	Hidden bool   `json:"hidden"`
}

type blockAxisStyle struct {
	Title string   `json:"title"`
	Min   *float64 `json:"min"`
	Max   *float64 `json:"max"`
	Log   bool     `json:"log"`
	Grid  *bool    `json:"grid"`
}

type blockRule struct {
	Kind     string          `json:"kind"`
	Column   string          `json:"column"`
	Operator string          `json:"operator"`
	Value    json.RawMessage `json:"value"`
	Value2   *float64        `json:"value2"`
	Status   string          `json:"status"`
	Tint     string          `json:"color"` //nolint:misspell // the shared model names the key `color`
	WholeRow bool            `json:"wholeRow"`
	Scale    string          `json:"scale"`
	Min      *float64        `json:"min"`
	Max      *float64        `json:"max"`
	Mid      *float64        `json:"mid"`
}

// blockCrossZone is the formatting of one zone of a cross table.
type blockCrossZone struct {
	Bold   bool   `json:"bold"`
	Italic bool   `json:"italic"`
	Align  string `json:"align"`
	Fill   string `json:"fill"`
	Colour string `json:"color"` //nolint:misspell // the shared model names the key `color`
}

// blockCrossStyle is the rules of a cross table block: lines, totals and the
// formatting of its zones.
type blockCrossStyle struct {
	Borders    string                    `json:"borders"`
	Totals     string                    `json:"totals"`
	Separators *bool                     `json:"separators"`
	Zones      map[string]blockCrossZone `json:"zones"`
}

// blockFormat is the `format` object of a block.
type blockFormat struct {
	Format         map[string]blockFormatOptions `json:"format"`
	ColumnStyle    map[string]blockColumnStyle   `json:"columnStyle"`
	Striped        *bool                         `json:"striped"`
	Density        string                        `json:"density"`
	TotalsRow      bool                          `json:"totalsRow"`
	RowHeight      *int                          `json:"rowHeight"`
	HeaderHeight   *int                          `json:"headerHeight"`
	CrossStyle     *blockCrossStyle              `json:"crossStyle"`
	Conditional    []blockRule                   `json:"conditional"`
	SeriesColors   map[string]string             `json:"seriesColors"`
	ValueAxis      *blockAxisStyle               `json:"valueAxis"`
	CategoryAxis   *blockAxisStyle               `json:"categoryAxis"`
	LegendPosition string                        `json:"legendPosition"`
	ShowLegend     *bool                         `json:"showLegend"`
	ShowValues     bool                          `json:"showValues"`
	Stack          string                        `json:"stack"`
}

func finite(v *float64) bool { return v == nil || (!math.IsNaN(*v) && !math.IsInf(*v, 0)) }

// parseBlockFormat reads a block's format strictly: unknown keys and wrong
// types are errors. An absent or null format is the zero value.
func parseBlockFormat(raw json.RawMessage) (blockFormat, error) {
	var f blockFormat
	if len(raw) == 0 || string(raw) == "null" {
		return f, nil
	}
	if len(raw) > MaxBlockFormatSize {
		return f, fmt.Errorf("format is larger than %d KiB", MaxBlockFormatSize>>10)
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&f); err != nil {
		return f, fmt.Errorf("format is not valid: %w", err)
	}
	return f, nil
}

// validateBlockFormat checks the format of a block: shapes, enums and limits
// of the shared format model. Which columns exist is not checked: that
// depends on the query, which runs with the viewer's permissions (ADR-0007).
func validateBlockFormat(raw json.RawMessage) error {
	f, err := parseBlockFormat(raw)
	if err != nil {
		return err
	}
	name := func(k string) bool { return k != "" && len(k) <= maxFormatText }
	if len(f.Format) > MaxBlockFormatColumns || len(f.ColumnStyle) > MaxBlockFormatColumns {
		return fmt.Errorf("format covers at most %d columns", MaxBlockFormatColumns)
	}
	for k, o := range f.Format {
		if !name(k) {
			return fmt.Errorf("format column names are 1 to %d characters", maxFormatText)
		}
		if o.Style != "" && !numberStyle[o.Style] {
			return fmt.Errorf("format of %q has an unknown style", k)
		}
		if o.Currency != "" && !currencyISO.MatchString(o.Currency) {
			return fmt.Errorf("format of %q: currency is a three-letter code", k)
		}
		if o.Decimals != nil && (*o.Decimals < 0 || *o.Decimals > 10) {
			return fmt.Errorf("format of %q: decimals are between 0 and 10", k)
		}
		if len(o.Prefix) > maxFormatAffix || len(o.Suffix) > maxFormatAffix {
			return fmt.Errorf("format of %q: prefix and suffix are at most %d characters", k, maxFormatAffix)
		}
		if o.DateGranular != "" && !dateGrain[o.DateGranular] {
			return fmt.Errorf("format of %q has an unknown date granularity", k)
		}
		if len(o.Pattern) > maxFormatPattern || len(o.TimeZone) > 64 || len(o.NullText) > maxFormatAffix {
			return fmt.Errorf("format of %q has a text that is too long", k)
		}
	}
	for k, c := range f.ColumnStyle {
		if !name(k) {
			return fmt.Errorf("format column names are 1 to %d characters", maxFormatText)
		}
		if c.Align != "" && c.Align != "left" && c.Align != "center" && c.Align != "right" { //nolint:misspell // the shared model's alignment value
			return fmt.Errorf("column style of %q: align is left, centre or right", k)
		}
		if c.Width != nil && (*c.Width < 1 || *c.Width > maxColumnWidth) {
			return fmt.Errorf("column style of %q: width is between 1 and %d", k, maxColumnWidth)
		}
	}
	for _, h := range []*int{f.RowHeight, f.HeaderHeight} {
		if h != nil && (*h < 1 || *h > maxRowHeight) {
			return fmt.Errorf("row heights are between 1 and %d", maxRowHeight)
		}
	}
	if f.Density != "" && f.Density != "compact" && f.Density != "comfortable" {
		return fmt.Errorf("density is compact or comfortable")
	}
	if len(f.Conditional) > MaxBlockRules {
		return fmt.Errorf("format has at most %d conditional rules", MaxBlockRules)
	}
	for i, r := range f.Conditional {
		if err := validateBlockRule(r); err != nil {
			return fmt.Errorf("rule %d: %w", i+1, err)
		}
	}
	if len(f.SeriesColors) > MaxBlockSeriesColors {
		return fmt.Errorf("format has at most %d series colours", MaxBlockSeriesColors)
	}
	for k, c := range f.SeriesColors {
		if !name(k) || !hexColour.MatchString(c) {
			return fmt.Errorf("series colours need a name and a colour such as #257de0")
		}
	}
	for _, a := range []*blockAxisStyle{f.ValueAxis, f.CategoryAxis} {
		if a == nil {
			continue
		}
		if len(a.Title) > maxFormatText || !finite(a.Min) || !finite(a.Max) {
			return fmt.Errorf("axis needs a title of at most %d characters and finite limits", maxFormatText)
		}
	}
	if p := f.LegendPosition; p != "" && p != "top" && p != "bottom" && p != "right" {
		return fmt.Errorf("legend position is top, bottom or right")
	}
	if err := validateCrossStyle(f.CrossStyle); err != nil {
		return err
	}
	if s := f.Stack; s != "" && s != "none" && s != "normal" && s != "percent" {
		return fmt.Errorf("stack is none, normal or percent")
	}
	return nil
}

var (
	crossBorders = map[string]bool{"none": true, "horizontal": true, "vertical": true, "grid": true}
	crossTotals  = map[string]bool{"none": true, "row": true, "column": true, "both": true}
	crossZones   = map[string]bool{"header": true, "rowLabel": true, "body": true, "total": true}
)

func validateCrossStyle(c *blockCrossStyle) error {
	if c == nil {
		return nil
	}
	if c.Borders != "" && !crossBorders[c.Borders] {
		return fmt.Errorf("cross table borders are none, horizontal, vertical or grid")
	}
	if c.Totals != "" && !crossTotals[c.Totals] {
		return fmt.Errorf("cross table totals are none, row, column or both")
	}
	for k, z := range c.Zones {
		if !crossZones[k] {
			return fmt.Errorf("cross table zone %q is unknown", k)
		}
		if z.Align != "" && z.Align != "left" && z.Align != "center" && z.Align != "right" { //nolint:misspell // the shared model's alignment value
			return fmt.Errorf("cross table zone %q: align is left, centre or right", k)
		}
		if (z.Fill != "" && !hexColour.MatchString(z.Fill)) || (z.Colour != "" && !hexColour.MatchString(z.Colour)) {
			return fmt.Errorf("cross table zone %q: colours are such as #257de0", k)
		}
	}
	return nil
}

func validateBlockRule(r blockRule) error {
	if r.Column == "" || len(r.Column) > maxFormatText {
		return fmt.Errorf("needs a column")
	}
	if !finite(r.Value2) || !finite(r.Min) || !finite(r.Max) || !finite(r.Mid) {
		return fmt.Errorf("numbers must be finite")
	}
	switch r.Kind {
	case "threshold":
		if !ruleOperators[r.Operator] {
			return fmt.Errorf("has an unknown operator")
		}
		if r.Status != "" && !ruleStatuses[r.Status] {
			return fmt.Errorf("has an unknown status")
		}
		if r.Tint != "" && !hexColour.MatchString(r.Tint) {
			return fmt.Errorf("colour is such as #257de0")
		}
		if len(r.Value) > 0 && string(r.Value) != "null" {
			var n float64
			var s string
			if json.Unmarshal(r.Value, &n) != nil && (json.Unmarshal(r.Value, &s) != nil || len(s) > maxFormatText) {
				return fmt.Errorf("value is a number or a text of at most %d characters", maxFormatText)
			}
		}
	case "scale":
		if r.Scale != "sequential" && r.Scale != "diverging" {
			return fmt.Errorf("scale is sequential or diverging")
		}
	case "bar":
	default:
		return fmt.Errorf("kind is threshold, scale or bar")
	}
	return nil
}

// printPattern is the Excel-style number pattern of a column format for the
// print engine, or "" to keep the print default. Compact and duration styles
// have no pattern, and a custom pattern is used as written.
func (o blockFormatOptions) printPattern() string {
	affix := func(p string) string {
		return quoteLiteral(o.Prefix) + p + quoteLiteral(o.Suffix)
	}
	if o.Pattern != "" {
		return affix(o.Pattern)
	}
	// Thousands: true or absent groups digits (the print default), false does not.
	// Only number, currency and percent styles group, as on screen.
	grouped := "#,##0"
	if o.Thousands != nil && !*o.Thousands {
		grouped = "0"
	}
	digits := ""
	if o.Decimals != nil && *o.Decimals > 0 {
		digits = "." + strings.Repeat("0", *o.Decimals)
	}
	switch o.Style {
	case "percent":
		if o.PercentIsWhole {
			return affix(grouped + digits + `"%"`)
		}
		return affix(grouped + digits + "%")
	case "currency":
		code := o.Currency
		if code == "" {
			code = "USD"
		}
		if o.Decimals == nil {
			digits = ".00"
		}
		return affix(grouped + digits + quoteLiteral(" "+code))
	case "", "number":
		if o.Decimals == nil {
			if o.Prefix == "" && o.Suffix == "" {
				return ""
			}
			return affix(grouped + ".##")
		}
		return affix(grouped + digits)
	}
	return ""
}

// defaultPattern applies the thousands switch to the print default pattern of
// a numeric column (a pattern that groups digits), used when printPattern has
// none and the model gives no pattern of its own. A model pattern wins, as it
// does on screen.
func (o blockFormatOptions) defaultPattern(def string) string {
	if o.Thousands != nil && !*o.Thousands && (o.Style == "" || o.Style == "number") && o.Pattern == "" {
		return strings.Replace(def, "#,##0", "0", 1)
	}
	return def
}

func quoteLiteral(s string) string {
	if s == "" {
		return ""
	}
	return `"` + strings.ReplaceAll(s, `"`, "") + `"`
}
