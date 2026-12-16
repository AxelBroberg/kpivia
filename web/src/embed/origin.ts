// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

/**
 * Origin matching for the embed handshake. The patterns are the host origins
 * the server allows to frame embeds (KPIVIA_EMBED_FRAME_ANCESTORS), where the
 * host name may start with one wildcard label (`https://*.sharepoint.com`).
 * They mirror what the browser enforces for frame-ancestors.
 */
export function originAllowed(origin: string, patterns: readonly string[]): boolean {
  let url: URL
  try {
    url = new URL(origin)
  } catch {
    return false
  }
  // Only a plain origin: no path, credentials or opaque "null" origins.
  if (url.protocol !== 'https:' || url.origin !== origin) return false
  return patterns.some((pattern) => matches(url, pattern))
}

function matches(url: URL, pattern: string): boolean {
  let p: URL
  try {
    p = new URL(pattern.replace('://*.', '://wildcard.'))
  } catch {
    return false
  }
  if (p.protocol !== 'https:' || p.port !== url.port) return false
  if (!pattern.includes('://*.')) return p.hostname === url.hostname
  // *.example.com matches sub.example.com, not example.com or evil-example.com.
  const suffix = p.hostname.slice('wildcard'.length) // ".example.com"
  return url.hostname.endsWith(suffix) && url.hostname.length > suffix.length
}
