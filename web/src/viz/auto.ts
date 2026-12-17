// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import {
  column,
  distinctCount,
  isDimension,
  isMeasure,
  isNumericType,
  isTemporalType,
  numericStats,
} from './result'
import type { VizSettings, VizType } from './settings'
import type { QueryResult, ResultColumn } from './types'

export interface Suggestion {
  type: VizType
  settings: VizSettings
  /** Higher is better; the first suggestion is the default. */
  score: number
  /** Why this chart fits, for the chart picker. */
  reason: string
}

const LAT = /^(lat|latitude)$/i
const LON = /^(lon|lng|long|longitude)$/i
const COUNTRY = /(^|_)(country|country_code|iso2|iso3|nation)($|_)/i
const SOURCE = /^(source|from|src)(_|$)/i
const TARGET = /^(target|to|dst|destination)(_|$)/i
const STAGE = /(^|_)(stage|step|funnel)($|_)/i

/**
 * Suggests visualisations for a result from its shape: column types,
 * semantic roles, cardinality and names. Deterministic, so the same query
 * always opens as the same chart.
 */
export function suggestVisualizations(result: QueryResult): Suggestion[] {
  const out: Suggestion[] = []
  const add = (type: VizType, score: number, settings: VizSettings, reason: string) => {
    out.push({ type, score, settings, reason })
  }
  const cols = result.columns
  const measures = cols.filter(isMeasure)
  const dims = cols.filter(isDimension)
  const temporal = dims.filter((c) => isTemporalType(c.type))
  const categorical = dims.filter((c) => !isTemporalType(c.type))
  const card = (c: ResultColumn) => distinctCount(column(result, c.name), 1000)
  const m = measures.map((c) => c.name)

  add('table', 1, {}, 'Every result can be shown as a table.')
  if (!result.rowCount || !cols.length) return out

  const lat = cols.find((c) => LAT.test(c.name) && isNumericType(c.type))
  const lon = cols.find((c) => LON.test(c.name) && isNumericType(c.type))
  if (lat && lon) {
    const value = measures.find((c) => c !== lat && c !== lon)
    add(
      'map',
      90,
      {
        mapMode: 'points',
        latitude: lat.name,
        longitude: lon.name,
        measures: value ? [value.name] : [],
        dimension: categorical[0]?.name,
      },
      'Latitude and longitude columns.',
    )
  }

  // A single row of numbers is a headline figure.
  if (result.rowCount === 1 && measures.length === 1 && !temporal.length) {
    add('kpi', 95, { measures: [m[0] ?? ''] }, 'One row with a number.')
    add('gauge', 30, { measures: [m[0] ?? ''] }, 'One number on a scale.')
  } else if (result.rowCount === 1 && measures.length > 1 && !temporal.length) {
    // A headline card shows one figure: with several numbers, show them all.
    add('table', 95, {}, 'One row with several numbers.')
    add('kpi', 30, { measures: [m[0] ?? ''] }, 'The first number as a headline figure.')
  }

  const [m0] = m
  if (!m0) return out.sort((a, b) => b.score - a.score)

  // Time series.
  const time = temporal[0]
  if (time) {
    const others = categorical.filter((c) => card(c) <= 24)
    const breakout =
      measures.length === 1 && others[0] && card(others[0]) <= 8 ? others[0].name : undefined
    const base: VizSettings = {
      dimension: time.name,
      measures: breakout ? [m0] : m.slice(0, 8),
      breakout,
    }
    const points = card(time)
    if (points > 1) {
      add('line', 85, base, 'A measure over time.')
      add(
        'area',
        55,
        { ...base, stack: breakout || m.length > 1 ? 'normal' : 'none' },
        'Totals over time.',
      )
      add('bar', points <= 24 ? 60 : 35, base, 'Few time periods compare well as bars.')
      add('kpi', 50, { dimension: time.name, measures: [m0] }, 'Latest value with its trend.')
      if (measures.length >= 2)
        add(
          'combo',
          45,
          { ...base, breakout: undefined, lineMeasures: m.slice(1, 2) },
          'Two measures on one scale.',
        )
    }
    if (categorical[0] && card(categorical[0]) > 8) {
      add(
        'heatmap',
        40,
        { dimension: time.name, breakout: categorical[0].name, measures: [m0] },
        'Two dimensions with many values.',
      )
    }
  }

  // Flows between two categories.
  const src = categorical.find((c) => SOURCE.test(c.name))
  const dst = categorical.find((c) => TARGET.test(c.name))
  if (src && dst) {
    add(
      'sankey',
      88,
      { source: src.name, targetColumn: dst.name, measures: [m0] },
      'Source and target columns.',
    )
  }

  const country = categorical.find((c) => COUNTRY.test(c.name))
  if (country) {
    add(
      'map',
      80,
      { mapMode: 'choropleth', dimension: country.name, measures: [m0] },
      'A country column.',
    )
  }

  // One category.
  const cat = categorical[0]
  if (cat && !time) {
    const n = card(cat)
    const stats = numericStats(column(result, m0))
    const allPositive = (stats?.min ?? -1) >= 0
    const second = categorical[1]
    if (second) {
      const n2 = card(second)
      if (n2 <= 8 && measures.length === 1) {
        add(
          'bar',
          80,
          { dimension: cat.name, breakout: second.name, measures: [m0], stack: 'normal' },
          'A measure split by two categories.',
        )
      }
      add(
        'heatmap',
        n > 8 && n2 > 8 ? 75 : 45,
        { dimension: cat.name, breakout: second.name, measures: [m0] },
        'A measure by two categories.',
      )
      add(
        'pivot',
        50,
        { pivotRows: [cat.name], pivotColumns: [second.name], measures: [m0] },
        'A cross-tab of two categories.',
      )
      if (allPositive) {
        add(
          'treemap',
          35,
          { path: [cat.name, second.name], measures: [m0] },
          'Parts of a whole, nested.',
        )
      }
    } else {
      const longLabels = column(result, cat.name).some((v) => String(v).length > 14)
      add(
        'bar',
        80,
        {
          dimension: cat.name,
          measures: m.slice(0, 8),
          orientation: n > 12 || longLabels ? 'horizontal' : 'vertical',
          sort: measures.length === 1 && !STAGE.test(cat.name) ? 'desc' : 'none',
        },
        'Compare a measure across categories.',
      )
      if (STAGE.test(cat.name) && allPositive) {
        add('funnel', 86, { dimension: cat.name, measures: [m0] }, 'Stages that narrow.')
      }
      if (allPositive && n >= 2 && n <= 6 && measures.length === 1) {
        add(
          'pie',
          50,
          { dimension: cat.name, measures: [m0], donut: true },
          'A few parts of a whole.',
        )
      }
      if (allPositive && n > 6 && measures.length === 1) {
        add('treemap', 40, { dimension: cat.name, measures: [m0] }, 'Many parts of a whole.')
      }
      if (!allPositive && measures.length === 1 && n <= 24) {
        add(
          'waterfall',
          40,
          { dimension: cat.name, measures: [m0] },
          'Positive and negative changes.',
        )
      }
    }
  }

  // Two or three numbers without a category: correlation.
  if (measures.length >= 2 && !time && (!cat || card(cat) > 24)) {
    add(
      'scatter',
      measures.length >= 2 && result.rowCount > 2 ? 70 : 20,
      {
        measures: m.slice(0, 2),
        size: m[2],
        dimension: cat?.name,
      },
      measures.length >= 3
        ? 'Three measures: x, y and bubble size.'
        : 'Two measures against each other.',
    )
  }

  // Dedupe by type keeping the best score.
  const best = new Map<VizType, Suggestion>()
  for (const s of out) {
    const prev = best.get(s.type)
    if (!prev || prev.score < s.score) best.set(s.type, s)
  }
  return [...best.values()].sort((a, b) => b.score - a.score)
}

/** The visualisation a result opens as when the user has not chosen one. */
export function autoVisualization(result: QueryResult): Suggestion {
  return suggestVisualizations(result)[0] ?? { type: 'table', settings: {}, score: 1, reason: '' }
}
