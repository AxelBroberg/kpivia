// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

/**
 * How a cross table block draws itself from its `crossStyle` rules: which
 * totals it shows, which lines separate cells and how each zone (header, row
 * labels, body, totals) is formatted. Pure, so it can be tested without a DOM.
 */

import type { CSSProperties } from 'react'

import type { CrossStyle, CrossZone } from '@/viz/settings'

export interface CrossLayout {
  rowTotals: boolean
  columnTotals: boolean
  separators: boolean
  horizontal: boolean
  vertical: boolean
}

/** What a cross table shows. A table with no column field has no row totals. */
export function crossLayout(style: CrossStyle | undefined, hasColumns: boolean): CrossLayout {
  const totals = style?.totals ?? 'row'
  const borders = style?.borders ?? 'none'
  return {
    rowTotals: hasColumns && (totals === 'row' || totals === 'both'),
    columnTotals: totals === 'column' || totals === 'both',
    separators: style?.separators !== false,
    horizontal: borders === 'horizontal' || borders === 'grid',
    vertical: borders === 'vertical' || borders === 'grid',
  }
}

const ALIGN = { left: 'text-left', center: 'text-center', right: 'text-right' } as const

/** Classes and inline colours of one zone; `base` is the zone's default alignment. */
export function zoneStyle(
  style: CrossStyle | undefined,
  zone: CrossZone,
  base: keyof typeof ALIGN,
): { className: string; css: CSSProperties | undefined } {
  const z = style?.zones?.[zone]
  const classes: string[] = [ALIGN[z?.align ?? base]]
  if (z?.bold) classes.push('font-bold')
  if (z?.italic) classes.push('italic')
  const css: CSSProperties = {}
  if (z?.fill) css.backgroundColor = z.fill
  if (z?.color) css.color = z.color
  return { className: classes.join(' '), css: Object.keys(css).length > 0 ? css : undefined }
}

/** Border classes of a body, row-label or total cell. */
export function borderClasses(l: CrossLayout, lastColumn: boolean): string {
  return [l.horizontal && 'border-b', l.vertical && !lastColumn && 'border-r']
    .filter(Boolean)
    .join(' ')
}
