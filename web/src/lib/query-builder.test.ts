// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { describe, expect, it } from 'vitest'

import type { SemanticModel } from '@/api/semantic'

import {
  EMPTY_STATE,
  type BuilderField,
  buildFields,
  drillInto,
  fromQuery,
  filterComplete,
  toQuery,
  typedValue,
} from './query-builder'

const models = [
  {
    id: '1',
    version: 1,
    createdAt: '',
    updatedAt: '',
    model: {
      name: 'orders',
      label: 'Orders',
      data_source: 'dw',
      dimensions: [
        { name: 'status', type: 'string' },
        { name: 'created_at', label: 'Created', type: 'timestamp', time_grains: ['day', 'month'] },
        { name: 'secret', type: 'string', hidden: true },
      ],
      measures: [
        { name: 'order_count', label: 'Orders', agg: 'count' },
        { name: 'revenue', agg: 'sum', column: 'amount' },
        { name: 'cost', agg: 'sum', column: 'cost', hidden: true },
      ],
      metrics: [{ name: 'aov', type: 'ratio' }],
    },
  },
] as unknown as SemanticModel[]

describe('buildFields', () => {
  const fields = buildFields(models)

  it('flattens models, skipping hidden fields', () => {
    expect(fields.map((f) => f.ref)).toEqual([
      'orders.status',
      'orders.created_at',
      'orders.order_count',
      'orders.revenue',
      'orders.aov',
    ])
  })

  it('knows kinds, labels and grains', () => {
    const byRef = new Map(fields.map((f) => [f.ref, f]))
    expect(byRef.get('orders.order_count')).toMatchObject({
      kind: 'measure',
      label: 'Orders',
      type: 'integer',
    })
    expect(byRef.get('orders.revenue')?.label).toBe('revenue')
    expect(byRef.get('orders.created_at')?.grains).toEqual(['day', 'month'])
  })
})

describe('typedValue', () => {
  it('types numbers and keeps big ones exact', () => {
    expect(typedValue(' 42 ', 'integer')).toBe(42)
    expect(typedValue('9007199254740993', 'integer')).toBe('9007199254740993')
    expect(typedValue('1.5', 'decimal')).toBe(1.5)
    expect(typedValue('abc', 'integer')).toBe('abc')
    expect(typedValue('TRUE', 'boolean')).toBe(true)
    expect(typedValue('x', 'string')).toBe('x')
  })
})

describe('toQuery', () => {
  const fields = new Map<string, BuilderField>(buildFields(models).map((f) => [f.ref, f]))

  it('is undefined until something is selected', () => {
    expect(toQuery(EMPTY_STATE, fields)).toBeUndefined()
  })

  it('builds measures, dimensions with grain, typed filters and sort', () => {
    const q = toQuery(
      {
        measures: ['orders.revenue'],
        dimensions: [{ field: 'orders.created_at', grain: 'month' }],
        filters: [
          { id: 'a', field: 'orders.status', op: 'in', value: 'paid, shipped' },
          { id: 'b', field: 'orders.revenue', op: 'gt', value: '100' },
          { id: 'c', field: 'orders.status', op: 'eq', value: '' },
        ],
        sort: { field: 'orders.revenue', desc: true },
        limit: 50,
      },
      fields,
    )
    expect(q).toEqual({
      measures: ['orders.revenue'],
      dimensions: [{ field: 'orders.created_at', grain: 'month' }],
      filters: [
        { field: 'orders.status', op: 'in', values: ['paid', 'shipped'] },
        { field: 'orders.revenue', op: 'gt', values: [100] },
      ],
      sort: [{ field: 'orders.revenue', desc: true }],
      limit: 50,
    })
  })

  it('clamps the limit', () => {
    const q = toQuery({ ...EMPTY_STATE, measures: ['orders.revenue'], limit: 10_000_000 }, fields)
    expect(q?.limit).toBe(10000)
  })

  it('checks filter arity', () => {
    const between = { id: 'x', field: 'orders.revenue', op: 'between' as const, value: '1' }
    expect(filterComplete(between, 'decimal')).toBe(false)
    expect(filterComplete({ ...between, value: '1, 5' }, 'decimal')).toBe(true)
    expect(filterComplete({ ...between, op: 'is_null', value: '' }, 'decimal')).toBe(true)
  })
})

describe('drillInto', () => {
  it('filters the first dimension and groups by the next one', () => {
    const next = drillInto(
      {
        ...EMPTY_STATE,
        measures: ['orders.revenue'],
        dimensions: [{ field: 'orders.status' }],
      },
      'paid',
      { field: 'orders.created_at', grain: 'day' },
    )
    expect(next.dimensions).toEqual([{ field: 'orders.created_at', grain: 'day' }])
    expect(next.filters).toMatchObject([{ field: 'orders.status', op: 'eq', value: 'paid' }])
  })
})

describe('fromQuery', () => {
  const fields = new Map<string, BuilderField>(buildFields(models).map((f) => [f.ref, f]))

  it('is empty for no query', () => {
    expect(fromQuery(undefined)).toEqual(EMPTY_STATE)
  })

  it('round-trips a query through the builder state', () => {
    const q = {
      measures: ['orders.revenue'],
      dimensions: [{ field: 'orders.created_at', grain: 'month' as const }],
      filters: [{ field: 'orders.status', op: 'in' as const, values: ['paid', 'shipped'] }],
      sort: [{ field: 'orders.revenue', desc: true }],
      limit: 50,
    }
    expect(toQuery(fromQuery(q), fields)).toEqual(q)
  })
})
