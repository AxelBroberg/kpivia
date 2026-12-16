// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { categoryKey, column, columnLabel, distinctValues, getColumn, toNumber } from '../result'
import type { EChartsVisualization } from '../visualization'
import {
  annotationMarks,
  asOption,
  baseOption,
  bold,
  plainText,
  gridOption,
  legendOption,
  MAX_SERIES,
  measureFormatter,
  SAMPLING_THRESHOLD,
  valueAxis,
} from './common'

// Beyond the first three colours, shape keeps groups apart for colour-blind readers.
const SYMBOLS = ['circle', 'rect', 'triangle', 'diamond', 'roundRect', 'pin', 'arrow', 'circle']

const scatter: EChartsVisualization = {
  type: 'scatter',
  kind: 'echarts',
  validate: (ctx) =>
    (ctx.settings.measures?.length ?? 0) >= 2 ? [] : ['Choose two numeric columns for x and y.'],
  buildOption(ctx) {
    const { settings, result, palette: p, t } = ctx
    const [xName = '', yName = ''] = settings.measures ?? []
    const xs = column(result, xName)
    const ys = column(result, yName)
    const sizes = settings.size ? column(result, settings.size) : null
    const labels = settings.dimension ? column(result, settings.dimension) : null
    const groups = settings.breakout ? column(result, settings.breakout) : null
    const keys = groups ? distinctValues(groups).slice(0, MAX_SERIES) : [null]
    const keyIndex = new Map(keys.map((k, i) => [categoryKey(k), i]))

    let maxSize = 0
    if (sizes) for (const s of sizes) maxSize = Math.max(maxSize, Math.abs(toNumber(s) ?? 0))

    const buckets = keys.map(() => [] as unknown[][])
    xs.forEach((xv, r) => {
      const x = toNumber(xv)
      const y = toNumber(ys[r] ?? null)
      if (x === null || y === null) return
      const gi = groups ? keyIndex.get(categoryKey(groups[r] ?? null)) : 0
      if (gi === undefined) return
      buckets[gi]?.push([x, y, sizes ? (toNumber(sizes[r] ?? null) ?? 0) : 0, labels?.[r] ?? null])
    })
    const fx = measureFormatter(ctx, xName)
    const fy = measureFormatter(ctx, yName)
    const fs = settings.size ? measureFormatter(ctx, settings.size) : null
    const groupFmt = settings.breakout ? ctx.formatters[settings.breakout] : undefined
    const names = keys.map((k) =>
      k === null ? columnLabel(getColumn(result, yName)) : groupFmt ? groupFmt(k) : String(k),
    )
    const legend = legendOption(ctx, groups ? names : [])
    const total = buckets.reduce((s, b) => s + b.length, 0)
    const xCol = getColumn(result, xName)
    const yCol = getColumn(result, yName)

    return asOption({
      ...baseOption(
        ctx,
        `${t('viz.type.scatter')}: ${columnLabel(yCol)} / ${columnLabel(xCol)}. ${t('viz.desc.points', { count: total })}`,
      ),
      legend,
      grid: gridOption(Boolean(legend)),
      tooltip: {
        ...(baseOption(ctx, '').tooltip as object),
        trigger: 'item',
        formatter: (x: { seriesName: string; value: unknown[] }) => {
          const [vx, vy, vs, label] = x.value
          const head =
            typeof label === 'string' || typeof label === 'number' ? String(label) : x.seriesName
          return [
            bold(head),
            `${plainText(columnLabel(xCol))}: ${fx(vx)}`,
            `${plainText(columnLabel(yCol))}: ${fy(vy)}`,
            fs && settings.size
              ? `${plainText(columnLabel(getColumn(result, settings.size)))}: ${fs(vs)}`
              : '',
          ]
            .filter(Boolean)
            .join('\n')
        },
      },
      xAxis: {
        ...valueAxis(ctx, xCol),
        scale: true,
        name: columnLabel(xCol),
        nameLocation: 'middle',
        nameGap: 28,
        nameTextStyle: { color: p.textSecondary },
      },
      yAxis: {
        ...valueAxis(ctx, yCol),
        scale: true,
        name: columnLabel(yCol),
        nameTextStyle: { color: p.textSecondary, align: 'left' },
      },
      series: buckets.map((data, i) => ({
        type: 'scatter',
        name: names[i],
        data,
        symbol: SYMBOLS[i] ?? 'circle',
        symbolSize: sizes
          ? (v: number[]) => 8 + 32 * Math.sqrt(Math.abs(v[2] ?? 0) / (maxSize || 1))
          : 8,
        itemStyle: {
          color: p.series[i] ?? p.textSecondary,
          opacity: sizes ? 0.75 : 0.85,
          borderColor: p.surface,
          borderWidth: 1,
        },
        emphasis: { focus: 'series' },
        ...(total > SAMPLING_THRESHOLD ? { large: true } : {}),
        ...(i === 0 ? annotationMarks(ctx) : {}),
      })),
    })
  },
}

export default scatter
