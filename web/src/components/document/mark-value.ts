// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { createFormatter } from '@/viz/format'
import type { QueryResult } from '@/viz/types'

import type { DrillValue } from './hierarchies'

/**
 * The value of a clicked chart mark in a result column: the cell whose formatted
 * or plain text is the mark's name, else the cell at the mark's position.
 */
export function markValue(
  result: QueryResult,
  field: string,
  mark: { name: string; dataIndex: number },
  locale: string,
): { value: DrillValue; label: string } | undefined {
  const i = result.columns.findIndex((c) => c.name === field)
  const col = result.columns[i]
  const values = result.data[i]
  if (!col || !values) return undefined
  const fmt = createFormatter(col, locale, {}, values)
  let at = values.findIndex((v) => v !== null && (String(v) === mark.name || fmt(v) === mark.name))
  if (at < 0) at = mark.dataIndex
  const v = values[at]
  if (v === null || v === undefined || v === '') return undefined
  return { value: v, label: fmt(v) }
}
