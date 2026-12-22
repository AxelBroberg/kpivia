// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import type { FormatOptions } from './format'
import type { StatusRole } from './palette'

export type VizType =
  | 'table'
  | 'pivot'
  | 'bar'
  | 'line'
  | 'area'
  | 'combo'
  | 'pie'
  | 'scatter'
  | 'kpi'
  | 'gauge'
  | 'funnel'
  | 'heatmap'
  | 'map'
  | 'sankey'
  | 'waterfall'
  | 'treemap'

/** A reference line, shaded band or labelled point drawn over a chart. */
export type Annotation =
  | { kind: 'line'; axis: 'x' | 'y'; value: number | string; label?: string }
  | { kind: 'band'; axis: 'x' | 'y'; from: number | string; to: number | string; label?: string }
  | { kind: 'point'; x: number | string; y: number; label: string }

export type Operator = '>' | '>=' | '<' | '<=' | '=' | '!='

/** Colour a cell when its value meets a condition. */
export interface ThresholdRule {
  kind: 'threshold'
  column: string
  operator: Operator | 'between' | 'isNull'
  value?: number | string
  value2?: number
  /** Status colour with icon, or a custom colour. */
  status?: StatusRole
  color?: string
  /** Colour the whole row instead of only the cell. */
  wholeRow?: boolean
}

/** Shade a numeric column on the sequential or diverging scale. */
export interface ScaleRule {
  kind: 'scale'
  column: string
  scale: 'sequential' | 'diverging'
  min?: number
  max?: number
  /** Midpoint for a diverging scale; defaults to 0. */
  mid?: number
}

/** Draw an in-cell bar proportional to the value. */
export interface DataBarRule {
  kind: 'bar'
  column: string
}

export type ConditionalRule = ThresholdRule | ScaleRule | DataBarRule

/** Layout and emphasis of one table column. */
export interface ColumnStyle {
  align?: 'left' | 'center' | 'right'
  /** Wrap long text instead of keeping it on one line. */
  wrap?: boolean
  /** Column width in pixels. */
  width?: number
  bold?: boolean
  hidden?: boolean
}

/** How one axis looks. Every field is optional. */
export interface AxisStyle {
  title?: string
  min?: number
  max?: number
  /** Logarithmic scale (value axis only; needs positive values). */
  log?: boolean
  /** Draw gridlines for this axis. */
  grid?: boolean
}

export type Aggregation = 'sum' | 'avg' | 'count' | 'min' | 'max'

/**
 * Settings of a visualisation. One flat object for every chart type so a
 * user can switch type and keep the encodings that still apply. Column
 * fields hold column names of the result.
 */
export interface VizSettings {
  /** Category or x axis column. */
  dimension?: string
  /** Value columns (y axis, slice size, cell value). */
  measures?: string[]
  /** Splits one measure into a series per value of this column. */
  breakout?: string
  /** Bubble size column for scatter plots. */
  size?: string

  stack?: 'none' | 'normal' | 'percent'
  orientation?: 'vertical' | 'horizontal'
  smooth?: boolean
  donut?: boolean
  /** Measures drawn as lines in a combo chart; the rest are bars. */
  lineMeasures?: string[]
  sort?: 'none' | 'asc' | 'desc'

  /** KPI: compare with the previous row or a fixed target. */
  comparison?: 'previous' | 'target' | 'none'
  target?: number
  /** Whether higher values are good (colours the KPI delta). */
  goodDirection?: 'up' | 'down'

  /** Gauge scale and coloured bands (each band ends at `to`). */
  min?: number
  max?: number
  bands?: { to: number; status: StatusRole }[]

  /** Map: shaded countries or points at coordinates. */
  mapMode?: 'choropleth' | 'points'
  latitude?: string
  longitude?: string

  /** Sankey links. */
  source?: string
  targetColumn?: string

  /** Treemap hierarchy, outermost first. */
  path?: string[]

  /** Pivot layout. */
  pivotRows?: string[]
  pivotColumns?: string[]
  aggregation?: Aggregation
  showTotals?: boolean

  title?: string
  showLegend?: boolean
  showValues?: boolean
  format?: Record<string, FormatOptions>
  /** Per-chart display names keyed by column name; win over model labels. */
  labels?: Record<string, string>
  conditional?: ConditionalRule[]
  annotations?: Annotation[]

  /** Table columns keyed by column name. */
  columnStyle?: Record<string, ColumnStyle>
  /** Table: alternate row shading, row density and a totals row of sums. */
  striped?: boolean
  density?: 'compact' | 'comfortable'
  totalsRow?: boolean
  /** Table: the height in pixels of each data row and of the header row. */
  rowHeight?: number
  headerHeight?: number
  /** Cross table: lines between cells, totals and per-zone formatting. */
  crossStyle?: CrossStyle

  /** Colour per series, keyed by series name or measure column; hex such as #257de0. */
  seriesColors?: Record<string, string>
  /** Axis titles, ranges, log scale and gridlines. */
  valueAxis?: AxisStyle
  categoryAxis?: AxisStyle
  legendPosition?: 'top' | 'bottom' | 'right'
}

/** The parts of a cross table that carry their own formatting. */
export const CROSS_ZONES = ['header', 'rowLabel', 'body', 'total'] as const
export type CrossZone = (typeof CROSS_ZONES)[number]

/** Formatting of one zone of a cross table; colours are hex such as #257de0. */
export interface CrossZoneStyle {
  bold?: boolean
  italic?: boolean
  align?: 'left' | 'center' | 'right'
  fill?: string
  color?: string
}

/** Rules for a cross table, as in a report tool's cross table formatting. */
export interface CrossStyle {
  /** Lines between body cells: none, horizontal only, vertical only, or a full grid. */
  borders?: 'none' | 'horizontal' | 'vertical' | 'grid'
  /** Totals: a column of row totals, a row of column totals, both or none. Default row. */
  totals?: 'none' | 'row' | 'column' | 'both'
  /** A line under the header and above the totals row. Default true. */
  separators?: boolean
  zones?: Partial<Record<CrossZone, CrossZoneStyle>>
}
