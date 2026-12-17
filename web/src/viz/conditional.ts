// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { mix, readableTextOn } from './color'
import type { ChartPalette, StatusRole } from './palette'
import { column, numericStats, toNumber, type NumericStats } from './result'
import type { ConditionalRule, ThresholdRule } from './settings'
import type { Cell, QueryResult } from './types'

/** How one cell should look after conditional formatting. */
export interface CellStyle {
  background?: string
  color?: string
  /** Status shown as icon and label, never colour alone. */
  status?: StatusRole
  /** Data bar length in [0, 1] and where zero sits, for negative values. */
  bar?: { from: number; to: number; negative: boolean }
}

/** The inline style of a styled cell: its colours and data bar. */
export function cellCss(style: CellStyle | undefined): React.CSSProperties | undefined {
  if (!style) return undefined
  const css: React.CSSProperties = {}
  if (style.background) css.backgroundColor = style.background
  if (style.color) css.color = style.color
  if (style.bar) {
    const c = style.bar.negative ? 'var(--chart-8)' : 'var(--chart-1)'
    const from = `${(style.bar.from * 100).toFixed(2)}%`
    const to = `${(style.bar.to * 100).toFixed(2)}%`
    css.backgroundImage = `linear-gradient(to right, transparent ${from}, color-mix(in oklab, ${c} 28%, transparent) ${from}, color-mix(in oklab, ${c} 28%, transparent) ${to}, transparent ${to})`
  }
  return css
}

export const STATUS_ICON: Record<StatusRole, string> = {
  good: '●',
  warning: '▲',
  serious: '◆',
  critical: '✖',
}

export function ruleMatches(rule: ThresholdRule, cell: Cell): boolean {
  if (rule.operator === 'isNull') return cell === null
  if (cell === null) return false
  const n = toNumber(cell)
  const v = rule.value
  if (rule.operator === 'between') {
    return (
      n !== null && typeof v === 'number' && rule.value2 !== undefined && n >= v && n <= rule.value2
    )
  }
  if (typeof v === 'number') {
    if (n === null) return false
    switch (rule.operator) {
      case '>':
        return n > v
      case '>=':
        return n >= v
      case '<':
        return n < v
      case '<=':
        return n <= v
      case '=':
        return n === v
      case '!=':
        return n !== v
    }
  }
  const s = String(cell)
  switch (rule.operator) {
    case '=':
      return s === String(v)
    case '!=':
      return s !== String(v)
    default:
      return false
  }
}

/**
 * Pre-computes column statistics once and returns a function that styles a
 * cell. Later rules win over earlier ones for the same property.
 */
export function createCellStyler(
  result: QueryResult,
  rules: readonly ConditionalRule[],
  palette: ChartPalette,
): (row: number, columnName: string) => CellStyle | undefined {
  if (!rules.length) return () => undefined
  const stats = new Map<string, NumericStats | null>()
  const statsFor = (name: string) => {
    if (!stats.has(name)) stats.set(name, numericStats(column(result, name)))
    return stats.get(name) ?? null
  }
  const cols = new Map<string, Cell[]>()
  const colFor = (name: string) => {
    let c = cols.get(name)
    if (!c) {
      c = column(result, name)
      cols.set(name, c)
    }
    return c
  }

  return (row, columnName) => {
    let style: CellStyle | undefined
    for (const rule of rules) {
      const own = rule.column === columnName
      if (!own && !(rule.kind === 'threshold' && rule.wholeRow)) continue
      const cell = colFor(rule.column)[row] ?? null
      if (rule.kind === 'threshold') {
        if (!ruleMatches(rule, cell)) continue
        const color = rule.color ?? (rule.status ? palette.status[rule.status] : undefined)
        if (!color) continue
        const background = mix(palette.surface, color, 0.22)
        style = {
          ...style,
          background,
          color: readableTextOn(background, palette.mode === 'light' ? '#191919' : '#0b0b0b'),
          ...(rule.status && own ? { status: rule.status } : {}),
        }
      } else if (rule.kind === 'scale') {
        const n = toNumber(cell)
        const s = statsFor(rule.column)
        if (n === null || !s) continue
        const min = rule.min ?? s.min
        const max = rule.max ?? s.max
        let background: string
        if (rule.scale === 'diverging') {
          const mid = rule.mid ?? 0
          const [neg, neutral, pos] = palette.diverging
          const tPos = max > mid ? Math.min(1, (n - mid) / (max - mid)) : 0
          const tNeg = min < mid ? Math.min(1, (mid - n) / (mid - min)) : 0
          background = n >= mid ? mix(neutral, pos, tPos) : mix(neutral, neg, tNeg)
        } else {
          const t = max > min ? (n - min) / (max - min) : 0
          const ramp = palette.sequential
          const from = palette.mode === 'light' ? ramp[0] : ramp[ramp.length - 1]
          const to = palette.mode === 'light' ? ramp[ramp.length - 2] : ramp[1]
          background = mix(
            from ?? palette.surface,
            to ?? palette.surface,
            Math.max(0, Math.min(1, t)),
          )
        }
        style = { ...style, background, color: readableTextOn(background) }
      } else {
        const n = toNumber(cell)
        const s = statsFor(rule.column)
        if (n === null || !s) continue
        const lo = Math.min(0, s.min)
        const hi = Math.max(0, s.max)
        const span = hi - lo || 1
        const zero = (0 - lo) / span
        const at = (n - lo) / span
        style = {
          ...style,
          bar: { from: Math.min(zero, at), to: Math.max(zero, at), negative: n < 0 },
        }
      }
    }
    return style
  }
}
