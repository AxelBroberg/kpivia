// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { readableTextOn, shade } from '../color'
import { categoryKey, column, columnLabel, getColumn, toNumber } from '../result'
import type { EChartsVisualization } from '../visualization'
import { asOption, baseOption, measureFormatter } from './common'

interface Node {
  name: string
  value: number
  children?: Node[]
  itemStyle?: { color: string; borderColor?: string }
  label?: { color: string }
  upperLabel?: { color: string }
}

const treemap: EChartsVisualization = {
  type: 'treemap',
  kind: 'echarts',
  validate: (ctx) =>
    (ctx.settings.path?.length ?? (ctx.settings.dimension ? 1 : 0)) && ctx.settings.measures?.[0]
      ? []
      : ['Choose one or more grouping columns and a value column.'],
  buildOption(ctx) {
    const { settings, result, palette: p, t } = ctx
    const path = settings.path ?? (settings.dimension ? [settings.dimension] : [])
    const measure = settings.measures?.[0] ?? ''
    const levels = path.map((c) => column(result, c))
    const vals = column(result, measure)
    const root: Node = { name: t('viz.total'), value: 0, children: [] }
    vals.forEach((v, r) => {
      const n = toNumber(v)
      if (n === null || n <= 0) return
      let node = root
      node.value += n
      levels.forEach((lv, li) => {
        const cell = lv[r] ?? null
        const fmt = ctx.formatters[path[li] ?? '']
        const name = cell === null ? t('viz.null') : fmt ? fmt(cell) : categoryKey(cell)
        node.children ??= []
        let child = node.children.find((c) => c.name === name)
        if (!child) {
          child = { name, value: 0 }
          node.children.push(child)
        }
        child.value += n
        node = child
      })
    })
    const top = (root.children ?? []).sort((a, b) => b.value - a.value)
    // Colour follows the top-level group; nested nodes inherit it.
    const paint = (n: Node, c: string) => {
      // A parent's border colour fills its header strip.
      n.itemStyle = { color: c, ...(n.children ? { borderColor: c } : {}) }
      n.label = { color: readableTextOn(c) }
      if (n.children) n.upperLabel = { color: readableTextOn(c) }
      n.children?.sort((a, b) => b.value - a.value)
      // Siblings step a little in lightness so their borders read.
      n.children?.forEach((child, j) => {
        paint(child, shade(c, [0, -0.05, 0.05, -0.1, 0.1][j % 5] ?? 0))
      })
    }
    top.forEach((n, i) => {
      paint(n, p.series[i] ?? p.textSecondary)
    })
    const fmt = measureFormatter(ctx, measure)
    return asOption({
      ...baseOption(
        ctx,
        `${t('viz.type.treemap')}: ${columnLabel(getColumn(result, measure))} by ${path.map((c) => columnLabel(getColumn(result, c))).join(', ')}. ${t('viz.desc.categories', { count: top.length })}`,
      ),
      tooltip: { ...(baseOption(ctx, '').tooltip as object), trigger: 'item', valueFormatter: fmt },
      series: [
        {
          type: 'treemap',
          name: columnLabel(getColumn(result, measure)),
          left: 0,
          right: 0,
          top: 0,
          bottom: path.length > 1 ? 32 : 0,
          roam: false,
          nodeClick: path.length > 1 ? 'zoomToNode' : false,
          breadcrumb: {
            show: path.length > 1,
            bottom: 0,
            itemStyle: { color: p.grid, textStyle: { color: p.textPrimary } },
          },
          label: {
            formatter: (x: { name: string; value: number }) => `${x.name}\n${fmt(x.value)}`,
            fontSize: 12,
          },
          upperLabel: { show: path.length > 1, height: 20, color: p.textPrimary },
          itemStyle: { borderColor: p.surface, borderWidth: 2, gapWidth: 2 },
          levels: [
            { itemStyle: { borderWidth: 0, gapWidth: 2 } },
            {
              colorSaturation: [0.35, 0.6],
              itemStyle: { gapWidth: 1, borderColorSaturation: 0.6 },
            },
          ],
          data: top,
        },
      ],
    })
  },
}

export default treemap
