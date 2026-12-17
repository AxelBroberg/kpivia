// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { ruleMatches } from './conditional'
import type { StatusRole } from './palette'
import type { ThresholdRule } from './settings'
import type { VizContext } from './visualization'

/** What the rules say about one data point of a chart. */
export interface PointRule {
  color: string
  /** Set when the rule has a status: the tooltip and description name it, so colour is not the only signal. */
  status?: StatusRole
}

/**
 * The threshold rules that colour the marks of a measure. Charts support
 * threshold rules on the plotted measure only: no whole-row rules, colour
 * scales or data bars.
 */
export function chartRules(ctx: VizContext, measure: string): ThresholdRule[] {
  return (ctx.settings.conditional ?? []).filter(
    (r): r is ThresholdRule => r.kind === 'threshold' && !r.wholeRow && r.column === measure,
  )
}

/** The look of a point with this value: the last matching rule wins, as in tables. */
export function pointRule(
  ctx: VizContext,
  rules: readonly ThresholdRule[],
  value: number | null,
): PointRule | undefined {
  let out: PointRule | undefined
  for (const rule of rules) {
    if (!ruleMatches(rule, value)) continue
    const color = rule.color ?? (rule.status ? ctx.palette.status[rule.status] : undefined)
    if (color) out = { color, ...(rule.status ? { status: rule.status } : {}) }
  }
  return out
}

/** The status of a point as text for tooltips: ` (Critical)`, or empty. */
export function statusSuffix(ctx: VizContext, p: PointRule | undefined): string {
  return p?.status ? ` (${ctx.t(`viz.status.${p.status}`)})` : ''
}

/** A sentence for the chart description: how many points have each status. */
export function describeStatuses(ctx: VizContext, points: readonly (PointRule | undefined)[]) {
  const counts = new Map<StatusRole, number>()
  for (const p of points) if (p?.status) counts.set(p.status, (counts.get(p.status) ?? 0) + 1)
  if (counts.size === 0) return ''
  const list = [...counts].map(([s, n]) => `${ctx.t(`viz.status.${s}`)} ${n}`).join(', ')
  return ctx.t('viz.desc.statuses', { list })
}
