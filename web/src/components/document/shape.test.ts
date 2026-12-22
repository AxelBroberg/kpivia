// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { describe, expect, it } from 'vitest'

import { fromRows } from '@/viz/result'
import type { QueryResult } from '@/viz/types'

import {
  applyRanking,
  rankGroups,
  applySorts,
  crossColumnOrder,
  crossRowOrder,
  headerRuns,
  clearSort,
  filterToValue,
  moveSort,
  sectionValues,
  setSortDir,
  shapeResult,
  sortOf,
} from './shape'

const sales: QueryResult = fromRows(
  [
    { name: 'region', type: 'string', semantic: { role: 'dimension' } },
    { name: 'channel', type: 'string', semantic: { role: 'dimension' } },
    { name: 'revenue', type: 'decimal', semantic: { role: 'measure' } },
  ],
  [
    ['south', 'web', '20.5'],
    ['north', 'shop', '100'],
    ['north', 'web', '9'],
    ['east', 'web', null],
    ['west', 'shop', '1000'],
  ],
)

const col = (r: QueryResult, name: string) => r.data[r.columns.findIndex((c) => c.name === name)]

describe('applySorts', () => {
  it('sorts text ascending and descending', () => {
    expect(col(applySorts(sales, [{ field: 'region', dir: 'asc' }]), 'region')).toEqual([
      'east',
      'north',
      'north',
      'south',
      'west',
    ])
    expect(col(applySorts(sales, [{ field: 'region', dir: 'desc' }]), 'region')).toEqual([
      'west',
      'south',
      'north',
      'north',
      'east',
    ])
  })

  it('sorts measures as numbers, not text, and keeps missing values last in both directions', () => {
    expect(col(applySorts(sales, [{ field: 'revenue', dir: 'asc' }]), 'revenue')).toEqual([
      '9',
      '20.5',
      '100',
      '1000',
      null,
    ])
    expect(col(applySorts(sales, [{ field: 'revenue', dir: 'desc' }]), 'revenue')).toEqual([
      '1000',
      '100',
      '20.5',
      '9',
      null,
    ])
  })

  it('orders several sorts by priority and keeps whole rows together', () => {
    const r = applySorts(sales, [
      { field: 'region', dir: 'asc' },
      { field: 'revenue', dir: 'desc' },
    ])
    expect(col(r, 'region')).toEqual(['east', 'north', 'north', 'south', 'west'])
    expect(col(r, 'revenue')).toEqual([null, '100', '9', '20.5', '1000'])
    expect(col(r, 'channel')).toEqual(['web', 'shop', 'web', 'web', 'shop'])
    expect(r.rowCount).toBe(5)
  })

  it('is stable, ignores unknown fields and does not touch the input', () => {
    const before = JSON.stringify(sales)
    expect(applySorts(sales, [{ field: 'nope', dir: 'asc' }])).toBe(sales)
    expect(applySorts(sales, undefined)).toBe(sales)
    expect(col(applySorts(sales, [{ field: 'channel', dir: 'asc' }]), 'region')).toEqual([
      'north',
      'west',
      'south',
      'north',
      'east',
    ])
    expect(JSON.stringify(sales)).toBe(before)
  })
})

describe('applyRanking', () => {
  it('keeps the top N by a measure, best first', () => {
    const r = applyRanking(sales, { measure: 'revenue', n: 2, order: 'top' })
    expect(col(r, 'revenue')).toEqual(['1000', '100'])
    expect(col(r, 'region')).toEqual(['west', 'north'])
    expect(r.rowCount).toBe(2)
  })

  it('keeps the bottom N and skips rows without a value', () => {
    const r = applyRanking(sales, { measure: 'revenue', n: 2, order: 'bottom' })
    expect(col(r, 'revenue')).toEqual(['9', '20.5'])
  })

  it('returns everything for an unknown measure and handles N above the row count', () => {
    expect(applyRanking(sales, { measure: 'x', n: 2, order: 'top' })).toBe(sales)
    expect(applyRanking(sales, undefined)).toBe(sales)
    expect(applyRanking(sales, { measure: 'revenue', n: 99, order: 'top' }).rowCount).toBe(4)
  })

  it('ranks first, then sorts the survivors', () => {
    const r = shapeResult(sales, {
      ranking: { measure: 'revenue', n: 3, order: 'top' },
      sorts: [{ field: 'region', dir: 'asc' }],
    })
    expect(col(r, 'region')).toEqual(['north', 'south', 'west'])
  })
})

