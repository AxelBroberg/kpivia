// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { formatWithPattern } from './pattern'
import { isNumericType, isTemporalType, toNumber, toTime } from './result'
import type { Cell, QueryResult, ResultColumn } from './types'

export type NumberStyle = 'number' | 'currency' | 'percent' | 'compact' | 'duration'
export type DateGranularity =
  'year' | 'quarter' | 'month' | 'week' | 'day' | 'hour' | 'minute' | 'second'

/** User-chosen formatting for one column. Every field is optional. */
export interface FormatOptions {
  style?: NumberStyle
  /** ISO 4217 code for `currency`. */
  currency?: string
  /** Fixed number of fraction digits. */
  decimals?: number
  prefix?: string
  suffix?: string
  /** Percent values are ratios (0.25 = 25 %) unless this is true. */
  percentIsWhole?: boolean
  /**
   * Group digits with the locale's thousands separator. Absent keeps the
   * default of the style; `false` turns grouping off, `true` forces it. Ignored
   * for compact and duration styles and when a pattern applies (the pattern
   * wins).
   */
  thousands?: boolean
  dateGranularity?: DateGranularity
  /** IANA zone for timestamps; defaults to UTC so output is stable. */
  timeZone?: string
  /**
   * Excel-style pattern such as `#,##0.00;[Red](#,##0.00)`. Wins over the
   * style and decimals when it is valid.
   */
  pattern?: string
  /** Text shown for SQL NULL. */
  nullText?: string
}

export type CellFormatter = (cell: Cell) => string

const NULL_TEXT = '–'
const nfCache = new Map<string, Intl.NumberFormat>()
const dfCache = new Map<string, Intl.DateTimeFormat>()

function numberFormat(locale: string, opts: Intl.NumberFormatOptions): Intl.NumberFormat {
  const key = `${locale}|${JSON.stringify(opts)}`
  let nf = nfCache.get(key)
  if (!nf) {
    nf = new Intl.NumberFormat(locale, opts)
    nfCache.set(key, nf)
  }
  return nf
}

function dateFormat(locale: string, opts: Intl.DateTimeFormatOptions): Intl.DateTimeFormat {
  const key = `${locale}|${JSON.stringify(opts)}`
  let df = dfCache.get(key)
  if (!df) {
    df = new Intl.DateTimeFormat(locale, opts)
    dfCache.set(key, df)
  }
  return df
}

/** Picks number formatting from column semantics when the user chose none. */
export function inferFormat(col: ResultColumn): FormatOptions {
  const s = col.semantic
  if (s?.unit === 'currency') return { style: 'currency', currency: s.currency ?? 'USD' }
  if (s?.unit === 'percent') return { style: 'percent' }
  if (s?.unit === 'duration') return { style: 'duration' }
  if (s?.format && formatWithPattern(1, s.format, 'en-US')) return { pattern: s.format }
  if (s?.format?.endsWith('%')) return { style: 'percent' }
  const n = col.name.toLowerCase()
  if (/(^|_)(pct|percent|percentage|rate|ratio|share)($|_)/.test(n)) return { style: 'percent' }
  if (/(^|_)(duration|seconds|secs)($|_)/.test(n)) return { style: 'duration' }
  // A number grouped by is a label (a year, a code): 2024, not 2,024.
  if (s?.role === 'dimension') return { thousands: false }
  return {}
}

export function formatNumber(value: number, opts: FormatOptions, locale: string): string {
  if (opts.pattern) {
    const p = formatWithPattern(value, opts.pattern, locale)
    if (p) return `${opts.prefix ?? ''}${p.text}${opts.suffix ?? ''}`
  }
  const style = opts.style ?? 'number'
  const digits =
    opts.decimals === undefined
      ? {}
      : { minimumFractionDigits: opts.decimals, maximumFractionDigits: opts.decimals }
  const grouping = opts.thousands === undefined ? {} : { useGrouping: opts.thousands }
  let out: string
  switch (style) {
    case 'currency':
      out = numberFormat(locale, {
        style: 'currency',
        currency: opts.currency ?? 'USD',
        // Cents add noise to large amounts.
        ...(Math.abs(value) >= 1000 ? { minimumFractionDigits: 0, maximumFractionDigits: 0 } : {}),
        ...digits,
        ...grouping,
      }).format(value)
      break
    case 'percent':
      out = numberFormat(locale, {
        style: 'percent',
        maximumFractionDigits: 1,
        ...digits,
        ...grouping,
      }).format(opts.percentIsWhole ? value / 100 : value)
      break
    case 'compact':
      out = numberFormat(locale, {
        notation: 'compact',
        maximumFractionDigits: 1,
        ...digits,
      }).format(value)
      break
    case 'duration':
      out = formatDuration(value)
      break
    default:
      out = numberFormat(locale, {
        maximumFractionDigits: Math.abs(value) >= 100 ? 0 : 2,
        ...digits,
        ...grouping,
      }).format(value)
  }
  return `${opts.prefix ?? ''}${out}${opts.suffix ?? ''}`
}

