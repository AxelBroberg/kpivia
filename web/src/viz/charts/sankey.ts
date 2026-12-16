// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { categoryKey, column, columnLabel, getColumn, toNumber } from '../result'
import type { EChartsVisualization } from '../visualization'
import { asOption, baseOption, measureFormatter } from './common'

const sankey: EChartsVisualization = {
  type: 'sankey',
  kind: 'echarts',
  validate: (ctx) =>
    ctx.settings.source && ctx.settings.targetColumn && ctx.settings.measures?.[0]
      ? []
      : ['Choose a source column, a target column and a value column.'],
  buildOption(ctx) {
    const { settings, result, palette: p, t } = ctx
    const measure = settings.measures?.[0] ?? ''
    const src = column(result, settings.source ?? '')
    const dst = column(result, settings.targetColumn ?? '')
    const vals = column(result, measure)
    const nodes = new Map<string, number>()
    const links = new Map<string, number>()
    src.forEach((s, r) => {
      const v = toNumber(vals[r] ?? null)
      const a = categoryKey(s)
      const b = categoryKey(dst[r] ?? null)
      // Self-loops and cycles are invalid in a sankey; skip self-loops.
      if (v === null || v <= 0 || a === b) return
      if (!nodes.has(a)) nodes.set(a, nodes.size)
      if (!nodes.has(b)) nodes.set(b, nodes.size)
      links.set(`${a}\u0000${b}`, (links.get(`${a}\u0000${b}`) ?? 0) + v)
    })
    const fmt = measureFormatter(ctx, measure)
    return asOption({
      ...baseOption(
        ctx,
        `${t('viz.type.sankey')}: ${columnLabel(getColumn(result, measure))}. ${nodes.size} nodes, ${links.size} links.`,
      ),
      tooltip: { ...(baseOption(ctx, '').tooltip as object), trigger: 'item', valueFormatter: fmt },
      series: [
        {
          type: 'sankey',
          left: 8,
          right: 120,
          top: 8,
          bottom: 8,
          nodeGap: 10,
          nodeWidth: 12,
          draggable: false,
          emphasis: { focus: 'adjacency' },
          label: { color: p.textPrimary },
          lineStyle: { color: 'gradient', opacity: 0.35, curveness: 0.5 },
          itemStyle: { borderWidth: 0 },
          data: [...nodes].map(([name, i]) => ({
            name,
            itemStyle: { color: p.series[i % p.series.length] },
          })),
          links: [...links].map(([k, value]) => {
            const [source, target] = k.split('\u0000')
            return { source, target, value }
          }),
        },
      ],
    })
  },
}

export default sankey
