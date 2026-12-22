// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { describe, expect, it } from 'vitest'

import type { SemanticModel } from '@/api/semantic'

import { buildFields, type BuilderField, type SemanticQuery } from './query-builder'
import {
  EMPTY_PANEL,
  addNode,
  addResult,
  fromPanelQuery,
  groupEntries,
  isGroup,
  mapNode,
  moveFilter,
  newGroup,
  parentIds,
  groupOf,
  inputKind,
  leafFilters,
  moveResult,
  newFilter,
  objectTree,
  panelFilterComplete,
  panelOpsFor,
  removeResult,
  splitEntries,
  toStoredQuery,
  withOp,
  withQuerySource,
  switchRole,
} from './query-panel'

const models = [
  {
    model: {
      name: 'orders',
      label: 'Orders',
      data_source: 'dw',
      dimensions: [
        { name: 'status', label: 'Status', type: 'string', description: 'Order state' },
        { name: 'note', label: 'Note', type: 'string' },
        { name: 'created', label: 'Created', type: 'date' },
        { name: 'paid', label: 'Paid', type: 'boolean' },
        { name: 'qty', label: 'Quantity', type: 'integer' },
      ],
      measures: [{ name: 'revenue', label: 'Revenue', agg: 'sum' }],
    },
  },
] as unknown as SemanticModel[]

const fields = buildFields(models)
const byRef = new Map(fields.map((f) => [f.ref, f]))
const field = (ref: string): BuilderField => {
  const f = byRef.get(ref)
  if (!f) throw new Error(ref)
  return f
}
const f = (ref: string): BuilderField => {
  const found = byRef.get(ref)
  if (!found) throw new Error(ref)
  return found
}

describe('operator and type matrix', () => {
  const ops = (type: Parameters<typeof panelOpsFor>[0]) => panelOpsFor(type)

  it('offers the text operators only for strings', () => {
    expect(ops('string')).toEqual(
      expect.arrayContaining(['contains', 'not_contains', 'starts_with', 'ends_with']),
    )
    for (const type of ['integer', 'decimal', 'date', 'timestamp', 'boolean'] as const) {
      expect(ops(type)).not.toContain('contains')
    }
  })

  it('offers ranges for numbers and dates, not for booleans', () => {
    for (const type of ['integer', 'float', 'date', 'timestamptz'] as const) {
      expect(ops(type)).toEqual(expect.arrayContaining(['gt', 'gte', 'lt', 'lte', 'between']))
    }
    expect(ops('boolean')).toEqual(['eq', 'neq', 'is_null', 'not_null'])
  })

  it('offers ends with and is not between, now that the compiler runs them', () => {
    expect(ops('string')).toEqual(expect.arrayContaining(['not_between', 'ends_with']))
    expect(ops('integer')).toContain('not_between')
    expect(ops('date')).toContain('not_between')
    expect(ops('integer')).not.toContain('ends_with')
    expect(ops('boolean')).not.toContain('not_between')
  })

  it('picks the input of a type', () => {
    expect(inputKind('decimal')).toBe('number')
    expect(inputKind('date')).toBe('date')
    expect(inputKind('timestamptz')).toBe('datetime')
    expect(inputKind('boolean')).toBe('boolean')
    expect(inputKind('string')).toBe('text')
  })
})