describe('applyRanking by group', () => {
  const teu = fromRows(
    [
      { name: 'port', type: 'string' },
      { name: 'year', type: 'string' },
      { name: 'teu', type: 'integer' },
    ],
    [
      ['A', '2025', 9],
      ['B', '2025', 6],
      ['B', '2026', 6],
      ['C', '2025', 1],
      ['D', '2025', null],
    ],
  )
  const ports = (r: typeof teu) => r.data[0]

  it('ranks the sum per group and keeps every row of a kept group', () => {
    const top = applyRanking(teu, { measure: 'teu', n: 2, order: 'top' }, ['port'])
    expect(ports(top)).toEqual(['B', 'B', 'A'])
    const bottom = applyRanking(teu, { measure: 'teu', n: 2, order: 'bottom' }, ['port'])
    expect(ports(bottom)).toEqual(['C', 'A'])
  })

  it('ranks single rows when asked to or when nothing groups them', () => {
    const by = { measure: 'teu', n: 2, order: 'top' } as const
    expect(ports(applyRanking(teu, { ...by, by: 'rows' }, ['port']))).toEqual(['A', 'B'])
    expect(ports(applyRanking(teu, by))).toEqual(['A', 'B'])
  })

  it('groups by categories, cross table rows or the dimensions of a table', () => {
    const measure = (f: string) => f === 'teu'
    const slots = { category: ['port'], rows: ['year'], fields: ['port', 'teu'] }
    expect(rankGroups({ type: 'chart', kind: 'column' }, slots, measure)).toEqual(['port'])
    expect(rankGroups({ type: 'table', kind: 'cross' }, slots, measure)).toEqual(['year'])
    expect(rankGroups({ type: 'table', kind: 'vertical' }, slots, measure)).toEqual(['port'])
  })
})

describe('applyRanking with Others', () => {
  const ports = fromRows(
    [
      { name: 'port', type: 'string' },
      { name: 'year', type: 'string' },
      { name: 'teu', type: 'integer' },
      { name: 'rate', type: 'decimal', semantic: { combine: 'none' } },
      { name: 'peak', type: 'integer', semantic: { combine: 'max' } },
    ],
    [
      ['A', '2025', 90, 1, 5],
      ['B', '2025', 6, 2, 7],
      ['C', '2025', 3, 3, 9],
      ['C', '2026', 1, 3, 2],
    ],
  )
  const ranking = { measure: 'teu', n: 10, order: 'atLeast', min: 10, others: true } as const
  const others = { label: 'Others', split: ['year'] }
  const rows = (r: typeof ports) =>
    Array.from({ length: r.rowCount }, (_, i) => r.data.map((col) => col[i]))

  it('keeps groups from the threshold up and combines the rest as each measure allows', () => {
    const r = applyRanking(ports, ranking, ['port'], others)
    expect(rows(r)).toEqual([
      ['A', '2025', 90, 1, 5],
      ['Others', '2025', 9, null, 9],
      ['Others', '2026', 1, null, 2],
    ])
  })

  it('judges single rows when ranking rows', () => {
    const r = applyRanking(ports, { ...ranking, min: 6, by: 'rows' }, ['port'], {
      label: 'Others',
      split: [],
    })
    expect(r.data[0]).toEqual(['A', 'B', 'Others'])
    expect(r.data[2]).toEqual([90, 6, 4])
  })

  it('gathers what Top N leaves out and keeps Others last whatever the sorts say', () => {
    const r = shapeResult(
      ports,
      {
        ranking: { measure: 'teu', n: 2, order: 'top', others: true },
        sorts: [{ field: 'port', dir: 'desc' }],
      },
      ['port'],
      others,
    )
    expect(r.data[0]).toEqual(['B', 'A', 'Others', 'Others'])
  })

  it('only filters when Others is off', () => {
    const r = applyRanking(ports, { ...ranking, others: false }, ['port'], others)
    expect(r.data[0]).toEqual(['A'])
  })
})

