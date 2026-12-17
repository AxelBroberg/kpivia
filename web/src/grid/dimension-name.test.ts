// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { describe, expect, it } from 'vitest'

import { baseModelName, dimensionNameFor } from './dimension-name'

describe('dimensionNameFor', () => {
  it('makes a valid model name from a label', () => {
    expect(dimensionNameFor('Revenue band')).toBe('revenue_band')
    expect(dimensionNameFor('  Åldersgrupp (år) ')).toBe('ldersgrupp_r')
    expect(dimensionNameFor('2024 tiers')).toBe('g_2024_tiers')
    expect(dimensionNameFor('!!!')).toBe('')
  })
})

describe('baseModelName', () => {
  it('reads the model from the first dimension or measure', () => {
    expect(baseModelName({ dimensions: [{ field: 'orders.country' }], measures: [] })).toBe(
      'orders',
    )
    expect(baseModelName({ measures: ['sales.revenue'] })).toBe('sales')
    expect(baseModelName({ measures: [], dimensions: [] })).toBeUndefined()
  })
})
