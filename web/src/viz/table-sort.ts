// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { isNumericType, isTemporalType, toNumber, toTime } from './result'
import type { Cell, QueryResult } from './types'

export type SortState = { column: number; dir: 'asc' | 'desc' } | null

function compare(a: Cell, b: Cell, kind: 'number' | 'time' | 'text'): number {
  if (a === b) return 0
  if (a === null) return 1
  if (b === null) return -1
  if (kind === 'number') return (toNumber(a) ?? 0) - (toNumber(b) ?? 0)
  if (kind === 'time') return (toTime(a) ?? 0) - (toTime(b) ?? 0)
  return String(a).localeCompare(String(b))
}

export function sortedRowOrder(result: QueryResult, sort: SortState): number[] {
  const order = Array.from({ length: result.rowCount }, (_, i) => i)
  if (!sort) return order
  const col = result.columns[sort.column]
  const values = result.data[sort.column] ?? []
  if (!col) return order
  const kind = isNumericType(col.type) ? 'number' : isTemporalType(col.type) ? 'time' : 'text'
  const sign = sort.dir === 'asc' ? 1 : -1
  return order.sort((a, b) => {
    const va = values[a] ?? null
    const vb = values[b] ?? null
    // Empty values stay at the bottom in both directions.
    if (va === null || vb === null) return (va === null ? 1 : 0) - (vb === null ? 1 : 0) || a - b
    return sign * compare(va, vb, kind) || a - b
  })
}
