// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

/**
 * Sorting, ranking and section filtering of query results. Everything here is
 * pure and works on the column-major viz result, client-side: the stored query
 * is not changed, so a block's order never costs a round trip.
 */

import { isMeasure, toNumber } from '@/viz/result'
import type { Cell, QueryResult } from '@/viz/types'

import { isVariableItem } from './variables'

export type SortDir = 'asc' | 'desc'

export interface SortSpec {
  field: string
  dir: SortDir
}

export interface Ranking {
  measure: string
  n: number
  /** The N best, the N worst, or everything with at least `min`. */
  order: 'top' | 'bottom' | 'atLeast'
  /** The smallest value kept by `atLeast`. */
  min?: number
  /** Gathers what the ranking leaves out into one Others item. */
  others?: boolean
  /** What is ranked. Absent means the sum per group; `rows` ranks each result row on its own. */
  by?: 'rows'
}

export const MAX_SORTS = 10
export const MAX_RANK = 1000

/** Compares two cells: numbers numerically, anything else as text; missing values last. */
function compareCells(a: Cell, b: Cell, numeric: boolean): number {
  if (a === null || b === null) return a === b ? 0 : a === null ? 1 : -1
  if (numeric) {
    const x = toNumber(a)
    const y = toNumber(b)
    if (x !== null && y !== null) return x - y
  }
  if (typeof a === 'number' && typeof b === 'number') return a - b
  return String(a).localeCompare(String(b), undefined, { numeric: true, sensitivity: 'base' })
}

/** A copy of the result with its rows in the given order (indexes into the old rows). */
function reorder(result: QueryResult, rows: readonly number[]): QueryResult {
  return {
    ...result,
    data: result.data.map((col) => rows.map((r) => col[r] ?? null)),
    rowCount: rows.length,
  }
}

const rowIndexes = (result: QueryResult) => Array.from({ length: result.rowCount }, (_, i) => i)

/** Sorts rows by the sorts in order (the first is the primary key); unknown fields are skipped. */
export function applySorts(
  result: QueryResult,
  sorts: readonly SortSpec[] | undefined,
): QueryResult {
  const keys = (sorts ?? [])
    .map((s) => ({ s, i: result.columns.findIndex((c) => c.name === s.field) }))
    .filter((k) => k.i >= 0)
  if (keys.length === 0) return result
  const rows = rowIndexes(result).sort((a, b) => {
    for (const { s, i } of keys) {
      const col = result.data[i] ?? []
      const column = result.columns[i]
      const cmp = compareCells(col[a] ?? null, col[b] ?? null, column ? isMeasure(column) : false)
      // Missing values stay last in both directions.
      const missing = (col[a] ?? null) === null || (col[b] ?? null) === null
      if (cmp !== 0) return s.dir === 'desc' && !missing ? -cmp : cmp
    }
    return a - b
  })
  return reorder(result, rows)
}

/**
 * The objects whose values make one ranked group: a chart's categories, a cross
 * table's rows, and the dimensions a table shows. Without any, rows are ranked.
 */
export function rankGroups(
  block: { type: string; kind: string },
  slots: Partial<Record<'fields' | 'rows' | 'columns' | 'category' | 'series', string[]>>,
  isMeasureField: (field: string) => boolean,
): string[] {
  if (block.type === 'chart') return slots.category ?? slots.series ?? []
  if (block.type !== 'table') return []
  if (block.kind === 'cross') return slots.rows ?? slots.columns ?? []
  return (slots.fields ?? []).filter((f) => !isMeasureField(f))
}

/** How Others is made: its label, and the other dimensions the block shows, each kept apart. */
export interface OthersSpec {
  label: string
  split: readonly string[]
}

/** The dimensions a block shows besides the ranked ones: a cross table's columns, a chart's series. */
export function splitFields(
  block: { type: string; kind: string },
  slots: Partial<Record<'columns' | 'series', string[]>>,
  groups: readonly string[],
): string[] {
  const list =
    block.type === 'chart' ? slots.series : block.kind === 'cross' ? slots.columns : undefined
  return (list ?? []).filter((f) => !groups.includes(f))
}

/**
 * The rows of Others: one per value of the split dimensions, with the ranked
 * fields holding its label. Measures are added up, or their smallest or largest
 * taken, as the model says; a value that cannot be combined, such as an
 * average or a calculated value, is left empty rather than shown wrong.
 */
