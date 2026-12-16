// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { describe, expect, it } from 'vitest'

import type { SemanticModel } from '@/api/semantic'

import { buildFields, type BuilderField, type SemanticQuery } from './query-builder'
import {
  EMPTY_PANEL,
  addResult,
  fromPanelQuery,
  groupOf,
  inputKind,
  moveResult,
  newFilter,
  objectTree,
  panelFilterComplete,
  panelOpsFor,
  removeResult,
  splitEntries,
  toStoredQuery,
  withOp,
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
const f = (ref: string): BuilderField => {
  const found = byRef.get(ref)
  if (!found) throw new Error(ref)
  return found
}

describe('operator and type matrix', () => {
  const ops = (type: Parameters<typeof panelOpsFor>[0]) => panelOpsFor(type).map((o) => o.op)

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

  it('marks what the compiler cannot run as unsupported', () => {
    const unsupported = panelOpsFor('string')
      .filter((o) => !o.supported)
      .map((o) => o.op)
    expect(unsupported).toEqual(['not_between', 'ends_with'])
    expect(panelOpsFor('integer').filter((o) => !o.supported)).toEqual([
      { op: 'not_between', supported: false },
    ])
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
    expect(state.filters[0]?.values).toEqual(['paid', 'a, b'])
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
