// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { describe, expect, it } from 'vitest'

import type { DashboardFilter } from '@/components/dashboard/filters'

import { embedFilterValues } from './filters'

const filters = [
  { id: 'region', label: 'Region', type: 'text', op: 'eq', mappings: [], default: 'EU' },
  { id: 'year', label: 'Year', type: 'number', op: 'eq', mappings: [] },
] as unknown as DashboardFilter[]

describe('embedFilterValues', () => {
  it('uses defaults without a parameter', () => {
    expect(embedFilterValues(filters, undefined)).toEqual({ region: 'EU' })
  })

  it('overrides known filters only, with text values', () => {
    expect(embedFilterValues(filters, '{"region":"US","year":"2026","other":"x"}')).toEqual({
      region: 'US',
      year: '2026',
    })
    expect(embedFilterValues(filters, '{"region":5,"year":null}')).toEqual({ region: 'EU' })
  })

  it('ignores malformed parameters', () => {
    for (const p of ['nope', '[]', '"x"', 'null', '{']) {
      expect(embedFilterValues(filters, p), p).toEqual({ region: 'EU' })
    }
  })
})
