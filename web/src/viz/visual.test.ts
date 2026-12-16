// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

/**
 * Visual regression tests: every ECharts sample is rendered server-side to
 * SVG in both themes and compared with the committed snapshot in
 * `__visual__/`. Open those files to review a change; update them with
 * `pnpm test -u` after checking the diff.
 *
 * Labels come from `Intl`, whose output depends on the ICU data bundled with
 * Node, so generate snapshots with the Node version in `/.nvmrc` (as CI does).
 */
import { describe, expect, it } from 'vitest'

import { SAMPLES } from './__fixtures__/samples'
import { createVizContext } from './context'
import { init } from './echarts'
import { loadVisualization } from './registry'

/**
 * zrender numbers instances and CSS classes with global counters; renumber
 * them by first appearance so snapshots do not depend on test order.
 */
function normalize(svg: string): string {
  const ids = new Map<string, number>()
  return svg.replace(/\bzr\d+-/g, 'zr-').replace(/\bzr-cls-(\d+)/g, (_, n: string) => {
    if (!ids.has(n)) ids.set(n, ids.size)
    return `zr-cls-${ids.get(n) ?? 0}`
  })
}

const WIDTH = 640
const HEIGHT = 360

const echartsSamples = SAMPLES.filter((s) => !['table', 'pivot', 'kpi'].includes(s.type))

describe.each(['light', 'dark'] as const)('%s theme', (theme) => {
  it.each(echartsSamples.map((s) => [s.id, s] as const))('%s', async (id, sample) => {
    const impl = await loadVisualization(sample.type)
    if (impl.kind !== 'echarts') throw new Error(`${sample.type} is not an ECharts chart`)
    const ctx = createVizContext(sample.result, sample.settings, {
      theme,
      locale: 'en-US',
      decal: false,
      reducedMotion: true,
    })
    expect(impl.validate?.(ctx) ?? []).toEqual([])
    await impl.prepare?.(ctx)
    const chart = init(null, theme, {
      renderer: 'svg',
      ssr: true,
      width: WIDTH,
      height: sample.height ?? HEIGHT,
    })
    const option = impl.buildOption(ctx) as {
      aria?: { label?: { description?: string } }
      tooltip?: { renderMode?: string }
    }
    // HTML tooltips need inline styles, which the CSP blocks.
    expect(option.tooltip?.renderMode).toBe('richText')
    // Screen readers get a text summary of every chart.
    expect(option.aria?.label?.description?.length).toBeGreaterThan(20)
    chart.setOption(option)
    const svg = normalize(chart.renderToSVGString())
    chart.dispose()
    // A dark snapshot paints its own background so it reads on GitHub.
    const bg = theme === 'dark' ? ctx.palette.surface : '#ffffff'
    const doc = svg.replace(
      /^<svg([^>]*)>/,
      `<svg$1><rect width="100%" height="100%" fill="${bg}"/>`,
    )
    await expect(doc).toMatchFileSnapshot(`__visual__/${id}.${theme}.svg`)
  })
})
