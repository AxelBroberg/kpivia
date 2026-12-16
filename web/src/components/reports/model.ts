// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import type { ReportDefinition } from '@/api/reports'

export type Band = ReportDefinition['bands'][number]
export type BandType = Band['type']
export type Group = NonNullable<ReportDefinition['groups']>[number]
export type PageSize = ReportDefinition['page']['size']

export type ElementType = 'text' | 'field' | 'expression' | 'summary' | 'line' | 'box' | 'subreport'

/** A conditional style of an element. */
export interface StyleRule {
  if: string
  colour?: string
  fill?: string
  bold?: boolean
  italic?: boolean
}

/** A positioned element; all lengths are millimetres from the band's top left. */
export interface ReportElement {
  type: ElementType
  x: number
  y: number
  w: number
  h: number
  text?: string
  field?: string
  expr?: string
  fn?: 'sum' | 'count' | 'avg' | 'min' | 'max'
  scope?: 'group' | 'report'
  decimals?: number
  align?: 'left' | 'right' | 'center'
  bold?: boolean
  size?: number
  /** Excel-style number pattern; empty or absent means decimals/automatic. */
  format?: string
  italic?: boolean
  font?: 'sans' | 'serif' | 'mono'
  /** `#rrggbb` text and background colours. */
  colour?: string
  fill?: string
  /** Sides with a border: any of `l`, `t`, `r`, `b`. */
  border?: string
  borderColour?: string
  /** Conditional styles; the first rule whose condition holds wins. */
  rules?: StyleRule[]
  visibleIf?: string
  /** Subreport: the embedded report, the row field and the parameter it fills. */
  reportId?: string
  linkField?: string
  linkParam?: string
}

export const PAGE_MM: Record<PageSize, [number, number]> = {
  A3: [297, 420],
  A4: [210, 297],
  A5: [148, 210],
  Letter: [215.9, 279.4],
  Legal: [215.9, 355.6],
}

export const DEFAULT_MARGIN = 15

/** The grid that moving and resizing snap to, in millimetres. */
export const GRID_MM = 1

export function emptyReport(): ReportDefinition {
  return {
    schemaVersion: 1,
    page: {
      size: 'A4',
      orientation: 'portrait',
      margins: { top: 15, right: 15, bottom: 15, left: 15 },
    },
    parameters: [],
    datasets: [{ name: 'main', query: {} }],
    groups: [],
    bands: [
      { id: 'page_header', type: 'pageHeader', height: 12, elements: [] },
      { id: 'detail', type: 'detail', height: 7, elements: [] },
      { id: 'page_footer', type: 'pageFooter', height: 10, elements: [] },
    ],
  }
}

/** Width and height of the printable area, in millimetres. */
export function contentSize(def: ReportDefinition): { width: number; height: number } {
  const [w, h] = PAGE_MM[def.page.size]
  const [pw, ph] = def.page.orientation === 'landscape' ? [h, w] : [w, h]
  const m = def.page.margins ?? {}
  const left = m.left ?? DEFAULT_MARGIN
  const right = m.right ?? DEFAULT_MARGIN
  const top = m.top ?? DEFAULT_MARGIN
  const bottom = m.bottom ?? DEFAULT_MARGIN
  return { width: Math.max(0, pw - left - right), height: Math.max(0, ph - top - bottom) }
}

const SINGLE: BandType[] = ['reportHeader', 'pageHeader', 'detail', 'pageFooter', 'reportFooter']

/** Bands in the order they print, so the canvas reads like the page. */
export function orderedBands(def: ReportDefinition): Band[] {
  const groups = (def.groups ?? []).map((g) => g.name)
  const find = (type: BandType, group?: string) =>
    def.bands.find((b) => b.type === type && (group === undefined || b.group === group))
  const order: (Band | undefined)[] = [
    find('reportHeader'),
    find('pageHeader'),
    ...groups.map((g) => find('groupHeader', g)),
    find('detail'),
    ...[...groups].reverse().map((g) => find('groupFooter', g)),
    find('reportFooter'),
    find('pageFooter'),
  ]
  return order.filter((b): b is Band => b !== undefined)
}

