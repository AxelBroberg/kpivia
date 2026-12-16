// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import type { VizType } from './settings'
import type { Visualization } from './visualization'

type Loader = () => Promise<{ default: Visualization }>

/** Lazy loaders, one chunk per chart family. */
export const VISUALIZATION_LOADERS: Record<VizType, Loader> = {
  table: () => import('./charts/table'),
  pivot: () => import('./charts/pivot'),
  bar: () => import('./charts/bar'),
  line: () => import('./charts/line'),
  area: () => import('./charts/area'),
  combo: () => import('./charts/combo'),
  pie: () => import('./charts/pie'),
  scatter: () => import('./charts/scatter'),
  kpi: () => import('./charts/kpi'),
  gauge: () => import('./charts/gauge'),
  funnel: () => import('./charts/funnel'),
  heatmap: () => import('./charts/heatmap'),
  map: () => import('./charts/map'),
  sankey: () => import('./charts/sankey'),
  waterfall: () => import('./charts/waterfall'),
  treemap: () => import('./charts/treemap'),
}

export const VIZ_TYPES = Object.keys(VISUALIZATION_LOADERS) as VizType[]

export async function loadVisualization(type: VizType): Promise<Visualization> {
  const mod = await VISUALIZATION_LOADERS[type]()
  return mod.default
}