function othersRows(
  result: QueryResult,
  rows: readonly number[],
  groups: readonly number[],
  spec: OthersSpec,
): Cell[][] {
  const split = spec.split.map((f) => result.columns.findIndex((c) => c.name === f))
  const buckets = new Map<string, number[]>()
  for (const r of rows) {
    const key = JSON.stringify(split.map((i) => result.data[i]?.[r] ?? null))
    const list = buckets.get(key)
    if (list) list.push(r)
    else buckets.set(key, [r])
  }
  return [...buckets.values()].map((bucket) =>
    result.columns.map((column, i) => {
      if (groups.includes(i)) return spec.label
      const col = result.data[i] ?? []
      if (split.includes(i)) return col[bucket[0] ?? 0] ?? null
      const combine = column.semantic?.combine
      if (!isMeasure(column) || combine === 'none' || isVariableItem(column.name)) return null
      const values = bucket.flatMap((r) => toNumber(col[r] ?? null) ?? [])
      if (values.length === 0) return null
      if (combine === 'min') return values.reduce((a, b) => Math.min(a, b))
      if (combine === 'max') return values.reduce((a, b) => Math.max(a, b))
      return values.reduce((a, b) => a + b)
    }),
  )
}

/**
 * Keeps the top or bottom N groups by the sum of a measure, or the top or
 * bottom N rows when the ranking says so or there is nothing to group by. The
 * best comes first; a group keeps all its rows, in their own order. `atLeast`
 * keeps every group from `min` up. With `others`, what is left out follows the
 * kept rows as Others.
 */
export function applyRanking(
  result: QueryResult,
  ranking: Ranking | undefined,
  groups: readonly string[] = [],
  others?: OthersSpec,
): QueryResult {
  if (!ranking) return result
  const i = result.columns.findIndex((c) => c.name === ranking.measure)
  const atLeast = ranking.order === 'atLeast'
  const limit = atLeast ? (ranking.min ?? NaN) : ranking.n
  if (i < 0 || !Number.isFinite(limit) || (!atLeast && limit < 1)) return result
  const col = result.data[i] ?? []
  const named = groups
    .filter((g) => g !== ranking.measure)
    .map((g) => result.columns.findIndex((c) => c.name === g))
    .filter((k) => k >= 0)
  const keys = ranking.by === 'rows' ? [] : named
  const ranked = new Map<string, { sum: number | null; rows: number[] }>()
  for (const r of rowIndexes(result)) {
    const key =
      keys.length === 0 ? String(r) : JSON.stringify(keys.map((k) => result.data[k]?.[r] ?? null))
    const group = ranked.get(key) ?? { sum: null, rows: [] }
    ranked.set(key, group)
    group.rows.push(r)
    const value = toNumber(col[r] ?? null)
    if (value !== null) group.sum = (group.sum ?? 0) + value
  }
  const sign = ranking.order === 'bottom' ? 1 : -1
  const ordered = [...ranked.values()]
    .filter((g) => g.sum !== null && (!atLeast || g.sum >= limit))
    // The sort is stable: equal sums keep the order they were first seen in.
    .sort((a, b) => sign * ((a.sum ?? 0) - (b.sum ?? 0)))
  const rows = (atLeast ? ordered : ordered.slice(0, Math.floor(limit))).flatMap((g) => g.rows)
  const kept = reorder(result, rows)
  if (!ranking.others || !others || named.length === 0) return kept
  const inKept = new Set(rows)
  const left = rowIndexes(result).filter((r) => !inKept.has(r))
  return append(kept, othersRows(result, left, named, others))
}

/** The result with these rows after its own. */
function append(result: QueryResult, rows: readonly Cell[][]): QueryResult {
  if (rows.length === 0) return result
  return {
    ...result,
    data: result.data.map((col, i) => [...col, ...rows.map((r) => r[i] ?? null)]),
    rowCount: result.rowCount + rows.length,
  }
}

/** Ranking first (which rows), then the block's sorts (in which order). */
export function shapeResult(
  result: QueryResult,
  shape: { sorts?: readonly SortSpec[]; ranking?: Ranking },
  groups?: readonly string[],
  others?: OthersSpec,
): QueryResult {
  const ranked = applyRanking(result, shape.ranking, groups, others)
  // Others stays last, whatever the sorts say.
  const kept = applyRanking(result, shape.ranking && { ...shape.ranking, others: false }, groups)
  if (ranked.rowCount === kept.rowCount) return applySorts(ranked, shape.sorts)
  const tail = Array.from({ length: ranked.rowCount - kept.rowCount }, (_, r) =>
    ranked.data.map((col) => col[kept.rowCount + r] ?? null),
  )
  return append(applySorts(kept, shape.sorts), tail)
}

/**
 * The order of a cross table's rows, as indexes into its row keys. With two or
 * more row dimensions the rows are grouped by them: the block's sorts on row
 * dimensions come first, then the other row dimensions ascending, left to
 * right. A ranking or a sort on anything else (a measure, say) already sets the
 * order, so the rows are then kept as they came.
 */
