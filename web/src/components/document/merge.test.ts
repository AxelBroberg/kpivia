// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { describe, expect, it } from 'vitest'

import type { Cell, ColumnType, QueryResult } from '@/viz/types'

import {
  filterNormalised,
  involvedQueries,
  itemFor,
  joinResults,
  MAX_QUERY_ROWS,
  mergedItem,
  mergedValues,
  needsJoin,
  normalise,
  parseItem,
  pruneKeys,
  queryItem,
  sectionColumn,
  suggestMerges,
  withItems,
  type MergeKey,
} from './merge'

function result(
  cols: [string, ColumnType, 'dimension' | 'measure'][],
  rows: Cell[][],
): QueryResult {
  return {
    columns: cols.map(([name, type, role]) => ({ name, type, semantic: { role } })),
    data: cols.map((_, c) => rows.map((r) => r[c] ?? null)),
    rowCount: rows.length,
    truncated: false,
  }
}

const sales = result(
  [
    ['region', 'string', 'dimension'],
    ['revenue', 'decimal', 'measure'],
  ],
  [
    ['North', 10],
    ['South', 20],
    ['East', 30],
  ],
)
const budget = result(
  [
    ['area', 'string', 'dimension'],
    ['budget', 'decimal', 'measure'],
  ],
  [
    ['south ', 25],
    ['West', 40],
    ['North', 12],
  ],
)
const keys: MergeKey[] = [
  {
    name: 'Region',
    fields: [
      { queryId: 'q1', field: 'region' },
      { queryId: 'q2', field: 'area' },
    ],
  },
]
const salesSource = { queryId: 'q1', name: 'Sales', result: sales }
const sources = [salesSource, { queryId: 'q2', name: 'Budget', result: budget }]
const col = (r: QueryResult, name: string) => r.data[r.columns.findIndex((c) => c.name === name)]

describe('items', () => {
  it('tells plain, other-query and merged items apart', () => {
    expect(parseItem('revenue', 'q1')).toEqual({ kind: 'field', queryId: 'q1', field: 'revenue' })
    expect(parseItem(queryItem('q2', 'a:b'), 'q1')).toEqual({
      kind: 'field',
      queryId: 'q2',
      field: 'a:b',
    })
    expect(parseItem(mergedItem('Region'), 'q1')).toEqual({ kind: 'merged', name: 'Region' })
    expect(itemFor('q1', 'q1', 'x')).toBe('x')
    expect(itemFor('q1', 'q2', 'x')).toBe('q:q2:x')
    expect(itemFor(undefined, 'q2', 'x')).toBe('x')
  })

  it('finds the involved queries, primary first', () => {
    expect(involvedQueries(['m:Region', 'revenue', 'q:q2:budget'], 'q1', keys)).toEqual([
      'q1',
      'q2',
    ])
    expect(involvedQueries(['m:Region', 'q:q2:budget'], 'q1', keys)).toEqual(['q2'])
    // Only a merged dimension: the primary query when it is merged, else the first one merged.
    expect(involvedQueries(['m:Region'], 'q1', keys)).toEqual(['q1'])
    expect(involvedQueries(['m:Region'], 'q9', keys)).toEqual(['q1'])
    expect(needsJoin(['revenue'], 'q1')).toBe(false)
    expect(needsJoin(['m:Region'], 'q1')).toBe(true)
    expect(needsJoin(['q:q2:x'], 'q1')).toBe(true)
  })

  it('classifies merged items as dimensions and delegates the rest', () => {
    const c = withItems((q, f) =>
      f === 'revenue' ? 'measure' : q === 'q2' ? 'dimension' : undefined,
    )
    expect(c('q1', 'm:Region')).toBe('dimension')
    expect(c('q1', 'revenue')).toBe('measure')
    expect(c('q1', 'q:q2:anything')).toBe('dimension')
  })
})

describe('normalise', () => {
  it('compares text trimmed and case-folded, numbers by value and dates by day', () => {
    expect(normalise(' North ', 'text')).toBe(normalise('north', 'text'))
    expect(normalise('1.0', 'number')).toBe(normalise(1, 'number'))
    expect(normalise('2026-03-01T10:00:00Z', 'date')).toBe(normalise('2026-03-01', 'date'))
    expect(normalise(null, 'text')).not.toBe(normalise('', 'text'))
  })
})

