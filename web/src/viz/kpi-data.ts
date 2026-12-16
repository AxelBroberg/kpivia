// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { column, getColumn, isTemporalType, toNumber, toTime } from './result'
import type { VizSettings } from './settings'
import type { QueryResult } from './types'

export interface KpiValue {
  value: number | null
  /** The value compared against: previous period or target. */
  reference: number | null
  delta: number | null
  /** Relative change; null when the reference is zero or missing. */
  deltaRatio: number | null
  direction: 'up' | 'down' | 'flat' | null
  /** Whether the change is good, given `goodDirection`. */
  good: boolean | null
  /** Values in time order for the sparkline. */
  trend: number[]
  trendTimes: number[]
}

/**
 * KPI from a result: with a time dimension, the latest row is the value and
 * the one before it the previous period; otherwise the first row.
 */
export function computeKpi(result: QueryResult, settings: VizSettings): KpiValue {
  const measure = settings.measures?.[0]
  if (!measure) throw new Error('KPI needs a value column')
  const values = column(result, measure).map(toNumber)
  let order = values.map((_, i) => i)
  let times: number[] = []
  const dim = settings.dimension ? getColumn(result, settings.dimension) : undefined
  if (dim && isTemporalType(dim.type)) {
    const t = column(result, dim.name).map(toTime)
    order = order.filter((i) => t[i] !== null).sort((a, b) => (t[a] ?? 0) - (t[b] ?? 0))
    times = order.map((i) => t[i] ?? 0)
  }
  const ordered = order.map((i) => values[i] ?? null)
  const hasTime = times.length > 0
  const value = hasTime ? (ordered[ordered.length - 1] ?? null) : (ordered[0] ?? null)
  const comparison =
    settings.comparison ??
    (settings.target !== undefined ? 'target' : hasTime ? 'previous' : 'none')
  const reference =
    comparison === 'target'
      ? (settings.target ?? null)
      : comparison === 'previous' && hasTime
        ? (ordered[ordered.length - 2] ?? null)
        : null
  const delta = value !== null && reference !== null ? value - reference : null
  const deltaRatio = delta !== null && reference ? delta / Math.abs(reference) : null
  const direction = delta === null ? null : delta > 0 ? 'up' : delta < 0 ? 'down' : 'flat'
  const goodUp = (settings.goodDirection ?? 'up') === 'up'
  const good = direction === null || direction === 'flat' ? null : (direction === 'up') === goodUp
  const trend = hasTime ? ordered.filter((v): v is number => v !== null) : []
  return { value, reference, delta, deltaRatio, direction, good, trend, trendTimes: times }
}
