// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import type { Cell, ColumnType, QueryResult, ResultColumn } from './types'

const NUMERIC: ReadonlySet<ColumnType> = new Set(['integer', 'decimal', 'float'])
const TEMPORAL: ReadonlySet<ColumnType> = new Set(['date', 'timestamp'])

export const isNumericType = (t: ColumnType) => NUMERIC.has(t)
export const isTemporalType = (t: ColumnType) => TEMPORAL.has(t)

export const columnLabel = (c: ResultColumn) => c.label ?? c.name

/** Builds a result from row-major data; handy for tests, stories and fixtures. */
export function fromRows(columns: ResultColumn[], rows: readonly (readonly Cell[])[]): QueryResult {
  const data: Cell[][] = columns.map(() => [])
  for (const row of rows) {
    columns.forEach((_, c) => {
      data[c]?.push(row[c] ?? null)
    })
  }
  return { columns, data, rowCount: rows.length, truncated: false }
}

export function columnIndex(result: QueryResult, name: string): number {
  return result.columns.findIndex((c) => c.name === name)
}

export function column(result: QueryResult, name: string): Cell[] {
  const i = columnIndex(result, name)
  if (i < 0) throw new Error(`unknown column "${name}"`)
  return result.data[i] ?? []
}

export function getColumn(result: QueryResult, name: string): ResultColumn {
  const c = result.columns.find((col) => col.name === name)
  if (!c) throw new Error(`unknown column "${name}"`)
  return c
}

/** Converts a cell to a finite number, or null. */
export function toNumber(cell: Cell): number | null {
  if (cell === null) return null
  if (typeof cell === 'number') return Number.isFinite(cell) ? cell : null
  if (typeof cell === 'boolean') return cell ? 1 : 0
  if (cell.trim() === '') return null
  const n = Number(cell)
  return Number.isFinite(n) ? n : null
}

/** Converts a date or timestamp cell to epoch milliseconds, or null. */
export function toTime(cell: Cell): number | null {
  if (cell === null || typeof cell === 'boolean') return null
  if (typeof cell === 'number') return cell
  // A plain date is a calendar day, not an instant: read it as UTC midnight.
  const s = /^\d{4}-\d{2}-\d{2}$/.test(cell) ? `${cell}T00:00:00Z` : cell
  const t = Date.parse(s)
  return Number.isNaN(t) ? null : t
}

const ID_LIKE = /(^id$|_id$|Id$|^code$|_code$|^zip|postal)/

/** Whether a column should be aggregated and plotted on a value axis. */
export function isMeasure(c: ResultColumn): boolean {
  if (c.semantic?.role) return c.semantic.role === 'measure'
  return isNumericType(c.type) && !ID_LIKE.test(c.name)
}

export function isDimension(c: ResultColumn): boolean {
  return !isMeasure(c) && c.type !== 'json'
}

export function distinctCount(values: readonly Cell[], cap = Infinity): number {
  const seen = new Set<Cell>()
  for (const v of values) {
    seen.add(v)
    if (seen.size > cap) break
  }
  return seen.size
}

export interface NumericStats {
  min: number
  max: number
  sum: number
  count: number
}

export function numericStats(values: readonly Cell[]): NumericStats | null {
  let min = Infinity
  let max = -Infinity
  let sum = 0
  let count = 0
  for (const v of values) {
    const n = toNumber(v)
    if (n === null) continue
    if (n < min) min = n
    if (n > max) max = n
    sum += n
    count++
  }
  return count ? { min, max, sum, count } : null
}

/** Stringifies a dimension value for use as a category key. */
export function categoryKey(cell: Cell): string {
  return cell === null ? '∅' : String(cell)
}

/** Distinct values in first-seen order. */
export function distinctValues(values: readonly Cell[]): Cell[] {
  const seen = new Set<string>()
  const out: Cell[] = []
  for (const v of values) {
    const k = categoryKey(v)
    if (!seen.has(k)) {
      seen.add(k)
      out.push(v)
    }
  }
  return out
}

/** Applies per-chart display names over the columns' own labels. */
export function withLabels(
  result: QueryResult,
  labels: Readonly<Record<string, string>> | undefined,
): QueryResult {
  if (!labels || !Object.values(labels).some((v) => v.trim())) return result
  return {
    ...result,
    columns: result.columns.map((c) => {
      const label = labels[c.name]?.trim()
      return label ? { ...c, label } : c
    }),
  }
}