/** Band types that can still be added (single bands once, group bands once per group). */
export function addableBands(def: ReportDefinition): { type: BandType; group?: string }[] {
  const out: { type: BandType; group?: string }[] = []
  for (const type of SINGLE) {
    if (!def.bands.some((b) => b.type === type)) out.push({ type })
  }
  for (const g of def.groups ?? []) {
    for (const type of ['groupHeader', 'groupFooter'] as const) {
      if (!def.bands.some((b) => b.type === type && b.group === g.name))
        out.push({ type, group: g.name })
    }
  }
  return out
}

const BAND_HEIGHT: Record<BandType, number> = {
  reportHeader: 20,
  pageHeader: 12,
  groupHeader: 9,
  detail: 7,
  groupFooter: 9,
  pageFooter: 10,
  reportFooter: 12,
}

/** An id the server accepts: lower case letters, digits and underscores. */
export function bandId(def: ReportDefinition, type: BandType, group?: string): string {
  const base = (group ? `${type}_${group}` : type).replace(/([A-Z])/g, '_$1').toLowerCase()
  let id = base
  for (let n = 2; def.bands.some((b) => b.id === id); n++) id = `${base}_${String(n)}`
  return id
}

export function addBand(def: ReportDefinition, type: BandType, group?: string): ReportDefinition {
  if (!addableBands(def).some((a) => a.type === type && a.group === group)) return def
  const band: Band = { id: bandId(def, type, group), type, height: BAND_HEIGHT[type], elements: [] }
  if (group) band.group = group
  return { ...def, bands: [...def.bands, band] }
}

export function removeBand(def: ReportDefinition, id: string): ReportDefinition {
  return { ...def, bands: def.bands.filter((b) => b.id !== id) }
}

export function updateBand(
  def: ReportDefinition,
  id: string,
  patch: Partial<Band>,
): ReportDefinition {
  return { ...def, bands: def.bands.map((b) => (b.id === id ? { ...b, ...patch } : b)) }
}

/** A group name the server accepts, unique among the groups. */
export function groupName(def: ReportDefinition, field: string): string {
  const base = field
    .replace(/[^a-zA-Z0-9]+/g, '_')
    .replace(/^_+|_+$/g, '')
    .toLowerCase()
  const name = /^[a-z]/.test(base) ? base.slice(0, 40) : `g_${base.slice(0, 38)}`
  let out = name
  for (let n = 2; (def.groups ?? []).some((g) => g.name === out); n++) out = `${name}_${String(n)}`
  return out
}

export function addGroup(def: ReportDefinition, field: string): ReportDefinition {
  const f = field.trim()
  if (!f) return def
  const g: Group = { name: groupName(def, f), field: f, sort: 'asc', repeatHeader: true }
  return { ...def, groups: [...(def.groups ?? []), g] }
}

/** Removes a group and its bands (and the elements in them). */
export function removeGroup(def: ReportDefinition, name: string): ReportDefinition {
  return {
    ...def,
    groups: (def.groups ?? []).filter((g) => g.name !== name),
    bands: def.bands.filter((b) => b.group !== name),
  }
}

export function updateGroup(
  def: ReportDefinition,
  name: string,
  patch: Partial<Group>,
): ReportDefinition {
  return {
    ...def,
    groups: (def.groups ?? []).map((g) => (g.name === name ? { ...g, ...patch } : g)),
  }
}

export function elementsOf(band: Band): ReportElement[] {
  return (band.elements ?? []) as unknown as ReportElement[]
}

function withElements(
  def: ReportDefinition,
  bandId: string,
  f: (els: ReportElement[]) => ReportElement[],
) {
  return {
    ...def,
    bands: def.bands.map((b) =>
      b.id === bandId ? { ...b, elements: f(elementsOf(b)) as unknown as Band['elements'] } : b,
    ),
  }
}

