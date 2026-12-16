// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package config

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// frameAncestorPresets are the names that KPIVIA_EMBED_FRAME_ANCESTORS
// accepts besides origins. They cover the Microsoft hosts that frame apps in
// every tenant. SharePoint sites are tenant specific and must be listed as
// origins (https://contoso.sharepoint.com); sovereign clouds likewise.
var frameAncestorPresets = map[string][]string{
	// teams: the Teams clients (web, desktop and mobile web views).
	"teams": {
		"https://teams.microsoft.com",
		"https://*.teams.microsoft.com",
		"https://teams.cloud.microsoft",
		"https://*.teams.cloud.microsoft",
	},
	// office: Microsoft 365 hosts that run Teams and Outlook apps.
	"office": {
		"https://*.office.com",
		"https://*.microsoft365.com",
		"https://outlook.office365.com",
		"https://outlook.cloud.microsoft",
		"https://m365.cloud.microsoft",
	},
}

// maxFrameAncestors bounds the allow-list so the header stays small.
const maxFrameAncestors = 50

// ExpandFrameAncestorPresets replaces preset names with their origins and
// drops duplicates, keeping the order of first appearance. Unknown values
// pass through for ValidateFrameAncestor to reject.
func ExpandFrameAncestorPresets(items []string) []string {
	var out []string
	for _, item := range items {
		list := []string{item}
		if preset, ok := frameAncestorPresets[strings.ToLower(item)]; ok {
			list = preset
		}
		for _, v := range list {
			if !slices.Contains(out, v) {
				out = append(out, v)
			}
		}
	}
	return out
}

// ValidateFrameAncestor accepts one CSP frame-ancestors source that is safe
// to allow-list: an https origin (scheme, host and optional port, nothing
// else) whose host may start with one wildcard label ("*.sharepoint.com").
// A bare wildcard, keywords such as 'self', schemes alone, paths, query
// strings and credentials are rejected: the list is an explicit decision of
// the operator and must never allow framing by arbitrary sites.
func ValidateFrameAncestor(s string) error {
	bad := func(format string, args ...any) error {
		return fmt.Errorf("frame ancestor %q: %s", s, fmt.Sprintf(format, args...))
	}
	if s == "" || len(s) > 253 {
		return bad("must be an https origin such as https://contoso.sharepoint.com")
	}
	rest, ok := strings.CutPrefix(s, "https://")
	if !ok {
		return bad("must start with https:// (or be a preset: teams, office)")
	}
	if strings.ContainsAny(rest, "/?#@\\ \t\r\n;,'\"") {
		return bad("must be an origin only: no path, query, credentials or spaces")
	}
	host, port, hasPort := strings.Cut(rest, ":")
	if hasPort {
		n, err := strconv.Atoi(port)
		if err != nil || n < 1 || n > 65535 || port != strconv.Itoa(n) {
			return bad("invalid port")
		}
	}
	if host == "" {
		return bad("has no host")
	}
	wildcard := false
	if h, ok := strings.CutPrefix(host, "*."); ok {
		wildcard, host = true, h
	}
	labels := strings.Split(host, ".")
	// Two labels at least, also after a wildcard (*.sharepoint.com), so that
	// "*.com" never matches a whole top-level domain.
	if len(labels) < 2 && host != "localhost" {
		if wildcard {
			return bad("a wildcard needs at least two labels after it, like *.sharepoint.com")
		}
		return bad("host must be a fully qualified domain name")
	}
	for _, l := range labels {
		if l == "" || len(l) > 63 || l[0] == '-' || l[len(l)-1] == '-' {
			return bad("invalid host name")
		}
		for _, r := range l {
			if (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '-' {
				return bad("host must be lower case letters, digits, hyphens and dots")
			}
		}
	}
	return nil
}

// ErrTooManyFrameAncestors is returned by CheckFrameAncestors.
var ErrTooManyFrameAncestors = errors.New("too many frame ancestors")

// CheckFrameAncestors validates a whole list.
func CheckFrameAncestors(items []string) error {
	if len(items) > maxFrameAncestors {
		return fmt.Errorf("%w: at most %d", ErrTooManyFrameAncestors, maxFrameAncestors)
	}
	for _, it := range items {
		if err := ValidateFrameAncestor(it); err != nil {
			return err
		}
	}
	return nil
}
