// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { describe, expect, it } from 'vitest'

import { slices } from './charts/pie'
import { waterfallSteps } from './charts/waterfall'
import { createCellStyler } from './conditional'
import { createVizContext } from './context'
import { computeKpi } from './kpi-data'
import { PALETTES } from './palette'
import { pivot } from './pivot-data'
import { fromRows, toNumber, toTime } from './result'
import { sortedRowOrder } from './table-sort'

const sales = fromRows(
  [
    { name: 'region', type: 'string' },
    { name: 'channel', type: 'string' },
    { name: 'amount', type: 'decimal' },
  ],
  [
    ['North', 'Online', '10.5'],
    ['North', 'Retail', '4'],
    ['South', 'Online', '6'],
    ['South', 'Online', '1'],
    ['West', null, null],
  ],
)

describe('result helpers', () => {
  it('converts cells losslessly where possible', () => {
    expect(toNumber('12.50')).toBe(12.5)
    expect(toNumber('')).toBeNull()
    expect(toNumber('abc')).toBeNull()
    expect(toTime('2026-01-02')).toBe(Date.UTC(2026, 0, 2))
    expect(toTime('2026-01-02T10:00:00+02:00')).toBe(Date.UTC(2026, 0, 2, 8))
  })
})

describe('pivot', () => {
  it('cross-tabulates with totals', () => {
    const p = pivot(sales, ['region'], ['channel'], 'amount')
    expect(p.rowKeys).toEqual([['North'], ['South'], ['West']])
    expect(p.colKeys).toEqual([['Online'], ['Retail'], [null]])
    expect(p.cell(0, 0)).toBe(10.5)
    expect(p.cell(1, 0)).toBe(7)
    expect(p.cell(1, 1)).toBeNull()
    expect(p.rowTotal(0)).toBe(14.5)
    expect(p.colTotal(0)).toBe(17.5)
    expect(p.grandTotal).toBe(21.5)
  })

  it('supports other aggregations', () => {
    expect(pivot(sales, ['region'], [], 'amount', 'avg').cell(1, 0)).toBe(3.5)
    expect(pivot(sales, ['region'], [], 'amount', 'count').cell(2, 0)).toBe(1)
    expect(pivot(sales, ['region'], [], 'amount', 'max').cell(0, 0)).toBe(10.5)
  })
})

describe('conditional formatting', () => {
  const p = PALETTES.light
  it('applies thresholds with status, later rules winning', () => {
    const style = createCellStyler(
      sales,
      [
        { kind: 'threshold', column: 'amount', operator: '>', value: 5, status: 'good' },
        { kind: 'threshold', column: 'amount', operator: '>', value: 10, status: 'critical' },
      ],
      p,
    )
    expect(style(0, 'amount')?.status).toBe('critical')
    expect(style(2, 'amount')?.status).toBe('good')
    expect(style(1, 'amount')).toBeUndefined()
    expect(style(0, 'region')).toBeUndefined()
  })

  it('colours whole rows and matches text and nulls', () => {
    const style = createCellStyler(
      sales,
      [
        {
          kind: 'threshold',
          column: 'region',
          operator: '=',
          value: 'South',
          color: '#ff0000',
          wholeRow: true,
        },
        { kind: 'threshold', column: 'amount', operator: 'isNull', status: 'warning' },
      ],
      p,
    )
    expect(style(2, 'amount')?.background).toBeDefined()
    expect(style(2, 'amount')?.status).toBeUndefined()
    expect(style(4, 'amount')?.status).toBe('warning')
  })

  it('shades a colour scale and draws data bars', () => {
    const style = createCellStyler(
      sales,
      [
        { kind: 'scale', column: 'amount', scale: 'sequential' },
        { kind: 'bar', column: 'amount' },
      ],
      p,
    )
    expect(style(0, 'amount')?.background).not.toBe(style(3, 'amount')?.background)
    expect(style(0, 'amount')?.bar).toEqual({ from: 0, to: 1, negative: false })
  })
})

describe('kpi', () => {
  const series = fromRows(
    [
      { name: 'day', type: 'date' },
      { name: 'users', type: 'integer' },
    ],
    [
      ['2026-01-03', 90],
      ['2026-01-01', 100],
      ['2026-01-02', 120],
    ],
  )
  it('compares the latest period with the previous one', () => {
    const k = computeKpi(series, { dimension: 'day', measures: ['users'] })
    expect(k.value).toBe(90)
    expect(k.reference).toBe(120)
    expect(k.deltaRatio).toBeCloseTo(-0.25)
    expect(k.direction).toBe('down')
    expect(k.good).toBe(false)
    expect(k.trend).toEqual([100, 120, 90])
  })

  it('compares with a target and respects goodDirection', () => {
    const k = computeKpi(series, { measures: ['users'], target: 120, goodDirection: 'down' })
    expect(k.value).toBe(90)
    expect(k.good).toBe(true)
  })
})

describe('waterfall and pie', () => {
  it('computes running totals', () => {
    expect(waterfallSteps([10, -3, null, 5])).toEqual([
      { start: 0, end: 10, delta: 10 },
      { start: 10, end: 7, delta: -3 },
      { start: 7, end: 7, delta: 0 },
      { start: 7, end: 12, delta: 5 },
    ])
  })

  it('folds slices past the eighth into Other', () => {
    const r = fromRows(
      [
        { name: 'k', type: 'string' },
        { name: 'v', type: 'integer' },
      ],
      Array.from({ length: 12 }, (_, i) => [`k${i}`, 12 - i]),
    )
    const ctx = createVizContext(r, {}, { locale: 'en', theme: 'light' })
    const s = slices(ctx, 'k', 'v')
    expect(s).toHaveLength(8)
    expect(s[7]).toMatchObject({ name: 'Other', value: 5 + 4 + 3 + 2 + 1 })
  })
})

describe('table sorting', () => {
  it('sorts numbers, keeps nulls last and is stable', () => {
    expect(sortedRowOrder(sales, { column: 2, dir: 'asc' })).toEqual([3, 1, 2, 0, 4])
    expect(sortedRowOrder(sales, { column: 2, dir: 'desc' })).toEqual([0, 2, 1, 3, 4])
    expect(sortedRowOrder(sales, null)).toEqual([0, 1, 2, 3, 4])
  })
})
