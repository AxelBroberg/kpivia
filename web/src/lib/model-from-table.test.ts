// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { describe, expect, it } from 'vitest'

import type { CatalogColumn, CatalogTable } from '@/api/datasources'

import { addColumns, fieldName, unusedColumns } from './model-from-table'

const column = (name: string, type: string, extra: Partial<CatalogColumn> = {}) =>
  ({ name, type, databaseType: type, pii: false, semanticType: '', ...extra }) as CatalogColumn

const table = {
  name: 'sales',
  schema: 'main',
  primaryKey: [],
  columns: [
    column('Order ID', 'integer'),
    column('År', 'integer'),
    column('Län', 'string'),
    column('Försäljning (kr)', 'decimal'),
    column('forsaljning_kr', 'float'),
    column('ordered', 'timestamp', { databaseType: 'TIMESTAMP WITH TIME ZONE' }),
    column('mail', 'string', { pii: true, semanticType: 'email' }),
    column('payload', 'json'),
  ],
} as unknown as CatalogTable

const empty = { name: 'sales', data_source: 'files', dimensions: [], measures: [] }

describe('addColumns', () => {
  it('makes valid names and keeps the original column', () => {
    expect(fieldName('CustomerID')).toBe('customer_id')
    expect(fieldName('2026 budget')).toBe('c_2026_budget')
    expect(fieldName('%')).toBe('field')

    const model = addColumns(empty, table, 'Rows')
    expect(model.measures).toEqual([
      { name: 'row_count', label: 'Rows', agg: 'count' },
      {
        name: 'forsaljning_kr',
        column: 'Försäljning (kr)',
        label: 'Försäljning (kr)',
        agg: 'sum',
      },
      { name: 'forsaljning_kr_2', column: 'forsaljning_kr', label: 'forsaljning_kr', agg: 'sum' },
    ])
    expect(model.dimensions).toEqual([
      { name: 'order_id', column: 'Order ID', label: 'Order ID', type: 'integer' },
      { name: 'ar', column: 'År', label: 'År', type: 'integer' },
      { name: 'lan', column: 'Län', label: 'Län', type: 'string' },
      { name: 'ordered', type: 'timestamptz' },
      { name: 'mail', type: 'string', pii: 'email' },
    ])
    expect(unusedColumns(model, table)).toEqual([])
  })

  it('adds only what is missing and leaves existing fields alone', () => {
    const own = {
      ...empty,
      dimensions: [{ name: 'region', column: 'Län', type: 'string' as const, label: 'Region' }],
      measures: [{ name: 'total', agg: 'avg' as const, column: 'Försäljning (kr)' }],
    }
    const model = addColumns(own, table, 'Rows')
    expect(model.dimensions?.[0]).toEqual(own.dimensions[0])
    expect(model.measures?.[0]).toEqual(own.measures[0])
    expect(model.measures).toHaveLength(2) // no row count beside an own measure
    expect(model.dimensions?.map((d) => d.column ?? d.name)).not.toContain('Försäljning (kr)')
  })
})
