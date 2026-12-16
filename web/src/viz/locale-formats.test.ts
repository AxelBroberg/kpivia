// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { describe, expect, it } from 'vitest'

import { createTranslator } from './i18n'

const NBSP = new RegExp('[\\u00a0\\u202f]', 'g')
const norm = (s: string) => s.replace(NBSP, ' ')

// Expected values pin the CLDR conventions each supported locale must follow
// (decimal and grouping separators, date order, EUR placement).
const cases = [
  ['en', '1,234.5', '12/16/2026', '€1,234.50'],
  ['sv', '1 234,5', '2026-12-16', '1 234,50 €'],
  ['de', '1.234,5', '16.12.2026', '1.234,50 €'],
  ['fr', '1 234,5', '16/12/2026', '1 234,50 €'],
  ['nl', '1.234,5', '16-12-2026', '€ 1.234,50'],
  ['nl-BE', '1.234,5', '16/12/2026', '€ 1.234,50'],
  ['fr-BE', '1 234,5', '16/12/2026', '1 234,50 €'],
  ['de-BE', '1.234,5', '16.12.2026', '1.234,50 €'],
] as const

describe.each(cases)('formats for %s', (locale, number, date, eur) => {
  const when = new Date(Date.UTC(2026, 11, 16, 12))
  it('formats numbers, dates and EUR amounts', () => {
    expect(norm(new Intl.NumberFormat(locale).format(1234.5))).toBe(number)
    expect(new Intl.DateTimeFormat(locale, { timeZone: 'UTC' }).format(when)).toBe(date)
    expect(
      norm(new Intl.NumberFormat(locale, { style: 'currency', currency: 'EUR' }).format(1234.5)),
    ).toBe(eur)
  })
  it('has chart messages in the language', () => {
    const t = createTranslator(locale)
    expect(t('viz.empty')).toBeTruthy()
    if (locale !== 'en') expect(t('viz.empty')).not.toBe(createTranslator('en')('viz.empty'))
  })
})
