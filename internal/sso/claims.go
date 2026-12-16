// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package sso

import (
	"errors"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/AxelBroberg/kpivia/internal/auth"
)

const (
	maxGroups     = 500
	maxGroupBytes = 256
)

// Identity is what Kpivia takes from an ID token's claims.
type Identity struct {
	Subject       string
	Email         string
	EmailVerified bool
	Name          string
	Groups        []string
	// MFAAsserted: the provider's amr claim names a second factor.
	MFAAsserted bool
}

// GroupRole maps a value of the groups claim to a role.
type GroupRole struct {
	Group string
	Role  string
}

// errNoSubject: a token without a usable sub claim cannot identify anyone.
var errNoSubject = errors.New("sso: token has no subject")

// MapClaims extracts an Identity from the claims of a verified ID token,
// using the claim names configured for the provider.
//
// The standard email_verified claim describes the "email" claim only. When
// the provider is configured to read the address from another claim, the
// address counts as verified only if the administrator says the provider
// vouches for it (trustEmail).
func MapClaims(emailClaim, nameClaim, groupsClaim string, trustEmail bool, claims map[string]any) (Identity, error) {
	var id Identity
	sub, _ := claims["sub"].(string)
	if sub == "" || len(sub) > 255 || !utf8.ValidString(sub) {
		return id, errNoSubject
	}
	id.Subject = sub
	id.Email = strings.TrimSpace(stringClaim(claims, emailClaim))
	if emailClaim == "" || emailClaim == "email" {
		id.EmailVerified = boolClaim(claims["email_verified"])
	} else {
		id.EmailVerified = trustEmail
	}
	id.Name = strings.TrimSpace(stringClaim(claims, nameClaim))
	id.Groups = stringsClaim(lookupClaim(claims, groupsClaim))
	id.MFAAsserted = amrAssertsMFA(stringsClaim(claims["amr"]))
	return id, nil
}

// lookupClaim finds name in claims: an exact key first (claim names may be
// URLs with dots), else a dotted path into nested objects such as
// "realm_access.roles".
func lookupClaim(claims map[string]any, name string) any {
	if v, ok := claims[name]; ok {
		return v
	}
	if !strings.Contains(name, ".") {
		return nil
	}
	var cur any = claims
	for _, part := range strings.Split(name, ".") {
		m, ok := cur.(map[string]any)
		if !ok {
			return nil
		}
		if cur, ok = m[part]; !ok {
			return nil
		}
	}
	return cur
}

func stringClaim(claims map[string]any, name string) string {
	s, _ := lookupClaim(claims, name).(string)
	return s
}

// boolClaim accepts a JSON boolean, and the string "true" that some
// providers send for email_verified.
func boolClaim(v any) bool {
	switch x := v.(type) {
	case bool:
		return x
	case string:
		return strings.EqualFold(x, "true")
	}
	return false
}

// stringsClaim reads a claim that is an array of strings or a single
// string. Other values are ignored; the result is bounded.
func stringsClaim(v any) []string {
	var out []string
	add := func(s string) {
		s = strings.TrimSpace(s)
		if s != "" && len(s) <= maxGroupBytes && utf8.ValidString(s) && len(out) < maxGroups && !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	switch x := v.(type) {
	case string:
		add(x)
	case []any:
		for _, e := range x {
			if s, ok := e.(string); ok {
				add(s)
			}
		}
	}
	return out
}

// amrAssertsMFA reports whether the authentication methods references
// (RFC 8176) include a multi-factor, one-time-password or hardware-key
// method.
func amrAssertsMFA(amr []string) bool {
	for _, m := range amr {
		switch strings.ToLower(m) {
		case "mfa", "otp", "hwk":
			return true
		}
	}
	return false
}

// DesiredRoles returns the roles the mappings grant for groups, sorted and
// without duplicates.
func DesiredRoles(mappings []GroupRole, groups []string) []string {
	var roles []string
	for _, m := range mappings {
		if slices.Contains(groups, m.Group) && !slices.Contains(roles, m.Role) {
			roles = append(roles, m.Role)
		}
	}
	slices.Sort(roles)
	return roles
}

// displayName chooses the name of a provisioned user.
func (id Identity) displayName() string { return auth.NormalisedName(id.Name, id.Email) }

// SafeRedirect returns target if it is a same-origin path, else "/". It has
// the same rules as safeRedirect in web/src/lib/safe-redirect.ts and keeps
// the result free of control characters.
func SafeRedirect(target string) string {
	if len(target) == 0 || len(target) > 2048 || target[0] != '/' || strings.HasPrefix(target, "//") ||
		strings.ContainsAny(target, "\\") {
		return "/"
	}
	for _, r := range target {
		if r < 0x20 || r == 0x7f {
			return "/"
		}
	}
	return target
}
