// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package scim

import (
	"errors"
	"fmt"
	"strings"
)

// patchError is a rejected PATCH: scimType is the RFC 7644 error type.
type patchError struct {
	scimType string
	detail   string
}

func (e *patchError) Error() string { return e.detail }

func invalidValue(format string, args ...any) error {
	return &patchError{scimType: "invalidValue", detail: fmt.Sprintf(format, args...)}
}

func invalidPath(format string, args ...any) error {
	return &patchError{scimType: "invalidPath", detail: fmt.Sprintf(format, args...)}
}

// patchOp is one operation of a PATCH request.
type patchOp struct {
	op    string // add, replace or remove
	path  string
	value any
}

// parsePatch extracts the operations of a PATCH body whose keys are already
// lower-cased. Operation names are case-insensitive ("Replace" from Entra).
func parsePatch(body map[string]any) ([]patchOp, error) {
	raw, ok := body["operations"].([]any)
	if !ok || len(raw) == 0 {
		return nil, &patchError{scimType: "invalidSyntax", detail: "A PATCH request needs a non-empty Operations array."}
	}
	if len(raw) > 100 {
		return nil, &patchError{scimType: "tooMany", detail: "A PATCH request may contain at most 100 operations."}
	}
	ops := make([]patchOp, 0, len(raw))
	for _, r := range raw {
		m, ok := r.(map[string]any)
		if !ok {
			return nil, &patchError{scimType: "invalidSyntax", detail: "Every operation must be an object."}
		}
		name, _ := m["op"].(string)
		name = strings.ToLower(strings.TrimSpace(name))
		if name != "add" && name != "replace" && name != "remove" {
			return nil, &patchError{scimType: "invalidSyntax", detail: "The operation must be add, replace or remove."}
		}
		path, _ := m["path"].(string)
		ops = append(ops, patchOp{op: name, path: strings.TrimSpace(path), value: m["value"]})
	}
	return ops, nil
}

// attrPath is a parsed PATCH path (RFC 7644 section 3.5.2).
type attrPath struct {
	attr   string // lower-cased
	sub    string // lower-cased sub-attribute, if any
	filter Filter // attr[filter], if any
	// foreign is an attribute of an extension schema; Kpivia ignores those.
	foreign bool
}

var coreURNs = []string{
	"urn:ietf:params:scim:schemas:core:2.0:user:",
	"urn:ietf:params:scim:schemas:core:2.0:group:",
}

func parsePath(p string) (attrPath, error) {
	var out attrPath
	lp := strings.ToLower(p)
	for _, u := range coreURNs {
		if strings.HasPrefix(lp, u) {
			p, lp = p[len(u):], lp[len(u):]
			break
		}
	}
	if strings.HasPrefix(lp, "urn:") {
		out.foreign = true
		return out, nil
	}
	i := strings.IndexAny(p, "[.")
	if i < 0 {
		out.attr = lp
		return out, validAttr(out)
	}
	out.attr = lp[:i]
	rest := p[i:]
	if rest[0] == '[' {
		end := closingBracket(rest)
		if end < 0 {
			return out, invalidPath("The path %q has an unbalanced [.", p)
		}
		f, err := ParseFilter(rest[1:end])
		if err != nil {
			return out, invalidPath("The path filter of %q is invalid.", p)
		}
		out.filter = f
		rest = rest[end+1:]
	}
	if rest != "" {
		if rest[0] != '.' || len(rest) == 1 {
			return out, invalidPath("The path %q is invalid.", p)
		}
		out.sub = strings.ToLower(rest[1:])
	}
	return out, validAttr(out)
}

func validAttr(p attrPath) error {
	if p.attr == "" || strings.ContainsAny(p.attr, " \"()") || strings.Contains(p.sub, ".") {
		return invalidPath("The attribute path is invalid.")
	}
	return nil
}

// closingBracket returns the index of the ] that closes the [ at s[0],
// skipping brackets inside quoted strings.
func closingBracket(s string) int {
	inStr := false
	for i := 1; i < len(s); i++ {
		switch {
		case s[i] == '\\' && inStr:
			i++
		case s[i] == '"':
			inStr = !inStr
		case s[i] == ']' && !inStr:
			return i
		}
	}
	return -1
}

// flatten turns a path-less value object into (path, value) pairs. Entra
// sends both nested objects and dotted keys.
func flatten(op patchOp, fn func(path string, value any) error) error {
	m, ok := op.value.(map[string]any)
	if !ok {
		return invalidValue("An operation without a path needs an object as its value.")
	}
	for k, v := range m {
		if err := fn(k, v); err != nil {
			return err
		}
	}
	return nil
}

