// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { describe, expect, it } from 'vitest'

import { SAMPLES } from './__fixtures__/samples'
import { createVizContext } from './context'
import { loadVisualization } from './registry'
import type { ConditionalRule, VizSettings } from './settings'

async function build(id: string, extra: VizSettings) {
  const sample = SAMPLES.find((s) => s.id === id)
  if (!sample) throw new Error(`missing sample ${id}`)
  const impl = await loadVisualization(sample.type)
  if (impl.kind !== 'echarts') throw new Error('not echarts')
  const ctx = createVizContext(
    sample.result,
    { ...sample.settings, ...extra },
    { theme: 'light', locale: 'en-US', decal: false, reducedMotion: true },
  )
  await impl.prepare?.(ctx)
  return impl.buildOption(ctx) as {
    aria: { label: { description: string } }
    series: {
      data: unknown[]
      tooltip: { valueFormatter: (v: unknown, i: number) => string }
    }[]
  }
}

const measure = SAMPLES.find((s) => s.id === 'bar')?.settings.measures?.[0] ?? ''
const rule = (over: Partial<ConditionalRule> = {}): ConditionalRule =>
  ({
    kind: 'threshold',
    column: measure,
    operator: '>',
    value: -1,
    status: 'critical',
    ...over,
  }) as ConditionalRule

describe('conditional rules on charts', () => {
  it('colours matching bars and names the status in the tooltip and description', async () => {
    const o = await build('bar', { conditional: [rule()] })
    const s = o.series[0]
    const points = s?.data as { itemStyle?: { color?: string } }[]
    expect(points.every((p) => typeof p.itemStyle?.color === 'string')).toBe(true)
    expect(s?.tooltip.valueFormatter(1, 0)).toContain('(Critical)')
    expect(o.aria.label.description).toContain('Critical')
  })

  it('leaves marks alone when no rule matches or the rule is not a plain threshold', async () => {
    const plain = await build('bar', {})
    for (const conditional of [
      [rule({ operator: '<', value: -1 })],
      [rule({ column: 'other' })],
      [{ ...rule(), wholeRow: true } as ConditionalRule],
      [{ kind: 'scale', column: measure, scale: 'sequential' } as ConditionalRule],
      [{ kind: 'bar', column: measure } as ConditionalRule],
    ]) {
      const o = await build('bar', { conditional })
      expect(o.series[0]?.data).toEqual(plain.series[0]?.data)
      expect(o.aria.label.description).toBe(plain.aria.label.description)
    }
  })

  it('uses a custom colour without a status text, and the last matching rule wins', async () => {
    const o = await build('bar', {
      conditional: [rule({ status: 'good' }), rule({ status: undefined, color: '#123456' })],
    })
    const points = o.series[0]?.data as { itemStyle?: { color?: string } }[]
    expect(points[0]?.itemStyle?.color).toBe('#123456')
    expect(o.series[0]?.tooltip.valueFormatter(1, 0)).not.toContain('(')
  })

  it('colours line markers', async () => {
    const sample = SAMPLES.find((s) => s.type === 'line')
    if (!sample) throw new Error('missing line sample')
    const m = sample.settings.measures?.[0] ?? ''
    const o = await build(sample.id, { conditional: [rule({ column: m, status: 'warning' })] })
    expect(JSON.stringify(o.series[0]?.data)).toContain('itemStyle')
    expect(o.series[0]?.tooltip.valueFormatter(1, 0)).toContain('(Warning)')
  })

  it('colours pie slices', async () => {
    const sample = SAMPLES.find((s) => s.type === 'pie')
    if (!sample) throw new Error('missing pie sample')
    const m = sample.settings.measures?.[0] ?? ''
    const o = await build(sample.id, { conditional: [rule({ column: m, status: 'good' })] })
    expect(JSON.stringify(o.series[0]?.data)).toContain('itemStyle')
    expect(o.series[0]?.tooltip).toBeUndefined()
    expect(o.aria.label.description).toContain('Good')
  })
})
