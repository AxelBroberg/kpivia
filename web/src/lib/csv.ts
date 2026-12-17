// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { columnLabel } from '@/viz/result'
import type { Cell, QueryResult } from '@/viz/types'

const NUMERIC_TYPES = new Set(['integer', 'decimal', 'float'])
const NUMBER_TEXT = /^[-+]?(\d+\.?\d*|\.\d+)([eE][-+]?\d+)?$/

/**
 * Spreadsheet programs run a cell that starts with one of these as a formula.
 * A text cell that does is prefixed with an apostrophe so it stays text.
 */
const FORMULA_START = /^[=+\-@\t\r]/

function cellText(value: Cell, numeric: boolean): string {
  if (value === null) return ''
  if (typeof value === 'number' || typeof value === 'boolean') return String(value)
  // Decimals and large integers arrive as strings: a real number is not a formula.
  if (numeric && NUMBER_TEXT.test(value)) return value
  return FORMULA_START.test(value) ? `'${value}` : value
}

function quote(text: string): string {
  return /[",\r\n]/.test(text) ? `"${text.replaceAll('"', '""')}"` : text
}

/**
 * A result as CSV text: a header row of column labels, one line per row, CRLF line ends,
 * commas, quotes doubled. Cells that could run as a formula are neutralised (see above).
 * The result is column-major; only its columns are written, so what the viewer was
 * allowed to load is all there can be in the file.
 */
export function resultToCsv(result: QueryResult): string {
  const header = result.columns.map((c) => quote(cellText(columnLabel(c), false)))
  const lines = [header.join(',')]
  for (let r = 0; r < result.rowCount; r++) {
    lines.push(
      result.columns
        .map((c, i) => quote(cellText(result.data[i]?.[r] ?? null, NUMERIC_TYPES.has(c.type))))
        .join(','),
    )
  }
  return lines.join('\r\n') + '\r\n'
}

/** A safe file name for a download: no path characters, never empty. */
export function csvFileName(name: string): string {
  const base = name
    .replace(/[^\p{L}\p{N}._ -]+/gu, '_')
    .trim()
    .slice(0, 80)
  return `${base === '' ? 'export' : base}.csv`
}

/** Saves CSV text as a UTF-8 file with a byte order mark so Excel reads it as UTF-8. */
export function downloadCsv(name: string, text: string): void {
  const blob = new Blob(['\uFEFF', text], { type: 'text/csv;charset=utf-8' })
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = csvFileName(name)
  a.rel = 'noopener'
  document.body.append(a)
  a.click()
  a.remove()
  setTimeout(() => {
    URL.revokeObjectURL(url)
  }, 0)
}