// asBool accepts what Entra sends for active: a boolean or the strings
// "True" and "False" in any case.
func asBool(v any) (bool, error) {
	switch x := v.(type) {
	case bool:
		return x, nil
	case string:
		switch strings.ToLower(strings.TrimSpace(x)) {
		case "true":
			return true, nil
		case "false":
			return false, nil
		}
	}
	return false, invalidValue("The value must be true or false.")
}

func asString(v any) (string, error) {
	s, ok := v.(string)
	if !ok {
		return "", invalidValue("The value must be a string.")
	}
	return s, nil
}

// userChange is the effect of a PATCH or PUT on a person. Nil fields are
// unchanged. Attributes Kpivia does not store are ignored (RFC 7644 allows
// a service provider to ignore what it does not support, and Entra sends
// whatever the administrator mapped).
type userChange struct {
	userName    *string
	externalID  *string
	displayName *string
	formatted   *string
	given       *string
	family      *string
	email       *string
	active      *bool
}

// applyOps applies PATCH operations in order.
func (c *userChange) applyOps(ops []patchOp) error {
	for _, op := range ops {
		if op.path == "" {
			if op.op == "remove" {
				return &patchError{scimType: "noTarget", detail: "A remove operation needs a path."}
			}
			if err := flatten(op, func(k string, v any) error { return c.applyPath(op.op, k, v) }); err != nil {
				return err
			}
			continue
		}
		if err := c.applyPath(op.op, op.path, op.value); err != nil {
			return err
		}
	}
	return nil
}

func (c *userChange) applyPath(op, rawPath string, value any) error {
	p, err := parsePath(rawPath)
	if err != nil {
		return err
	}
	if p.foreign {
		return nil
	}
	remove := op == "remove"
	switch p.attr {
	case "username":
		if remove {
			return nil // required; nothing to remove
		}
		s, err := asString(value)
		if err != nil {
			return err
		}
		c.userName = &s
	case "externalid":
		s := ""
		if !remove {
			if s, err = asString(value); err != nil {
				return err
			}
		}
		c.externalID = &s
	case "displayname":
		if remove {
			return nil
		}
		s, err := asString(value)
		if err != nil {
			return err
		}
		c.displayName = &s
	case "name":
		if remove {
			return nil
		}
		return c.applyName(p.sub, value)
	case "emails":
		if remove {
			return nil
		}
		return c.applyEmail(p, value)
	case "active":
		if remove {
			return invalidValue("The active attribute cannot be removed.")
		}
		b, err := asBool(value)
		if err != nil {
			return err
		}
		c.active = &b
	}
	return nil
}

func (c *userChange) applyName(sub string, value any) error {
	set := func(sub string, v any) error {
		s, ok := v.(string)
		if !ok {
			if v == nil {
				return nil
			}
			return invalidValue("The name must be a string.")
		}
		switch sub {
		case "givenname":
			c.given = &s
		case "familyname":
			c.family = &s
		case "formatted":
			c.formatted = &s
		}
		return nil
	}
	if sub != "" {
		return set(sub, value)
	}
	m, ok := value.(map[string]any)
	if !ok {
		return invalidValue("The name must be an object.")
	}
	for k, v := range m {
		if err := set(k, v); err != nil {
			return err
		}
	}
	return nil
}

// workEmail is what a "work" email looks like to a path filter such as
// emails[type eq "work"].
var workEmail = map[string]any{"type": "work", "primary": true}

func (c *userChange) applyEmail(p attrPath, value any) error {
	if p.filter != nil && !p.filter.Match(workEmail) {
		return nil // some other kind of address
	}
	pick := func(v any) {
		if s, ok := v.(string); ok && s != "" {
			c.email = &s
		}
	}
	if p.sub != "" {
		if p.sub == "value" {
			pick(value)
		}
		return nil
	}
	var list []any
	switch x := value.(type) {
	case []any:
		list = x
	case map[string]any:
		list = []any{x}
	default:
		return invalidValue("The emails must be an array of objects.")
	}
	var first, work string
	for _, e := range list {
		m, ok := e.(map[string]any)
		if !ok {
			return invalidValue("Every email must be an object.")
		}
		v, _ := m["value"].(string)
		if v == "" {
			continue
		}
		if first == "" {
			first = v
		}
		if t, _ := m["type"].(string); strings.EqualFold(t, "work") {
			work = v
		}
		if pr, _ := m["primary"].(bool); pr && work == "" {
			work = v
		}
	}
	if work != "" {
		pick(work)
	} else {
		pick(first)
	}
	return nil
}

