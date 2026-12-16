// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

/**
 * Categorical chart palette, defined as the --chart-1 ... --chart-8 design
 * tokens in index.css (with separate light and dark steps). The order is the
 * colour-blind-safety mechanism: assign series to slots in order, keep a
 * series on its slot when filters change, and fold anything past eight into
 * "Other". Scatter, bubble and map charts use at most the first three slots.
 */
export const CHART_PALETTE_SIZE = 8

export const chartTokens = Array.from(
  { length: CHART_PALETTE_SIZE },
  (_, i) => `--chart-${String(i + 1)}`,
)

/**
 * Resolves the palette for the current theme, e.g. for an ECharts `color`
 * option. Call it again when the theme changes (see useTheme).
 */
export function getChartPalette(element: Element = document.documentElement): string[] {
  const style = getComputedStyle(element)
  return chartTokens.map((token) => style.getPropertyValue(token).trim())
}
