// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { describe, expect, it } from 'vitest'

import { cleanCrossStyle, cleanFormat, formatOf } from './block-format'
import { borderClasses, crossLayout, zoneStyle } from './cross-style'

describe('cross table layout', () => {
  it('defaults to row totals, separators and no cell lines', () => {
    expect(crossLayout(undefined, true)).toEqual({
      rowTotals: true,
      columnTotals: false,
      separators: true,
      horizontal: false,
      vertical: false,
    })
  })

  it('has no row totals without a column field', () => {
    expect(crossLayout(undefined, false).rowTotals).toBe(false)
    expect(crossLayout({ totals: 'both' }, false)).toMatchObject({
      rowTotals: false,
      columnTotals: true,
    })
  })

  it('reads totals, borders and separators', () => {
    expect(crossLayout({ totals: 'none' }, true)).toMatchObject({
      rowTotals: false,
      columnTotals: false,
    })
    expect(crossLayout({ totals: 'column' }, true)).toMatchObject({
      rowTotals: false,
      columnTotals: true,
    })
    const g = crossLayout({ borders: 'grid', separators: false }, true)
    expect(g).toMatchObject({ horizontal: true, vertical: true, separators: false })
    expect(borderClasses(g, false)).toBe('border-b border-r')
    expect(borderClasses(g, true)).toBe('border-b')
    expect(borderClasses(crossLayout({ borders: 'vertical' }, true), false)).toBe('border-r')
  })
})

describe('cross table zones', () => {
  it('uses the zone default alignment and no colours', () => {
    expect(zoneStyle(undefined, 'body', 'right')).toEqual({
      className: 'text-right',
      css: undefined,
    })
  })

  it('applies bold, italic, alignment and colours of the zone only', () => {
    const style = {
      zones: {
        header: {
          bold: true,
          italic: true,
          align: 'center' as const,
          fill: '#112233',
          color: '#ffffff',
        },
      },
    }
    expect(zoneStyle(style, 'header', 'right')).toEqual({
      className: 'text-center font-bold italic',
      css: { backgroundColor: '#112233', color: '#ffffff' },
    })
    expect(zoneStyle(style, 'body', 'right').css).toBeUndefined()
  })
})

describe('cross style in the block format', () => {
  it('drops invalid and default values', () => {
    expect(cleanCrossStyle({})).toBeUndefined()
    expect(
      cleanCrossStyle({
        borders: 'dashed' as never,
        separators: true,
        zones: { header: { fill: 'red', align: 'justify' as never, bold: false } },
      }),
    ).toBeUndefined()
    expect(
      cleanCrossStyle({
        borders: 'grid',
        totals: 'both',
        separators: false,
        zones: { total: { bold: true, fill: '#abcdef' }, body: {} },
      }),
    ).toEqual({
      borders: 'grid',
      totals: 'both',
      separators: false,
      zones: { total: { bold: true, fill: '#abcdef' } },
    })
  })

  it('is stored with the block format and read back', () => {
    const f = cleanFormat({ crossStyle: { borders: 'horizontal' } })
    expect(f).toEqual({ crossStyle: { borders: 'horizontal' } })
    expect(formatOf({ format: { crossStyle: { borders: 'horizontal' } } })).toEqual(f)
    expect(cleanFormat({ crossStyle: { borders: 'bogus' as never } })).toBeUndefined()
  })
})
