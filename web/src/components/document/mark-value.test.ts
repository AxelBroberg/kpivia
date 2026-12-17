// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { describe, expect, it } from 'vitest'

import type { QueryResult } from '@/viz/types'

import { markValue } from './mark-value'

const result: QueryResult = {
  queryId: 'q',
  columns: [
    { name: 's.region', type: 'string', label: 'Region' },
    { name: 's.year', type: 'integer', label: 'Year' },
  ],
  data: [
    ['North', 'South', null],
    [2024, 2025, 2026],
  ],
  rowCount: 3,
  truncated: false,
}

describe('markValue', () => {
  it('finds the cell a clicked mark names, else the one at its position', () => {
    expect(markValue(result, 's.region', { name: 'South', dataIndex: 0 }, 'en')?.value).toBe(
      'South',
    )
    expect(markValue(result, 's.region', { name: 'unknown', dataIndex: 0 }, 'en')?.value).toBe(
      'North',
    )
    expect(markValue(result, 's.year', { name: '2025', dataIndex: 0 }, 'en')?.value).toBe(2025)
  })

  it('gives nothing for an empty cell or an unknown column', () => {
    expect(markValue(result, 's.region', { name: '', dataIndex: 2 }, 'en')).toBeUndefined()
    expect(markValue(result, 's.nope', { name: 'North', dataIndex: 0 }, 'en')).toBeUndefined()
  })
})
