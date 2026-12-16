// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import type { EChartsOption } from 'echarts'

import { createAxisFormatter, inferGranularity, formatDate, type CellFormatter } from '../format'
import { seriesColor } from '../palette'
import {
  categoryKey,
  column,
  columnLabel,
  distinctValues,
  getColumn,
  isTemporalType,
  toNumber,
  toTime,
} from '../result'
import type { Annotation } from '../settings'
import type { Cell, ResultColumn } from '../types'
import type { VizContext } from '../visualization'

export const FONT_FAMILY = 'system-ui, -apple-system, "Segoe UI", Roboto, sans-serif'
/** Categorical slots; a ninth series folds into "Other". */
export const MAX_SERIES = 8
/** Above this many points per series, line charts downsample (LTTB). */
export const SAMPLING_THRESHOLD = 50_000

type Option = Record<string, unknown>

/** Options every ECharts visualisation starts from. */
export function baseOption(ctx: VizContext, description: string): Option {
  const p = ctx.palette
  return {
    backgroundColor: 'transparent',
    color: [...p.series],
    textStyle: { fontFamily: FONT_FAMILY, color: p.textSecondary, fontSize: 12 },
    animation: !ctx.reducedMotion,
    animationDuration: 300,
    animationDurationUpdate: 200,
    aria: {
      enabled: true,
      label: { enabled: true, description },
      decal: { show: ctx.decal },
    },
    // Rich-text tooltips are drawn by ECharts itself. HTML tooltips need
    // inline style attributes, which the CSP (style-src 'self') blocks.
    tooltip: {
      renderMode: 'richText',
      confine: true,
      backgroundColor: p.surface,
      borderColor: p.axis,
      borderWidth: 1,
      borderRadius: 6,
      padding: [6, 10],
      textStyle: {
        color: p.textPrimary,
        fontFamily: FONT_FAMILY,
        fontSize: 12,
        lineHeight: 18,
        rich: {
          b: { fontWeight: 600, color: p.textPrimary, fontFamily: FONT_FAMILY, fontSize: 12 },
        },
      },
    },
  }
}

export function legendOption(ctx: VizContext, names: string[]): Option | undefined {
  if (names.length < 2 || ctx.settings.showLegend === false) return undefined
  const pos = ctx.settings.legendPosition ?? 'top'
  const place =
    pos === 'bottom'
      ? { bottom: 0, left: 0 }
      : pos === 'right'
        ? { top: 0, right: 0, orient: 'vertical' as const }
        : { top: 0, left: 0 }
  return {
    type: 'scroll',
    ...place,
    icon: 'roundRect',
    itemWidth: 10,
    itemHeight: 10,
    itemGap: 16,
    textStyle: { color: ctx.palette.textSecondary },
    pageTextStyle: { color: ctx.palette.textSecondary },
    data: names,
  }
}

export function gridOption(
  hasLegend: boolean,
  position: 'top' | 'bottom' | 'right' = 'top',
): Option {
  return {
    left: 8,
    right: hasLegend && position === 'right' ? 140 : 24,
    top: hasLegend && position === 'top' ? 40 : 16,
    bottom: hasLegend && position === 'bottom' ? 40 : 8,
    outerBoundsMode: 'same',
    outerBoundsContain: 'axisLabel',
  }
}

/** A recessive value axis with compact labels. */
export function valueAxis(ctx: VizContext, col: ResultColumn | undefined, percent = false): Option {
  const p = ctx.palette
  const fmt = col
    ? createAxisFormatter(col, ctx.locale, ctx.settings.format?.[col.name])
    : (v: number) => String(v)
  const st = ctx.settings.valueAxis
  return {
    type: st?.log ? 'log' : 'value',
    axisLine: { show: false },
    axisTick: { show: false },
    splitLine: { show: st?.grid !== false, lineStyle: { color: p.grid, width: 1 } },
    ...(st?.title ? { name: st.title, nameTextStyle: { color: p.textSecondary } } : {}),
    ...(st?.min !== undefined ? { min: st.min } : {}),
    ...(st?.max !== undefined ? { max: st.max } : {}),
    axisLabel: {
      color: p.textSecondary,
      formatter: percent
        ? (v: number) => new Intl.NumberFormat(ctx.locale, { style: 'percent' }).format(v)
        : fmt,
    },
    ...(percent ? { max: 1 } : {}),
  }
}

