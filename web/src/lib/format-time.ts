// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { getFormatRegion } from './format-region'

const UNITS: [Intl.RelativeTimeFormatUnit, number][] = [
  ['year', 365 * 24 * 3600],
  ['month', 30 * 24 * 3600],
  ['week', 7 * 24 * 3600],
  ['day', 24 * 3600],
  ['hour', 3600],
  ['minute', 60],
]

/** "5 minutes ago", "in 2 days", "now" in the given language. */
export function formatRelative(iso: string, language: string, now = Date.now()): string {
  const seconds = (new Date(iso).getTime() - now) / 1000
  const rtf = new Intl.RelativeTimeFormat(language, { numeric: 'auto' })
  for (const [unit, size] of UNITS) {
    if (Math.abs(seconds) >= size) return rtf.format(Math.round(seconds / size), unit)
  }
  return rtf.format(0, 'second')
}

/** Date and time in the person's format region (else their language), e.g. "15 Dec 2026, 20:15". */
export function formatDateTime(iso: string, language: string): string {
  const region = getFormatRegion()
  return new Intl.DateTimeFormat(region === '' ? language : region, {
    dateStyle: 'medium',
    timeStyle: 'short',
  }).format(new Date(iso))
}
