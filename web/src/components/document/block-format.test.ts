// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { describe, expect, it } from 'vitest'

import { cleanFormat, formatOf, MAX_FORMAT_COLUMNS, MAX_FORMAT_RULES } from './block-format'
import { chartFormat } from './block-viz'
import { compatibleChartKinds, STACKING_KINDS } from './chart-kinds'
import { setBlockFormat, type DocumentDefinition } from './model'

const def = (format?: Record<string, unknown>): DocumentDefinition => ({
  schemaVersion: 1,
  queries: [],
  reports: [
    {
      id: 'r1',
      name: 'R',
      layout: 'canvas',
      blocks: [
        {
          id: 'b1',
          type: 'table',
          kind: 'vertical',
          x: 0,
          y: 0,
          w: 100,
          h: 100,
          ...(format ? { format } : {}),
        },
      ],
    },
  ],
})

describe('block format', () => {
  it('keeps the keys of the shared model and drops empty values', () => {
    const f = formatOf({
      format: { striped: true, colour: 'red', conditional: [], valueAxis: {}, showValues: true },
    })
    expect(f).toEqual({ striped: true, showValues: true })
    expect(formatOf(undefined)).toEqual({})
    expect(cleanFormat({})).toBeUndefined()
    expect(cleanFormat({ format: {}, seriesColors: undefined })).toBeUndefined()
  })

  it('applies the limits the server enforces', () => {
    const many = Object.fromEntries(
      Array.from({ length: MAX_FORMAT_COLUMNS + 5 }, (_, i) => [`c${i}`, { decimals: 1 }]),
    )
    const rules = Array.from({ length: MAX_FORMAT_RULES + 3 }, () => ({
      kind: 'bar' as const,
      column: 'a',
    }))
    const f = cleanFormat({ format: many, conditional: rules })
    expect(Object.keys(f?.format ?? {})).toHaveLength(MAX_FORMAT_COLUMNS)
    expect(f?.conditional).toHaveLength(MAX_FORMAT_RULES)
  })

  it('sets and clears the format of one block, and a no-op is the same document', () => {
    const d = def()
    const set = setBlockFormat(d, 'r1', 'b1', { totalsRow: true })
    expect(set.reports[0]?.blocks[0]?.format).toEqual({ totalsRow: true })
    expect(setBlockFormat(set, 'r1', 'b1', { totalsRow: true })).toBe(set)
    const cleared = setBlockFormat(set, 'r1', 'b1', undefined)
    expect(cleared.reports[0]?.blocks[0]).not.toHaveProperty('format')
    expect(setBlockFormat(d, 'r1', 'b1', undefined)).toBe(d)
    expect(setBlockFormat(d, 'r1', 'nope', { totalsRow: true })).toBe(d)
  })

  it('hands a chart only what it draws', () => {
    expect(
      chartFormat({
        format: { revenue: { decimals: 0 } },
        seriesColors: { revenue: '#257de0' },
        legendPosition: 'bottom',
        showLegend: false,
        stack: 'percent',
        striped: true,
        totalsRow: true,
      }),
    ).toEqual({
      format: { revenue: { decimals: 0 } },
      seriesColors: { revenue: '#257de0' },
      legendPosition: 'bottom',
      showLegend: false,
      stack: 'percent',
    })
  })

  it('offers only chart kinds that keep the assigned data', () => {
    const block = (kind: string, assignment: Record<string, string[]>) => ({
      type: 'chart' as const,
      kind,
      assignment,
    })
    const two = compatibleChartKinds(
      block('column', { category: ['a'], series: ['s'], values: ['x', 'y'] }),
    )
    expect(two).toContain('line')
    expect(two).not.toContain('waterfall')
    // Pie has no series slot: it is not offered while a series is assigned.
    expect(two).not.toContain('pie')
    const one = compatibleChartKinds(block('column', { category: ['a'], values: ['x'] }))
    expect(one).toEqual(expect.arrayContaining(['column', 'bar', 'area', 'pie', 'waterfall']))
    expect(compatibleChartKinds({ type: 'table', kind: 'vertical' })).toEqual([])
    expect(STACKING_KINDS.has('line')).toBe(false)
  })
})

describe('numberFontSize', () => {
  it('shrinks longer numbers within 12 to 24 px', async () => {
    const { numberFontSize } = await import('./block-format')
    expect(numberFontSize('9')).toContain('24px')
    expect(numberFontSize('54,374,961')).toBe('clamp(12px, calc(100cqw / 7.50), 24px)')
  })
})
