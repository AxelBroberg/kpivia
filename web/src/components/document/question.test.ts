// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { describe, expect, it } from 'vitest'

import type { Question } from '@/api/content'

import {
  documentFromQuery,
  documentFromQuestion,
  questionBlockSpec,
  questionQuery,
} from './question'

const item = {
  id: '0190f2f0-0000-7000-8000-0000000000a1',
  kind: 'question' as const,
  collectionId: null,
  name: 'Revenue by month',
  description: '',
  version: 1,
  createdBy: 'u',
  updatedBy: 'u',
  createdAt: '2026-01-01T00:00:00Z',
  updatedAt: '2026-01-01T00:00:00Z',
}

const semantic = (visualisation?: Record<string, unknown>): Question => ({
  ...item,
  definition: {
    kind: 'semantic',
    modelId: '0190f2f0-0000-7000-8000-0000000000b1',
    query: {
      measures: ['orders.revenue', 'orders.cost'],
      dimensions: [{ field: 'orders.ordered_at', grain: 'month' }, { field: 'orders.region' }],
      filters: [{ field: 'orders.status', op: 'eq', values: ['paid'] }],
    },
    visualisation,
  },
})

describe('questionQuery', () => {
  it('copies a semantic query with its filters and marks it semantic', () => {
    const q = semantic()
    const copy = questionQuery(q.definition)
    expect(copy).toMatchObject({
      kind: 'semantic',
      measures: ['orders.revenue', 'orders.cost'],
      filters: [{ field: 'orders.status', op: 'eq', values: ['paid'] }],
    })
    // A copy: editing it never reaches the saved question.
    if (copy?.kind === 'semantic') copy.measures = []
    expect(q.definition.query?.measures).toEqual(['orders.revenue', 'orders.cost'])
  })

  it('takes a SQL question as a SQL query and refuses incomplete ones', () => {
    expect(questionQuery({ kind: 'sql', dataSourceId: 'ds', sql: 'select 1' })).toEqual({
      kind: 'sql',
      dataSourceId: 'ds',
      sql: 'select 1',
    })
    expect(questionQuery({ kind: 'sql', sql: 'select 1' })).toBeUndefined()
    expect(questionQuery({ kind: 'semantic' })).toBeUndefined()
  })
})

describe('questionBlockSpec', () => {
  it.each([
    [{ type: 'bar' }, 'chart', 'column'],
    [{ type: 'bar', settings: { orientation: 'horizontal' } }, 'chart', 'bar'],
    [{ type: 'line' }, 'chart', 'line'],
    [{ type: 'area' }, 'chart', 'area'],
    [{ type: 'pie' }, 'chart', 'pie'],
    [{ type: 'combo' }, 'chart', 'combined'],
    [{ type: 'kpi' }, 'cell', 'number'],
    [{ type: 'table' }, 'table', 'vertical'],
    [{ type: 'heatmap' }, 'table', 'vertical'],
    [undefined, 'table', 'vertical'],
  ])('maps %j to %s %s', (visualisation, type, kind) => {
    expect(questionBlockSpec(semantic(visualisation).definition)).toEqual({ type, kind })
  })
})

describe('documentFromQuestion', () => {
  it('makes a one-query document with a block that has data from the query', () => {
    const d = documentFromQuestion(semantic({ type: 'area' }))
    expect(d?.queries).toHaveLength(1)
    expect(d?.queries[0]?.name).toBe('Revenue by month')
    const block = d?.reports[0]?.blocks[0]
    expect(block).toMatchObject({ type: 'chart', kind: 'area', queryId: 'q1' })
    // The first dimension (with its grain) is the category, the first measure the value.
    expect(block?.assignment).toMatchObject({
      category: ['orders.ordered_at__month'],
      values: ['orders.revenue'],
    })
  })

  it('gives a SQL question a block without data, and refuses a question without a query', () => {
    const sql: Question = {
      ...item,
      definition: { kind: 'sql', dataSourceId: 'ds', sql: 'select 1' },
    }
    expect(documentFromQuestion(sql)?.reports[0]?.blocks[0]?.assignment).toBeUndefined()
    expect(documentFromQuestion({ ...item, definition: { kind: 'semantic' } })).toBeUndefined()
  })

  it('also serves Explore: the same document from a bare query', () => {
    const d = documentFromQuery('Explore', {
      kind: 'semantic',
      measures: ['orders.revenue'],
      dimensions: [],
    })
    expect(d?.reports[0]?.blocks[0]).toMatchObject({ type: 'table', kind: 'vertical' })
  })

  it('puts every column of the query in the table it makes', () => {
    const d = documentFromQuery('Sales', {
      kind: 'semantic',
      dimensions: [{ field: 'sales.region' }],
      measures: ['sales.quantity', 'sales.amount'],
    })
    expect(d?.reports[0]?.blocks[0]?.assignment).toEqual({
      fields: ['sales.region', 'sales.quantity', 'sales.amount'],
    })
  })
})
