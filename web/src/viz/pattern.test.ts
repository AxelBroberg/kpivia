// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { describe, expect, it } from 'vitest'

import { compilePattern, formatWithPattern } from './pattern'

const f = (v: number, p: string, l = 'en-US') => formatWithPattern(v, p, l)?.text

describe('format patterns', () => {
  it('formats digits, grouping and decimals', () => {
    expect(f(1234.567, '#,##0.00')).toBe('1,234.57')
    expect(f(1234.567, '0.0')).toBe('1234.6')
    expect(f(7, '000')).toBe('007')
    expect(f(1234.5, '#,##0.00', 'sv-SE')?.replace(/\s/g, ' ')).toBe('1 234,50')
  })

  it('formats percent and literals', () => {
    expect(f(0.1234, '0.0%')).toBe('12.3%')
    expect(f(1250, '#,##0 "kr"')).toBe('1,250 kr')
    expect(f(5, '"≈"0')).toBe('≈5')
  })

  it('scales by trailing commas', () => {
    expect(f(1_520_000, '0.0,,"M"')).toBe('1.5M')
    expect(f(4200, '0,"k"')).toBe('4k')
  })

  it('picks sections for negative and zero values', () => {
    expect(f(-5, '0;(0)')).toBe('(5)')
    expect(f(0, '0;(0);"–"')).toBe('–')
    expect(f(-5, '0.0')).toBe('-5.0')
  })

  it('reports section colours', () => {
    expect(formatWithPattern(-3, '0;[Red]-0', 'en-US')?.color).toBeDefined()
  })

  it('rejects invalid patterns', () => {
    expect(compilePattern('abc')).toBeNull()
    expect(compilePattern('[Pink]0')).toBeNull()
    expect(compilePattern('0;0;0;0')).toBeNull()
    expect(f(1, '"unterminated')).toBeUndefined()
  })
})
