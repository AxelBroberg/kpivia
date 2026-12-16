// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

/**
 * Kpivia visualisation library. Import from `@/viz`; chart implementations
 * and ECharts load lazily when a chart is first rendered.
 */
export type { Cell, ColumnSemantic, ColumnType, QueryResult, ResultColumn } from './types'
export type { Annotation, ConditionalRule, VizSettings, VizType } from './settings'
export type { Visualization as VisualizationImpl, VizContext } from './visualization'
export type { FormatOptions, NumberStyle, DateGranularity } from './format'
export { Visualization, type VisualizationProps } from './Visualization'
export { autoVisualization, suggestVisualizations, type Suggestion } from './auto'
export {
  createFormatter,
  createFormatters,
  formatNumber,
  formatDate,
  formatDuration,
} from './format'
export { getVizPalette, PALETTES, CATEGORICAL, type ChartPalette } from './palette'
export { createCellStyler } from './conditional'
export { fromRows } from './result'
export { VIZ_TYPES, loadVisualization } from './registry'
export { createVizContext } from './context'
