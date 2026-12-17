// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { describe, expect, it } from 'vitest'

import {
  crossFilterValues,
  defaultValues,
  type DashboardFilter,
  filterValues,
  semanticFiltersFor,
} from './filters'

const m1 = '0190f2f0-0000-7000-8000-000000000001'
const m2 = '0190f2f0-0000-7000-8000-000000000002'

const region: DashboardFilter = {
  id: 'region',
  label: 'Region',
  type: 'text',
  op: 'in',
  mappings: [
    { modelId: m1, field: 'orders.region' },
    { modelId: m2, field: 'customers.country' },
  ],
}
const amount: DashboardFilter = {
  id: 'amount',
  label: 'Amount',
  type: 'number',
  op: 'between',
  mappings: [{ modelId: m1, field: 'orders.amount' }],
}

describe('dashboard filters', () => {
  it('maps one widget to a different field per model', () => {
    const values = { region: 'EU, US' }
    expect(semanticFiltersFor([region], values, m1)).toEqual([
      { field: 'orders.region', op: 'in', values: ['EU', 'US'] },
    ])
    expect(semanticFiltersFor([region], values, m2)).toEqual([
      { field: 'customers.country', op: 'in', values: ['EU', 'US'] },
    ])
  })

  it('leaves questions on unmapped models and unset filters alone', () => {
    expect(
      semanticFiltersFor([region], { region: 'EU' }, '0190f2f0-0000-7000-8000-000000000003'),
    ).toEqual([])
    expect(semanticFiltersFor([region, amount], {}, m1)).toEqual([])
    expect(semanticFiltersFor([region], { region: '  ' }, m1)).toEqual([])
  })

  it('parses numbers, ranges and booleans', () => {
    expect(filterValues(amount, '10, 20.5')).toEqual([10, 20.5])
    expect(filterValues(amount, '10')).toBeUndefined()
    expect(filterValues(amount, 'x, 5')).toBeUndefined()
    const flag: DashboardFilter = { id: 'f', label: 'F', type: 'boolean', op: 'eq', mappings: [] }
    expect(filterValues(flag, 'true')).toEqual([true])
    expect(filterValues(flag, 'false')).toEqual([false])
  })

  it('starts from defaults', () => {
    expect(
      defaultValues([
        { ...region, default: ['EU', 'US'] },
        { ...amount, default: 5 },
      ]),
    ).toEqual({
      region: 'EU, US',
      amount: '5',
    })
  })
})

describe('crossFilterValues', () => {
  const region: DashboardFilter = {
    id: 'f1',
    label: 'Region',
    type: 'text',
    op: 'eq',
    mappings: [
      { modelId: 'm1', field: 'Sales.region' },
      { modelId: 'm2', field: 'Stock.area' },
    ],
  }
  const src = { modelId: 'm2', field: 'Stock.area' }

  it('sets the filter that maps the clicked dimension, across models', () => {
    expect(crossFilterValues([region], {}, src, 'North')).toEqual({ f1: 'North' })
  })

  it('clears the filter when the same mark is clicked again', () => {
    expect(crossFilterValues([region], { f1: 'North' }, src, 'North')).toEqual({})
  })

  it('does nothing when no filter maps the dimension', () => {
    expect(crossFilterValues([region], {}, { modelId: 'm3', field: 'X.y' }, 'a')).toBeUndefined()
  })
})
