// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

/**
 * Returns `target` if it is a same-origin path, else "/". Prevents open
 * redirects through the ?redirect= parameter of the sign-in page.
 */
export function safeRedirect(target: unknown): string {
  if (typeof target !== 'string' || !target.startsWith('/') || target.startsWith('//')) return '/'
  if (target.includes('\\')) return '/'
  try {
    const url = new URL(target, 'http://kpivia.invalid')
    if (url.origin !== 'http://kpivia.invalid') return '/'
    return url.pathname + url.search + url.hash
  } catch {
    return '/'
  }
}

/** Paths that work without a session; they render without the app shell. */
export const PUBLIC_PATHS = [
  '/login',
  '/setup',
  '/invite',
  '/forgot-password',
  '/reset-password',
  '/digests/preferences',
  // Saved dashboards read without a connection (ADR-0030).
  '/offline',
  // Embedded pages get their identity from the host (ADR-0022).
  '/embed',
  // A public dashboard link: the secret in the path is the credential (ADR-0032).
  '/p',
] as const

export function isPublicPath(pathname: string): boolean {
  return PUBLIC_PATHS.some((p) => pathname === p || pathname.startsWith(`${p}/`))
}
