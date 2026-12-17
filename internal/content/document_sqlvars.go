// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package content

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

// MaxSQLVariables bounds the variables one stored SQL query declares.
const MaxSQLVariables = 50

// sqlVariableName is what may stand between the braces of a `{{name}}`.
var sqlVariableName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,63}$`)

// SQLVariable is a `{{name}}` variable that a stored SQL query declares. The
// viewer never supplies the statement or the variable's type: they answer a
// prompt (Prompt names it) and the server binds the checked value as a
// parameter. Without an answer the Default is used.
type SQLVariable struct {
	Name    string          `json:"name"`
	Type    string          `json:"type"` // text, number, date or boolean
	Default json.RawMessage `json:"default"`
	// Prompt is the id of the document prompt whose answer is the value.
	Prompt string `json:"prompt"`
}

// SQLPlaceholder is one `{{name}}` of a statement, outside literals and
// comments; Start and End are byte offsets of the whole placeholder.
type SQLPlaceholder struct {
	Name       string
	Start, End int
}

// ScanSQLPlaceholders finds the `{{name}}` placeholders of a statement. Text
// inside string literals, quoted identifiers, dollar-quoted strings and
// comments is not scanned, because a value bound there would be text and not
// a parameter; the names found there are returned in hidden so that saving
// can refuse them.
func ScanSQLPlaceholders(sql string) (found []SQLPlaceholder, hidden []string) {
	n := len(sql)
	skipTo := func(i int, end string) int {
		if j := strings.Index(sql[i:], end); j >= 0 {
			return i + j + len(end)
		}
		return n
	}
	note := func(from, to int) {
		for _, m := range placeholderPattern.FindAllStringSubmatch(sql[from:to], -1) {
			hidden = append(hidden, m[1])
		}
	}
	for i := 0; i < n; {
		c := sql[i]
		var end int
		switch {
		case c == '{' && strings.HasPrefix(sql[i:], "{{"):
			if m := placeholderPattern.FindStringSubmatchIndex(sql[i:]); m != nil && m[0] == 0 {
				found = append(found, SQLPlaceholder{Name: sql[i+m[2] : i+m[3]], Start: i, End: i + m[1]})
				i += m[1]
				continue
			}
			i++
			continue
		case c == '\'' || c == '"' || c == '`':
			// A doubled quote stays inside the literal.
			end = i + 1
			for end < n {
				if sql[end] == c {
					if end+1 < n && sql[end+1] == c {
						end += 2
						continue
					}
					end++
					break
				}
				end++
			}
		case c == '-' && strings.HasPrefix(sql[i:], "--"):
			end = skipTo(i, "\n")
		case c == '/' && strings.HasPrefix(sql[i:], "/*"):
			end = skipTo(i+2, "*/")
		case c == '$':
			tag := dollarTag(sql[i:])
			if tag == "" {
				i++
				continue
			}
			end = skipTo(i+len(tag), tag)
		default:
			i++
			continue
		}
		note(i, end)
		i = end
	}
	return found, hidden
}

var placeholderPattern = regexp.MustCompile(`\{\{\s*([A-Za-z_][A-Za-z0-9_]*)\s*\}\}`)

// dollarTag returns the opening tag ($$ or $name$) of a dollar-quoted string
// at the start of s, or "".
func dollarTag(s string) string {
	for i := 1; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '$':
			return s[:i+1]
		case c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || i > 1 && c >= '0' && c <= '9':
		default:
			return ""
		}
	}
	return ""
}

// SQLVariables reads the variables a stored SQL query object declares.
func SQLVariables(query json.RawMessage) []SQLVariable {
	var q struct {
		Variables []SQLVariable `json:"variables"`
	}
	if json.Unmarshal(query, &q) != nil {
		return nil
	}
	return q.Variables
}

// validateSQLQuery checks the variables of a stored SQL query: every
// `{{name}}` of the statement is declared, every declaration is used, types
// and defaults fit, and a prompt link names a single-valued prompt of the
// same type. A variable needs a default or a prompt, or the query could
// never run.
func validateSQLQuery(queryJSON json.RawMessage, prompts map[string]DocumentPrompt) error {
	var q struct {
		Kind      string          `json:"kind"`
		SQL       string          `json:"sql"`
		Variables json.RawMessage `json:"variables"`
	}
	if json.Unmarshal(queryJSON, &q) != nil || q.Kind != "sql" {
		return nil
	}
	bad := func(format string, a ...any) error {
		return fmt.Errorf("%w: document SQL %s", ErrInvalid, fmt.Sprintf(format, a...))
	}
	var vars []SQLVariable
	if len(q.Variables) > 0 && string(q.Variables) != "null" {
		if json.Unmarshal(q.Variables, &vars) != nil {
			return bad("variables must be a list of objects")
		}
	}
	if len(vars) > MaxSQLVariables {
		return bad("variables are limited to %d per query", MaxSQLVariables)
	}
	found, hidden := ScanSQLPlaceholders(q.SQL)
	if len(hidden) > 0 {
		return bad("variable {{%s}} is inside a string, quoted name or comment; put it where a value goes", hidden[0])
	}
	used := map[string]bool{}
	for _, f := range found {
		used[f.Name] = true
	}
	declared := map[string]bool{}
	for _, v := range vars {
		if !sqlVariableName.MatchString(v.Name) {
			return bad("variable names are letters, digits and underscores, starting with a letter or underscore")
		}
		if declared[v.Name] {
			return bad("variable %s is declared twice", v.Name)
		}
		declared[v.Name] = true
		if !used[v.Name] {
			return bad("variable %s is declared but not used in the statement", v.Name)
		}
		if !promptTypes[v.Type] {
			return bad("variable %s: type must be text, number, date or boolean", v.Name)
		}
		hasDefault := len(v.Default) > 0 && string(v.Default) != "null"
		if hasDefault {
			if _, err := CheckPromptValue(v.Type, v.Default); err != nil {
				return bad("variable %s: default %v", v.Name, err)
			}
		}
		if v.Prompt != "" {
			p, ok := prompts[v.Prompt]
			switch {
			case !ok:
				return bad("variable %s refers to an unknown prompt", v.Name)
			case p.Multi || p.Type != v.Type:
				return bad("variable %s needs a prompt of the same type that takes one value", v.Name)
			}
		} else if !hasDefault {
			return bad("variable %s needs a default or a prompt", v.Name)
		}
	}
	for name := range used {
		if !declared[name] {
			return bad("variable {{%s}} is used but not declared", name)
		}
	}
	return nil
}