export const MAX_ELEMENTS = 200

export function snap(value: number, grid = GRID_MM): number {
  return Math.round(value / grid) * grid
}

/** Default size of a new element of a type. */
export function newElement(type: ElementType, field?: string): ReportElement {
  switch (type) {
    case 'text':
      return { type, x: 0, y: 0, w: 40, h: 5, text: 'Text' }
    case 'field':
      return { type, x: 0, y: 0, w: 40, h: 5, field: field ?? '' }
    case 'expression':
      return { type, x: 0, y: 0, w: 40, h: 5, expr: field ? `[${field}]` : '' }
    case 'summary':
      return {
        type,
        x: 0,
        y: 0,
        w: 30,
        h: 5,
        fn: 'sum',
        field: field ?? '',
        scope: 'group',
        bold: true,
      }
    case 'line':
      return { type, x: 0, y: 0, w: 60, h: 0 }
    case 'box':
      return { type, x: 0, y: 0, w: 40, h: 12 }
    case 'subreport':
      return { type, x: 0, y: 0, w: 100, h: 5, reportId: '' }
  }
}

export function addElement(
  def: ReportDefinition,
  bandId: string,
  el: ReportElement,
): ReportDefinition {
  const band = def.bands.find((b) => b.id === bandId)
  if (!band || elementsOf(band).length >= MAX_ELEMENTS) return def
  return withElements(def, bandId, (els) => [...els, el])
}

export function removeElement(
  def: ReportDefinition,
  bandId: string,
  index: number,
): ReportDefinition {
  return withElements(def, bandId, (els) => els.filter((_, i) => i !== index))
}

export function updateElement(
  def: ReportDefinition,
  bandId: string,
  index: number,
  patch: Partial<ReportElement>,
): ReportDefinition {
  return withElements(def, bandId, (els) =>
    els.map((e, i) => (i === index ? { ...e, ...patch } : e)),
  )
}

/**
 * Moves an element to (x, y), snapped and kept inside the band's width and
 * height, so nothing ends up where it cannot print.
 */
export function placeElement(
  def: ReportDefinition,
  bandId: string,
  index: number,
  x: number,
  y: number,
): ReportDefinition {
  const band = def.bands.find((b) => b.id === bandId)
  const el = band && elementsOf(band)[index]
  if (!band || !el) return def
  const { width } = contentSize(def)
  const nx = Math.min(Math.max(0, snap(x)), Math.max(0, width - el.w))
  const ny = Math.min(Math.max(0, snap(y)), Math.max(0, band.height - el.h))
  return updateElement(def, bandId, index, { x: nx, y: ny })
}

/** Resizes an element, snapped, with a 1 mm minimum (a line may have no height) and kept on the band. */
export function resizeElement(
  def: ReportDefinition,
  bandId: string,
  index: number,
  w: number,
  h: number,
): ReportDefinition {
  const band = def.bands.find((b) => b.id === bandId)
  const el = band && elementsOf(band)[index]
  if (!band || !el) return def
  const { width } = contentSize(def)
  const nw = Math.min(Math.max(1, snap(w)), Math.max(1, width - el.x))
  const minH = el.type === 'line' ? 0 : 1
  const nh = Math.min(Math.max(minH, snap(h)), Math.max(minH, band.height - el.y))
  return updateElement(def, bandId, index, { w: nw, h: nh })
}

/** Field names a dataset query produces, in query order, for the field list. */
export function datasetFields(def: ReportDefinition): string[] {
  const q = def.datasets[0]?.query as {
    dimensions?: { field?: string }[]
    measures?: string[]
  }
  const dims = (q.dimensions ?? []).flatMap((d) => (d.field ? [d.field] : []))
  return [...dims, ...(q.measures ?? [])]
}

/** True when a band holds anything, so removing it should ask first. */
export function bandHasElements(band: Band): boolean {
  return elementsOf(band).length > 0
}