describe('filters and the semantic query', () => {
  const query: SemanticQuery = {
    measures: ['orders.revenue'],
    dimensions: [{ field: 'orders.status' }],
    filters: [
      { field: 'orders.status', op: 'in', values: ['paid', 'a, b'] },
      { field: 'orders.qty', op: 'between', values: [1, 10] },
      { field: 'orders.paid', op: 'eq', values: [true] },
      { field: 'orders.note', op: 'is_null' },
      { field: 'orders.created', op: 'gte', values: ['2026-01-01'] },
    ],
    limit: 500,
  }

  it('round-trips a stored query, keeping commas inside a value', () => {
    const state = fromPanelQuery(query)
    expect(leafFilters(state.filters)[0]?.values).toEqual(['paid', 'a, b'])
    expect(toStoredQuery(state, byRef)).toEqual(query)
  })

  it('types the values by the field type', () => {
    const q = toStoredQuery(
      {
        ...EMPTY_PANEL,
        measures: ['orders.revenue'],
        filters: [
          { id: '1', field: 'orders.qty', op: 'gt', values: ['5'] },
          { id: '2', field: 'orders.paid', op: 'eq', values: ['false'] },
          { id: '3', field: 'orders.status', op: 'eq', values: ['7'] },
        ],
      },
      byRef,
    )
    expect(q.filters?.map((x) => x.values)).toEqual([[5], [false], ['7']])
  })

  it('leaves incomplete filters out and keeps complete ones without results', () => {
    const q = toStoredQuery(
      {
        ...EMPTY_PANEL,
        filters: [
          { id: '1', field: 'orders.qty', op: 'between', values: ['1', ''] },
          { id: '2', field: 'orders.status', op: 'in', values: [] },
          { id: '3', field: 'orders.status', op: 'neq', values: ['x'] },
        ],
      },
      byRef,
    )
    expect(q.filters).toEqual([{ field: 'orders.status', op: 'neq', values: ['x'] }])
    expect(q.measures).toEqual([])
  })

  it('knows when a filter is complete', () => {
    const base = { id: '1', field: 'orders.qty' }
    expect(panelFilterComplete({ ...base, op: 'is_null', values: [] }, 'integer')).toBe(true)
    expect(panelFilterComplete({ ...base, op: 'eq', values: [' '] }, 'integer')).toBe(false)
    expect(panelFilterComplete({ ...base, op: 'between', values: ['1', '2'] }, 'integer')).toBe(
      true,
    )
    expect(panelFilterComplete({ ...base, op: 'in', values: ['1'] }, 'integer')).toBe(true)
  })

  it('fits the values to the operator that is chosen', () => {
    const eq = { ...newFilter(f('orders.status')), values: ['a'] }
    expect(withOp(eq, 'between', 'string').values).toEqual(['a', ''])
    expect(withOp(eq, 'in', 'string').values).toEqual(['a'])
    expect(withOp(eq, 'is_null', 'string').values).toEqual([])
    expect(withOp({ ...eq, op: 'in', values: ['a', 'b'] }, 'eq', 'string').values).toEqual(['a'])
    expect(newFilter(f('orders.paid')).values).toEqual(['true'])
  })

  it('splits typed or pasted lists', () => {
    expect(splitEntries('a, b\n c,,')).toEqual(['a', 'b', 'c'])
  })
})

describe('result objects', () => {
  it('adds once, groups dates by month and keeps kinds apart', () => {
    let s = addResult(EMPTY_PANEL, f('orders.created'))
    expect(s.dimensions).toEqual([{ field: 'orders.created', grain: 'month' }])
    s = addResult(s, f('orders.created'))
    s = addResult(s, f('orders.status'), 0)
    s = addResult(s, f('orders.revenue'))
    expect(s.dimensions.map((d) => d.field)).toEqual(['orders.status', 'orders.created'])
    expect(s.measures).toEqual(['orders.revenue'])
  })

  it('reorders within a kind and drops the sort of a removed object', () => {
    let s = addResult(addResult(EMPTY_PANEL, f('orders.status')), f('orders.qty'))
    s = moveResult(s, 'dimension', 0, 2)
    expect(s.dimensions.map((d) => d.field)).toEqual(['orders.qty', 'orders.status'])
    s = { ...s, sort: { field: 'orders.qty', desc: true } }
    expect(removeResult(s, 'orders.qty').sort).toBeUndefined()
  })
})

describe('object tree', () => {
  it('groups by role', () => {
    expect(groupOf(f('orders.revenue'))).toBe('measures')
    expect(groupOf(f('orders.created'))).toBe('time')
    expect(groupOf(f('orders.note'))).toBe('details')
    expect(groupOf(f('orders.status'))).toBe('dimensions')
    expect(objectTree(fields).map((g) => g.id)).toEqual([
      'dimensions',
      'details',
      'time',
      'measures',
    ])
  })

  it('searches label, name and description', () => {
    expect(objectTree(fields, { search: 'order state' })[0]?.fields.map((x) => x.name)).toEqual([
      'status',
    ])
    expect(objectTree(fields, { search: 'zzz' })).toEqual([])
    expect(objectTree(fields, { model: 'other' })).toEqual([])
  })
})

