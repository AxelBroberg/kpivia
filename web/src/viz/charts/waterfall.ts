// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { createAxisFormatter } from '../format'
import { columnLabel, getColumn } from '../result'
import type { EChartsVisualization } from '../visualization'
import {
  annotationMarks,
  asOption,
  baseOption,
  bold,
  plainText,
  cartesianData,
  categoryAxis,
  gridOption,
  measureFormatter,
  valueAxis,
} from './common'

/** Running totals: each bar floats from the previous total; a total bar ends the chart. */
export function waterfallSteps(values: readonly (number | null)[]) {
  let running = 0
  return values.map((v) => {
    const delta = v ?? 0
    const start = running
    running += delta
    return { start, end: running, delta }
  })
}

const waterfall: EChartsVisualization = {
  type: 'waterfall',
  kind: 'echarts',
  validate: (ctx) =>
    ctx.settings.dimension && ctx.settings.measures?.[0]
      ? []
      : ['Choose a step column and a change column.'],
  buildOption(ctx) {
    const { palette: p, t } = ctx
    const data = cartesianData({
      ...ctx,
      settings: {
        ...ctx.settings,
        breakout: undefined,
        measures: ctx.settings.measures?.slice(0, 1),
      },
    })
    const measure = data.series[0]?.measure ?? ''
    const steps = waterfallSteps(data.series[0]?.values ?? [])
    const total = steps[steps.length - 1]?.end ?? 0
    const fmt = measureFormatter(ctx, measure)
    const col0 = getColumn(ctx.result, measure)
    // Bar labels use compact numbers so neighbours do not collide.
    const short = createAxisFormatter(col0, ctx.locale, ctx.settings.format?.[measure])
    const labels = [...data.labels, t('viz.total')]
    const base = [...steps.map((s) => Math.min(s.start, s.end)), Math.min(0, total)]
    const bars = [
      ...steps.map((s) => ({
        value: Math.abs(s.delta),
        delta: s.delta,
        itemStyle: { color: s.delta >= 0 ? p.increase : p.decrease, borderRadius: 2 },
      })),
      { value: Math.abs(total), delta: total, itemStyle: { color: p.series[0], borderRadius: 2 } },
    ]
    const col = getColumn(ctx.result, measure)
    return asOption({
      ...baseOption(
        ctx,
        `${t('viz.type.waterfall')}: ${columnLabel(col)}. ${t('viz.desc.categories', { count: steps.length })} ${t('viz.total')}: ${fmt(total)}.`,
      ),
      grid: gridOption(false),
      tooltip: {
        ...(baseOption(ctx, '').tooltip as object),
        trigger: 'axis',
        axisPointer: { type: 'shadow', shadowStyle: { color: p.grid, opacity: 0.4 } },
        formatter: (items: { dataIndex: number; seriesIndex: number }[]) => {
          const it = items.find((i) => i.seriesIndex === 1)
          if (!it) return ''
          const bar = bars[it.dataIndex]
          const sign = bar && bar.delta > 0 && it.dataIndex < steps.length ? '+' : ''
          return `${plainText(labels[it.dataIndex] ?? '')}\n${bold(`${sign}${fmt(bar?.delta ?? 0)}`)}`
        },
      },
      xAxis: categoryAxis(ctx, labels),
      yAxis: valueAxis(ctx, col),
      series: [
        {
          type: 'bar',
          stack: 'w',
          silent: true,
          itemStyle: { color: 'transparent' },
          emphasis: { disabled: true },
          data: base,
          tooltip: { show: false },
        },
        {
          type: 'bar',
          stack: 'w',
          name: columnLabel(col),
          barMaxWidth: 48,
          data: bars.map((b) => ({ value: b.value, itemStyle: b.itemStyle })),
          label: {
            show: ctx.settings.showValues ?? steps.length <= 12,
            position: 'top',
            color: p.textPrimary,
            formatter: (x: { dataIndex: number }) => {
              const b = bars[x.dataIndex]
              const sign = b && b.delta > 0 && x.dataIndex < steps.length ? '+' : ''
              return `${sign}${short(b?.delta ?? 0)}`
            },
          },
          ...annotationMarks(ctx),
        },
      ],
    })
  },
}

export default waterfall
