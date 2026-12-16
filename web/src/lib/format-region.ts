// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useSyncExternalStore } from 'react'

/**
 * The region whose conventions format numbers, currencies and dates, kept
 * apart from the interface language: an English interface can show Swedish
 * numbers (`1 234,50`) and ISO-style dates. Empty means "follow the language".
 */
export const FORMAT_REGION_KEY = 'kpivia-format-region'

export const FORMAT_REGIONS = [
  'en-US',
  'en-GB',
  'sv-SE',
  'de-DE',
  'de-CH',
  'fr-FR',
  'fr-CH',
  'nl-NL',
  'nl-BE',
  'nb-NO',
  'da-DK',
  'fi-FI',
] as const

const listeners = new Set<() => void>()

/** The saved region, or '' when none (or an unsupported value) is saved. */
export function getFormatRegion(): string {
  try {
    const v = localStorage.getItem(FORMAT_REGION_KEY) ?? ''
    return (FORMAT_REGIONS as readonly string[]).includes(v) ? v : ''
  } catch {
    return ''
  }
}

export function setFormatRegion(region: string) {
  if (getFormatRegion() === region) return
  try {
    if (region) localStorage.setItem(FORMAT_REGION_KEY, region)
    else localStorage.removeItem(FORMAT_REGION_KEY)
  } catch {
    // Not persisted; the choice still applies until the page is reloaded.
  }
  listeners.forEach((l) => {
    l()
  })
}

function subscribe(cb: () => void) {
  listeners.add(cb)
  return () => {
    listeners.delete(cb)
  }
}

/** Re-renders when the region changes. */
export function useFormatRegion(): string {
  return useSyncExternalStore(subscribe, getFormatRegion, () => '')
}

/** A sample that shows what the region does to numbers, money and dates. */
export function regionExample(region: string): string {
  const day = new Date(Date.UTC(2026, 11, 16))
  const number = new Intl.NumberFormat(region).format(1234567.89)
  const money = new Intl.NumberFormat(region, { style: 'currency', currency: 'EUR' }).format(1234.5)
  const date = new Intl.DateTimeFormat(region, { dateStyle: 'medium', timeZone: 'UTC' }).format(day)
  return `${number} · ${money} · ${date}`
}