/** Formats seconds as `1d 2h`, `3h 4m`, `5m 6s` or `7.5s`. */
export function formatDuration(seconds: number): string {
  const sign = seconds < 0 ? '-' : ''
  let s = Math.abs(seconds)
  if (s < 60) return `${sign}${Number(s.toFixed(s < 10 ? 1 : 0))}s`
  const d = Math.floor(s / 86400)
  s -= d * 86400
  const h = Math.floor(s / 3600)
  s -= h * 3600
  const m = Math.floor(s / 60)
  s = Math.round(s - m * 60)
  const parts: string[] = []
  if (d) parts.push(`${d}d`)
  if (h) parts.push(`${h}h`)
  if (m && !d) parts.push(`${m}m`)
  if (s && !d && !h) parts.push(`${s}s`)
  return sign + parts.slice(0, 2).join(' ')
}

const GRANULARITY_OPTIONS: Record<DateGranularity, Intl.DateTimeFormatOptions> = {
  year: { year: 'numeric' },
  quarter: { year: 'numeric' },
  month: { year: 'numeric', month: 'short' },
  week: { year: 'numeric', month: 'short', day: 'numeric' },
  day: { year: 'numeric', month: 'short', day: 'numeric' },
  hour: { month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit' },
  minute: { month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit' },
  second: {
    year: 'numeric',
    month: 'short',
    day: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
    second: '2-digit',
  },
}

export function formatDate(
  epochMs: number,
  granularity: DateGranularity,
  locale: string,
  timeZone = 'UTC',
): string {
  const df = dateFormat(locale, { ...GRANULARITY_OPTIONS[granularity], timeZone })
  if (granularity === 'quarter') {
    const d = new Date(epochMs)
    const q = Math.floor(d.getUTCMonth() / 3) + 1
    return `Q${q} ${df.format(d)}`
  }
  return df.format(epochMs)
}

/**
 * Infers the coarsest granularity that still tells the values apart, for
 * example `month` when every value is the first of a month at midnight.
 */
export function inferGranularity(values: readonly Cell[]): DateGranularity {
  let level = 0 // 0 year, 1 quarter, 2 month, 3 day, 4 hour, 5 minute, 6 second
  for (const v of values) {
    const t = toTime(v)
    if (t === null) continue
    const d = new Date(t)
    if (d.getUTCMilliseconds() || d.getUTCSeconds()) return 'second'
    if (d.getUTCMinutes()) level = Math.max(level, 5)
    else if (d.getUTCHours()) level = Math.max(level, 4)
    else if (d.getUTCDate() !== 1) level = Math.max(level, 3)
    else if (d.getUTCMonth() % 3) level = Math.max(level, 2)
    else if (d.getUTCMonth()) level = Math.max(level, 1)
  }
  return (['year', 'quarter', 'month', 'day', 'hour', 'minute', 'second'] as const)[level] ?? 'day'
}

/** Returns a formatter for one column, merging user options over inferred ones. */
export function createFormatter(
  col: ResultColumn,
  locale: string,
  user: FormatOptions = {},
  values?: readonly Cell[],
): CellFormatter {
  const opts: FormatOptions = { ...inferFormat(col), ...user }
  const nullText = opts.nullText ?? NULL_TEXT
  if (isNumericType(col.type)) {
    return (cell) => {
      const n = toNumber(cell)
      return n === null ? nullText : formatNumber(n, opts, locale)
    }
  }
  if (isTemporalType(col.type)) {
    const granularity =
      opts.dateGranularity ??
      (values ? inferGranularity(values) : col.type === 'date' ? 'day' : 'second')
    return (cell) => {
      const t = toTime(cell)
      // A label among the dates, such as Others, is shown as it is.
      if (t === null) return typeof cell === 'string' && cell !== '' ? cell : nullText
      return formatDate(t, granularity, locale, opts.timeZone)
    }
  }
  if (col.type === 'boolean') {
    return (cell) => (cell === null ? nullText : cell === true || cell === 'true' ? '✓' : '✗')
  }
  return (cell) => {
    if (cell === null) return nullText
    if (typeof cell === 'object') return JSON.stringify(cell)
    return `${opts.prefix ?? ''}${String(cell)}${opts.suffix ?? ''}`
  }
}

/** Formatters for every column of a result, keyed by column name. */
export function createFormatters(
  result: QueryResult,
  locale: string,
  user: Record<string, FormatOptions> = {},
): Record<string, CellFormatter> {
  const out: Record<string, CellFormatter> = {}
  result.columns.forEach((col, i) => {
    out[col.name] = createFormatter(col, locale, user[col.name], result.data[i])
  })
  return out
}

/** Compact formatter for value axes: `1.2K`, `3.4M`, `25%`, `$1.2K`. */
export function createAxisFormatter(
  col: ResultColumn,
  locale: string,
  user: FormatOptions = {},
): (value: number) => string {
  const opts: FormatOptions = { ...inferFormat(col), ...user }
  if (opts.style === 'percent' || opts.style === 'duration') {
    return (v) => formatNumber(v, { ...opts, decimals: undefined }, locale)
  }
  if (opts.style === 'currency') {
    return (v) =>
      numberFormat(locale, {
        style: 'currency',
        currency: opts.currency ?? 'USD',
        notation: 'compact',
        // Explicit minimum: the default (2 for currencies) is clamped to the
        // maximum differently by different ICU versions ("€260K" vs "€260.0K").
        minimumFractionDigits: 0,
        maximumFractionDigits: 1,
      }).format(v)
  }
  return (v) => formatNumber(v, { ...opts, style: 'compact', decimals: undefined }, locale)
}
