// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package semantic

import (
	"strconv"
	"strings"
	"unicode"
)

// ImplicitModel builds a model for a plain table, so that every table can be
// queried before anyone curates a model (ADR-0003). Every column becomes a
// dimension; the model gets a row count and a sum for each numeric column
// that does not look like a key.
func ImplicitModel(dataSource string, t TableRef, cols []Column) *Model {
	m := &Model{
		Name:       SanitiseName(t.Name),
		Label:      t.Name,
		DataSource: dataSource,
		Table:      &t,
	}
	used := map[string]bool{}
	unique := func(name string) string {
		base, n := name, 2
		for used[name] {
			suffix := "_" + strconv.Itoa(n)
			name = base[:min(len(base), maxNameLen-len(suffix))] + suffix
			n++
		}
		used[name] = true
		return name
	}
	for _, c := range cols {
		typ := c.Type
		if !typ.Valid() {
			typ = TypeUnknown
		}
		m.Dimensions = append(m.Dimensions, &Dimension{Name: unique(SanitiseName(c.Name)), Label: c.Name, Type: typ, Column: c.Name})
	}
	m.Measures = append(m.Measures, &Measure{Name: unique("count"), Label: "Count", Agg: AggCount})
	for _, c := range cols {
		lower := strings.ToLower(c.Name)
		if !c.Type.Numeric() || lower == "id" || strings.HasSuffix(lower, "_id") || strings.HasSuffix(lower, "id") && c.Type == TypeInteger {
			continue
		}
		m.Measures = append(m.Measures, &Measure{Name: unique("sum_" + SanitiseName(c.Name)), Label: "Sum of " + c.Name, Agg: AggSum, Column: c.Name})
	}
	return m
}

// SanitiseName turns an arbitrary identifier into a valid model or field name
// (see ValidName): lower-case, non-alphanumerics become underscores, a
// leading digit gets a prefix, and the result is truncated to 63 bytes.
func SanitiseName(s string) string {
	var b strings.Builder
	lastUnderscore := false
	for _, r := range strings.ToLower(s) {
		switch {
		case r < unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsDigit(r)):
			b.WriteRune(r)
			lastUnderscore = false
		case !lastUnderscore && b.Len() > 0:
			b.WriteByte('_')
			lastUnderscore = true
		}
	}
	name := strings.TrimRight(b.String(), "_")
	if name == "" || !unicode.IsLetter(rune(name[0])) {
		name = "t_" + name
		name = strings.TrimRight(name, "_")
	}
	if len(name) > maxNameLen {
		name = strings.TrimRight(name[:maxNameLen], "_")
	}
	return name
}
