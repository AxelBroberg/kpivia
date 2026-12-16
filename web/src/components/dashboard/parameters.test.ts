// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { describe, expect, it } from 'vitest'

import { clampParameter, defaultParameterValues, parametersFor } from './parameters'

const growth = { id: 'g', label: 'Growth', key: 'sales.growth', default: 0.05, min: 0, max: 1 }
const price = { id: 'p', label: 'Price', key: 'cost.price', default: 10 }

describe('dashboard parameters', () => {
  it('starts at the defaults', () => {
    expect(defaultParameterValues([growth, price])).toEqual({ g: 0.05, p: 10 })
  })

  it('sends only changed parameters of models the query reads', () => {
    const q = { measures: ['sales.forecast'] }
    expect(parametersFor([growth, price], { g: 0.2, p: 12 }, q)).toEqual({ 'sales.growth': 0.2 })
    expect(parametersFor([growth, price], { g: 0.05, p: 10 }, q)).toBeUndefined()
    expect(parametersFor([], {}, q)).toBeUndefined()
  })

  it('finds models in dimensions, filters and segments', () => {
    const q = { measures: ['other.n'], dimensions: [{ field: 'cost.region' }] }
    expect(parametersFor([price], { p: 11 }, q)).toEqual({ 'cost.price': 11 })
  })

  it('clamps typed values to the range', () => {
    expect(clampParameter(growth, '2')).toBe(1)
    expect(clampParameter(growth, '-3')).toBe(0)
    expect(clampParameter(growth, '0.3')).toBe(0.3)
    expect(clampParameter(growth, 'abc')).toBeUndefined()
    expect(clampParameter(growth, '')).toBeUndefined()
  })
})
