// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

/**
 * Chart colours. Categorical slots are colour-blind safe in their fixed
 * order (adjacent pairs keep OKLab ΔE ≥ 8 under protan and deutan
 * simulation) and every slot reaches 3:1 contrast against the chart surface
 * in both themes; `palette.test.ts` enforces this. The CSS custom properties
 * `--chart-1` to `--chart-8` in `index.css` carry the same values so
 * Tailwind utilities and charts agree.
 *
 * Rules: assign slots in order and never cycle; a ninth series folds into
 * "Other". Colour follows the entity, never its rank.
 */
import { chartTokens } from '@/lib/chart-palette'

export type ThemeMode = 'light' | 'dark'
export type StatusRole = 'good' | 'warning' | 'serious' | 'critical'

export interface ChartPalette {
  mode: ThemeMode
  /** Categorical slots 1 to 8, in order. */
  series: readonly string[]
  /** Single-hue ramp from light to dark for magnitude. */
  sequential: readonly string[]
  /** Negative pole, neutral midpoint, positive pole. */
  diverging: readonly [string, string, string]
  status: Readonly<Record<StatusRole, string>>
  surface: string
  textPrimary: string
  textSecondary: string
  grid: string
  axis: string
  /** Bars going up and down in waterfalls and KPI deltas. */
  increase: string
  decrease: string
}

export const CATEGORICAL: Readonly<Record<ThemeMode, readonly string[]>> = {
  light: ['#257de0', '#d4601f', '#00876c', '#a87600', '#d0457f', '#008a17', '#6a4ce2', '#dc3c3d'],
  dark: ['#338ced', '#e76624', '#00a888', '#d28e05', '#e24d8b', '#0aac23', '#9887ef', '#eb6263'],
}

/** Number of slots that stay distinguishable when every pair can touch (scatter, maps). */
export const ALL_PAIRS_SAFE_SLOTS = 3

const SEQUENTIAL_BLUE = [
  '#cce3fd',
  '#9dc8f7',
  '#6aabf1',
  '#338ced',
  '#2370cd',
  '#1757ac',
  '#0e3d7e',
] as const

const LIGHT: ChartPalette = {
  mode: 'light',
  series: CATEGORICAL.light,
  sequential: SEQUENTIAL_BLUE,
  diverging: ['#dc3c3d', '#efefef', '#2370cd'],
  status: { good: '#0aac23', warning: '#fbb315', serious: '#f18a59', critical: '#dc3c3d' },
  surface: '#ffffff',
  textPrimary: '#191919',
  textSecondary: '#666666',
  grid: '#e7e7e7',
  axis: '#c2c2c2',
  increase: '#008a17',
  decrease: '#dc3c3d',
}

const DARK: ChartPalette = {
  mode: 'dark',
  series: CATEGORICAL.dark,
  sequential: [...SEQUENTIAL_BLUE].reverse(),
  diverging: ['#eb6263', '#383838', '#338ced'],
  status: { good: '#0aac23', warning: '#fbb315', serious: '#f18a59', critical: '#dc3c3d' },
  surface: '#0a0a0a',
  textPrimary: '#efefef',
  textSecondary: '#9c9c9c',
  grid: '#303030',
  axis: '#474747',
  increase: '#0aac23',
  decrease: '#eb6263',
}

export const PALETTES: Readonly<Record<ThemeMode, ChartPalette>> = { light: LIGHT, dark: DARK }

/** Whether the app currently renders in dark mode (`.dark` on <html>). */
export function currentTheme(): ThemeMode {
  if (typeof document === 'undefined') return 'light'
  return document.documentElement.classList.contains('dark') ? 'dark' : 'light'
}

/**
 * Returns the palette for a theme, taking `--chart-1..8` from CSS when the
 * page defines them so a deployment can re-brand by overriding the tokens.
 */
export function getVizPalette(mode: ThemeMode = currentTheme(), el?: Element): ChartPalette {
  const base = PALETTES[mode]
  if (typeof window === 'undefined' || typeof getComputedStyle === 'undefined') return base
  const style = getComputedStyle(el ?? document.documentElement)
  const series = base.series.map((fallback, i) => {
    const v = style.getPropertyValue(chartTokens[i] ?? '').trim()
    return /^#[0-9a-f]{6}$/i.test(v) ? v : fallback
  })
  return { ...base, series }
}

/** Colour for the n-th series (0-based); past the last slot, the "Other" grey. */
export function seriesColor(palette: ChartPalette, index: number): string {
  return palette.series[index] ?? palette.textSecondary
}

/** Picks a colour from the sequential ramp for t in [0, 1]. */
export function sequentialColor(palette: ChartPalette, t: number): string {
  const ramp = palette.sequential
  const i = Math.round(Math.min(1, Math.max(0, t)) * (ramp.length - 1))
  return ramp[i] ?? ramp[0] ?? palette.series[0] ?? '#000000'
}