export function categoryAxis(ctx: VizContext, labels: string[]): Option {
  const p = ctx.palette
  const st = ctx.settings.categoryAxis
  return {
    type: 'category',
    data: labels,
    ...(st?.title
      ? {
          name: st.title,
          nameLocation: 'middle',
          nameGap: 28,
          nameTextStyle: { color: p.textSecondary },
        }
      : {}),
    ...(st?.grid ? { splitLine: { show: true, lineStyle: { color: p.grid, width: 1 } } } : {}),
    axisLine: { lineStyle: { color: p.axis } },
    axisTick: { show: false },
    axisLabel: { color: p.textSecondary, hideOverlap: true },
  }
}

export function timeAxis(ctx: VizContext, values: readonly Cell[]): Option {
  const p = ctx.palette
  const granularity = inferGranularity(values)
  return {
    type: 'time',
    axisLine: { lineStyle: { color: p.axis } },
    axisTick: { show: false },
    splitLine: { show: false },
    axisLabel: {
      color: p.textSecondary,
      hideOverlap: true,
      formatter: (v: number) => formatDate(v, granularity, ctx.locale),
    },
  }
}

/** The user's colour for a series (by any of its names), else the palette slot. */
function pickColor(ctx: VizContext, names: readonly string[], slot: number): string {
  for (const n of names) {
    const c = ctx.settings.seriesColors?.[n]
    if (c && /^#[0-9a-f]{3,8}$/i.test(c)) return c
  }
  return seriesColor(ctx.palette, slot)
}

export interface SeriesSpec {
  /** Display name. */
  name: string
  /** Measure column this series plots. */
  measure: string
  values: (number | null)[]
  color: string
}

export interface CartesianData {
  dimension: ResultColumn | undefined
  /** Category keys in axis order. */
  categories: Cell[]
  labels: string[]
  /** Epoch ms per category when the dimension is temporal. */
  times: (number | null)[] | null
  series: SeriesSpec[]
}

/**
 * Groups a result into categories and series: one series per measure, or,
 * with a breakout column, one series per breakout value of the first
 * measure. Values for repeated keys are summed. Series past the eighth slot
 * fold into "Other" so colours are never cycled.
 */
export function cartesianData(ctx: VizContext): CartesianData {
  const { result, settings, t } = ctx
  const dimName = settings.dimension
  const measures = settings.measures ?? []
  const dimension = dimName ? getColumn(result, dimName) : undefined
  const dimValues = dimName ? column(result, dimName) : null
  const temporal = dimension ? isTemporalType(dimension.type) : false

  let categories: Cell[] = dimValues ? distinctValues(dimValues) : [null]
  if (temporal) {
    categories = [...categories].sort((a, b) => (toTime(a) ?? 0) - (toTime(b) ?? 0))
  }
  const index = new Map(categories.map((c, i) => [categoryKey(c), i]))
  const rowCategory = (r: number) =>
    dimValues ? (index.get(categoryKey(dimValues[r] ?? null)) ?? 0) : 0

  const series: SeriesSpec[] = []
  const breakout = settings.breakout
  if (breakout && measures[0]) {
    const measure = measures[0]
    const bValues = column(result, breakout)
    const mValues = column(result, measure)
    const fmt = ctx.formatters[breakout]
    let keys = distinctValues(bValues)
    // Keep the largest groups when folding so "Other" holds the tail.
    if (keys.length > MAX_SERIES) {
      const totals = new Map<string, number>()
      bValues.forEach((b, r) => {
        totals.set(
          categoryKey(b),
          (totals.get(categoryKey(b)) ?? 0) + Math.abs(toNumber(mValues[r] ?? null) ?? 0),
        )
      })
      keys = [...keys].sort(
        (a, b) => (totals.get(categoryKey(b)) ?? 0) - (totals.get(categoryKey(a)) ?? 0),
      )
    }
    const kept = keys.slice(0, MAX_SERIES - 1 + (keys.length === MAX_SERIES ? 1 : 0))
    const keyIndex = new Map(kept.map((k, i) => [categoryKey(k), i]))
    const folded = keys.length > kept.length
    const count = kept.length + (folded ? 1 : 0)
    const sums = Array.from({ length: count }, () =>
      new Array<number | null>(categories.length).fill(null),
    )
    bValues.forEach((b, r) => {
      const si = keyIndex.get(categoryKey(b)) ?? kept.length
      const n = toNumber(mValues[r] ?? null)
      const row = sums[si]
      if (!row || n === null) return
      const ci = rowCategory(r)
      row[ci] = (row[ci] ?? 0) + n
    })
    kept.forEach((k, i) => {
      series.push({
        name: fmt ? fmt(k) : String(k),
        measure,
        values: sums[i] ?? [],
        color: pickColor(ctx, [String(k), measure], i),
      })
    })
    if (folded) {
      series.push({
        name: t('viz.other'),
        measure,
        values: sums[kept.length] ?? [],
        color: ctx.palette.textSecondary,
      })
    }
  } else {
    measures.slice(0, MAX_SERIES).forEach((m, i) => {
      const values = new Array<number | null>(categories.length).fill(null)
      column(result, m).forEach((v, r) => {
        const n = toNumber(v)
        if (n === null) return
        const ci = rowCategory(r)
        values[ci] = (values[ci] ?? 0) + n
      })
      series.push({
        name: columnLabel(getColumn(result, m)),
        measure: m,
        values,
        color: pickColor(ctx, [m, columnLabel(getColumn(result, m))], i),
      })
    })
  }

  const dimFmt: CellFormatter | undefined = dimName ? ctx.formatters[dimName] : undefined
  return {
    dimension,
    categories,
    labels: categories.map((c) => (c === null ? t('viz.null') : dimFmt ? dimFmt(c) : String(c))),
    times: temporal ? categories.map((c) => toTime(c)) : null,
    series,
  }
}

/** Sorts categories by the total of all series, when the settings ask for it. */
export function sortCategories(data: CartesianData, order: 'none' | 'asc' | 'desc' | undefined) {
  if (!order || order === 'none' || data.times) return data
  const totals = data.categories.map((_, i) =>
    data.series.reduce((s, ser) => s + (ser.values[i] ?? 0), 0),
  )
  const idx = totals
    .map((_, i) => i)
    .sort((a, b) => {
      const d = (totals[a] ?? 0) - (totals[b] ?? 0)
      return order === 'asc' ? d : -d
    })
  return {
    ...data,
    categories: idx.map((i) => data.categories[i] ?? null),
    labels: idx.map((i) => data.labels[i] ?? ''),
    series: data.series.map((s) => ({ ...s, values: idx.map((i) => s.values[i] ?? null) })),
  }
}

export function measureFormatter(ctx: VizContext, measure: string): (v: unknown) => string {
  const f = ctx.formatters[measure]
  return (v) => {
    const raw = Array.isArray(v) ? (v as unknown[])[v.length - 1] : v
    const cell = typeof raw === 'number' || typeof raw === 'string' ? raw : null
    return f ? f(cell) : String(cell)
  }
}

/** ECharts markLine / markArea / markPoint for the user's annotations. */
export function annotationMarks(
  ctx: VizContext,
  opts: { horizontal?: boolean; time?: boolean } = {},
): Option {
  const anns: Annotation[] = ctx.settings.annotations ?? []
  if (!anns.length) return {}
  const p = ctx.palette
  // In a horizontal bar chart the value axis is x.
  const axisKey = (axis: 'x' | 'y') =>
    opts.horizontal ? (axis === 'x' ? 'yAxis' : 'xAxis') : axis === 'x' ? 'xAxis' : 'yAxis'
  const coerce = (axis: 'x' | 'y', v: number | string) =>
    axis === 'x' && opts.time && typeof v === 'string' ? (toTime(v) ?? v) : v
  const lines = anns
    .filter((a) => a.kind === 'line')
    .map((a) => ({
      [axisKey(a.axis)]: coerce(a.axis, a.value),
      name: a.label ?? '',
      label: { formatter: a.label ?? '', color: p.textPrimary, position: 'insideEndTop' },
    }))
  const bands = anns
    .filter((a) => a.kind === 'band')
    .map((a) => [
      {
        [axisKey(a.axis)]: coerce(a.axis, a.from),
        name: a.label ?? '',
        label: { color: p.textSecondary, position: 'insideTop' },
      },
      { [axisKey(a.axis)]: coerce(a.axis, a.to) },
    ])
  const points = anns
    .filter((a) => a.kind === 'point')
    .map((a) => ({
      coord: [opts.time && typeof a.x === 'string' ? (toTime(a.x) ?? a.x) : a.x, a.y],
      value: a.label,
      symbol: 'circle',
      symbolSize: 10,
      itemStyle: { color: p.textPrimary, borderColor: p.surface, borderWidth: 2 },
      label: {
        position: 'top',
        distance: 6,
        color: p.textPrimary,
        fontWeight: 600,
        formatter: '{c}',
        backgroundColor: p.surface,
        padding: [2, 4],
        borderRadius: 3,
      },
    }))
  return {
    ...(lines.length
      ? {
          markLine: {
            silent: true,
            symbol: 'none',
            lineStyle: { color: p.textSecondary, type: 'dashed', width: 1 },
            data: lines,
          },
        }
      : {}),
    ...(bands.length
      ? { markArea: { silent: true, itemStyle: { color: p.grid, opacity: 0.6 }, data: bands } }
      : {}),
    ...(points.length ? { markPoint: { data: points } } : {}),
  }
}

/** A short text summary for screen readers (ECharts aria description). */
export function describeCartesian(ctx: VizContext, chart: string, data: CartesianData): string {
  const { t } = ctx
  const measures = [...new Set(data.series.map((s) => s.measure))]
    .map((m) => columnLabel(getColumn(ctx.result, m)))
    .join(', ')
  const head = data.dimension
    ? t('viz.desc.chart', { chart, measures, dimension: columnLabel(data.dimension) })
    : t('viz.desc.chartNoDim', { chart, measures })
  const first = data.series[0]
  if (!first) return head
  let max = -Infinity
  let min = Infinity
  let maxI = 0
  let minI = 0
  first.values.forEach((v, i) => {
    if (v === null) return
    if (v > max) {
      max = v
      maxI = i
    }
    if (v < min) {
      min = v
      minI = i
    }
  })
  const fmt = measureFormatter(ctx, first.measure)
  const parts = [head, t('viz.desc.categories', { count: data.categories.length })]
  if (Number.isFinite(max)) {
    parts.push(
      t('viz.desc.range', {
        maxLabel: data.labels[maxI] ?? '',
        max: fmt(max),
        minLabel: data.labels[minI] ?? '',
        min: fmt(min),
      }),
    )
  }
  return parts.join(' ')
}

export function asOption(o: Option): EChartsOption {
  return o
}

/**
 * Neutralises ECharts rich-text markup (`{style|text}`) in data values shown
 * in tooltips, so a value cannot restyle or hide the tooltip text.
 */
export function plainText(s: string): string {
  return s.replace(/[{}]/g, (c) => (c === '{' ? '(' : ')'))
}

/** Bold line in a rich-text tooltip. */
export const bold = (s: string) => `{b|${plainText(s)}}`
