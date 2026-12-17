// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import type { VizSettings, VizType } from '@/viz/settings'

import { assignedFields, findQuery, type DocumentBlock, type DocumentDefinition } from './model'
import type { BlockFormat } from './block-format'
import type { Slots } from './slots'

interface Mapping {
  type: VizType
  settings?: VizSettings
}

/** How a chart block kind is drawn by the viz library; tables and cells are drawn by the editor. */
export function vizFor(block: Pick<DocumentBlock, 'type' | 'kind'>): Mapping | undefined {
  if (block.type !== 'chart') return undefined
  switch (block.kind) {
    case 'column':
      return { type: 'bar', settings: { orientation: 'vertical' } }
    case 'bar':
      return { type: 'bar', settings: { orientation: 'horizontal' } }
    case 'line':
      return { type: 'line' }
    case 'area':
      return { type: 'area' }
    case 'pie':
      return { type: 'pie' }
    case 'combined':
      return { type: 'combo' }
    case 'scatter':
      return { type: 'scatter' }
    case 'waterfall':
      return { type: 'waterfall' }
    default:
      return undefined
  }
}

/** The viz settings of a chart from its slots: Category, Series and Values. */
export function settingsFor(block: Pick<DocumentBlock, 'kind'>, slots: Slots): VizSettings {
  const map = vizFor({ type: 'chart', kind: block.kind })
  const settings: VizSettings = { ...map?.settings }
  const [category] = slots.category ?? []
  const [series] = slots.series ?? []
  const values = slots.values ?? []
  if (category) settings.dimension = category
  if (values.length > 0) settings.measures = block.kind === 'scatter' ? values.slice(0, 2) : values
  if (series) settings.breakout = series
  if (block.kind === 'combined' && values.length > 1) settings.lineMeasures = values.slice(1)
  return settings
}

/** Whether the canvas draws real data for this block instead of its placeholder. */
export const showsData = (d: DocumentDefinition, b: DocumentBlock) =>
  Boolean(
    b.queryId &&
    findQuery(d, b.queryId) &&
    assignedFields(b).length > 0 &&
    (b.type === 'table' || vizFor(b) !== undefined || (b.type === 'cell' && b.kind === 'number')),
  )

/** The part of a block's format a chart draws: number formats, colours, axes, legend, labels and stacking. */
export function chartFormat(f: BlockFormat): VizSettings {
  const out: VizSettings = {}
  if (f.format) out.format = f.format
  if (f.seriesColors) out.seriesColors = f.seriesColors
  if (f.valueAxis) out.valueAxis = f.valueAxis
  if (f.categoryAxis) out.categoryAxis = f.categoryAxis
  if (f.legendPosition) out.legendPosition = f.legendPosition
  if (f.showLegend !== undefined) out.showLegend = f.showLegend
  if (f.showValues !== undefined) out.showValues = f.showValues
  if (f.stack) out.stack = f.stack
  // Charts colour marks by threshold rules on a measure; scales and data bars stay table-only.
  const thresholds = f.conditional?.filter((r) => r.kind === 'threshold' && !r.wholeRow)
  if (thresholds?.length) out.conditional = thresholds
  return out
}
