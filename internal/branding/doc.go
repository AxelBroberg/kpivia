// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Package branding stores the instance's white-label settings: product name,
// colours, a font preset, a logo and text added to every email.
//
// The public part (name, colours, font, whether a logo exists) is readable
// without signing in, because the sign-in page and embedded pages need it.
// Fonts are presets of system font stacks, never URLs: the strict CSP forbids
// remote fonts and Kpivia loads nothing from third parties.
package branding
