// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { chartRules, describeStatuses, pointRule, statusSuffix } from '../chart-rules'
import { categoryKey, column, columnLabel, getColumn, toNumber } from '../result'
import type { EChartsVisualization, VizContext } from '../visualization'
import { asOption, baseOption, legendOption, MAX_SERIES, measureFormatter } from './common'

export interface Slice {
  name: string
  value: number
  color: string
}

/** Groups by dimension, keeps the largest slices and folds the rest into "Other". */
export function slices(ctx: VizContext, dimension: string, measure: string): Slice[] {
  const dims = column(ctx.result, dimension)
  const vals = column(ctx.result, measure)
  const sums = new Map<string, { cell: (typeof dims)[number]; value: number }>()
  dims.forEach((d, r) => {
    const n = toNumber(vals[r] ?? null)
    if (n === null || n <= 0) return
    const k = categoryKey(d)
    const prev = sums.get(k)
    sums.set(k, { cell: d, value: (prev?.value ?? 0) + n })
  })
  const sorted = [...sums.values()].sort((a, b) => b.value - a.value)
  const keep = sorted.length > MAX_SERIES ? MAX_SERIES - 1 : sorted.length
  const fmt = ctx.formatters[dimension]
  const out: Slice[] = sorted.slice(0, keep).map((s, i) => ({
    name: s.cell === null ? ctx.t('viz.null') : fmt ? fmt(s.cell) : String(s.cell),
    value: s.value,
    color: ctx.palette.series[i] ?? ctx.palette.textSecondary,
  }))
  const rest = sorted.slice(keep).reduce((s, x) => s + x.value, 0)
  if (rest > 0)
    out.push({ name: ctx.t('viz.other'), value: rest, color: ctx.palette.textSecondary })
  return out
}

const pie: EChartsVisualization = {
  type: 'pie',
  kind: 'echarts',
  validate: (ctx) =>
    ctx.settings.dimension && ctx.settings.measures?.[0]
      ? []
      : ['Choose a category column and a value column.'],
  buildOption(ctx) {
    const { settings, palette: p, t } = ctx
    const dimension = settings.dimension ?? ''
    const measure = settings.measures?.[0] ?? ''
    const data = slices(ctx, dimension, measure)
    const fmt = measureFormatter(ctx, measure)
    const rules = chartRules(ctx, measure)
    const points = data.map((d) => pointRule(ctx, rules, d.value))
    const total = data.reduce((s, d) => s + d.value, 0)
    const pct = new Intl.NumberFormat(ctx.locale, { style: 'percent', maximumFractionDigits: 1 })
    const top = data[0]
    const description = [
      t('viz.desc.chart', {
        chart: t('viz.type.pie'),
        measures: columnLabel(getColumn(ctx.result, measure)),
        dimension: columnLabel(getColumn(ctx.result, dimension)),
      }),
      t('viz.desc.categories', { count: data.length }),
      top ? `${top.name}: ${fmt(top.value)} (${pct.format(top.value / total)}).` : '',
      describeStatuses(ctx, points),
    ]
      .filter(Boolean)
      .join(' ')
    const legend = legendOption(
      ctx,
      data.map((d) => d.name),
    )
    return asOption({
      ...baseOption(ctx, description),
      legend: legend ? { ...legend, type: 'scroll' } : undefined,
      tooltip: {
        ...(baseOption(ctx, '').tooltip as object),
        trigger: 'item',
        valueFormatter: (v: unknown, i: number) => fmt(v) + statusSuffix(ctx, points[i]),
      },
      series: [
        {
          type: 'pie',
          name: columnLabel(getColumn(ctx.result, measure)),
          radius: settings.donut ? ['42%', '62%'] : [0, '62%'],
          center: ['50%', legend ? '55%' : '50%'],
          padAngle: 1,
          itemStyle: {
            borderColor: p.surface,
            borderWidth: 2,
            borderRadius: settings.donut ? 4 : 0,
          },
          label: {
            color: p.textPrimary,
            alignTo: 'edge',
            edgeDistance: 4,
            overflow: 'truncate',
            formatter: (x: { name: string; percent: number }) =>
              `${x.name}\n${pct.format(x.percent / 100)}`,
          },
          labelLine: { lineStyle: { color: p.axis } },
          emphasis: { scaleSize: 4 },
          data: data.map((d, i) => ({
            name: d.name,
            value: d.value,
            itemStyle: { color: points[i]?.color ?? d.color },
          })),
        },
      ],
      ...(settings.donut
        ? {
            title: {
              text: fmt(total),
              subtext: t('viz.total'),
              left: 'center',
              top: legend ? '49%' : '44%',
              textStyle: { color: p.textPrimary, fontSize: 18, fontWeight: 600 },
              subtextStyle: { color: p.textSecondary },
            },
          }
        : {}),
    })
  },
}

export default pie
