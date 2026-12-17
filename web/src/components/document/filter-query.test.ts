// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { describe, expect, it } from 'vitest'

import { filterQueryChoices } from './filter-query-choices'
import {
  filterQueriesValid,
  hasQueryFilters,
  queryFilterRefs,
  withoutFiltersOn,
  withoutQueryFilters,
} from './filter-query'
import { removeQuery, type DocumentDefinition } from './model'

const sem = (filters: unknown[] = [], extra: Record<string, unknown> = {}) => ({
  kind: 'semantic',
  dimensions: [{ field: 's.region' }],
  measures: ['s.total'],
  filters,
  ...extra,
})
const on = (query: string, op = 'in_query', column?: string) => ({
  field: 's.region',
  op,
  query,
  ...(column ? { column } : {}),
})
const doc = (queries: { id: string; query: Record<string, unknown> }[]): DocumentDefinition => ({
  schemaVersion: 1,
  queries: queries.map((q) => ({ ...q, name: q.id })),
  reports: [],
})

describe('queryFilterRefs', () => {
  it('lists the filters that take their values from another query', () => {
    const q = sem([
      { field: 's.x', op: 'eq', values: [1] },
      on('a', 'in_query', 's.region'),
      on('b', 'not_in_query'),
    ])
    expect(queryFilterRefs(q)).toEqual([{ query: 'a', column: 's.region' }, { query: 'b' }])
    expect(hasQueryFilters(q)).toBe(true)
    expect(hasQueryFilters(sem())).toBe(false)
    expect(queryFilterRefs({ kind: 'sql', filters: [on('a')] })).toEqual([])
  })
})

describe('comparison with the result of a query', () => {
  const cmp = (query: string) => ({ field: 's.total', op: 'cmp_query', cmp: 'gt', query })
  it('counts as a filter on another query everywhere the list filters do', () => {
    const q = sem([{ field: 's.x', op: 'eq', values: [1] }, cmp('a')])
    expect(queryFilterRefs(q)).toEqual([{ query: 'a' }])
    expect(withoutQueryFilters(q)).toEqual(sem([{ field: 's.x', op: 'eq', values: [1] }]))
    expect(withoutFiltersOn(q, 'a')).toEqual(sem([{ field: 's.x', op: 'eq', values: [1] }]))
    expect(
      filterQueriesValid([
        { id: 'a', query: sem([cmp('b')]) },
        { id: 'b', query: sem([on('c')]) },
        { id: 'c', query: sem([]) },
      ]),
    ).toBe(true)
    expect(
      filterQueriesValid([
        { id: 'a', query: sem([cmp('b')]) },
        { id: 'b', query: sem([cmp('a')]) },
      ]),
    ).toBe(false)
  })
})

describe('withoutQueryFilters', () => {
  it('drops them for an ad hoc run and keeps the others', () => {
    const q = sem([{ field: 's.x', op: 'eq', values: [1] }, on('a')], { limit: 5 })
    expect(withoutQueryFilters(q)).toEqual(
      sem([{ field: 's.x', op: 'eq', values: [1] }], { limit: 5 }),
    )
    const only = withoutQueryFilters(sem([on('a')]))
    expect(only).not.toHaveProperty('filters')
    const plain = sem([{ field: 's.x', op: 'eq', values: [1] }])
    expect(withoutQueryFilters(plain)).toBe(plain)
  })

  it('removes only the filters on one query', () => {
    const q = sem([on('a'), on('b', 'not_in_query')])
    expect(withoutFiltersOn(q, 'a').filters).toEqual([on('b', 'not_in_query')])
    expect(withoutFiltersOn(q, 'zz')).toBe(q)
  })
})

describe('filterQueriesValid', () => {
  const q = (id: string, ...refs: string[]) => ({ id, query: sem(refs.map((r) => on(r))) })
  it('accepts up to two levels and refuses cycles and deeper chains', () => {
    expect(filterQueriesValid([q('a'), q('b', 'a'), q('c', 'b')])).toBe(true)
    expect(filterQueriesValid([q('a'), q('b', 'a'), q('c', 'b'), q('d', 'c')])).toBe(false)
    expect(filterQueriesValid([q('a', 'b'), q('b', 'a')])).toBe(false)
    expect(filterQueriesValid([q('a', 'a')])).toBe(false)
  })
})

describe('filterQueryChoices', () => {
  it('offers other semantic queries that keep the document valid', () => {
    const d = doc([
      { id: 'a', query: sem() },
      { id: 'b', query: sem([on('a')]) },
      { id: 'c', query: sem() },
      { id: 'sql', query: { kind: 'sql', dataSourceId: 'd', sql: 'select 1' } },
      { id: 'cmb', query: { kind: 'combine', op: 'union', left: 'a', right: 'c' } },
      { id: 'empty', query: { kind: 'semantic' } },
    ])
    // c may use a or b ... but b depends on a, so c -> b -> a is two levels: fine.
    expect(filterQueryChoices(d, 'c').map((c) => c.query.id)).toEqual(['a', 'b'])
    // a may not use b (b depends on a: a cycle) and never itself.
    expect(filterQueryChoices(d, 'a').map((c) => c.query.id)).toEqual(['c'])
    // The columns are those the server derives.
    expect(filterQueryChoices(d, 'c')[0]?.columns.map((x) => x.name)).toEqual([
      's.region',
      's.total',
    ])
  })

  it('does not exceed the depth the server takes', () => {
    const d = doc([
      { id: 'a', query: sem() },
      { id: 'b', query: sem([on('a')]) },
      { id: 'c', query: sem([on('b')]) },
      { id: 'd', query: sem() },
    ])
    // d -> c -> b -> a would be three levels.
    expect(filterQueryChoices(d, 'd').map((c) => c.query.id)).toEqual(['a', 'b'])
    // a -> d is fine for a, but then c -> b -> a -> d would be three levels.
    expect(filterQueryChoices(d, 'a').map((c) => c.query.id)).toEqual([])
  })
})

describe('removeQuery', () => {
  it('takes the filters on the removed query with it', () => {
    const d = doc([
      { id: 'a', query: sem() },
      { id: 'b', query: sem([{ field: 's.x', op: 'eq', values: [1] }, on('a')]) },
    ])
    const next = removeQuery(d, 'a')
    expect(next.queries).toHaveLength(1)
    expect(next.queries[0]?.query.filters).toEqual([{ field: 's.x', op: 'eq', values: [1] }])
  })
})