describe('sort list edits', () => {
  it('adds new sorts last, changes a direction in place and clears', () => {
    let s = setSortDir(undefined, 'a', 'asc')
    s = setSortDir(s, 'b', 'desc')
    s = setSortDir(s, 'a', 'desc')
    expect(s).toEqual([
      { field: 'a', dir: 'desc' },
      { field: 'b', dir: 'desc' },
    ])
    expect(sortOf(s, 'b')).toEqual({ dir: 'desc', position: 2 })
    expect(sortOf(s, 'z')).toBeUndefined()
    expect(clearSort(s, 'a')).toEqual([{ field: 'b', dir: 'desc' }])
  })

  it('moves a sort within the order', () => {
    const s = [
      { field: 'a', dir: 'asc' as const },
      { field: 'b', dir: 'asc' as const },
      { field: 'c', dir: 'asc' as const },
    ]
    expect(moveSort(s, 2, 0).map((x) => x.field)).toEqual(['c', 'a', 'b'])
    expect(moveSort(s, 0, 99).map((x) => x.field)).toEqual(['b', 'c', 'a'])
  })
})

describe('sections', () => {
  it('lists distinct values in result order, or sorted', () => {
    expect(sectionValues(sales, 'region')).toEqual(['south', 'north', 'east', 'west'])
    expect(sectionValues(sales, 'region', 'asc')).toEqual(['east', 'north', 'south', 'west'])
    expect(sectionValues(sales, 'region', 'desc')).toEqual(['west', 'south', 'north', 'east'])
    expect(sectionValues(sales, 'nope')).toEqual([])
    expect(sectionValues(undefined, 'region')).toEqual([])
  })

  it('filters a result to one value, whole rows, and leaves other results alone', () => {
    const r = filterToValue(sales, 'region', 'north')
    expect(col(r, 'revenue')).toEqual(['100', '9'])
    expect(col(r, 'channel')).toEqual(['shop', 'web'])
    expect(r.rowCount).toBe(2)
    expect(filterToValue(sales, 'nope', 'x')).toBe(sales)
  })
})

describe('crossRowOrder', () => {
  const keys = [
    [4, 'ANTWERP'],
    [1, 'BALTIMORE'],
    [10, 'ANTWERP'],
    [1, 'ANTWERP'],
  ]
  const rows = ['month', 'pol']
  const order = (shape: Parameters<typeof crossRowOrder>[3], dims = rows) =>
    crossRowOrder(keys, dims, ['year'], shape)

  it('groups by the row dimensions ascending, numbers as numbers', () => {
    expect(order({})).toEqual([3, 1, 0, 2])
  })

  it('puts sorted row dimensions first and ignores column sorts', () => {
    const sorts = [
      { field: 'year', dir: 'asc' as const },
      { field: 'pol', dir: 'desc' as const },
    ]
    expect(order({ sorts })).toEqual([1, 3, 0, 2])
  })

  it('keeps the order under a ranking, a measure sort or a single row dimension', () => {
    const asCame = [0, 1, 2, 3]
    expect(order({ ranking: { measure: 'teu', n: 4, order: 'top' } })).toEqual(asCame)
    expect(order({ sorts: [{ field: 'teu', dir: 'desc' }] })).toEqual(asCame)
    expect(order({}, ['month'])).toEqual(asCame)
  })
})

describe('stacked cross table columns', () => {
  const keys = [
    [2026, 'B'],
    [2025, 'B'],
    [2026, 'A'],
    [2025, 'A'],
  ]

  it('groups the columns and follows the sorts on column dimensions', () => {
    const columns = ['year', 'pol']
    expect(crossColumnOrder(keys, columns, undefined)).toEqual([3, 1, 2, 0])
    expect(
      crossColumnOrder(keys, columns, [
        { field: 'year', dir: 'desc' },
        { field: 'teu', dir: 'asc' },
      ]),
    ).toEqual([2, 0, 3, 1])
  })

  it('spans each header over its group', () => {
    const order = [3, 1, 2, 0]
    expect(headerRuns(keys, order, 0)).toEqual([
      { start: 0, span: 2 },
      { start: 2, span: 2 },
    ])
    expect(headerRuns(keys, order, 1)).toHaveLength(4)
  })
})
