// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import type { Meta, StoryObj } from '@storybook/react-vite'

import { AUTO_SAMPLES, SAMPLES } from './__fixtures__/samples'
import { Visualization } from './Visualization'

/**
 * One story per chart sample. The same samples drive the SVG visual tests
 * in `visual.test.ts` and the /charts gallery page.
 */
const meta = {
  title: 'Visualisation/Charts',
  component: Visualization,
  args: { decal: false, locale: 'en-US', height: 360 },
  argTypes: {
    locale: { control: 'inline-radio', options: ['en-US', 'sv-SE'] },
    decal: { control: 'boolean', description: 'Patterned fills' },
  },
} satisfies Meta<typeof Visualization>

export default meta
type Story = StoryObj<typeof meta>

function sample(id: string): Pick<Story, 'args' | 'name'> {
  const s = SAMPLES.find((x) => x.id === id)
  if (!s) throw new Error(`unknown sample ${id}`)
  return {
    name: s.title,
    args: { result: s.result, type: s.type, settings: s.settings, height: s.height ?? 360 },
  }
}

export const KpiTrend: Story = sample('kpi-trend')
export const KpiTarget: Story = sample('kpi-target')
export const Gauge: Story = sample('gauge')
export const Bar: Story = sample('bar')
export const BarStacked: Story = sample('bar-stacked')
export const BarHorizontal: Story = sample('bar-horizontal')
export const Line: Story = sample('line')
export const Area: Story = sample('area')
export const AreaPercent: Story = sample('area-percent')
export const Combo: Story = sample('combo')
export const Pie: Story = sample('pie')
export const Donut: Story = sample('donut')
export const Scatter: Story = sample('scatter')
export const Funnel: Story = sample('funnel')
export const Heatmap: Story = sample('heatmap')
export const MapChoropleth: Story = sample('map-choropleth')
export const MapPoints: Story = sample('map-points')
export const Sankey: Story = sample('sankey')
export const Waterfall: Story = sample('waterfall')
export const Treemap: Story = sample('treemap')
export const Pivot: Story = sample('pivot')
export const Table: Story = sample('table')

/** No type or settings: the chart is picked from the shape of the result. */
export const AutoPicked: Story = {
  args: {
    result: AUTO_SAMPLES[0]?.result ?? { columns: [], data: [], rowCount: 0, truncated: false },
  },
}

export const Empty: Story = {
  args: {
    result: {
      columns: [{ name: 'x', type: 'integer' }],
      data: [[]],
      rowCount: 0,
      truncated: false,
    },
  },
}

export const Patterns: Story = {
  ...sample('bar-stacked'),
  name: 'Patterned fills',
  args: { ...sample('bar-stacked').args, decal: true },
}
