// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package lineage

import (
	"regexp"
	"strings"
)

// TableRef is a table named in SQL.
type TableRef struct {
	Schema string
	Name   string
}

var (
	reLineComment  = regexp.MustCompile(`--[^\n]*`)
	reBlockComment = regexp.MustCompile(`(?s)/\*.*?\*/`)
	reString       = regexp.MustCompile(`'(?:[^']|'')*'`)
	reTemplate     = regexp.MustCompile(`\{\{.*?\}\}|\{%.*?%\}|\$\{[^}]*\}|:[A-Za-z_]\w*|@[A-Za-z_]\w*`)
	reFuncFrom     = regexp.MustCompile(`(?i)\b(extract|substring|trim|overlay|position)\s*\([^()]*\)`)
	reCTE          = regexp.MustCompile(`(?i)(?:\bwith(?:\s+recursive)?|,)\s*("[^"]+"|[A-Za-z_]\w*)\s*(?:\([^)]*\)\s*)?as\s*\(`)
	reSubquery     = regexp.MustCompile(`(?i)\(\s*(select|with)\b`)
	// ident is one name part: "quoted", `quoted`, [bracketed] or plain.
	identPart = `(?:"[^"]+"|` + "`[^`]+`" + `|\[[^\]]+\]|[A-Za-z_][\w$]*)`
	reFrom    = regexp.MustCompile(`(?i)\b(?:from|join)\s+(` + identPart + `(?:\s*\.\s*` + identPart + `){0,2})(\s*\()?`)
	// reMore matches the ", other_table" of a comma join at the start of s.
	reMore  = regexp.MustCompile(`^(?:\s+(?:as\s+)?[A-Za-z_]\w*)?\s*,\s*(` + identPart + `(?:\s*\.\s*` + identPart + `){0,2})(\s*\()?`)
	reSplit = regexp.MustCompile(`\s*\.\s*`)
)

// ParseSQLTables finds the tables a SELECT statement reads, by pattern
// matching. It is best effort: it handles comments, string literals, quoted
// names, schema-qualified names, joins, comma joins and common table
// expressions, and it skips subqueries and table functions. The score
// between 0 and 1 says how much to trust the result: it drops for CTEs,
// subqueries, template placeholders and statements that name no table.
func ParseSQLTables(sql string) (refs []TableRef, score float64) {
	s := reBlockComment.ReplaceAllString(sql, " ")
	s = reLineComment.ReplaceAllString(s, " ")
	s = reString.ReplaceAllString(s, "''")
	score = 0.9
	if reTemplate.MatchString(s) {
		score -= 0.3
		s = reTemplate.ReplaceAllString(s, "x")
	}
	s = reFuncFrom.ReplaceAllString(s, " ")
	ctes := map[string]bool{}
	for _, m := range reCTE.FindAllStringSubmatch(s, -1) {
		ctes[strings.ToLower(unquote(m[1]))] = true
	}
	if len(ctes) > 0 {
		score -= 0.2
	}
	if reSubquery.MatchString(s) {
		score -= 0.1
	}
	seen := map[TableRef]bool{}
	add := func(raw string) {
		parts := reSplit.Split(strings.TrimSpace(raw), -1)
		for i := range parts {
			parts[i] = unquote(parts[i])
		}
		var r TableRef
		switch len(parts) {
		case 1:
			r = TableRef{Name: parts[0]}
		default:
			r = TableRef{Schema: parts[len(parts)-2], Name: parts[len(parts)-1]}
		}
		if r.Name == "" || (r.Schema == "" && ctes[strings.ToLower(r.Name)]) {
			return
		}
		key := TableRef{Schema: strings.ToLower(r.Schema), Name: strings.ToLower(r.Name)}
		if !seen[key] {
			seen[key] = true
			refs = append(refs, r)
		}
	}
	for _, loc := range reFrom.FindAllStringSubmatchIndex(s, -1) {
		if loc[4] >= 0 { // followed by "(": a function, not a table
			continue
		}
		add(s[loc[2]:loc[3]])
		rest := s[loc[1]:]
		for {
			m := reMore.FindStringSubmatchIndex(rest)
			if m == nil {
				break
			}
			if m[4] < 0 {
				add(rest[m[2]:m[3]])
			}
			rest = rest[m[1]:]
		}
	}
	if len(refs) == 0 {
		score = 0.3
	}
	if score < 0.3 {
		score = 0.3
	}
	return refs, score
}

func unquote(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 {
		switch {
		case s[0] == '"' && s[len(s)-1] == '"', s[0] == '`' && s[len(s)-1] == '`', s[0] == '[' && s[len(s)-1] == ']':
			return s[1 : len(s)-1]
		}
	}
	return s
}
