// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import {
  describeStatuses,
  chartRules,
  pointRule,
  statusSuffix,
  type PointRule,
} from '../chart-rules'
import { getColumn } from '../result'
import type { VizContext } from '../visualization'
import {
  annotationMarks,
  asOption,
  baseOption,
  cartesianData,
  categoryAxis,
  describeCartesian,
  gridOption,
  legendOption,
  measureFormatter,
  SAMPLING_THRESHOLD,
  sortCategories,
  timeAxis,
  valueAxis,
} from './common'

export type CartesianKind = 'bar' | 'line' | 'area' | 'combo'

const CHART_KEY = {
  bar: 'viz.type.bar',
  line: 'viz.type.line',
  area: 'viz.type.area',
  combo: 'viz.type.combo',
} as const

export function validateCartesian(ctx: VizContext): string[] {
  const errors: string[] = []
  if (!ctx.settings.measures?.length) errors.push('Choose at least one value column.')
  return errors
}

/** Bar, line, area and combo charts: one shared value axis, never two. */
export function buildCartesian(ctx: VizContext, kind: CartesianKind) {
  const { settings, palette: p } = ctx
  const horizontal = kind === 'bar' && settings.orientation === 'horizontal'
  const data = sortCategories(cartesianData(ctx), kind === 'bar' ? settings.sort : 'none')
  const stack = settings.stack ?? (kind === 'area' && data.series.length > 1 ? 'normal' : 'none')
  const percent = stack === 'percent'
  const lineMeasures = new Set(
    settings.lineMeasures ?? (kind === 'combo' ? (settings.measures ?? []).slice(1) : []),
  )
  const time = data.times !== null && !horizontal && kind !== 'bar'

  const totals = percent
    ? data.categories.map((_, i) =>
        data.series.reduce((s, ser) => s + Math.abs(ser.values[i] ?? 0), 0),
      )
    : null
  const pointCount = data.categories.length
  const showSymbol = pointCount <= 24

  const statuses: (PointRule | undefined)[] = []
  const series = data.series.map((s, si) => {
    // Threshold rules on the measure colour single marks; the status is also named in the tooltip.
    const rules = chartRules(ctx, s.measure)
    const points = s.values.map((v) => pointRule(ctx, rules, v))
    statuses.push(...points)
    const asLine =
      kind === 'line' || kind === 'area' || (kind === 'combo' && lineMeasures.has(s.measure))
    const values = s.values.map((v, i) => {
      const val = totals && v !== null ? v / (totals[i] === 0 ? 1 : (totals[i] ?? 1)) : v
      const point = time ? [data.times?.[i] ?? null, val] : val
      const rule = points[i]
      return rule ? { value: point, itemStyle: { color: rule.color } } : point
    })
    const fmt = percent
      ? (v: unknown) =>
          new Intl.NumberFormat(ctx.locale, { style: 'percent', maximumFractionDigits: 1 }).format(
            Number(v),
          )
      : measureFormatter(ctx, s.measure)
    const tipFmt = (v: unknown, i: number) => fmt(v) + statusSuffix(ctx, points[i])
    const common = {
      name: s.name,
      data: values,
      itemStyle: { color: s.color },
      emphasis: { focus: 'series' },
      tooltip: { valueFormatter: tipFmt },
      ...(stack !== 'none' && !(kind === 'combo' && asLine) ? { stack: 'total' } : {}),
      ...(si === 0 ? annotationMarks(ctx, { horizontal, time }) : {}),
    }
    if (asLine) {
      return {
        ...common,
        type: 'line',
        smooth: settings.smooth ?? false,
        connectNulls: false,
        showSymbol: showSymbol || points.some(Boolean),
        symbol: 'circle',
        symbolSize: 8,
        lineStyle: { width: 2, color: s.color },
        itemStyle: { color: s.color, borderColor: p.surface, borderWidth: 2 },
        ...(pointCount > SAMPLING_THRESHOLD ? { sampling: 'lttb', large: true } : {}),
        ...(kind === 'area' ? { areaStyle: { opacity: stack === 'none' ? 0.15 : 0.85 } } : {}),
        ...(settings.showValues
          ? {
              label: {
                show: true,
                position: 'top',
                color: p.textPrimary,
                formatter: (x: { value: unknown }) => fmt(x.value),
              },
            }
          : {}),
      }
    }
    const radius = horizontal ? [0, 4, 4, 0] : [4, 4, 0, 0]
    return {
      ...common,
      type: 'bar',
      barMaxWidth: 48,
      itemStyle: {
        color: s.color,
        borderRadius: stack !== 'none' && si < data.series.length - 1 ? 0 : radius,
        borderColor: stack !== 'none' ? p.surface : undefined,
        borderWidth: stack !== 'none' ? 1 : 0,
      },
      ...(pointCount > SAMPLING_THRESHOLD ? { large: true } : {}),
      ...(settings.showValues
        ? {
            label: {
              show: true,
              position: stack !== 'none' ? 'inside' : horizontal ? 'right' : 'top',
              color: p.textPrimary,
              formatter: (x: { value: unknown }) => fmt(x.value),
            },
          }
        : {}),
    }
  })

  const names = data.series.map((s) => s.name)
  const legend = legendOption(ctx, names)
  const firstMeasure = settings.measures?.[0]
  const vAxis = valueAxis(
    ctx,
    firstMeasure ? getColumn(ctx.result, firstMeasure) : undefined,
    percent,
  )
  const cAxis = time && data.times ? timeAxis(ctx, data.categories) : categoryAxis(ctx, data.labels)
  const option = {
    ...baseOption(
      ctx,
      [describeCartesian(ctx, ctx.t(CHART_KEY[kind]), data), describeStatuses(ctx, statuses)]
        .filter(Boolean)
        .join(' '),
    ),
    legend,
    grid: gridOption(Boolean(legend), settings.legendPosition),
    tooltip: {
      ...(baseOption(ctx, '').tooltip as object),
      trigger: 'axis',
      axisPointer: {
        type: kind === 'bar' ? 'shadow' : 'line',
        lineStyle: { color: p.axis },
        shadowStyle: { color: p.grid, opacity: 0.4 },
      },
    },
    xAxis: horizontal ? vAxis : { ...cAxis, boundaryGap: kind === 'bar' || kind === 'combo' },
    yAxis: horizontal ? { ...cAxis, inverse: true } : vAxis,
    series,
  }
  return asOption(option)
}
