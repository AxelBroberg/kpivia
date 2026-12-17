// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { describe, expect, it } from 'vitest'

import {
  createAxisFormatter,
  createFormatter,
  formatDuration,
  formatNumber,
  inferFormat,
  inferGranularity,
} from './format'

describe('thousands switch', () => {
  it('keeps the default grouping when absent and honours true and false', () => {
    expect(formatNumber(1234567.5, {}, 'en-US')).toBe('1,234,568')
    expect(formatNumber(1234567.5, { thousands: true }, 'en-US')).toBe('1,234,568')
    expect(formatNumber(1234567.5, { thousands: false }, 'en-US')).toBe('1234568')
    expect(formatNumber(-1234.5, { thousands: false, decimals: 1 }, 'en-US')).toBe('-1234.5')
    expect(formatNumber(-1234.5, { thousands: true, decimals: 1 }, 'en-US')).toBe('-1,234.5')
  })

  it('uses the separator of the locale', () => {
    expect(formatNumber(1234567, { thousands: true }, 'sv-SE')).toBe('1\u00a0234\u00a0567')
    expect(formatNumber(1234567, { thousands: true }, 'de-DE')).toBe('1.234.567')
    expect(formatNumber(1234567, { thousands: false }, 'de-DE')).toBe('1234567')
    // 1234 is not grouped by Spanish defaults; true forces it.
    expect(formatNumber(1234, { thousands: true }, 'es-ES')).toBe('1.234')
  })

  it('applies to currency and percent', () => {
    expect(
      formatNumber(1234567, { style: 'currency', currency: 'EUR', thousands: false }, 'en-US'),
    ).toBe('€1234567')
    expect(
      formatNumber(1234.5, { style: 'percent', percentIsWhole: true, thousands: false }, 'en-US'),
    ).toBe('1234.5%')
    expect(formatNumber(12345.6, { style: 'percent', percentIsWhole: true }, 'en-US')).toBe(
      '12,345.6%',
    )
  })

  it('lets a custom pattern win and skips compact and duration', () => {
    expect(formatNumber(1234567, { pattern: '#,##0', thousands: false }, 'en-US')).toBe('1,234,567')
    expect(formatNumber(1_520_000, { style: 'compact', thousands: false }, 'en-US')).toBe('1.5M')
    expect(formatNumber(3700, { style: 'duration', thousands: false }, 'en-US')).toBe('1h 1m')
  })

  it('reaches column formatters', () => {
    const f = createFormatter({ name: 'n', type: 'integer' }, 'en-US', { thousands: false })
    expect(f(1234567)).toBe('1234567')
    expect(f(null)).toBe('–')
  })
})

describe('formatNumber', () => {
  it('formats plain numbers by locale', () => {
    expect(formatNumber(1234.567, {}, 'en-US')).toBe('1,235')
    expect(formatNumber(12.345, {}, 'en-US')).toBe('12.35')
    expect(formatNumber(1234.5, { decimals: 1 }, 'sv-SE')).toBe('1 234,5')
  })

  it('formats currency, dropping cents on large amounts', () => {
    expect(formatNumber(1_234_567.89, { style: 'currency', currency: 'EUR' }, 'en-US')).toBe(
      '€1,234,568',
    )
    expect(formatNumber(12.5, { style: 'currency', currency: 'EUR' }, 'en-US')).toBe('€12.50')
    expect(formatNumber(99, { style: 'currency', currency: 'SEK' }, 'sv-SE')).toBe('99,00 kr')
  })

  it('formats ratios and whole numbers as percent', () => {
    expect(formatNumber(0.1234, { style: 'percent' }, 'en-US')).toBe('12.3%')
    expect(formatNumber(12.34, { style: 'percent', percentIsWhole: true }, 'en-US')).toBe('12.3%')
  })

  it('formats compact numbers with prefix and suffix', () => {
    expect(formatNumber(1_520_000, { style: 'compact' }, 'en-US')).toBe('1.5M')
    expect(formatNumber(42, { prefix: '~', suffix: ' pcs' }, 'en-US')).toBe('~42 pcs')
  })
})