export function crossRowOrder(
  rowKeys: readonly Cell[][],
  rows: readonly string[],
  columns: readonly string[],
  shape: { sorts?: readonly SortSpec[] | undefined; ranking?: Ranking | undefined },
): number[] {
  const order = rowKeys.map((_, i) => i)
  const sorts = shape.sorts ?? []
  const other = sorts.some((s) => !rows.includes(s.field) && !columns.includes(s.field))
  if (rows.length < 2 || shape.ranking || other) return order
  const keys = [
    ...sorts.filter((s) => rows.includes(s.field)),
    ...rows
      .filter((r) => !sorts.some((s) => s.field === r))
      .map((field) => ({ field, dir: 'asc' as const })),
  ].map((s) => ({ i: rows.indexOf(s.field), desc: s.dir === 'desc' }))
  return order.sort((a, b) => {
    for (const { i, desc } of keys) {
      const x = rowKeys[a]?.[i] ?? null
      const y = rowKeys[b]?.[i] ?? null
      const cmp = compareCells(x, y, false)
      // Missing values stay last in both directions.
      if (cmp !== 0) return desc && x !== null && y !== null ? -cmp : cmp
    }
    return a - b
  })
}

/**
 * The order of a cross table's columns. With two or more column dimensions the
 * columns are grouped by them, so each header spans its group. Pass `ranking`
 * when the ranking ranks the columns: their order is then kept.
 */
export function crossColumnOrder(
  colKeys: readonly Cell[][],
  columns: readonly string[],
  sorts: readonly SortSpec[] | undefined,
  ranking?: Ranking,
): number[] {
  const own = (sorts ?? []).filter((s) => columns.includes(s.field))
  return crossRowOrder(colKeys, columns, [], { sorts: own, ranking })
}

/**
 * The header cells of one level of stacked column headers: neighbouring columns
 * that share the key down to this level are one cell. Positions are in `order`.
 */
export function headerRuns(
  colKeys: readonly Cell[][],
  order: readonly number[],
  level: number,
): { start: number; span: number }[] {
  const path = (c: number) => JSON.stringify((colKeys[c] ?? []).slice(0, level + 1))
  const runs: { start: number; span: number }[] = []
  order.forEach((c, i) => {
    const run = runs[runs.length - 1]
    if (run && path(order[run.start] ?? -1) === path(c)) run.span++
    else runs.push({ start: i, span: 1 })
  })
  return runs
}

/** Sets or changes the direction of a field's sort, keeping its place; a new sort goes last. */
export function setSortDir(sorts: readonly SortSpec[] | undefined, field: string, dir: SortDir) {
  const list = sorts ?? []
  if (list.some((s) => s.field === field)) {
    return list.map((s) => (s.field === field ? { ...s, dir } : s))
  }
  return list.length >= MAX_SORTS ? [...list] : [...list, { field, dir }]
}

export const clearSort = (sorts: readonly SortSpec[] | undefined, field: string): SortSpec[] =>
  (sorts ?? []).filter((s) => s.field !== field)

/** Moves a sort to another place in the order. */
export function moveSort(sorts: readonly SortSpec[] | undefined, from: number, to: number) {
  const list = [...(sorts ?? [])]
  const [item] = list.splice(from, 1)
  if (!item) return list
  list.splice(Math.min(Math.max(to, 0), list.length), 0, item)
  return list
}

export const sortOf = (sorts: readonly SortSpec[] | undefined, field: string) => {
  const i = (sorts ?? []).findIndex((s) => s.field === field)
  return i < 0 ? undefined : { dir: (sorts ?? [])[i]?.dir ?? 'asc', position: i + 1 }
}

/** The distinct values of a column in result order, or sorted when the section says so. */
export function sectionValues(
  result: QueryResult | undefined,
  dimension: string,
  sort?: string,
): Cell[] {
  const i = result?.columns.findIndex((c) => c.name === dimension) ?? -1
  if (!result || i < 0) return []
  const seen = new Set<Cell>()
  for (const v of result.data[i] ?? []) seen.add(v)
  const values = [...seen]
  if (sort === 'asc' || sort === 'desc') {
    values.sort((a, b) => {
      const cmp = compareCells(a, b, false)
      return sort === 'desc' && a !== null && b !== null ? -cmp : cmp
    })
  }
  return values
}

/** The rows of a result where the column equals the value; a result without the column is returned whole. */
export function filterToValue(result: QueryResult, dimension: string, value: Cell): QueryResult {
  const i = result.columns.findIndex((c) => c.name === dimension)
  if (i < 0) return result
  const col = result.data[i] ?? []
  return reorder(
    result,
    rowIndexes(result).filter((r) => (col[r] ?? null) === value),
  )
}

/** The zoom that fits a page of `need` px into `avail` px while reading; 1 when it fits or while designing. */
export function fitScale(readOnly: boolean, need: number, avail: number): number {
  return readOnly && need > avail ? Math.max(0.4, avail / need) : 1
}