describe('filter groups', () => {
  const eq = (id: string, field: string, v: string) => ({
    id,
    field,
    op: 'eq' as const,
    values: [v],
  })
  const base = { ...EMPTY_PANEL, measures: ['orders.revenue'] }

  it('stores top-level filters flat and a group as where', () => {
    const g = {
      ...newGroup('or'),
      id: 'g1',
      children: [eq('b', 'orders.status', 'x'), eq('c', 'orders.note', 'y')],
    }
    const q = toStoredQuery({ ...base, filters: [eq('a', 'orders.status', 'paid'), g] }, byRef)
    expect(q.filters).toEqual([{ field: 'orders.status', op: 'eq', values: ['paid'] }])
    expect(q.where).toEqual({
      op: 'or',
      filters: [
        { field: 'orders.status', op: 'eq', values: ['x'] },
        { field: 'orders.note', op: 'eq', values: ['y'] },
      ],
    })
  })

  it('stores nothing new for a query without groups', () => {
    const q = toStoredQuery({ ...base, filters: [eq('a', 'orders.status', 'paid')] }, byRef)
    expect(q.where).toBeUndefined()
    expect(q.distinct).toBeUndefined()
  })

  it('leaves out empty groups and incomplete filters inside groups', () => {
    const empty = { ...newGroup('or'), id: 'e' }
    const half = {
      ...newGroup('and'),
      id: 'h',
      children: [{ id: 'x', field: 'orders.qty', op: 'gt' as const, values: [''] }],
    }
    expect(toStoredQuery({ ...base, filters: [empty, half] }, byRef).where).toBeUndefined()
  })

  it('wraps several top-level groups in an all-of group and unwraps them again', () => {
    const g1 = { ...newGroup('or'), id: 'g1', children: [eq('a', 'orders.status', 'x')] }
    const g2 = { ...newGroup('or'), id: 'g2', children: [eq('b', 'orders.note', 'y')] }
    const q = toStoredQuery({ ...base, filters: [g1, g2] }, byRef)
    expect(q.where?.op).toBe('and')
    expect(q.where?.filters?.map((x) => x.op)).toEqual(['or', 'or'])
    const back = fromPanelQuery(q)
    expect(back.filters.map((n) => isGroup(n) && n.group)).toEqual(['or', 'or'])
    expect(toStoredQuery(back, byRef)).toEqual(q)
  })

  it('round-trips nested groups and keeps prompts inside them', () => {
    const query = {
      measures: ['orders.revenue'],
      dimensions: [],
      where: {
        op: 'or',
        filters: [
          { field: 'orders.status', op: 'ends_with', values: ['x'] },
          {
            op: 'and',
            filters: [
              { field: 'orders.qty', op: 'not_between', values: [1, 5] },
              { field: 'orders.created', op: 'gte', prompt: 'p1' },
            ],
          },
        ],
      },
      limit: 1000,
    } as unknown as SemanticQuery
    const state = fromPanelQuery(query)
    expect(groupEntries(state.filters).map((g) => `${g.mode}${String(g.depth)}`)).toEqual([
      'or1',
      'and2',
    ])
    expect(leafFilters(state.filters).map((l) => l.prompt)).toEqual([undefined, undefined, 'p1'])
    expect(toStoredQuery(state, byRef)).toEqual(query)
  })

  it('adds, moves and removes nodes in the tree', () => {
    const g = { ...newGroup('or'), id: 'g' }
    const a = eq('a', 'orders.status', 'x')
    let nodes = addNode(addNode([], g), a, 'g')
    expect(parentIds(nodes).get('a')).toBe('g')
    nodes = moveFilter(nodes, 'a', undefined)
    expect(parentIds(nodes).has('a')).toBe(false)
    nodes = moveFilter(nodes, 'a', 'g')
    expect(parentIds(nodes).get('a')).toBe('g')
    // A group is never moved by moveFilter.
    expect(moveFilter(nodes, 'g', 'g')).toEqual(nodes)
    nodes = mapNode(nodes, 'a', () => undefined)
    expect(leafFilters(nodes)).toEqual([])
  })

  it('stores ends with and is not between with their values', () => {
    const q = toStoredQuery(
      {
        ...base,
        filters: [
          { id: '1', field: 'orders.status', op: 'ends_with', values: ['ed'] },
          { id: '2', field: 'orders.qty', op: 'not_between', values: ['1', '9'] },
          { id: '3', field: 'orders.qty', op: 'not_between', values: ['1'] },
        ],
      },
      byRef,
    )
    expect(q.filters).toEqual([
      { field: 'orders.status', op: 'ends_with', values: ['ed'] },
      { field: 'orders.qty', op: 'not_between', values: [1, 9] },
    ])
  })
})

describe('distinct', () => {
  it('is stored for a query without measures and left out when there are measures', () => {
    const dims = { ...EMPTY_PANEL, dimensions: [{ field: 'orders.status' }], distinct: true }
    expect(toStoredQuery(dims, byRef).distinct).toBe(true)
    expect(toStoredQuery({ ...dims, measures: ['orders.revenue'] }, byRef).distinct).toBeUndefined()
    expect(fromPanelQuery(toStoredQuery(dims, byRef)).distinct).toBe(true)
  })
})

