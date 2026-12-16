// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { readableTextOn } from '../color'
import { column, columnLabel, getColumn, numericStats, toNumber } from '../result'
import type { EChartsVisualization } from '../visualization'
import { asOption, baseOption, bold, measureFormatter, plainText } from './common'
import { loadedWorld, loadWorld, resolveCountry, WORLD_MAP } from './geo'

const map: EChartsVisualization = {
  type: 'map',
  kind: 'echarts',
  validate: (ctx) => {
    const s = ctx.settings
    if (s.mapMode === 'points') {
      return s.latitude && s.longitude ? [] : ['Choose latitude and longitude columns.']
    }
    return s.dimension && s.measures?.[0] ? [] : ['Choose a country column and a value column.']
  },
  prepare: async () => {
    await loadWorld()
  },
  buildOption(ctx) {
    const { settings, result, palette: p, t } = ctx
    const world = loadedWorld()
    if (!world) throw new Error('map geometry is not loaded; call prepare() first')
    const measure = settings.measures?.[0]
    const fmt = measure ? measureFormatter(ctx, measure) : (v: unknown) => String(v)
    const geo = {
      map: WORLD_MAP,
      roam: false,
      // Natural Earth includes Antarctica, which only takes up space.
      regions: [
        { name: 'Antarctica', itemStyle: { opacity: 0 }, label: { show: false }, silent: true },
      ],
      itemStyle: {
        areaColor: p.mode === 'light' ? '#efefef' : '#262626',
        borderColor: p.surface,
        borderWidth: 0.5,
      },
      emphasis: { itemStyle: { areaColor: p.grid }, label: { show: false } },
      select: { disabled: true },
      top: 8,
      bottom: 40,
      left: 8,
      right: 8,
    }

    if (settings.mapMode === 'points') {
      const lat = column(result, settings.latitude ?? '')
      const lon = column(result, settings.longitude ?? '')
      const vals = measure ? column(result, measure) : null
      const names = settings.dimension ? column(result, settings.dimension) : null
      const stats = vals ? numericStats(vals) : null
      const data = lat.flatMap((la, r) => {
        const y = toNumber(la)
        const x = toNumber(lon[r] ?? null)
        if (x === null || y === null) return []
        return [
          {
            name: names ? String(names[r] ?? '') : '',
            value: [x, y, vals ? (toNumber(vals[r] ?? null) ?? 0) : 1],
          },
        ]
      })
      return asOption({
        ...baseOption(
          ctx,
          `${t('viz.type.map')}: ${measure ? columnLabel(getColumn(result, measure)) : ''}. ${t('viz.desc.points', { count: data.length })}`,
        ),
        tooltip: {
          ...(baseOption(ctx, '').tooltip as object),
          trigger: 'item',
          formatter: (x: { name: string; value: number[] }) =>
            `${plainText(x.name)}${measure ? `\n${bold(fmt(x.value[2]))}` : ''}`,
        },
        geo,
        series: [
          {
            type: 'scatter',
            coordinateSystem: 'geo',
            name: measure ? columnLabel(getColumn(result, measure)) : t('viz.type.map'),
            data,
            symbolSize: (v: number[]) =>
              stats
                ? 6 + 22 * Math.sqrt(Math.abs(v[2] ?? 0) / Math.max(Math.abs(stats.max), 1e-9))
                : 8,
            itemStyle: { color: p.series[0], opacity: 0.8, borderColor: p.surface, borderWidth: 1 },
          },
        ],
      })
    }

    const countries = column(result, settings.dimension ?? '')
    const vals = column(result, measure ?? '')
    const sums = new Map<string, number>()
    let unmatched = 0
    countries.forEach((c, r) => {
      const n = toNumber(vals[r] ?? null)
      if (c === null || n === null) return
      const region = resolveCountry(world, String(c))
      if (!region) {
        unmatched++
        return
      }
      sums.set(region, (sums.get(region) ?? 0) + n)
    })
    const data = [...sums].map(([name, value]) => ({ name, value }))
    const stats = numericStats(data.map((d) => d.value))
    const top = [...data].sort((a, b) => b.value - a.value)[0]
    const label = measure ? columnLabel(getColumn(result, measure)) : ''
    return asOption({
      ...baseOption(
        ctx,
        `${t('viz.type.map')}: ${label}. ${t('viz.desc.categories', { count: data.length })}${top ? ` ${top.name}: ${fmt(top.value)}.` : ''}${unmatched ? ` ${unmatched} unmatched.` : ''}`,
      ),
      tooltip: {
        ...(baseOption(ctx, '').tooltip as object),
        trigger: 'item',
        formatter: (x: { name: string; value: unknown }) =>
          typeof x.value === 'number' && !Number.isNaN(x.value)
            ? `${plainText(x.name)}\n${bold(fmt(x.value))}`
            : plainText(x.name),
      },
      visualMap: {
        type: 'continuous',
        min: stats?.min ?? 0,
        max: stats?.max ?? 1,
        calculable: true,
        orient: 'horizontal',
        left: 'center',
        bottom: 0,
        itemHeight: 160,
        itemWidth: 10,
        textStyle: { color: p.textSecondary },
        formatter: (v: number) => fmt(v),
        inRange: { color: [...p.sequential] },
      },
      series: [
        {
          type: 'map',
          name: label,
          geoIndex: 0,
          data,
          label: { color: readableTextOn(p.sequential[p.sequential.length - 1] ?? '#000000') },
        },
      ],
      geo,
    })
  },
}

export default map
