// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import type { FormatOptions } from './format'

export interface FormatPreset {
  id: string
  options: FormatOptions
}

/** One-tap formats for numeric columns; the panel labels them through i18n. */
export const NUMBER_PRESETS: readonly FormatPreset[] = [
  { id: 'auto', options: {} },
  { id: 'integer', options: { style: 'number', decimals: 0 } },
  { id: 'decimals2', options: { style: 'number', decimals: 2 } },
  { id: 'percent0', options: { style: 'percent', decimals: 0 } },
  { id: 'percent1', options: { style: 'percent', decimals: 1 } },
  { id: 'compact', options: { style: 'compact' } },
  { id: 'sek0', options: { style: 'currency', currency: 'SEK', decimals: 0 } },
  { id: 'eur0', options: { style: 'currency', currency: 'EUR', decimals: 0 } },
  { id: 'usd2', options: { style: 'currency', currency: 'USD', decimals: 2 } },
  { id: 'duration', options: { style: 'duration' } },
]

/** The preset whose options equal `value`, or `custom`. */
export function presetIdOf(value: FormatOptions | undefined): string {
  // The thousands switch is a modifier of a preset, not part of it.
  const v: FormatOptions = { ...value }
  delete v.thousands
  if (v.pattern) return 'custom'
  const keys = (o: FormatOptions) => JSON.stringify(Object.entries(o).sort())
  return NUMBER_PRESETS.find((p) => keys(p.options) === keys(v))?.id ?? 'custom'
}

export const CURRENCIES = ['SEK', 'EUR', 'USD', 'GBP', 'NOK', 'DKK', 'CHF', 'JPY'] as const
