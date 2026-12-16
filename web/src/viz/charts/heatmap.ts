// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import {
  categoryKey,
  column,
  columnLabel,
  distinctValues,
  getColumn,
  isTemporalType,
  numericStats,
  toNumber,
  toTime,
} from '../result'
import type { EChartsVisualization } from '../visualization'
import { asOption, baseOption, bold, categoryAxis, measureFormatter, plainText } from './common'

const heatmap: EChartsVisualization = {
  type: 'heatmap',
  kind: 'echarts',
  validate: (ctx) =>
    ctx.settings.dimension && ctx.settings.breakout && ctx.settings.measures?.[0]
      ? []
      : ['Choose two category columns and a value column.'],
  buildOption(ctx) {
    const { settings, result, palette: p, t } = ctx
    const xName = settings.dimension ?? ''
    const yName = settings.breakout ?? ''
    const measure = settings.measures?.[0] ?? ''
    const xs = column(result, xName)
    const ys = column(result, yName)
    const vs = column(result, measure)
    const order = (name: string, vals: typeof xs) => {
      const d = distinctValues(vals)
      return isTemporalType(getColumn(result, name).type)
        ? d.sort((a, b) => (toTime(a) ?? 0) - (toTime(b) ?? 0))
        : d
    }
    const xKeys = order(xName, xs)
    const yKeys = order(yName, ys)
    const xi = new Map(xKeys.map((k, i) => [categoryKey(k), i]))
    const yi = new Map(yKeys.map((k, i) => [categoryKey(k), i]))
    const cells = new Map<string, number>()
    xs.forEach((x, r) => {
      const n = toNumber(vs[r] ?? null)
      if (n === null) return
      const key = `${xi.get(categoryKey(x))}|${yi.get(categoryKey(ys[r] ?? null))}`
      cells.set(key, (cells.get(key) ?? 0) + n)
    })
    const data = [...cells].map(([k, v]) => [...k.split('|').map(Number), v])
    const stats = numericStats(data.map((d) => d[2] ?? null))
    const fx = ctx.formatters[xName]
    const fy = ctx.formatters[yName]
    const fmt = measureFormatter(ctx, measure)
    const label = (f: typeof fx, k: (typeof xKeys)[number]) =>
      k === null ? t('viz.null') : f ? f(k) : String(k)
    const diverging = (stats?.min ?? 0) < 0 && (stats?.max ?? 0) > 0
    const bound = Math.max(Math.abs(stats?.min ?? 0), Math.abs(stats?.max ?? 0))
    return asOption({
      ...baseOption(
        ctx,
        `${t('viz.type.heatmap')}: ${columnLabel(getColumn(result, measure))} by ${columnLabel(getColumn(result, xName))} and ${columnLabel(getColumn(result, yName))}. ${t('viz.desc.points', { count: data.length })}`,
      ),
      tooltip: {
        ...(baseOption(ctx, '').tooltip as object),
        trigger: 'item',
        formatter: (x: { value: number[] }) => {
          const [a = 0, b = 0, v = 0] = x.value
          return `${plainText(label(fx, xKeys[a] ?? null))} · ${plainText(label(fy, yKeys[b] ?? null))}\n${bold(fmt(v))}`
        },
      },
      grid: {
        left: 8,
        right: 16,
        top: 8,
        bottom: 48,
        outerBoundsMode: 'same',
        outerBoundsContain: 'axisLabel',
      },
      xAxis: {
        ...categoryAxis(
          ctx,
          xKeys.map((k) => label(fx, k)),
        ),
        splitArea: { show: false },
      },
      yAxis: {
        ...categoryAxis(
          ctx,
          yKeys.map((k) => label(fy, k)),
        ),
        axisLine: { show: false },
      },
      visualMap: {
        type: 'continuous',
        min: diverging ? -bound : (stats?.min ?? 0),
        max: diverging ? bound : (stats?.max ?? 1),
        calculable: true,
        orient: 'horizontal',
        left: 'center',
        bottom: 0,
        itemHeight: 160,
        itemWidth: 10,
        textStyle: { color: p.textSecondary },
        formatter: (v: number) => fmt(v),
        inRange: { color: diverging ? [...p.diverging] : [...p.sequential] },
      },
      series: [
        {
          type: 'heatmap',
          name: columnLabel(getColumn(result, measure)),
          data,
          itemStyle: { borderColor: p.surface, borderWidth: 2, borderRadius: 2 },
          emphasis: { itemStyle: { borderColor: p.textPrimary, borderWidth: 1 } },
          label: {
            show: settings.showValues ?? xKeys.length * yKeys.length <= 60,
            formatter: (x: { value: number[] }) => fmt(x.value[2]),
            fontSize: 10,
          },
        },
      ],
    })
  },
}

export default heatmap
