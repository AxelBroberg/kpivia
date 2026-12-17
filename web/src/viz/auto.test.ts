// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { describe, expect, it } from 'vitest'

import { AUTO_SAMPLES, SAMPLES } from './__fixtures__/samples'
import { autoVisualization, suggestVisualizations } from './auto'
import { fromRows } from './result'

const sample = (id: string) => {
  const s = AUTO_SAMPLES.find((x) => x.id === id)
  if (!s) throw new Error(id)
  return s.result
}

describe('autoVisualization', () => {
  it.each([
    ['auto-time', 'line'],
    ['auto-category', 'bar'],
    ['auto-single', 'kpi'],
    ['auto-flows', 'sankey'],
    ['auto-country', 'map'],
    ['auto-scatter', 'scatter'],
  ])('%s opens as %s', (id, type) => {
    expect(autoVisualization(sample(id)).type).toBe(type)
  })

  it('splits a time series by a low-cardinality category', () => {
    expect(autoVisualization(sample('auto-time')).settings).toMatchObject({
      dimension: 'month',
      breakout: 'channel',
      measures: ['revenue'],
    })
  })

  it('turns bars horizontal for long labels and sorts them', () => {
    const r = SAMPLES.find((s) => s.id === 'bar-horizontal')?.result
    if (!r) throw new Error('missing sample')
    expect(autoVisualization(r).settings).toMatchObject({ orientation: 'horizontal', sort: 'desc' })
  })

  it('treats id columns as dimensions, not measures', () => {
    const r = fromRows(
      [
        { name: 'customer_id', type: 'integer' },
        { name: 'orders', type: 'integer' },
      ],
      [
        [1, 3],
        [2, 5],
      ],
    )
    expect(autoVisualization(r).settings.measures).toEqual(['orders'])
  })

  it('shows every number of a single row, not just the first, as a table', () => {
    const r = fromRows(
      [
        { name: 'units', type: 'integer' },
        { name: 'revenue', type: 'decimal' },
        { name: 'cost', type: 'decimal' },
      ],
      [[45000, 1200000.5, 800000.25]],
    )
    expect(autoVisualization(r).type).toBe('table')
    expect(suggestVisualizations(r).map((x) => x.type)).toContain('kpi')
  })

  it('falls back to a table for empty and text-only results', () => {
    expect(autoVisualization(fromRows([{ name: 'a', type: 'string' }], [])).type).toBe('table')
    expect(autoVisualization(fromRows([{ name: 'a', type: 'string' }], [['x']])).type).toBe('table')
  })

  it('suggests a funnel for stage columns and always offers a table', () => {
    const r = SAMPLES.find((s) => s.id === 'funnel')?.result
    if (!r) throw new Error('missing sample')
    const types = suggestVisualizations(r).map((s) => s.type)
    expect(types[0]).toBe('funnel')
    expect(types).toContain('table')
  })
})
