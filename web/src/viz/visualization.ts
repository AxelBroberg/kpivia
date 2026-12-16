// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import type { EChartsOption } from 'echarts'
import type { ComponentType } from 'react'

import type { CellFormatter } from './format'
import type { Translate } from './i18n'
import type { ChartPalette } from './palette'
import type { VizSettings, VizType } from './settings'
import type { QueryResult } from './types'

/** Everything a visualisation needs to draw one result. */
export interface VizContext {
  result: QueryResult
  settings: VizSettings
  palette: ChartPalette
  locale: string
  t: Translate
  /** Formatter per column name, honouring `settings.format`. */
  formatters: Record<string, CellFormatter>
  /** Patterned fills for colour-blind users, print and forced colours. */
  decal: boolean
  /** Skip animation (prefers-reduced-motion, tests, exports). */
  reducedMotion: boolean
}

/**
 * The contract every chart implements (ADR-0005). The renderer lazy-loads
 * an implementation by type, so the ECharts bundle is only fetched when a
 * chart is on screen, and a type can move to another library without
 * touching callers.
 */
export type Visualization = EChartsVisualization | ComponentVisualization

interface VisualizationBase {
  type: VizType
  /** Problems that stop the chart from drawing, as user-facing text. */
  validate?: (ctx: VizContext) => string[]
}

export interface EChartsVisualization extends VisualizationBase {
  kind: 'echarts'
  /** Pure function from a result to an ECharts option; snapshot-tested. */
  buildOption: (ctx: VizContext) => EChartsOption
  /** One-off async setup, such as registering map geometry. */
  prepare?: (ctx: VizContext) => Promise<void>
}

export interface ComponentVisualization extends VisualizationBase {
  kind: 'component'
  Component: ComponentType<{ ctx: VizContext; height: number }>
}
