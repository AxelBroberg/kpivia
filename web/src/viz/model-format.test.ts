// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { describe, expect, it } from 'vitest'

import { createFormatter } from './format'
import { withModelFormats, withQueryRoles } from './model-format'
import { withLabels } from './result'
import type { QueryResult } from './types'

const result: QueryResult = {
  columns: [
    { name: 'region', type: 'string' },
    { name: 'revenue', type: 'float' },
  ],
  data: [['N'], [1234.5]],
  rowCount: 1,
  truncated: false,
}

describe('withModelFormats', () => {
  it('lets a column inherit the field format and an override win', () => {
    const out = withModelFormats(result, [
      { name: 'orders', measures: [{ name: 'revenue', format: '#,##0.0 "kr"' }] },
    ])
    const col = out.columns[1]
    if (!col) throw new Error('missing column')
    expect(createFormatter(col, 'en-US')(1234.5)).toBe('1,234.5 kr')
    expect(createFormatter(col, 'en-US', { pattern: '0' })(1234.5)).toBe('1235')
    expect(out.columns[0]).toBe(result.columns[0])
  })

  it('returns the result untouched without formats', () => {
    expect(withModelFormats(result, [{ name: 'orders' }])).toBe(result)
  })
})

describe('display labels', () => {
  it('uses model labels, and a per-chart name wins', () => {
    const out = withModelFormats(result, [
      { name: 'orders', measures: [{ name: 'revenue', label: 'Net revenue' }] },
    ])
    expect(out.columns[1]?.label).toBe('Net revenue')
    expect(withLabels(out, { revenue: 'Sales' }).columns[1]?.label).toBe('Sales')
    expect(withLabels(out, { revenue: '  ' })).toBe(out)
  })
})

describe('withQueryRoles', () => {
  it('takes the role of a column from the query, not from its type', () => {
    const column = (name: string) => ({ name, type: 'integer' as const })
    const result = {
      columns: [column('s.year'), column('s.day__month'), column('s.amount'), column('other')],
      data: [],
      rowCount: 0,
      truncated: false,
    }
    const roles = withQueryRoles(result, {
      dimensions: [{ field: 's.year' }, { field: 's.day', grain: 'month' }],
      measures: ['s.amount'],
    }).columns.map((c) => c.semantic?.role)
    expect(roles).toEqual(['dimension', 'dimension', 'measure', undefined])
  })
})
