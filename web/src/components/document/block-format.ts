// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

/**
 * A block's format (ADR-0029): the part of the shared viz settings that the
 * Format section of the right panel edits, stored as `block.format`. It is
 * the same model the other tools use (`@/viz/settings`), not a second one.
 * The limits mirror internal/content/document_format.go.
 */

import { CROSS_ZONES, type CrossStyle, type CrossZoneStyle, type VizSettings } from '@/viz/settings'

import type { DocumentBlock } from './model'

export const MAX_FORMAT_COLUMNS = 64
export const MAX_FORMAT_RULES = 20
export const MAX_FORMAT_SERIES_COLORS = 32

const KEYS = [
  'format',
  'columnStyle',
  'striped',
  'density',
  'totalsRow',
  'rowHeight',
  'headerHeight',
  'crossStyle',
  'conditional',
  'seriesColors',
  'valueAxis',
  'categoryAxis',
  'legendPosition',
  'showLegend',
  'showValues',
  'stack',
] as const

export type BlockFormat = Pick<VizSettings, (typeof KEYS)[number]>

const isEmpty = (v: unknown): boolean =>
  v === undefined ||
  v === '' ||
  (Array.isArray(v) && v.length === 0) ||
  (typeof v === 'object' && v !== null && !Array.isArray(v) && Object.keys(v).length === 0)

/** The format of a block, only the keys of the shared model. */
export function formatOf(block: Pick<DocumentBlock, 'format'> | undefined): BlockFormat {
  const raw = block?.format
  if (!raw) return {}
  const out: Record<string, unknown> = {}
  for (const k of KEYS) if (!isEmpty(raw[k])) out[k] = raw[k]
  return out
}

const HEX = /^#[0-9a-fA-F]{6}$/
const BORDERS = ['none', 'horizontal', 'vertical', 'grid']
const TOTALS = ['none', 'row', 'column', 'both']
const ALIGNS = ['left', 'center', 'right']

function cleanZone(z: CrossZoneStyle | undefined): CrossZoneStyle | undefined {
  if (!z) return undefined
  const out: CrossZoneStyle = {}
  if (z.bold) out.bold = true
  if (z.italic) out.italic = true
  if (z.align && ALIGNS.includes(z.align)) out.align = z.align
  if (z.fill && HEX.test(z.fill)) out.fill = z.fill
  if (z.color && HEX.test(z.color)) out.color = z.color
  return Object.keys(out).length > 0 ? out : undefined
}

/** A cross table style with only valid, non-default values, or undefined. */
export function cleanCrossStyle(c: CrossStyle | undefined): CrossStyle | undefined {
  if (!c) return undefined
  const out: CrossStyle = {}
  if (c.borders && BORDERS.includes(c.borders)) out.borders = c.borders
  if (c.totals && TOTALS.includes(c.totals)) out.totals = c.totals
  if (c.separators === false) out.separators = false
  const zones: NonNullable<CrossStyle['zones']> = {}
  for (const z of CROSS_ZONES) {
    const v = cleanZone(c.zones?.[z])
    if (v) zones[z] = v
  }
  if (Object.keys(zones).length > 0) out.zones = zones
  return Object.keys(out).length > 0 ? out : undefined
}

const take = <T>(o: Record<string, T> | undefined, n: number): Record<string, T> | undefined =>
  o ? Object.fromEntries(Object.entries(o).slice(0, n)) : undefined

/**
 * The format to store: known keys only, empty values dropped, and the limits
 * the server enforces applied. `undefined` when nothing is left.
 */
export function cleanFormat(f: BlockFormat | undefined): BlockFormat | undefined {
  if (!f) return undefined
  const src: Record<string, unknown> = {
    ...f,
    format: take(f.format, MAX_FORMAT_COLUMNS),
    columnStyle: take(f.columnStyle, MAX_FORMAT_COLUMNS),
    conditional: f.conditional?.slice(0, MAX_FORMAT_RULES),
    seriesColors: take(f.seriesColors, MAX_FORMAT_SERIES_COLORS),
    crossStyle: cleanCrossStyle(f.crossStyle),
  }
  const out: Record<string, unknown> = {}
  for (const k of KEYS) if (!isEmpty(src[k])) out[k] = src[k]
  return Object.keys(out).length > 0 ? out : undefined
}

/** A number shrinks (down to 12 px) to fit the cell instead of being cut off; at most 24 px. */
export function numberFontSize(text: string): string {
  const chars = Math.max(text.length, 1)
  return `clamp(12px, calc(100cqw / ${(chars * 0.75).toFixed(2)}), 24px)`
}
