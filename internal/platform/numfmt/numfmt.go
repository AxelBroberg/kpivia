// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Package numfmt formats numbers with Excel-style patterns such as
// "#,##0.00", "0.0%", "#,##0;[Red](#,##0)" or `0.0,,"M"`, using the
// separators of a format region. It mirrors web/src/viz/pattern.ts so that
// screens, PDFs and e-mails show the same text.
package numfmt

import (
	"math"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Result is formatted text and the colour named by the pattern, if any.
type Result struct {
	Text   string
	Colour string
}

type section struct {
	prefix, suffix string
	minInt         int
	minFrac        int
	maxFrac        int
	grouping       bool
	scale          int
	percent        bool
	colour         string
	literal        bool
}

var colours = map[string]string{"red": "#c0392b", "green": "#1e8449", "blue": "#2471a3"}

// Pattern is a compiled pattern.
type Pattern struct {
	pos, neg, zero *section
}

// Compile parses pattern; ok is false when it is not valid.
func Compile(pattern string) (*Pattern, bool) {
	parts := splitSections(pattern)
	if len(parts) == 0 || len(parts) > 3 {
		return nil, false
	}
	secs := make([]*section, len(parts))
	for i, p := range parts {
		s, ok := parseSection(p)
		if !ok {
			return nil, false
		}
		secs[i] = s
	}
	if secs[0].literal {
		return nil, false
	}
	p := &Pattern{pos: secs[0]}
	if len(secs) > 1 {
		p.neg = secs[1]
	}
	if len(secs) > 2 {
		p.zero = secs[2]
	}
	return p, true
}

func splitSections(pattern string) []string {
	var out []string
	var cur strings.Builder
	quoted := false
	for i := 0; i < len(pattern); i++ {
		ch := pattern[i]
		if ch == '"' {
			quoted = !quoted
		}
		if ch == '\\' && i+1 < len(pattern) {
			cur.WriteByte(ch)
			i++
			cur.WriteByte(pattern[i])
			continue
		}
		if ch == ';' && !quoted {
			out = append(out, cur.String())
			cur.Reset()
		} else {
			cur.WriteByte(ch)
		}
	}
	return append(out, cur.String())
}

func parseSection(src string) (*section, bool) {
	s := &section{}
	seenNumber, inFrac := false, false
	pendingCommas := 0
	var out strings.Builder
	flush := func() {
		if seenNumber {
			s.suffix += out.String()
		} else {
			s.prefix += out.String()
		}
		out.Reset()
	}
	for i := 0; i < len(src); {
		ch := src[i]
		switch {
		case ch == '"':
			end := strings.IndexByte(src[i+1:], '"')
			if end < 0 {
				return nil, false
			}
			out.WriteString(src[i+1 : i+1+end])
			i += end + 2
			continue
		case ch == '\\':
			i++
			if i < len(src) {
				_, n := utf8.DecodeRuneInString(src[i:])
				out.WriteString(src[i : i+n])
				i += n
			}
			continue
		case ch == '[':
			end := strings.IndexByte(src[i:], ']')
			if end < 0 {
				return nil, false
			}
			c, ok := colours[strings.ToLower(src[i+1:i+end])]
			if !ok {
				return nil, false
			}
			s.colour = c
			i += end + 1
			continue
		case ch == '0' || ch == '#':
			if seenNumber && out.Len() > 0 {
				return nil, false
			}
			if !seenNumber {
				flush()
			}
			seenNumber = true
			pendingCommas = 0
			if inFrac {
				s.maxFrac++
				if ch == '0' {
					s.minFrac++
				}
			} else if ch == '0' {
				s.minInt++
			}
		case ch == ',' && seenNumber:
			pendingCommas++
		case ch == ',':
			s.grouping = true
		case ch == '.' && !inFrac:
			if pendingCommas > 0 {
				s.grouping = true
			}
			pendingCommas = 0
			inFrac = true
			seenNumber = true
		case ch == '%':
			s.percent = true
			out.WriteByte('%')
		default:
			_, n := utf8.DecodeRuneInString(src[i:])
			out.WriteString(src[i : i+n])
			i += n
			continue
		}
		i++
	}
	if !seenNumber {
		if out.Len() == 0 {
			return nil, false
		}
		s.literal = true
		s.prefix = out.String()
		return s, true
	}
	s.scale = pendingCommas
	if hasInnerComma(src) {
		s.grouping = true
	}
	flush()
	return s, true
}

// hasInnerComma reports a comma between two digit placeholders outside quotes.
func hasInnerComma(src string) bool {
	quoted := false
	var prev byte
	for i := 0; i < len(src); i++ {
		c := src[i]
		if c == '"' {
			quoted = !quoted
			continue
		}
		if quoted {
			continue
		}
		if (c == '0' || c == '#') && prev == ',' && i >= 2 && (src[i-2] == '0' || src[i-2] == '#') {
			return true
		}
		prev = c
	}
	return false
}

// Format formats v for the given region (for example "sv-SE"; empty is
// en-US).
func (p *Pattern) Format(v float64, region string) Result {
	sec := p.pos
	negative := false
	switch {
	case v == 0 && p.zero != nil:
		sec = p.zero
	case v < 0 && p.neg != nil:
		sec, negative = p.neg, true
	}
	if sec.literal {
		return Result{Text: sec.prefix, Colour: sec.colour}
	}
	sign := ""
	if v < 0 && !negative {
		sign = "-"
	}
	n := math.Abs(v)
	for i := 0; i < sec.scale; i++ {
		n /= 1000
	}
	if sec.percent {
		n *= 100
	}
	digits := formatDigits(n, sec, SeparatorsFor(region))
	return Result{Text: sign + sec.prefix + digits + sec.suffix, Colour: sec.colour}
}

func formatDigits(n float64, sec *section, sep Separators) string {
	// Round half away from zero at maxFrac, as spreadsheets do.
	s := strconv.FormatFloat(n, 'f', sec.maxFrac, 64)
	intPart, frac, _ := strings.Cut(s, ".")
	for len(frac) > sec.minFrac && strings.HasSuffix(frac, "0") {
		frac = frac[:len(frac)-1]
	}
	minInt := sec.minInt
	if minInt < 1 {
		minInt = 1
	}
	for len(intPart) < minInt {
		intPart = "0" + intPart
	}
	if sec.grouping {
		intPart = group(intPart, sep)
	}
	if frac != "" {
		return intPart + sep.Decimal + frac
	}
	return intPart
}

func group(digits string, sep Separators) string {
	if len(digits) <= 3 || (sep.MinGroup == 2 && len(digits) <= 4) {
		return digits
	}
	var b strings.Builder
	first := len(digits) % 3
	if first > 0 {
		b.WriteString(digits[:first])
	}
	for i := first; i < len(digits); i += 3 {
		if b.Len() > 0 {
			b.WriteString(sep.Group)
		}
		b.WriteString(digits[i : i+3])
	}
	return b.String()
}

// Separators are the decimal and grouping marks of a region.
type Separators struct {
	Decimal, Group string
	// MinGroup is 2 when grouping starts at five digits (Spanish style);
	// the supported regions all use 3 (zero value).
	MinGroup int
}

const nbsp = " "

// SeparatorsFor returns the separators of a region such as "de-DE".
func SeparatorsFor(region string) Separators {
	switch region {
	case "sv-SE", "nb-NO", "fi-FI":
		return Separators{Decimal: ",", Group: nbsp}
	case "fr-FR":
		return Separators{Decimal: ",", Group: " "}
	case "fr-CH":
		return Separators{Decimal: ",", Group: " "}
	case "de-DE", "nl-NL", "nl-BE", "da-DK":
		return Separators{Decimal: ",", Group: "."}
	case "de-CH":
		return Separators{Decimal: ".", Group: "’"}
	default:
		return Separators{Decimal: ".", Group: ","}
	}
}
