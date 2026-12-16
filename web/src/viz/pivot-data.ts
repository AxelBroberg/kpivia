// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { categoryKey, column, getColumn, toNumber } from './result'
import type { Aggregation } from './settings'
import type { Cell, QueryResult } from './types'

interface Acc {
  sum: number
  count: number
  min: number
  max: number
}

const empty = (): Acc => ({ sum: 0, count: 0, min: Infinity, max: -Infinity })

function add(acc: Acc, n: number) {
  acc.sum += n
  acc.count++
  if (n < acc.min) acc.min = n
  if (n > acc.max) acc.max = n
}

function value(acc: Acc | undefined, agg: Aggregation): number | null {
  if (!acc?.count) return agg === 'count' ? 0 : null
  switch (agg) {
    case 'sum':
      return acc.sum
    case 'avg':
      return acc.sum / acc.count
    case 'count':
      return acc.count
    case 'min':
      return acc.min
    case 'max':
      return acc.max
  }
}

export interface PivotTable {
  rowKeys: Cell[][]
  colKeys: Cell[][]
  /** Aggregated value for a row key index and column key index. */
  cell: (r: number, c: number) => number | null
  rowTotal: (r: number) => number | null
  colTotal: (c: number) => number | null
  grandTotal: number | null
}

/** Cross-tabulates a measure by row and column dimensions. */
export function pivot(
  result: QueryResult,
  rows: string[],
  cols: string[],
  measure: string,
  agg: Aggregation = 'sum',
): PivotTable {
  const rv = rows.map((r) => column(result, r))
  const cv = cols.map((c) => column(result, c))
  const mv = column(result, measure)
  getColumn(result, measure)
  const rowIndex = new Map<string, number>()
  const colIndex = new Map<string, number>()
  const rowKeys: Cell[][] = []
  const colKeys: Cell[][] = []
  const cells = new Map<string, Acc>()
  const rowTotals: Acc[] = []
  const colTotals: Acc[] = []
  const grand = empty()

  for (let i = 0; i < result.rowCount; i++) {
    const rk = rv.map((v) => v[i] ?? null)
    const ck = cv.map((v) => v[i] ?? null)
    const rks = rk.map(categoryKey).join('\u0000')
    const cks = ck.map(categoryKey).join('\u0000')
    let ri = rowIndex.get(rks)
    if (ri === undefined) {
      ri = rowKeys.length
      rowIndex.set(rks, ri)
      rowKeys.push(rk)
      rowTotals.push(empty())
    }
    let ci = colIndex.get(cks)
    if (ci === undefined) {
      ci = colKeys.length
      colIndex.set(cks, ci)
      colKeys.push(ck)
      colTotals.push(empty())
    }
    const n = agg === 'count' ? 1 : toNumber(mv[i] ?? null)
    if (n === null) continue
    const key = `${ri}|${ci}`
    let acc = cells.get(key)
    if (!acc) {
      acc = empty()
      cells.set(key, acc)
    }
    add(acc, n)
    add(rowTotals[ri] ?? empty(), n)
    add(colTotals[ci] ?? empty(), n)
    add(grand, n)
  }
  return {
    rowKeys,
    colKeys,
    cell: (r, c) => value(cells.get(`${r}|${c}`), agg),
    rowTotal: (r) => value(rowTotals[r], agg),
    colTotal: (c) => value(colTotals[c], agg),
    grandTotal: value(grand, agg),
  }
}