describe('joinResults', () => {
  const items = ['m:Region', 'revenue', 'q:q2:budget']

  it('is a full outer join in first-query order, then the extra keys', () => {
    const r = joinResults({ items, primary: 'q1', keys, sources })
    expect(col(r, 'm:Region')).toEqual(['North', 'South', 'East', 'West'])
    expect(col(r, 'revenue')).toEqual([10, 20, 30, null])
    expect(col(r, 'q:q2:budget')).toEqual([12, 25, null, 40])
    expect(r.rowCount).toBe(4)
    expect(r.columns.map((c) => c.label)).toEqual(['Region', 'revenue', 'budget'])
    // The merged column is a dimension even when its type is numeric.
    expect(r.columns[0]?.semantic?.role).toBe('dimension')
  })

  it('labels a column of another query with its query when the label repeats', () => {
    const other = result(
      [
        ['area', 'string', 'dimension'],
        ['revenue', 'decimal', 'measure'],
      ],
      [['north', 1]],
    )
    const r = joinResults({
      items: ['m:Region', 'revenue', 'q:q2:revenue'],
      primary: 'q1',
      keys,
      sources: [salesSource, { queryId: 'q2', name: 'Budget', result: other }],
    })
    expect(r.columns.map((c) => c.label)).toEqual(['Region', 'revenue', 'revenue (Budget)'])
  })

  it('sums the measures of a query that has several rows for a key, and only then', () => {
    const dup = result(
      [
        ['area', 'string', 'dimension'],
        ['year', 'string', 'dimension'],
        ['budget', 'decimal', 'measure'],
      ],
      [
        ['North', '2025', 5],
        ['north', '2026', 7],
        ['South', '2026', 1],
      ],
    )
    const r = joinResults({
      items: ['m:Region', 'revenue', 'q:q2:budget', 'q:q2:year'],
      primary: 'q1',
      keys,
      sources: [salesSource, { queryId: 'q2', name: 'Budget', result: dup }],
    })
    expect(col(r, 'q:q2:budget')).toEqual([12, 1, null])
    // A dimension takes the first row's value.
    expect(col(r, 'q:q2:year')).toEqual(['2025', '2026', null])
    // The first query had one row per key: used as returned.
    expect(col(r, 'revenue')).toEqual([10, 20, 30])
  })

  it('leaves a missing measure null, not zero, when the query has no value', () => {
    const nulls = result(
      [
        ['area', 'string', 'dimension'],
        ['budget', 'decimal', 'measure'],
      ],
      [
        ['North', null],
        ['North', null],
      ],
    )
    const r = joinResults({
      items: ['m:Region', 'q:q2:budget'],
      primary: 'q1',
      keys,
      sources: [salesSource, { queryId: 'q2', name: 'Budget', result: nulls }],
    })
    expect(col(r, 'q:q2:budget')?.[0]).toBeNull()
  })

  it('does not aggregate a block that involves one query', () => {
    const r = joinResults({
      items: ['m:Region', 'revenue'],
      primary: 'q1',
      keys,
      sources: [{ queryId: 'q1', name: 'Sales', result: sales }],
    })
    expect(col(r, 'm:Region')).toEqual(['North', 'South', 'East'])
    expect(col(r, 'revenue')).toEqual([10, 20, 30])
  })

  it('joins dates by day and numbers by value', () => {
    const a = result(
      [
        ['d', 'date', 'dimension'],
        ['x', 'decimal', 'measure'],
      ],
      [['2026-01-02', 1]],
    )
    const b = result(
      [
        ['t', 'timestamp', 'dimension'],
        ['y', 'decimal', 'measure'],
      ],
      [['2026-01-02T08:00:00Z', 2]],
    )
    const dk: MergeKey[] = [
      {
        name: 'Day',
        fields: [
          { queryId: 'a', field: 'd' },
          { queryId: 'b', field: 't' },
        ],
      },
    ]
    const r = joinResults({
      items: ['m:Day', 'x', 'q:b:y'],
      primary: 'a',
      keys: dk,
      sources: [
        { queryId: 'a', name: 'A', result: a },
        { queryId: 'b', name: 'B', result: b },
      ],
    })
    expect(r.rowCount).toBe(1)
    expect(col(r, 'q:b:y')).toEqual([2])
  })

  it('caps each query and the joined rows, and says so', () => {
    const big = (name: string) =>
      result(
        [
          [name, 'integer', 'dimension'],
          ['v', 'integer', 'measure'],
        ],
        Array.from({ length: MAX_QUERY_ROWS + 5 }, (_, i) => [i, i]),
      )
    const k: MergeKey[] = [
      {
        name: 'N',
        fields: [
          { queryId: 'a', field: 'a' },
          { queryId: 'b', field: 'b' },
        ],
      },
    ]
    const r = joinResults({
      items: ['m:N', 'v', 'q:b:v'],
      primary: 'a',
      keys: k,
      sources: [
        { queryId: 'a', name: 'A', result: big('a') },
        { queryId: 'b', name: 'B', result: big('b') },
      ],
    })
    expect(r.rowCount).toBe(MAX_QUERY_ROWS)
    expect(r.truncated).toBe(true)
  })

  it('gives a query that is not merged on the key no rows', () => {
    const lone = result([['v', 'integer', 'measure']], [[1]])
    const r = joinResults({
      items: ['m:Region', 'revenue', 'q:q3:v'],
      primary: 'q1',
      keys,
      sources: [salesSource, { queryId: 'q3', name: 'Lone', result: lone }],
    })
    expect(col(r, 'q:q3:v')).toEqual([null, null, null])
  })

  it('filters each query by a section, leaving a query without a mapped field alone', () => {
    const r = joinResults({
      items,
      primary: 'q1',
      keys,
      sources,
      filter: (q, res) => {
        const c = sectionColumn(keys, { dimension: 'm:Region' }, q)
        return c ? filterNormalised(res, c, 'south') : res
      },
    })
    expect(col(r, 'm:Region')).toEqual(['South'])
    expect(col(r, 'revenue')).toEqual([20])
    expect(col(r, 'q:q2:budget')).toEqual([25])
  })
})

