// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package content

import (
	"encoding/json"
	"fmt"
	"strings"
)

// Limits of document hierarchies (ADR-0029): ordered lists of dimensions a
// viewer drills down through, such as Year > Quarter > Month.
const (
	MaxDocumentHierarchies = 20
	MaxHierarchyLevels     = 10
)

// DocumentHierarchy is a drill hierarchy of a document definition. Levels are
// semantic dimension references (`model.field`), coarsest first.
type DocumentHierarchy struct {
	ID     string   `json:"id"`
	Name   string   `json:"name"`
	Levels []string `json:"levels"`
}

// DocumentHierarchies reads the hierarchies of a stored document definition;
// a definition that cannot be read has none.
func DocumentHierarchies(definition json.RawMessage) []DocumentHierarchy {
	var d struct {
		Hierarchies []DocumentHierarchy `json:"hierarchies"`
	}
	if json.Unmarshal(definition, &d) != nil {
		return nil
	}
	return d.Hierarchies
}

// validateHierarchies checks the hierarchies of a document: unique ids and
// names, between two and MaxHierarchyLevels levels, each level a distinct
// `model.field` reference. Whether a field is a dimension of a model is
// checked when a drill runs, against the stored query (ADR-0007).
func validateHierarchies(d *documentDefinition) error {
	bad := func(format string, a ...any) error {
		return fmt.Errorf("%w: document hierarchies %s", ErrInvalid, fmt.Sprintf(format, a...))
	}
	if len(d.Hierarchies) > MaxDocumentHierarchies {
		return bad("are at most %d", MaxDocumentHierarchies)
	}
	ids, names := map[string]bool{}, map[string]bool{}
	for _, h := range d.Hierarchies {
		if !documentIDPattern.MatchString(h.ID) || ids[h.ID] {
			return bad("need unique ids matching %s", documentIDPattern)
		}
		ids[h.ID] = true
		if h.Name == "" || len(h.Name) > 200 || names[h.Name] {
			return bad("need a unique name of 1 to 200 characters")
		}
		names[h.Name] = true
		if len(h.Levels) < 2 || len(h.Levels) > MaxHierarchyLevels {
			return bad("%q: need between 2 and %d levels", h.Name, MaxHierarchyLevels)
		}
		seen := map[string]bool{}
		for _, l := range h.Levels {
			if !validHierarchyLevel(l) || seen[l] {
				return bad("%q: levels must be distinct dimensions written model.field", h.Name)
			}
			seen[l] = true
		}
	}
	return nil
}

func validHierarchyLevel(l string) bool {
	model, field, ok := strings.Cut(l, ".")
	return ok && model != "" && field != "" && len(l) <= 200 && !strings.HasPrefix(l, mergedItemPrefix) && !strings.ContainsAny(l, " \t\n\"")
}
