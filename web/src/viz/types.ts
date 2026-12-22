// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

/**
 * Columnar query result: the input of every visualisation.
 *
 * The shape mirrors the query engine's JSON response so a result can be
 * handed to a chart without copying. Values are stored column-major:
 * `data[columnIndex][rowIndex]`.
 *
 * Encoding rules (lossless JSON):
 * - `integer` values outside the JS safe range and every `decimal` value
 *   arrive as strings; `toNumber` converts them for plotting.
 * - `date` is `YYYY-MM-DD`, `timestamp` is RFC 3339 with an offset and `time`
 *   is `HH:MM:SS[.fff]`.
 * - SQL NULL is `null`.
 */
export type ColumnType =
  | 'string'
  | 'integer'
  | 'decimal'
  | 'float'
  | 'boolean'
  | 'date'
  | 'timestamp'
  | 'time'
  | 'json'
  | 'unknown'

export type Cell = string | number | boolean | null

/** Optional hints from the semantic layer about what a column means. */
export interface ColumnSemantic {
  role?: 'dimension' | 'measure'
  unit?: 'currency' | 'percent' | 'duration'
  /** ISO 4217 code when `unit` is `currency`. */
  currency?: string
  /** Free-form format hint from the model, for example `0.0%`. */
  format?: string
  /** How values of several rows make one; absent means they add up. */
  combine?: 'min' | 'max' | 'none'
}

export interface ResultColumn {
  name: string
  type: ColumnType
  /** The database's own type name, for display only. */
  dbType?: string
  /** Human label; falls back to `name`. */
  label?: string
  /** IANA zone the engine converted `timestamp` values to for display. */
  timezone?: string
  semantic?: ColumnSemantic
}

export interface QueryResult {
  queryId?: string
  columns: ResultColumn[]
  /** Column-major values: `data[c][r]`. */
  data: Cell[][]
  rowCount: number
  /** True when the engine stopped at a row limit. */
  truncated: boolean
  durationMs?: number
}
