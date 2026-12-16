// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

/// <reference types="node" />
import { readFileSync } from 'node:fs'

import { describe, expect, it } from 'vitest'

import {
  contrastRatio,
  deltaE,
  hexToOklab,
  oklch,
  oklchToHex,
  readableTextOn,
  simulateOklab,
} from './color'
import { ALL_PAIRS_SAFE_SLOTS, CATEGORICAL, PALETTES, type ThemeMode } from './palette'

// Thresholds from the data-viz palette method: OKLab ΔE ×100 with the
// Machado 2009 severity-1 simulation.
const CVD_TARGET = 8
const NORMAL_FLOOR = 15
const CONTRAST_MIN = 3 // WCAG 2.2 SC 1.4.11 non-text contrast
const BAND: Record<ThemeMode, [number, number]> = { light: [0.43, 0.78], dark: [0.48, 0.7] }
const CHROMA_FLOOR = 0.1

// Read from disk: Vitest stubs CSS imports (css: false in vite.config.ts).
const css = readFileSync(`${import.meta.dirname}/../index.css`, 'utf8')

function cssBlock(selector: string): string {
  const start = css.indexOf(`${selector} {`)
  return css.slice(start, css.indexOf('}', start))
}

function cssVar(block: string, name: string): string {
  const m = new RegExp(`--${name}:\\s*([^;]+);`).exec(block)
  if (!m?.[1]) throw new Error(`--${name} missing`)
  return m[1].trim()
}

function cssColor(value: string): string {
  if (value.startsWith('#')) return value
  const m = /^oklch\(([\d.]+) ([\d.]+) ([\d.]+)\)$/.exec(value)
  if (!m) throw new Error(`unsupported colour ${value}`)
  return oklchToHex(Number(m[1]), Number(m[2]), Number(m[3]))
}

/** Element access that fails the test instead of returning undefined. */
function at<T>(xs: readonly T[], i: number): T {
  const v = xs[i]
  if (v === undefined) throw new Error(`index ${i} out of range`)
  return v
}

const pairs = (n: number, all: boolean) =>
  all
    ? Array.from({ length: n }, (_, i) =>
        Array.from({ length: n - i - 1 }, (_, j) => [i, i + j + 1] as const),
      ).flat()
    : Array.from({ length: n - 1 }, (_, i) => [i, i + 1] as const)

describe.each(['light', 'dark'] as const)('%s categorical palette', (mode) => {
  const series = CATEGORICAL[mode]
  const selector = mode === 'light' ? ':root' : '.dark'
  const block = cssBlock(selector)
  const surfaces = [cssColor(cssVar(block, 'background')), cssColor(cssVar(block, 'card'))]

  it('matches the --chart-N tokens in index.css', () => {
    series.forEach((hex, i) => {
      expect(cssVar(block, `chart-${i + 1}`).toLowerCase()).toBe(hex)
    })
  })

  it.each(surfaces)('every slot has at least 3:1 contrast against %s', (surface) => {
    for (const hex of series) {
      expect(contrastRatio(hex, surface), hex).toBeGreaterThanOrEqual(CONTRAST_MIN)
    }
  })

  it('stays inside the lightness band and above the chroma floor', () => {
    for (const hex of series) {
      const { l, c } = oklch(hex)
      expect(l, hex).toBeGreaterThanOrEqual(BAND[mode][0])
      expect(l, hex).toBeLessThanOrEqual(BAND[mode][1])
      expect(c, hex).toBeGreaterThanOrEqual(CHROMA_FLOOR)
    }
  })

  it('keeps adjacent slots apart for protan and deutan viewers', () => {
    for (const [a, b] of pairs(series.length, false)) {
      for (const kind of ['protan', 'deutan'] as const) {
        const d = deltaE(simulateOklab(at(series, a), kind), simulateOklab(at(series, b), kind))
        expect(d, `${series[a]} vs ${series[b]} (${kind})`).toBeGreaterThanOrEqual(CVD_TARGET)
      }
    }
  })

  it('keeps adjacent slots apart for full colour vision', () => {
    for (const [a, b] of pairs(series.length, false)) {
      const d = deltaE(hexToOklab(at(series, a)), hexToOklab(at(series, b)))
      expect(d, `${series[a]} vs ${series[b]}`).toBeGreaterThanOrEqual(NORMAL_FLOOR)
    }
  })

  it('keeps the first slots apart pairwise for scatter plots and maps', () => {
    for (const [a, b] of pairs(ALL_PAIRS_SAFE_SLOTS, true)) {
      for (const kind of ['protan', 'deutan'] as const) {
        const d = deltaE(simulateOklab(at(series, a), kind), simulateOklab(at(series, b), kind))
        expect(d).toBeGreaterThanOrEqual(CVD_TARGET)
      }
      expect(deltaE(hexToOklab(at(series, a)), hexToOklab(at(series, b)))).toBeGreaterThanOrEqual(
        NORMAL_FLOOR,
      )
    }
  })

  it('has readable label colours on every slot', () => {
    for (const hex of series) {
      expect(contrastRatio(readableTextOn(hex), hex)).toBeGreaterThanOrEqual(3)
    }
  })

  it('has chart text that meets 4.5:1 on the chart surface', () => {
    const p = PALETTES[mode]
    expect(contrastRatio(p.textPrimary, p.surface)).toBeGreaterThanOrEqual(4.5)
    expect(contrastRatio(p.textSecondary, p.surface)).toBeGreaterThanOrEqual(4.5)
  })
})

describe('sequential ramp', () => {
  it('gets steadily darker', () => {
    const ls = PALETTES.light.sequential.map((h) => oklch(h).l)
    ls.slice(1).forEach((l, i) => {
      expect(l).toBeLessThan(at(ls, i))
    })
  })
})
