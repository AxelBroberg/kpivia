// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { describe, expect, it } from 'vitest'

import {
  addCombination,
  brokenCombinations,
  canCombine,
  columnsOf,
  combineProblem,
  effectiveQuery,
  operandChoices,
  partnersOf,
  shapeOf,
  suggestOperands,
} from './combine'
import {
  isRunnable,
  parseQuery,
  removeQuery,
  type DocumentDefinition,
  type StoredQuery,
} from './model'

const sales = {
  kind: 'semantic',
  dimensions: [{ field: 'orders.region' }, { field: 'orders.day', grain: 'month' }],
  measures: ['orders.revenue'],
}
const budget = { ...sales, filters: [{ field: 'orders.year', op: 'eq', values: [2025] }] }
const other = { kind: 'semantic', dimensions: [{ field: 'orders.country' }], measures: [] }
const sql = { kind: 'sql', dataSourceId: 'd', sql: 'select 1' }
const combo = (op: string, left: string, right: string) => ({ kind: 'combine', op, left, right })

function doc(...queries: [string, Record<string, unknown>][]): DocumentDefinition {
  return {
    schemaVersion: 1,
    queries: queries.map(([id, query]): StoredQuery => ({ id, name: id.toUpperCase(), query })),
    reports: [],
  }
}

describe('combined query shape', () => {
  it('derives columns as the engine returns them: dimensions, then measures', () => {
    expect(shapeOf(sales)).toEqual([
      { name: 'orders.region', kind: 'dimension' },
      { name: 'orders.day__month', kind: 'dimension' },
      { name: 'orders.revenue', kind: 'measure' },
    ])
    expect(shapeOf(sql)).toBeUndefined()
    expect(shapeOf(combo('union', 'a', 'b'))).toBeUndefined()
    expect(shapeOf({ sql: 'select 1' })).toBeUndefined()
  })

  it('returns the columns of the left operand for a combination', () => {
    const d = doc(['a', sales], ['b', budget], ['c', combo('union', 'a', 'b')])
    expect(columnsOf(d, 'c')).toEqual(shapeOf(sales))
    expect(columnsOf(d, 'zz')).toBeUndefined()
  })
})

describe('combineProblem', () => {
  const a: [string, Record<string, unknown>] = ['a', sales]
  const b: [string, Record<string, unknown>] = ['b', budget]

  it('accepts operands with the same columns, nested up to two levels', () => {
    const d = doc(a, b, ['c', combo('union', 'a', 'b')], ['d', combo('except', 'c', 'a')])
    expect(combineProblem(d, 'c')).toBeUndefined()
    expect(combineProblem(d, 'd')).toBeUndefined()
    expect(brokenCombinations(d)).toEqual([])
  })

  it.each([
    ['a missing operand', doc(a, ['c', combo('union', 'a', 'zz')]), 'missing'],
    ['a SQL operand', doc(a, ['s', sql], ['c', combo('union', 'a', 's')]), 'sql'],
    ['no columns', doc(a, ['e', { kind: 'semantic' }], ['c', combo('union', 'a', 'e')]), 'empty'],
    ['other columns', doc(a, ['o', other], ['c', combo('union', 'a', 'o')]), 'shape'],
    [
      'another grain',
      doc(
        a,
        [
          'g',
          {
            ...sales,
            dimensions: [{ field: 'orders.region' }, { field: 'orders.day', grain: 'year' }],
          },
        ],
        ['c', combo('union', 'a', 'g')],
      ),
      'shape',
    ],
    [
      'a dimension against a measure',
      doc(
        ['p', { dimensions: [{ field: 'x.a' }] }],
        ['q', { measures: ['x.a'] }],
        ['c', combo('union', 'p', 'q')],
      ),
      'shape',
    ],
    ['itself', doc(a, ['c', combo('union', 'a', 'c')]), 'cycle'],
    ['a cycle', doc(a, ['c', combo('union', 'a', 'd')], ['d', combo('union', 'a', 'c')]), 'cycle'],
    [
      'three levels',
      doc(
        a,
        b,
        ['c', combo('union', 'a', 'b')],
        ['d', combo('union', 'c', 'a')],
        ['e', combo('union', 'd', 'a')],
      ),
      'depth',
    ],
  ])('refuses %s', (_name, d, want) => {
    expect(combineProblem(d, d.queries.at(-1)?.id ?? '')).toBe(want)
    expect(brokenCombinations(d)).toContain(d.queries.at(-1)?.id)
  })
})