describe('sections', () => {
  it('maps a section dimension to each query', () => {
    expect(sectionColumn(keys, { dimension: 'm:Region' }, 'q2')).toBe('area')
    expect(sectionColumn(keys, { dimension: 'm:Region' }, 'q3')).toBeUndefined()
    expect(sectionColumn(keys, { dimension: 'region', queryId: 'q1' }, 'q2')).toBe('area')
    expect(sectionColumn(keys, { dimension: 'region', queryId: 'q1' }, 'q1')).toBe('region')
    expect(sectionColumn(keys, { dimension: 'other', queryId: 'q1' }, 'q2')).toBeUndefined()
  })

  it('lists the values of a merged dimension across queries once', () => {
    const key: MergeKey = {
      name: 'Region',
      fields: [
        { queryId: 'q1', field: 'region' },
        { queryId: 'q2', field: 'area' },
      ],
    }
    const m = mergedValues(
      key,
      new Map([
        ['q1', sales],
        ['q2', budget],
      ]),
    )
    expect(m.values).toEqual(['North', 'South', 'East', 'West'])
    expect(m.column?.name).toBe('region')
  })
})

describe('suggestMerges and pruneKeys', () => {
  const q = (id: string, ...dims: [string, ColumnType][]) => ({
    id,
    name: id,
    dimensions: dims.map(([name, type]) => ({ name, label: name, type })),
  })
  it('suggests same-named dimensions of the same type across queries, once each', () => {
    const s = suggestMerges(
      [
        q('a', ['orders.region', 'string'], ['year', 'integer']),
        q('b', ['budget.region', 'string'], ['year', 'string']),
        q('c', ['region', 'string']),
      ],
      [],
    )
    expect(s).toHaveLength(1)
    expect(s[0]?.fields.map((f) => f.queryId)).toEqual(['a', 'b', 'c'])
    // Already merged ones are not suggested again.
    expect(
      suggestMerges(
        [q('a', ['region', 'string']), q('b', ['region', 'string'])],
        [
          {
            name: 'Region',
            fields: [
              { queryId: 'a', field: 'region' },
              { queryId: 'b', field: 'region' },
            ],
          },
        ],
      ),
    ).toEqual([])
  })

  it('drops fields of removed queries or columns and keys that lose a query', () => {
    const semantic = (...f: string[]) => ({
      kind: 'semantic',
      dimensions: f.map((field) => ({ field })),
    })
    expect(
      pruneKeys(keys, [
        { id: 'q1', query: semantic('region') },
        { id: 'q2', query: { kind: 'sql', sql: 'select 1' } },
      ]),
    ).toEqual(keys)
    expect(pruneKeys(keys, [{ id: 'q1', query: semantic('region') }])).toEqual([])
    expect(
      pruneKeys(keys, [
        { id: 'q1', query: semantic('other') },
        { id: 'q2', query: semantic('area') },
      ]),
    ).toEqual([])
  })
})
