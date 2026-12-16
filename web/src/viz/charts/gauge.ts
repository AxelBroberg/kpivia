// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { column, columnLabel, getColumn, numericStats, toNumber } from '../result'
import type { EChartsVisualization } from '../visualization'
import { asOption, baseOption, measureFormatter } from './common'

/** Rounds up to 1, 2, 2.5 or 5 times a power of ten. */
export function niceCeil(v: number): number {
  if (v <= 0) return 1
  const exp = 10 ** Math.floor(Math.log10(v))
  for (const m of [1, 2, 2.5, 5, 10]) if (v <= m * exp) return m * exp
  return 10 * exp
}

const gauge: EChartsVisualization = {
  type: 'gauge',
  kind: 'echarts',
  validate: (ctx) => (ctx.settings.measures?.[0] ? [] : ['Choose a value column.']),
  buildOption(ctx) {
    const { settings, palette: p, t } = ctx
    const measure = settings.measures?.[0] ?? ''
    const values = column(ctx.result, measure)
    const value = toNumber(values[0] ?? null) ?? 0
    const min = settings.min ?? 0
    const max = settings.max ?? niceCeil(Math.max(value, numericStats(values)?.max ?? 0) * 1.1)
    const fmt = measureFormatter(ctx, measure)
    const bands = settings.bands?.length
      ? settings.bands.map((b) => [(b.to - min) / (max - min || 1), p.status[b.status]] as const)
      : [[1, p.grid] as const]
    const label = columnLabel(getColumn(ctx.result, measure))
    return asOption({
      ...baseOption(
        ctx,
        `${t('viz.type.gauge')}: ${label} ${fmt(value)} (${fmt(min)} – ${fmt(max)}).`,
      ),
      series: [
        {
          type: 'gauge',
          name: label,
          min,
          max,
          startAngle: 210,
          endAngle: -30,
          radius: '90%',
          center: ['50%', '58%'],
          progress: { show: !settings.bands?.length, width: 14, itemStyle: { color: p.series[0] } },
          axisLine: { lineStyle: { width: 14, color: bands } },
          pointer: settings.bands?.length
            ? { width: 4, length: '60%', itemStyle: { color: p.textPrimary } }
            : { show: false },
          anchor: {
            show: Boolean(settings.bands?.length),
            size: 10,
            itemStyle: { color: p.textPrimary },
          },
          axisTick: { show: false },
          splitLine: { show: false },
          axisLabel: { show: false },
          title: { show: true, offsetCenter: [0, '78%'], color: p.textSecondary, fontSize: 12 },
          detail: {
            valueAnimation: !ctx.reducedMotion,
            offsetCenter: [0, '45%'],
            color: p.textPrimary,
            fontSize: 26,
            fontWeight: 600,
            formatter: fmt,
          },
          data: [{ value, name: `${label}  (${fmt(min)} – ${fmt(max)})` }],
        },
      ],
    })
  },
}

export default gauge