// displayNameOf composes the display name from the parts a client sent.
func (c *userChange) displayNameOf() (string, bool) {
	switch {
	case c.displayName != nil && strings.TrimSpace(*c.displayName) != "":
		return *c.displayName, true
	case c.formatted != nil && strings.TrimSpace(*c.formatted) != "":
		return *c.formatted, true
	case c.given != nil && c.family != nil && strings.TrimSpace(*c.given+" "+*c.family) != "":
		return *c.given + " " + *c.family, true
	}
	return "", false
}

// member is a member of a group in a PATCH being applied.
type member struct {
	value   string // user id
	display string
}

// groupChange is the state of a group while a PATCH or PUT is applied.
type groupChange struct {
	displayName *string
	externalID  *string
	members     []member
	// membersTouched says whether any operation addressed the members.
	membersTouched bool
}

func (g *groupChange) applyOps(ops []patchOp) error {
	for _, op := range ops {
		if op.path == "" {
			if op.op == "remove" {
				return &patchError{scimType: "noTarget", detail: "A remove operation needs a path."}
			}
			if err := flatten(op, func(k string, v any) error { return g.applyPath(op.op, k, v) }); err != nil {
				return err
			}
			continue
		}
		if err := g.applyPath(op.op, op.path, op.value); err != nil {
			return err
		}
	}
	return nil
}

func (g *groupChange) applyPath(op, rawPath string, value any) error {
	p, err := parsePath(rawPath)
	if err != nil {
		return err
	}
	if p.foreign {
		return nil
	}
	switch p.attr {
	case "displayname":
		if op == "remove" {
			return invalidValue("The displayName cannot be removed.")
		}
		s, err := asString(value)
		if err != nil {
			return err
		}
		g.displayName = &s
	case "externalid":
		s := ""
		if op != "remove" {
			if s, err = asString(value); err != nil {
				return err
			}
		}
		g.externalID = &s
	case "members":
		return g.applyMembers(op, p, value)
	}
	return nil
}

func memberValues(v any) ([]member, error) {
	var list []any
	switch x := v.(type) {
	case nil:
		return nil, nil
	case []any:
		list = x
	case map[string]any:
		list = []any{x}
	default:
		return nil, invalidValue("The members must be an array of objects with a value.")
	}
	out := make([]member, 0, len(list))
	for _, e := range list {
		m, ok := e.(map[string]any)
		if !ok {
			return nil, invalidValue("Every member must be an object with a value.")
		}
		s, ok := m["value"].(string)
		if !ok || s == "" {
			return nil, invalidValue("Every member needs a value (the user's id).")
		}
		d, _ := m["display"].(string)
		out = append(out, member{value: s, display: d})
	}
	return out, nil
}

func (g *groupChange) applyMembers(op string, p attrPath, value any) error {
	g.membersTouched = true
	if p.sub != "" {
		return nil // for example members[value eq "x"].display: read-only
	}
	switch op {
	case "remove":
		if p.filter != nil {
			kept := g.members[:0:0]
			for _, m := range g.members {
				if !p.filter.Match(map[string]any{"value": m.value, "display": m.display}) {
					kept = append(kept, m)
				}
			}
			g.members = kept
			return nil
		}
		vals, err := memberValues(value)
		if err != nil {
			return err
		}
		if len(vals) == 0 {
			g.members = nil // "remove members" without a value removes them all
			return nil
		}
		g.remove(vals)
	case "add":
		vals, err := memberValues(value)
		if err != nil {
			return err
		}
		g.add(vals)
	case "replace":
		vals, err := memberValues(value)
		if err != nil {
			return err
		}
		g.members = nil
		g.add(vals)
	}
	return nil
}

func (g *groupChange) add(vals []member) {
	for _, v := range vals {
		dup := false
		for _, m := range g.members {
			if strings.EqualFold(m.value, v.value) {
				dup = true
				break
			}
		}
		if !dup {
			g.members = append(g.members, v)
		}
	}
}

func (g *groupChange) remove(vals []member) {
	kept := g.members[:0:0]
	for _, m := range g.members {
		drop := false
		for _, v := range vals {
			if strings.EqualFold(m.value, v.value) {
				drop = true
				break
			}
		}
		if !drop {
			kept = append(kept, m)
		}
	}
	g.members = kept
}

// asPatchError returns the patch error in err's chain.
func asPatchError(err error) (*patchError, bool) {
	var pe *patchError
	if errors.As(err, &pe) {
		return pe, true
	}
	return nil, false
}
