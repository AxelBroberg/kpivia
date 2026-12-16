// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { afterEach, describe, expect, it } from 'vitest'

import i18n, { changeLanguage, detectLanguage } from '.'

afterEach(async () => {
  localStorage.clear()
  await changeLanguage('en')
})

describe('Belgian locales', () => {
  it('fall back to the parent catalogue', async () => {
    await changeLanguage('nl')
    const nl = i18n.t('nav.home')
    for (const [regional, parent] of [
      ['nl-BE', 'nl'],
      ['fr-BE', 'fr'],
      ['de-BE', 'de'],
    ] as const) {
      await changeLanguage(parent)
      const expected = i18n.t('nav.home')
      await changeLanguage(regional)
      expect(i18n.language).toBe(regional)
      expect(i18n.t('nav.home')).toBe(expected)
    }
    expect(nl).not.toBe('Home')
  })

  it('use Belgian formats through Intl', async () => {
    await changeLanguage('nl-BE')
    const date = new Date(Date.UTC(2026, 11, 16, 12))
    expect(new Intl.DateTimeFormat(i18n.language, { timeZone: 'UTC' }).format(date)).toBe(
      '16/12/2026',
    )
    expect(
      new Intl.NumberFormat(i18n.language, { style: 'currency', currency: 'EUR' }).format(1234.5),
    ).toMatch(/1\.234,50/)
  })

  it('are detected from the browser language, falling back to the base language', () => {
    const set = (langs: string[]) =>
      Object.defineProperty(navigator, 'languages', { value: langs, configurable: true })
    localStorage.clear()
    set(['nl-BE', 'en'])
    expect(detectLanguage()).toBe('nl-BE')
    set(['nl-NL'])
    expect(detectLanguage()).toBe('nl')
    set(['fr-CH'])
    expect(detectLanguage()).toBe('fr')
  })
})