describe('choosing operands', () => {
  const d = doc(
    ['a', sales],
    ['b', budget],
    ['o', other],
    ['s', sql],
    ['c', combo('union', 'a', 'b')],
    ['n', combo('union', 'c', 'a')],
  )

  it('offers semantic queries and shallow combinations, not SQL, and nothing deeper than two levels', () => {
    expect(operandChoices(d).map((c) => c.query.id)).toEqual(['a', 'b', 'o', 'c'])
  })

  it('never offers a combination, or what uses it, as its own operand', () => {
    expect(operandChoices(d, 'c').map((c) => c.query.id)).toEqual(['a', 'b', 'o'])
  })

  it('offers as the second query only those with the same columns', () => {
    expect(partnersOf(d, 'a').map((c) => c.query.id)).toEqual(['a', 'b', 'c'])
    expect(partnersOf(d, 'o').map((c) => c.query.id)).toEqual(['o'])
    expect(partnersOf(d, 's')).toEqual([])
  })

  it('suggests a pair of different queries, and says when there is none', () => {
    expect(suggestOperands(d)).toEqual({ left: 'a', right: 'b' })
    expect(canCombine(d)).toBe(true)
    const none = doc(['a', sales], ['o', other], ['s', sql])
    expect(suggestOperands(none)).toBeUndefined()
    expect(canCombine(none)).toBe(false)
  })

  it('adds a valid combination and refuses an invalid one', () => {
    const base = doc(['a', sales], ['b', budget], ['o', other])
    const r = addCombination(base, 'Both', { op: 'intersect', left: 'a', right: 'b' })
    expect(r.id).toBeDefined()
    expect(r.definition.queries.at(-1)).toMatchObject({
      name: 'Both',
      query: { kind: 'combine', op: 'intersect', left: 'a', right: 'b' },
    })
    expect(addCombination(base, 'No', { op: 'union', left: 'a', right: 'o' })).toEqual({
      definition: base,
    })
  })
})

describe('combined queries in the model', () => {
  it('parses and runs a combination only when both operands are named', () => {
    const q = parseQuery(combo('except', 'a', 'b'))
    expect(q).toEqual({ kind: 'combine', op: 'except', left: 'a', right: 'b' })
    expect(q && isRunnable(q)).toBe(true)
    expect(isRunnable({ kind: 'combine', op: 'union', left: 'a', right: '' })).toBe(false)
    // An unknown operation falls back to union rather than breaking the editor.
    expect(parseQuery(combo('minus', 'a', 'b'))).toMatchObject({ op: 'union' })
  })

  it('removes the combinations that use a removed query', () => {
    const d = doc(
      ['a', sales],
      ['b', budget],
      ['c', combo('union', 'a', 'b')],
      ['n', combo('union', 'c', 'a')],
      ['o', other],
    )
    expect(removeQuery(d, 'b').queries.map((q) => q.id)).toEqual(['a', 'o'])
    expect(removeQuery(d, 'c').queries.map((q) => q.id)).toEqual(['a', 'b', 'o'])
    expect(removeQuery(d, 'o').queries.map((q) => q.id)).toEqual(['a', 'b', 'c', 'n'])
  })

  it('leaves the blocks that used a removed combination without a query', () => {
    const d: DocumentDefinition = {
      ...doc(['a', sales], ['b', budget], ['c', combo('union', 'a', 'b')]),
      reports: [
        {
          id: 'r',
          name: 'R',
          layout: 'canvas',
          blocks: [
            { id: 'x', type: 'table', kind: 'vertical', queryId: 'c', x: 0, y: 0, w: 1, h: 1 },
          ],
        },
      ],
    }
    expect(removeQuery(d, 'a').reports[0]?.blocks[0]).not.toHaveProperty('queryId')
  })
})

describe('effectiveQuery', () => {
  it('stands for the operands, so their prompts and page filters are asked and sent', () => {
    const left = {
      kind: 'semantic',
      measures: ['orders.revenue'],
      dimensions: [{ field: 'orders.region' }],
      filters: [{ field: 'orders.year', op: 'gte', prompt: 'p1' }],
    }
    const right = {
      kind: 'semantic',
      measures: ['orders.revenue', 'plan.budget'],
      dimensions: [{ field: 'orders.region' }],
      where: { op: 'or', filters: [{ field: 'plan.kind', op: 'eq', prompt: 'p2' }] },
    }
    const byId: Record<string, Record<string, unknown>> = { l: left, r: right }
    const e = effectiveQuery(combo('union', 'l', 'r'), (id) => byId[id])
    expect(e.measures).toEqual(['orders.revenue', 'plan.budget'])
    expect(JSON.stringify(e.filters)).toContain('p1')
    expect(JSON.stringify(e.filters)).toContain('p2')
    // Other queries are returned as they are.
    expect(effectiveQuery(left, (id) => byId[id])).toBe(left)
    // An operand that is not found adds nothing.
    expect(effectiveQuery(combo('union', 'zz', 'l'), (id) => byId[id]).measures).toEqual([
      'orders.revenue',
    ])
  })
})
