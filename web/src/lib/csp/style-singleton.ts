// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

/**
 * CSP-safe stand-in for `react-style-singleton` (aliased in vite.config.ts).
 *
 * Radix UI locks page scroll under modals through react-remove-scroll, which
 * injects a runtime <style> element. The Content-Security-Policy
 * (`style-src 'self'`, no 'unsafe-inline') blocks that element and logs a
 * violation on every dialog, sheet and menu. The rules it would add live
 * statically in index.css instead (`body[data-scroll-locked]`), so this
 * module renders nothing.
 */
// The originals take the CSS text as an argument; ignoring it is the point.
export function styleSingleton() {
  return function Style() {
    return null
  }
}

export function styleHookSingleton() {
  return () => undefined
}

export function stylesheetSingleton() {
  return { add: () => undefined, remove: () => undefined }
}