describe('formatDuration', () => {
  it.each([
    [7.5, '7.5s'],
    [45, '45s'],
    [125, '2m 5s'],
    [3_720, '1h 2m'],
    [90_000, '1d 1h'],
    [-60, '-1m'],
  ])('%d seconds is %s', (s, out) => {
    expect(formatDuration(s)).toBe(out)
  })
})

describe('dates', () => {
  it('infers the coarsest granularity', () => {
    expect(inferGranularity(['2026-01-01', '2027-01-01'])).toBe('year')
    expect(inferGranularity(['2026-01-01', '2026-04-01'])).toBe('quarter')
    expect(inferGranularity(['2026-01-01', '2026-02-01'])).toBe('month')
    expect(inferGranularity(['2026-01-01', '2026-01-02'])).toBe('day')
    expect(inferGranularity(['2026-01-01T10:00:00Z'])).toBe('hour')
    expect(inferGranularity(['2026-01-01T10:00:30Z'])).toBe('second')
  })

  it('formats dates in UTC by default', () => {
    const f = createFormatter({ name: 'm', type: 'date' }, 'en-US', {}, [
      '2026-03-01',
      '2026-04-01',
    ])
    expect(f('2026-03-01')).toBe('Mar 2026')
    const q = createFormatter({ name: 'q', type: 'date' }, 'en-US', { dateGranularity: 'quarter' })
    expect(q('2026-08-01')).toBe('Q3 2026')
  })

  it('honours a time zone for timestamps', () => {
    const f = createFormatter({ name: 't', type: 'timestamp' }, 'en-GB', {
      dateGranularity: 'hour',
      timeZone: 'Europe/Stockholm',
    })
    expect(f('2026-06-01T10:00:00Z')).toBe('1 Jun, 12:00')
  })
})

describe('createFormatter', () => {
  it('uses semantic hints from the model', () => {
    const f = createFormatter(
      { name: 'amount', type: 'decimal', semantic: { unit: 'currency', currency: 'EUR' } },
      'en-US',
    )
    expect(f('19.90')).toBe('€19.90')
    expect(f(null)).toBe('–')
  })

  it('infers percent and duration from column names', () => {
    expect(inferFormat({ name: 'churn_rate', type: 'float' })).toEqual({ style: 'percent' })
    expect(inferFormat({ name: 'session_duration', type: 'float' })).toEqual({ style: 'duration' })
  })

  it('keeps big integers that arrive as strings', () => {
    const f = createFormatter({ name: 'n', type: 'integer' }, 'en-US')
    expect(f('9007199254740993')).toBe('9,007,199,254,740,992')
  })

  it('formats booleans and text', () => {
    expect(createFormatter({ name: 'b', type: 'boolean' }, 'en')(true)).toBe('✓')
    expect(createFormatter({ name: 's', type: 'string' }, 'en', { nullText: 'n/a' })(null)).toBe(
      'n/a',
    )
  })

  it('makes compact axis labels', () => {
    const cur = createAxisFormatter(
      { name: 'r', type: 'decimal', semantic: { unit: 'currency', currency: 'USD' } },
      'en-US',
    )
    expect(cur(2_500_000)).toBe('$2.5M')
    expect(createAxisFormatter({ name: 'x', type: 'integer' }, 'en-US')(12_000)).toBe('12K')
  })
})

describe('format patterns', () => {
  it('applies a user pattern over the style', () => {
    expect(formatNumber(1234.5, { style: 'currency', pattern: '#,##0.0 "kr"' }, 'en-US')).toBe(
      '1,234.5 kr',
    )
  })

  it('inherits the model field format as a pattern', () => {
    const col = { name: 'x', type: 'float' as const, semantic: { format: '0.0%' } }
    expect(createFormatter(col, 'en-US')(0.256)).toBe('25.6%')
  })
})
