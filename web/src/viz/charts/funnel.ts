// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { columnLabel, getColumn } from '../result'
import type { EChartsVisualization } from '../visualization'
import { asOption, baseOption, cartesianData, measureFormatter } from './common'

const funnel: EChartsVisualization = {
  type: 'funnel',
  kind: 'echarts',
  validate: (ctx) =>
    ctx.settings.dimension && ctx.settings.measures?.[0]
      ? []
      : ['Choose a stage column and a value column.'],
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
    const values = data.series[0]?.values ?? []
    const measure = data.series[0]?.measure ?? ''
    const fmt = measureFormatter(ctx, measure)
    const first = values[0] ?? 0
    const pct = new Intl.NumberFormat(ctx.locale, { style: 'percent', maximumFractionDigits: 1 })
    // An ordinal ramp: the first stage is darkest, later stages step lighter
    // but never below 2:1 against the surface.
    const ramp = p.mode === 'light' ? p.sequential.slice(2).reverse() : p.sequential.slice(1, 6)
    const color = (i: number) =>
      ramp[
        Math.min(
          ramp.length - 1,
          Math.round((i / Math.max(1, values.length - 1)) * (ramp.length - 1)),
        )
      ] ?? p.textSecondary
    const last = values[values.length - 1] ?? 0
    return asOption({
      ...baseOption(
        ctx,
        `${t('viz.type.funnel')}: ${columnLabel(getColumn(ctx.result, measure))}. ${t('viz.desc.categories', { count: values.length })} ${data.labels[0] ?? ''} ${fmt(first)}; ${data.labels[values.length - 1] ?? ''} ${fmt(last)} (${pct.format(first ? last / first : 0)}).`,
      ),
      tooltip: { ...(baseOption(ctx, '').tooltip as object), trigger: 'item', valueFormatter: fmt },
      series: [
        {
          type: 'funnel',
          name: columnLabel(getColumn(ctx.result, measure)),
          sort: 'none',
          left: 8,
          width: '58%',
          top: 8,
          bottom: 8,
          gap: 2,
          labelLine: { show: true, length: 12, lineStyle: { color: p.axis } },
          minSize: '8%',
          itemStyle: { borderColor: p.surface, borderWidth: 0 },
          label: {
            position: 'right',
            color: p.textPrimary,
            formatter: (x: { name: string; value: number }) =>
              `${x.name}  ${fmt(x.value)}  (${pct.format(first ? x.value / first : 0)})`,
          },
          data: values.map((v, i) => {
            const c = color(i)
            return {
              name: data.labels[i],
              value: v ?? 0,
              itemStyle: { color: c },
            }
          }),
        },
      ],
    })
  },
}

export default funnel
