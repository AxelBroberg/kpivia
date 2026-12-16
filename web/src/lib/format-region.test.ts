// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { afterEach, describe, expect, it } from 'vitest'

import { createFormatter } from '@/viz/format'
import { defaultLocale } from '@/viz/i18n'

import { getFormatRegion, regionExample, setFormatRegion } from './format-region'

afterEach(() => {
  setFormatRegion('')
})

describe('format region', () => {
  it('overrides the interface language for numbers only', () => {
    document.documentElement.lang = 'en'
    expect(defaultLocale()).toBe('en')
    setFormatRegion('sv-SE')
    expect(getFormatRegion()).toBe('sv-SE')
    expect(defaultLocale()).toBe('sv-SE')
    const fmt = createFormatter({ name: 'x', type: 'float' }, defaultLocale(), { decimals: 2 })
    expect(fmt(1234.5).replace(/\s/g, ' ')).toBe('1 234,50')
  })

  it('ignores unsupported saved values', () => {
    localStorage.setItem('kpivia-format-region', 'xx-ZZ')
    expect(getFormatRegion()).toBe('')
    localStorage.removeItem('kpivia-format-region')
  })

  it('shows an example for the region', () => {
    expect(regionExample('en-US')).toContain('1,234,567.89')
  })
})
