// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { describe, expect, it } from 'vitest'

import { emptyDocument } from './model'
import { summaryItems } from './summary-items'

describe('summaryItems', () => {
  it('sends only semantic queries and at most twelve', () => {
    const def = emptyDocument()
    def.queries = [
      { id: 'q1', name: 'Revenue', query: { measures: ['orders.revenue'] } },
      { id: 'q2', name: 'Raw SQL', query: { sql: 'select 1', data_source: 'dw' } },
      ...Array.from({ length: 20 }, (_, i) => ({
        id: `x${String(i)}`,
        name: `Q${String(i)}`,
        query: { dimensions: [{ field: 'orders.status' }] },
      })),
    ]
    const items = summaryItems(def)
    expect(items).toHaveLength(12)
    expect(items[0]).toEqual({ title: 'Revenue', query: { measures: ['orders.revenue'] } })
    expect(items.some((i) => i.title === 'Raw SQL')).toBe(false)
  })
})
