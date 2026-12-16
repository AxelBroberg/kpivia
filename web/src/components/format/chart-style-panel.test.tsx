// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { fireEvent, render, screen } from '@testing-library/react'
import { describe, expect, it, vi, beforeAll } from 'vitest'

import '@/i18n'
import { ensureSections } from '@/i18n/sections'

import { getVizPalette } from '@/viz/palette'

import { ChartStylePanel, type ChartStyle } from './chart-style-panel'

const columns = [
  { name: 'region', type: 'string' as const },
  { name: 'revenue', type: 'float' as const, label: 'Revenue' },
]

beforeAll(async () => {
  await ensureSections('format')
})

describe('ChartStylePanel', () => {
  it('sets a series colour and an axis title', () => {
    const onChange = vi.fn<(s: ChartStyle) => void>()
    render(
      <ChartStylePanel
        columns={columns}
        palette={getVizPalette('light')}
        style={{}}
        onChange={onChange}
      />,
    )
    fireEvent.change(screen.getByLabelText('Colour of Revenue'), { target: { value: '#112233' } })
    expect(onChange).toHaveBeenLastCalledWith({ seriesColors: { revenue: '#112233' } })
    fireEvent.change(screen.getByLabelText('Value axis title'), { target: { value: 'SEK' } })
    expect(onChange).toHaveBeenLastCalledWith({ valueAxis: { title: 'SEK' } })
  })

  it('switches to a logarithmic scale and hides the legend', () => {
    const onChange = vi.fn<(s: ChartStyle) => void>()
    render(
      <ChartStylePanel
        columns={columns}
        palette={getVizPalette('light')}
        style={{}}
        onChange={onChange}
      />,
    )
    fireEvent.click(screen.getByLabelText('Logarithmic scale'))
    expect(onChange).toHaveBeenLastCalledWith({ valueAxis: { log: true } })
    fireEvent.change(screen.getByLabelText('Legend'), { target: { value: 'hidden' } })
    expect(onChange).toHaveBeenLastCalledWith({ showLegend: false })
  })
})