describe('filters on the result of another query', () => {
  const stored = {
    measures: ['orders.revenue'],
    filters: [
      { field: 'orders.status', op: 'in_query', query: 'q1', column: 'orders.status' },
      { field: 'orders.status', op: 'not_in_query', query: 'q2' },
    ],
  } as unknown as SemanticQuery

  it('round-trips through the panel as the list operators with a source', () => {
    const state = fromPanelQuery(stored)
    const [a, b] = leafFilters(state.filters)
    expect(a).toMatchObject({
      op: 'in',
      values: [],
      ofQuery: { query: 'q1', column: 'orders.status' },
    })
    expect(b).toMatchObject({ op: 'not_in', ofQuery: { query: 'q2' } })
    expect(b?.ofQuery).not.toHaveProperty('column')
    expect(toStoredQuery(state, byRef).filters).toEqual(stored.filters)
  })

  it('is complete with a query and nothing typed, and incomplete without one', () => {
    const f = { ...newFilter(field('orders.status')), op: 'in' as const, values: [] }
    expect(panelFilterComplete(f, 'string')).toBe(false)
    expect(panelFilterComplete({ ...f, ofQuery: { query: 'q1' } }, 'string')).toBe(true)
    expect(panelFilterComplete({ ...f, ofQuery: { query: '' } }, 'string')).toBe(false)
    expect(
      toStoredQuery({ ...EMPTY_PANEL, filters: [{ ...f, ofQuery: { query: '' } }] }, byRef).filters,
    ).toBeUndefined()
  })

  it('takes a source only for the list operators, and typed values again without one', () => {
    const base = { ...newFilter(field('orders.status')), op: 'in' as const, values: ['a', 'b'] }
    const set = withQuerySource(base, { query: 'q1' })
    expect(set).toMatchObject({ op: 'in', values: [], ofQuery: { query: 'q1' } })
    expect(withQuerySource({ ...base, op: 'eq' }, { query: 'q1' }).op).toBe('in')
    expect(withQuerySource({ ...set, prompt: 'p1' }, { query: 'q1' })).not.toHaveProperty('prompt')
    // Leaving the list operators, or choosing typed values, drops the source.
    expect(withOp(set, 'eq', 'string')).not.toHaveProperty('ofQuery')
    expect(withOp(set, 'not_in', 'string')).toMatchObject({
      op: 'not_in',
      ofQuery: { query: 'q1' },
    })
    expect(withQuerySource(set, undefined)).not.toHaveProperty('ofQuery')
  })

  it('stays at the top level: a filter moved into a group is typed again', () => {
    const group = newGroup('or')
    const f = withQuerySource(
      { ...newFilter(field('orders.status')), op: 'in' as const },
      { query: 'q1' },
    )
    const nodes = moveFilter(addNode([f], group), f.id, group.id)
    const moved = leafFilters(nodes)[0]
    expect(moved).toBeDefined()
    expect(moved).not.toHaveProperty('ofQuery')
  })

  it('round-trips a comparison with the single value of another query', () => {
    const cmp = {
      measures: ['orders.revenue'],
      filters: [
        { field: 'orders.qty', op: 'cmp_query', cmp: 'gt', query: 'q1', column: 'orders.revenue' },
        { field: 'orders.qty', op: 'cmp_query', cmp: 'ne', query: 'q2' },
      ],
    } as unknown as SemanticQuery
    const state = fromPanelQuery(cmp)
    const [a, b] = leafFilters(state.filters)
    expect(a).toMatchObject({
      op: 'gt',
      values: [],
      ofQuery: { query: 'q1', column: 'orders.revenue' },
    })
    expect(b).toMatchObject({ op: 'neq', ofQuery: { query: 'q2' } })
    expect(toStoredQuery(state, byRef).filters).toEqual(cmp.filters)
  })

  it('compares only with the comparison operators and keeps the source between them', () => {
    const base = { ...newFilter(field('orders.qty')), op: 'in' as const, values: ['1'] }
    const set = withQuerySource(base, { query: 'q1' }, 'compare')
    expect(set).toMatchObject({ op: 'eq', values: [], ofQuery: { query: 'q1' } })
    expect(withQuerySource({ ...base, op: 'lte' }, { query: 'q1' }, 'compare').op).toBe('lte')
    expect(panelFilterComplete(set, 'integer')).toBe(true)
    expect(panelFilterComplete({ ...set, ofQuery: { query: '' } }, 'integer')).toBe(false)
    expect(withOp(set, 'gte', 'integer')).toMatchObject({ op: 'gte', ofQuery: { query: 'q1' } })
    // A list or a typed value is another use of the query: the source goes.
    expect(withOp(set, 'in', 'integer')).not.toHaveProperty('ofQuery')
    expect(withOp(set, 'between', 'integer')).not.toHaveProperty('ofQuery')
    expect(withOp(withQuerySource(base, { query: 'q1' }), 'eq', 'integer')).not.toHaveProperty(
      'ofQuery',
    )
  })
})

describe('switchRole', () => {
  it('moves a result object between values and dimensions', () => {
    const state = { ...EMPTY_PANEL, measures: ['s.year'] }
    const grouped = switchRole(state, 's.year')
    expect(grouped.dimensions).toEqual([{ field: 's.year' }])
    expect(grouped.measures).toEqual([])
    expect(switchRole(grouped, 's.year').measures).toEqual(['s.year'])
  })
})
