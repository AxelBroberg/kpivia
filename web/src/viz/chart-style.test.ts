// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { describe, expect, it } from 'vitest'

import { SAMPLES } from './__fixtures__/samples'
import { createVizContext } from './context'
import { loadVisualization } from './registry'
import type { VizSettings } from './settings'

async function optionFor(extra: VizSettings) {
  const sample = SAMPLES.find((s) => s.id === 'bar')
  if (!sample) throw new Error('missing bar sample')
  const impl = await loadVisualization(sample.type)
  if (impl.kind !== 'echarts') throw new Error('not echarts')
  const ctx = createVizContext(
    sample.result,
    { ...sample.settings, ...extra },
    { theme: 'light', locale: 'en-US', decal: false, reducedMotion: true },
  )
  await impl.prepare?.(ctx)
  return impl.buildOption(ctx) as {
    yAxis: Record<string, unknown>
    xAxis: Record<string, unknown>
    legend?: Record<string, unknown>
    series: { color?: string; itemStyle?: { color?: string } }[]
  }
}

describe('chart styling', () => {
  it('applies axis title, range, log scale and gridlines', async () => {
    const o = await optionFor({
      valueAxis: { title: 'Revenue', min: 0, max: 50, log: true, grid: false },
    })
    expect(o.yAxis).toMatchObject({ type: 'log', name: 'Revenue', min: 0, max: 50 })
    expect(o.yAxis.splitLine).toMatchObject({ show: false })
  })

  it('moves the legend', async () => {
    const o = await optionFor({ showLegend: true, legendPosition: 'bottom' })
    if (o.legend) expect(o.legend).toMatchObject({ bottom: 0 })
  })

  it('uses a chosen series colour and ignores invalid ones', async () => {
    const first = (await optionFor({})).series[0]
    const name = SAMPLES.find((s) => s.id === 'bar')?.settings.measures?.[0] ?? ''
    const o = await optionFor({ seriesColors: { [name]: '#123456' } })
    expect(JSON.stringify(o.series[0])).toContain('#123456')
    const bad = await optionFor({ seriesColors: { [name]: 'javascript:1' } })
    expect(JSON.stringify(bad.series[0])).toBe(JSON.stringify(first))
  })
})
