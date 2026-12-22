// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

/**
 * Document definition (ADR-0029, schemaVersion 1) and the pure, immutable
 * edits the editor makes to it. The shapes and limits mirror the Go
 * validator in internal/content/document.go.
 */

import type { SemanticQuery } from '@/lib/query-builder'

import type { TableSizes } from '@/components/ui/table-sizes'

import { cleanFormat, formatOf, type BlockFormat } from './block-format'
import { moveItem, type Point } from './dnd'
import { withoutFiltersOn } from './filter-query'
import {
  findKey,
  involvedQueries,
  isMergedItem,
  itemFor,
  mergedItem,
  parseItem,
  pruneKeys,
  withItems,
  MAX_MERGE_KEYS,
  type MergeKey,
} from './merge'
import type { DocumentHierarchy } from './hierarchies'
import type { PageFilter } from './page-filters'
import type { DocumentPrompt } from './prompts'
import {
  addVariable,
  findVariable,
  removeVariable,
  renameVariable,
  updateVariable,
  variableItem,
  MAX_VARIABLES,
  type Variable,
} from './variables'
import {
  MAX_RANK,
  MAX_SORTS,
  setSortDir,
  clearSort,
  type Ranking,
  type SortDir,
  type SortSpec,
} from './shape'
import {
  SLOT_IDS,
  convertAssignment,
  putField,
  removeField,
  slotsFor,
  takesData,
  type Classify,
  type FieldKind,
  type SlotId,
  readSlots,
} from './slots'

export { takesData }

export const MAX_REPORTS = 30
export const MAX_QUERIES = 20
export const MAX_BLOCKS = 300
export const MAX_SECTIONS = 10
export const MAX_FORMULA = 2000
export const MAX_NAME = 200
export const MAX_GEOMETRY = 100000
export const MIN_BLOCK_SIZE = 24
export const GRID = 8

export const TABLE_KINDS = ['vertical', 'horizontal', 'cross', 'form'] as const
export const CHART_KINDS = [
  'column',
  'line',
  'bar',
  'area',
  'combined',
  'scatter',
  'waterfall',
  'pie',
] as const
export const CELL_KINDS = ['blank', 'number', 'formula'] as const

export type BlockType = 'table' | 'chart' | 'cell'

export const KINDS: Record<BlockType, readonly string[]> = {
  table: TABLE_KINDS,
  chart: CHART_KINDS,
  cell: CELL_KINDS,
}

export interface BlockSpec {
  type: BlockType
  kind: string
}

export interface DocumentBlock {
  id: string
  type: BlockType
  kind: string
  queryId?: string
  x: number
  y: number
  w: number
  h: number
  assignment?: Record<string, unknown>
  format?: Record<string, unknown>
  formula?: string
  text?: string
  z?: number
  /** The section band the block repeats in; x and y are then relative to the band. */
  sectionId?: string
  /** Client-side row order, the first entry is the primary key. */
  sorts?: SortSpec[]
  /** Keeps the top or bottom N rows by a measure. */
  ranking?: Ranking
}

export interface DocumentSection {
  id: string
  /** The result column (of `queryId`) whose values the section repeats over. */
  dimension: string
  queryId?: string
  /** Start each value on a new page when printed. */
  break?: boolean
  sort?: SortDir
}

export interface DocumentReport {
  id: string
  name: string
  layout: 'canvas' | 'print'
  filters?: Record<string, unknown>[]
  /** Page filters of the tab (see page-filters.ts); applied to the queries of the same model. */
  pageFilters?: PageFilter[]
  sections?: DocumentSection[]
  blocks: DocumentBlock[]
  print?: Record<string, unknown>
}

export interface DocumentDefinition {
  schemaVersion: 1
  queries: {
    id: string
    name: string
    query: Record<string, unknown>
    refreshOnOpen?: boolean
  }[]
  /** Questions asked of the viewer on open and refresh (see prompts.ts). */
  prompts?: DocumentPrompt[]
  /** Merged dimensions (ADR-0029); see merge.ts. */
  mergeKeys?: MergeKey[]
  /** Drill hierarchies (ADR-0029); see hierarchies.ts. */
  hierarchies?: DocumentHierarchy[]
  controls?: {
    id: string
    label: string
    type: string
    op?: string
    default?: unknown
    mappings?: { queryId: string; field: string }[]
  }[]
  /** Named formulas that blocks use as calculated columns (see variables.ts). */
  variables?: Variable[]
  reports: DocumentReport[]
}

export const isKind = (type: BlockType, kind: string) => KINDS[type].includes(kind)

/** The first free id `<prefix><n>` that no id in `taken` uses. */
export function nextId(prefix: string, taken: Iterable<string>): string {
  const used = new Set(taken)
  let n = used.size + 1
  while (used.has(`${prefix}${String(n)}`)) n++
  return `${prefix}${String(n)}`
}

const allIds = (d: DocumentDefinition) => d.reports.map((r) => r.id)
const blockIds = (r: DocumentReport) => r.blocks.map((b) => b.id)

export function emptyDocument(): DocumentDefinition {
  return {
    schemaVersion: 1,
    queries: [],
    reports: [{ id: 'r1', name: 'Report 1', layout: 'canvas', blocks: [] }],
  }
}

export const findReport = (d: DocumentDefinition, reportId: string) =>
  d.reports.find((r) => r.id === reportId)

export const findBlock = (d: DocumentDefinition, reportId: string, blockId: string) =>
  findReport(d, reportId)?.blocks.find((b) => b.id === blockId)

function updateReport(
  d: DocumentDefinition,
  reportId: string,
  fn: (r: DocumentReport) => DocumentReport,
): DocumentDefinition {
  const report = findReport(d, reportId)
  if (!report) return d
  const next = fn(report)
  if (next === report) return d
  return { ...d, reports: d.reports.map((r) => (r.id === reportId ? next : r)) }
}

function updateBlock(
  d: DocumentDefinition,
  reportId: string,
  blockId: string,
  fn: (b: DocumentBlock) => DocumentBlock,
): DocumentDefinition {
  const block = findBlock(d, reportId, blockId)
  if (!block) return d
  const next = fn(block)
  if (next === block) return d
  return updateReport(d, reportId, (r) => ({
    ...r,
    blocks: r.blocks.map((b) => (b.id === blockId ? next : b)),
  }))
}

const clamp = (v: number, min: number, max: number) => Math.min(max, Math.max(min, v))
const geom = (v: number) => clamp(Number.isFinite(v) ? Math.round(v) : 0, 0, MAX_GEOMETRY)

/** Snaps a coordinate to the grid; a grid of 0 or less leaves it alone. */
export const snap = (v: number, grid = GRID) => (grid > 0 ? Math.round(v / grid) * grid : v)

// Reports.

export interface Result {
  definition: DocumentDefinition
  /** The id of the report or block the edit created, if any. */
  id?: string
}

export function addReport(d: DocumentDefinition, name?: string): Result {
  if (d.reports.length >= MAX_REPORTS) return { definition: d }
  const id = nextId('r', allIds(d))
  const label = (name ?? `Report ${String(d.reports.length + 1)}`).slice(0, MAX_NAME)
  return {
    definition: {
      ...d,
      reports: [...d.reports, { id, name: label, layout: 'canvas', blocks: [] }],
    },
    id,
  }
}

/** Removes a report; a document always keeps at least one. */
export function removeReport(d: DocumentDefinition, reportId: string): DocumentDefinition {
  if (d.reports.length <= 1 || !findReport(d, reportId)) return d
  return { ...d, reports: d.reports.filter((r) => r.id !== reportId) }
}

export function renameReport(
  d: DocumentDefinition,
  reportId: string,
  name: string,
): DocumentDefinition {
  const trimmed = name.trim().slice(0, MAX_NAME)
  if (!trimmed) return d
  return updateReport(d, reportId, (r) => (r.name === trimmed ? r : { ...r, name: trimmed }))
}

// Blocks.

const DEFAULT_SIZE: Record<BlockType, { w: number; h: number }> = {
  table: { w: 360, h: 220 },
  chart: { w: 320, h: 220 },
  cell: { w: 160, h: 64 },
}

/** Width of the free area that new blocks are placed into. */
const PLACE_WIDTH = 720

/** First spot (row by row) where a block of this size does not cover another block. */
function freeSpot(blocks: readonly DocumentBlock[], w: number, h: number): Point | undefined {
  const gap = GRID * 2
  const overlaps = (x: number, y: number) =>
    blocks.some((b) => x < b.x + b.w && b.x < x + w && y < b.y + b.h && b.y < y + h)
  const bottom = blocks.reduce((m, b) => Math.max(m, b.y + b.h), 0)
  for (let y = gap; y <= bottom + gap; y += gap) {
    for (let x = gap; x + w <= PLACE_WIDTH; x += gap) {
      if (!overlaps(x, y)) return { x, y }
    }
  }
  return undefined
}

const topZ = (r: DocumentReport) => r.blocks.reduce((m, b) => Math.max(m, b.z ?? 0), 0)
const bottomZ = (r: DocumentReport) => r.blocks.reduce((m, b) => Math.min(m, b.z ?? 0), 0)

/** Adds a block, cascaded so that new blocks do not hide each other, on top. */
export function addBlock(
  d: DocumentDefinition,
  reportId: string,
  spec: BlockSpec,
  at?: Point,
  sectionId?: string,
): Result {
  const report = findReport(d, reportId)
  if (!report || report.blocks.length >= MAX_BLOCKS || !isKind(spec.type, spec.kind)) {
    return { definition: d }
  }
  if (sectionId && !findSection(d, reportId, sectionId)) sectionId = undefined
  const id = nextId('b', blockIds(report))
  const step = (report.blocks.length % 10) * GRID * 2
  const size = DEFAULT_SIZE[spec.type]
  const free = at
    ? undefined
    : freeSpot(
        report.blocks.filter((b) => b.sectionId === sectionId),
        size.w,
        size.h,
      )
  const block: DocumentBlock = {
    id,
    ...spec,
    x: at ? geom(snap(at.x)) : (free?.x ?? GRID * 2 + step),
    y: at ? geom(snap(at.y)) : (free?.y ?? GRID * 2 + step),
    ...size,
    z: report.blocks.length === 0 ? 0 : topZ(report) + 1,
  }
  if (sectionId) block.sectionId = sectionId
  return {
    definition: updateReport(d, reportId, (r) => ({ ...r, blocks: [...r.blocks, block] })),
    id,
  }
}

export function removeBlock(
  d: DocumentDefinition,
  reportId: string,
  blockId: string,
): DocumentDefinition {
  if (!findBlock(d, reportId, blockId)) return d
  return updateReport(d, reportId, (r) => ({
    ...r,
    blocks: r.blocks.filter((b) => b.id !== blockId),
  }))
}

/** Inserts a copy of `block` (new id, offset one grid step, on top). */
export function pasteBlock(d: DocumentDefinition, reportId: string, block: DocumentBlock): Result {
  const report = findReport(d, reportId)
  if (!report || report.blocks.length >= MAX_BLOCKS) return { definition: d }
  const id = nextId('b', blockIds(report))
  const copy: DocumentBlock = {
    ...structuredClone(block),
    id,
    x: geom(block.x + GRID * 2),
    y: geom(block.y + GRID * 2),
    z: topZ(report) + 1,
  }
  return {
    definition: updateReport(d, reportId, (r) => ({ ...r, blocks: [...r.blocks, copy] })),
    id,
  }
}

export function duplicateBlock(d: DocumentDefinition, reportId: string, blockId: string): Result {
  const block = findBlock(d, reportId, blockId)
  return block ? pasteBlock(d, reportId, block) : { definition: d }
}

export function moveBlock(
  d: DocumentDefinition,
  reportId: string,
  blockId: string,
  x: number,
  y: number,
): DocumentDefinition {
  return updateBlock(d, reportId, blockId, (b) => {
    const nx = geom(x)
    const ny = geom(y)
    return nx === b.x && ny === b.y ? b : { ...b, x: nx, y: ny }
  })
}

export function resizeBlock(
  d: DocumentDefinition,
  reportId: string,
  blockId: string,
  w: number,
  h: number,
): DocumentDefinition {
  return updateBlock(d, reportId, blockId, (b) => {
    const nw = Math.max(MIN_BLOCK_SIZE, geom(w))
    const nh = Math.max(MIN_BLOCK_SIZE, geom(h))
    return nw === b.w && nh === b.h ? b : { ...b, w: nw, h: nh }
  })
}

export function bringToFront(
  d: DocumentDefinition,
  reportId: string,
  blockId: string,
): DocumentDefinition {
  const report = findReport(d, reportId)
  const block = findBlock(d, reportId, blockId)
  if (!report || !block) return d
  const others = report.blocks.filter((b) => b.id !== blockId)
  const top = others.reduce((m, b) => Math.max(m, b.z ?? 0), Number.NEGATIVE_INFINITY)
  if (others.length === 0 || (block.z ?? 0) > top) return d
  return updateBlock(d, reportId, blockId, (b) => ({ ...b, z: top + 1 }))
}

export function sendToBack(
  d: DocumentDefinition,
  reportId: string,
  blockId: string,
): DocumentDefinition {
  const report = findReport(d, reportId)
  const block = findBlock(d, reportId, blockId)
  if (!report || !block) return d
  const others = report.blocks.filter((b) => b.id !== blockId)
  const bottom = others.reduce((m, b) => Math.min(m, b.z ?? 0), Number.POSITIVE_INFINITY)
  if (others.length === 0 || (block.z ?? 0) < bottom) return d
  return updateBlock(d, reportId, blockId, (b) => ({ ...b, z: bottom - 1 }))
}

export { bottomZ, topZ }

/**
 * Changes what a block is, keeping its place and size and its data: objects
 * move to the slots that mean the same (rows and category, columns and
 * series, values). A formula is kept only on cells.
 */
export function turnInto(
  d: DocumentDefinition,
  reportId: string,
  blockId: string,
  spec: BlockSpec,
  classify?: Classify,
): DocumentDefinition {
  if (!isKind(spec.type, spec.kind)) return d
  return updateBlock(d, reportId, blockId, (b) => {
    if (b.type === spec.type && b.kind === spec.kind) return b
    const next: DocumentBlock = { ...convertAssignment(b, spec, classify), ...spec }
    if (b.type !== spec.type) delete next.format
    if (spec.type !== 'cell') {
      delete next.formula
      delete next.text
    } else if (spec.kind !== 'formula') {
      delete next.formula
    }
    return next
  })
}

/**
 * Replaces the block's format (ADR-0029); `undefined` or an empty format
 * clears it. Unknown keys are dropped and the server's limits applied.
 */
export function setBlockFormat(
  d: DocumentDefinition,
  reportId: string,
  blockId: string,
  format: BlockFormat | undefined,
): DocumentDefinition {
  return updateBlock(d, reportId, blockId, (b) => {
    const next = cleanFormat(format)
    if (JSON.stringify(next) === JSON.stringify(b.format)) return b
    const rest = omit(b, ['format'])
    return next ? { ...rest, format: next } : rest
  })
}

/** Keeps the column widths and row heights of a table block, beside its other formatting. */
export function setTableSizes(
  d: DocumentDefinition,
  reportId: string,
  blockId: string,
  sizes: TableSizes,
): DocumentDefinition {
  const format = formatOf(findBlock(d, reportId, blockId))
  const columnStyle = { ...format.columnStyle }
  for (const [key, width] of Object.entries(sizes.widths)) {
    columnStyle[key] = { ...columnStyle[key], width }
  }
  return setBlockFormat(d, reportId, blockId, {
    ...format,
    columnStyle,
    rowHeight: sizes.rowHeight,
    headerHeight: sizes.headerHeight,
  })
}

/** Sets the formula of a cell block (at most 2000 characters). */
export function setFormula(
  d: DocumentDefinition,
  reportId: string,
  blockId: string,
  formula: string,
): DocumentDefinition {
  return updateBlock(d, reportId, blockId, (b) => {
    if (b.type !== 'cell') return b
    const value = formula.slice(0, MAX_FORMULA)
    if (value === (b.formula ?? '')) return b
    // A cell that holds a formula is a formula cell.
    const kind = value.startsWith('=') ? 'formula' : b.kind
    return { ...b, kind, formula: value }
  })
}

export function setText(
  d: DocumentDefinition,
  reportId: string,
  blockId: string,
  text: string,
): DocumentDefinition {
  return updateBlock(d, reportId, blockId, (b) => (b.text === text ? b : { ...b, text }))
}

// Sections.

export const findSection = (d: DocumentDefinition, reportId: string, sectionId: string) =>
  findReport(d, reportId)?.sections?.find((x) => x.id === sectionId)

function updateSection(
  d: DocumentDefinition,
  reportId: string,
  sectionId: string,
  fn: (s: DocumentSection) => DocumentSection,
): DocumentDefinition {
  if (!findSection(d, reportId, sectionId)) return d
  return updateReport(d, reportId, (r) => ({
    ...r,
    sections: (r.sections ?? []).map((s) => (s.id === sectionId ? fn(s) : s)),
  }))
}

/** Adds a section over a dimension (a result column of a query). */
export function addSection(
  d: DocumentDefinition,
  reportId: string,
  dimension: string,
  queryId?: string,
): Result {
  const report = findReport(d, reportId)
  const dim = dimension.trim().slice(0, MAX_NAME)
  if (!report || !dim || (report.sections?.length ?? 0) >= MAX_SECTIONS) return { definition: d }
  const id = nextId(
    's',
    (report.sections ?? []).map((s) => s.id),
  )
  const section: DocumentSection = { id, dimension: dim }
  if (!isMergedItem(dim) && queryId && findQuery(d, queryId)) section.queryId = queryId
  return {
    definition: updateReport(d, reportId, (r) => ({
      ...r,
      sections: [...(r.sections ?? []), section],
    })),
    id,
  }
}

/**
 * Splits the report by a dimension: adds a section and, when it is the first,
 * repeats what the page already shows in it. Text above the first table or
 * chart is a title and stays once at the top; `repeats` keeps other blocks
 * (say, of a query without the dimension) out as well.
 */
export function splitReport(
  d: DocumentDefinition,
  reportId: string,
  dimension: string,
  queryId?: string,
  repeats: (b: DocumentBlock) => boolean = () => true,
): Result {
  const first = (findReport(d, reportId)?.sections?.length ?? 0) === 0
  const added = addSection(d, reportId, dimension, queryId)
  const { id } = added
  if (!id || !first) return added
  const blocks = findReport(d, reportId)?.blocks ?? []
  const isText = (b: DocumentBlock) => b.type === 'cell' && b.kind === 'text'
  const dataTop = Math.min(...blocks.filter((b) => !isText(b)).map((b) => b.y))
  const moved = blocks.filter((b) => (isText(b) ? b.y >= dataTop : repeats(b)))
  const shift = Math.min(...moved.map((b) => b.y)) - GRID * 2
  const ids = new Set(moved.map((b) => b.id))
  return {
    id,
    definition: updateReport(added.definition, reportId, (r) => ({
      ...r,
      blocks: r.blocks.map((b) =>
        ids.has(b.id) ? { ...b, sectionId: id, y: geom(b.y - shift) } : b,
      ),
    })),
  }
}

/** Removes a section; its blocks go back to the page, below the free blocks, arranged as they were. */
export function removeSection(
  d: DocumentDefinition,
  reportId: string,
  sectionId: string,
): DocumentDefinition {
  const report = findReport(d, reportId)
  if (!report) return d
  const inside = report.blocks.filter((b) => b.sectionId === sectionId)
  const top = Math.min(...inside.map((b) => b.y))
  const start = report.blocks.some((b) => !b.sectionId) ? snap(freeBottom(report) + GRID) : GRID * 2
  const next = updateReport(d, reportId, (r) => ({
    ...r,
    blocks: r.blocks.map((b) =>
      b.sectionId === sectionId ? { ...omit(b, ['sectionId']), y: geom(b.y - top + start) } : b,
    ),
  }))
  return updateReport(next, reportId, (r) => {
    const { pageFilters, ...rest } = r
    // A page filter scoped to the section goes with it: the server refuses a scope naming no section.
    const kept = (pageFilters ?? []).filter(
      (f) => typeof f.scope !== 'object' || f.scope.sectionId !== sectionId,
    )
    return {
      ...rest,
      sections: (r.sections ?? []).filter((s) => s.id !== sectionId),
      ...(kept.length > 0 ? { pageFilters: kept } : {}),
    }
  })
}

export function toggleSectionBreak(
  d: DocumentDefinition,
  reportId: string,
  sectionId: string,
): DocumentDefinition {
  return updateSection(d, reportId, sectionId, (s) => ({ ...s, break: !s.break }))
}

/** Points a section at another dimension of a query. */
export function setSectionDimension(
  d: DocumentDefinition,
  reportId: string,
  sectionId: string,
  dimension: string,
  queryId?: string,
): DocumentDefinition {
  const dim = dimension.trim().slice(0, MAX_NAME)
  if (!dim) return d
  return updateSection(d, reportId, sectionId, (s) => {
    const next: DocumentSection = { ...s, dimension: dim }
    if (isMergedItem(dim)) delete next.queryId
    else if (queryId && findQuery(d, queryId)) next.queryId = queryId
    return next
  })
}

export function setSectionSort(
  d: DocumentDefinition,
  reportId: string,
  sectionId: string,
  sort: SortDir | undefined,
): DocumentDefinition {
  return updateSection(d, reportId, sectionId, (s) => {
    if (s.sort === sort) return s
    const rest = omit(s, ['sort'])
    return sort ? { ...rest, sort } : rest
  })
}

// Page layout: free blocks on top, then one band per section.

export const SECTION_HEADER = 44
export const MIN_HEADER = 48
const BAND_PAD = 16
const MIN_BAND_CONTENT = 96

export interface BandLayout {
  id: string
  top: number
  height: number
}
export interface PageLayout {
  headerHeight: number
  bands: BandLayout[]
}

const freeBlocks = (r: DocumentReport) => r.blocks.filter((b) => !b.sectionId)

/** The bottom edge of the blocks that sit on the page itself, outside any section. */
export const freeBottom = (r: DocumentReport, except?: string) =>
  freeBlocks(r)
    .filter((b) => b.id !== except)
    .reduce((m, b) => Math.max(m, b.y + b.h), 0)

/** The height of what a section repeats: its blocks and some room below them. */
export const bandContent = (r: DocumentReport, sectionId: string) =>
  r.blocks
    .filter((b) => b.sectionId === sectionId)
    .reduce((m, b) => Math.max(m, b.y + b.h + BAND_PAD), MIN_BAND_CONTENT)

/**
 * Where the section bands sit: below the free blocks. A split page without free
 * blocks has no header. `headerHeight` can be frozen while a block is dragged so
 * the bands do not move under the pointer.
 */
export function pageLayout(
  r: DocumentReport,
  opts: { headerHeight?: number; repeats?: Record<string, number> } = {},
): PageLayout {
  const empty = (r.sections?.length ?? 0) > 0 && freeBlocks(r).length === 0
  const headerHeight =
    opts.headerHeight ?? (empty ? 0 : Math.max(MIN_HEADER, freeBottom(r) + BAND_PAD))
  let top = headerHeight
  const bands = (r.sections ?? []).map((s) => {
    const band = {
      id: s.id,
      top,
      height: (SECTION_HEADER + bandContent(r, s.id)) * Math.max(1, opts.repeats?.[s.id] ?? 1),
    }
    top += band.height
    return band
  })
  return { headerHeight, bands }
}

/**
 * Moves a block into a section band, or out to the page. Coordinates are
 * converted so the block keeps its place on screen where that is possible;
 * leaving a band puts the block below the free blocks.
 */
export function moveToSection(
  d: DocumentDefinition,
  reportId: string,
  blockId: string,
  sectionId: string | undefined,
  layout?: PageLayout,
): DocumentDefinition {
  const report = findReport(d, reportId)
  const block = findBlock(d, reportId, blockId)
  if (!report || !block || (block.sectionId ?? undefined) === sectionId) return d
  if (sectionId && !findSection(d, reportId, sectionId)) return d
  const lay = layout ?? pageLayout(report)
  return updateBlock(d, reportId, blockId, (b) => {
    const rest = omit(b, ['sectionId'])
    if (!sectionId) {
      const y = report.blocks.some((x) => !x.sectionId && x.id !== blockId)
        ? snap(freeBottom(report, blockId) + GRID)
        : GRID * 2
      return { ...rest, y: geom(y) }
    }
    const top = lay.bands.find((x) => x.id === sectionId)?.top ?? 0
    const abs = b.sectionId
      ? (lay.bands.find((x) => x.id === b.sectionId)?.top ?? 0) + SECTION_HEADER + b.y
      : b.y
    return { ...rest, sectionId, y: geom(snap(Math.max(0, abs - top - SECTION_HEADER))) }
  })
}

/**
 * After a free block was dragged over a band, puts it into that band. The
 * layout is the one from before the drag (so the bands did not move).
 */
export function settleBlock(
  d: DocumentDefinition,
  reportId: string,
  blockId: string,
  layout: PageLayout,
): DocumentDefinition {
  const b = findBlock(d, reportId, blockId)
  if (!b || b.sectionId) return d
  const cy = b.y + b.h / 2
  const band = layout.bands.find((x) => cy >= x.top && cy < x.top + x.height)
  return band ? moveToSection(d, reportId, blockId, band.id, layout) : d
}

// Sorting and ranking.

/** Sets the direction of a field's sort (a new field is added last); `undefined` clears it. */
export function setBlockSort(
  d: DocumentDefinition,
  reportId: string,
  blockId: string,
  field: string,
  dir: SortDir | undefined,
): DocumentDefinition {
  return updateBlock(d, reportId, blockId, (b) => {
    const sorts = dir ? setSortDir(b.sorts, field, dir) : clearSort(b.sorts, field)
    const rest = omit(b, ['sorts'])
    return sorts.length > 0 ? { ...rest, sorts: sorts.slice(0, MAX_SORTS) } : rest
  })
}

/** Replaces the block's sorts (their order is the key order). */
export function setBlockSorts(
  d: DocumentDefinition,
  reportId: string,
  blockId: string,
  sorts: readonly SortSpec[],
): DocumentDefinition {
  return updateBlock(d, reportId, blockId, (b) => {
    const rest = omit(b, ['sorts'])
    return sorts.length > 0 ? { ...rest, sorts: sorts.slice(0, MAX_SORTS) } : rest
  })
}

/** Keeps the top or bottom N rows by a measure; `undefined` clears the ranking. */
export function setBlockRanking(
  d: DocumentDefinition,
  reportId: string,
  blockId: string,
  ranking: Ranking | undefined,
): DocumentDefinition {
  return updateBlock(d, reportId, blockId, (b) => {
    const rest = omit(b, ['ranking'])
    if (!ranking?.measure) return rest
    const n = Math.min(MAX_RANK, Math.max(1, Math.floor(ranking.n) || 1))
    const extra = {
      ...(ranking.by === 'rows' ? { by: ranking.by } : {}),
      ...(ranking.order === 'atLeast' ? { min: ranking.min ?? 0 } : {}),
      ...(ranking.others ? { others: true } : {}),
    }
    return { ...rest, ranking: { measure: ranking.measure, n, order: ranking.order, ...extra } }
  })
}

// Structure tree.

/** Blocks from the back of the page to the front: what the structure panel lists. */
export const stackOrder = (r: DocumentReport): DocumentBlock[] =>
  [...r.blocks].sort((a, b) => (a.z ?? 0) - (b.z ?? 0) || a.y - b.y || a.x - b.x)

/** Moves a block in the stack to an insertion index of the stack order and renumbers z to match. */
export function moveInStack(
  d: DocumentDefinition,
  reportId: string,
  blockId: string,
  toIndex: number,
): DocumentDefinition {
  const report = findReport(d, reportId)
  if (!report) return d
  const order = stackOrder(report)
  const from = order.findIndex((b) => b.id === blockId)
  if (from < 0) return d
  const ids = moveItem(
    order.map((b) => b.id),
    from,
    toIndex,
  )
  if (ids.every((id, i) => id === order[i]?.id)) return d
  return updateReport(d, reportId, (r) => ({
    ...r,
    blocks: r.blocks.map((b) => ({ ...b, z: ids.indexOf(b.id) })),
  }))
}

export type TreeNode =
  | { kind: 'report'; id: string; label: string; children: TreeNode[] }
  | { kind: 'section'; id: string; label: string; children: TreeNode[] }
  | {
      kind: 'block'
      id: string
      label: string
      block: DocumentBlock
      /** Position in the stack order of the whole report (back to front). */
      stackIndex: number
      children: TreeNode[]
    }

/** Reports > sections > blocks, as the structure panel shows it; free blocks follow the sections. */
export function documentTree(d: DocumentDefinition, reportId: string): TreeNode | undefined {
  const report = findReport(d, reportId)
  if (!report) return undefined
  const blocks: TreeNode[] = stackOrder(report).map((b, stackIndex) => ({
    kind: 'block',
    id: b.id,
    label: b.id,
    block: b,
    stackIndex,
    children: [],
  }))
  const inSection = (id: string | undefined) =>
    blocks.filter((n) => n.kind === 'block' && n.block.sectionId === id)
  const sections: TreeNode[] = (report.sections ?? []).map((s) => ({
    kind: 'section',
    id: s.id,
    label: s.dimension,
    children: inSection(s.id),
  }))
  const known = new Set((report.sections ?? []).map((s) => s.id))
  const free = blocks.filter(
    (n) => n.kind === 'block' && !(n.block.sectionId && known.has(n.block.sectionId)),
  )
  return { kind: 'report', id: report.id, label: report.name, children: [...sections, ...free] }
}

// Queries.

/**
 * A stored query: a semantic (builder) query or SQL on a data source. The
 * definition keeps it as an opaque object (ADR-0029); this is its typed shape.
 */
export type DocQuery =
  | ({ kind: 'semantic' } & SemanticQuery)
  | { kind: 'sql'; dataSourceId: string; sql: string; variables?: SqlVariable[] }
  | CombineQuery

/** The set operations of a combined query (ADR-0029, "Combined queries"). */
export const COMBINE_OPS = ['union', 'union_all', 'intersect', 'except'] as const
export type CombineOp = (typeof COMBINE_OPS)[number]

/**
 * A combined query: two other semantic queries of the document, combined in
 * the server with a set operation, each operand run as the viewer.
 */
export interface CombineQuery {
  kind: 'combine'
  op: CombineOp
  left: string
  right: string
}

/**
 * A `{{name}}` variable of a stored statement. The viewer only answers the
 * prompt it is bound to; the server binds the value as a parameter and uses
 * the default when there is no answer.
 */
export interface SqlVariable {
  name: string
  type: 'text' | 'number' | 'date' | 'boolean'
  default?: string | number | boolean
  /** The id of the document prompt whose answer is the value. */
  prompt?: string
}

export type StoredQuery = DocumentDefinition['queries'][number]

/** A copy of `o` without the given keys. */
function omit<T extends object, K extends keyof T>(o: T, keys: readonly K[]): Omit<T, K> {
  const drop = new Set<PropertyKey>(keys)
  return Object.fromEntries(Object.entries(o).filter(([k]) => !drop.has(k))) as Omit<T, K>
}

export const emptySemantic = (): DocQuery => ({ kind: 'semantic', measures: [], dimensions: [] })
export const emptySql = (dataSourceId = ''): DocQuery => ({ kind: 'sql', dataSourceId, sql: '' })

/** Types an opaque stored query, or undefined when it is neither shape. */
export function parseQuery(raw: Record<string, unknown>): DocQuery | undefined {
  if (raw.kind === 'sql') {
    return {
      kind: 'sql',
      dataSourceId: typeof raw.dataSourceId === 'string' ? raw.dataSourceId : '',
      sql: typeof raw.sql === 'string' ? raw.sql : '',
      ...(Array.isArray(raw.variables) && raw.variables.length > 0
        ? { variables: raw.variables as SqlVariable[] }
        : {}),
    }
  }
  if (raw.kind === 'combine') {
    return {
      kind: 'combine',
      op: COMBINE_OPS.find((o) => o === raw.op) ?? 'union',
      left: typeof raw.left === 'string' ? raw.left : '',
      right: typeof raw.right === 'string' ? raw.right : '',
    }
  }
  // Documents written before the discriminator existed hold a bare semantic query.
  if (raw.kind === 'semantic' || raw.kind === undefined) return { ...raw, kind: 'semantic' }
  return undefined
}

/** Whether a query has what it needs to run. */
export function isRunnable(q: DocQuery): boolean {
  if (q.kind === 'sql') return q.dataSourceId !== '' && q.sql.trim() !== ''
  if (q.kind === 'combine') return q.left !== '' && q.right !== ''
  return (q.measures?.length ?? 0) > 0 || (q.dimensions?.length ?? 0) > 0
}

/** The query as the semantic API takes it (without the discriminator). */
export function semanticBody(q: Extract<DocQuery, { kind: 'semantic' }>): SemanticQuery {
  return omit(q, ['kind'])
}

export const findQuery = (d: DocumentDefinition, queryId: string) =>
  d.queries.find((q) => q.id === queryId)

function updateQuery(
  d: DocumentDefinition,
  queryId: string,
  fn: (q: StoredQuery) => StoredQuery,
): DocumentDefinition {
  const q = findQuery(d, queryId)
  if (!q) return d
  const next = fn(q)
  if (next === q) return d
  return { ...d, queries: d.queries.map((x) => (x.id === queryId ? next : x)) }
}

export function addQuery(d: DocumentDefinition, name?: string, query?: DocQuery): Result {
  if (d.queries.length >= MAX_QUERIES) return { definition: d }
  const id = nextId(
    'q',
    d.queries.map((q) => q.id),
  )
  const label = (name ?? `Query ${String(d.queries.length + 1)}`).slice(0, MAX_NAME)
  const stored: StoredQuery = { id, name: label, query: { ...(query ?? emptySemantic()) } }
  return { definition: { ...d, queries: [...d.queries, stored] }, id }
}

export function renameQuery(d: DocumentDefinition, queryId: string, name: string) {
  const trimmed = name.trim().slice(0, MAX_NAME)
  if (!trimmed) return d
  return updateQuery(d, queryId, (q) => (q.name === trimmed ? q : { ...q, name: trimmed }))
}

export function setQuery(d: DocumentDefinition, queryId: string, query: DocQuery) {
  return pruneMerged(updateQuery(d, queryId, (q) => ({ ...q, query: { ...query } })))
}

/**
 * Makes a column-backed measure of a query a dimension, or the other way
 * round. Blocks keep the object where its new role has a place; a slot that
 * only takes the old role gives it up.
 */
export function switchObjectRole(
  d: DocumentDefinition,
  queryId: string,
  field: string,
  classify: Classify,
): DocumentDefinition {
  const stored = findQuery(d, queryId)
  const query = stored?.query as DocQuery | undefined
  if (query?.kind !== 'semantic') return d
  const dimensions = query.dimensions ?? []
  const measures = query.measures ?? []
  const toDimension = measures.includes(field)
  if (!toDimension && !dimensions.some((x) => x.field === field)) return d
  const next = toDimension
    ? {
        ...query,
        measures: measures.filter((m) => m !== field),
        dimensions: [...dimensions, { field }],
      }
    : {
        ...query,
        measures: [...measures, field],
        dimensions: dimensions.filter((x) => x.field !== field),
      }
  // Measures group their rows already; the server refuses distinct with them.
  if (next.measures.length > 0) delete next.distinct
  const kind = toDimension ? 'dimension' : 'measure'
  const kindOf: Classify = (q, f) => (q === queryId && f === field ? kind : classify(q, f))
  const place = (b: DocumentBlock): DocumentBlock => {
    if (b.queryId !== queryId) return b
    const slots = readSlots(b, classify)
    const defs = slotsFor(b)
    const at = defs.find((def) => slots[def.id]?.includes(field))
    if (!at || at.accepts === 'any' || at.accepts === kind) return b
    const without = removeField(b, field, classify)
    const room = defs.find(
      (def) =>
        (def.accepts === 'any' || def.accepts === kind) &&
        (readSlots(without, kindOf)[def.id]?.length ?? 0) < def.max,
    )
    return room ? putField(without, queryId, field, { slot: room.id, classify: kindOf }) : without
  }
  const changed = setQuery(d, queryId, next)
  return {
    ...changed,
    reports: changed.reports.map((r) => ({
      ...r,
      blocks: r.blocks.map(place),
      // Only a dimension can repeat a section.
      ...(r.sections && !toDimension
        ? { sections: r.sections.filter((s) => !(s.queryId === queryId && s.dimension === field)) }
        : {}),
    })),
  }
}

export function setRefreshOnOpen(d: DocumentDefinition, queryId: string, on: boolean) {
  return updateQuery(d, queryId, (q) =>
    Boolean(q.refreshOnOpen) === on ? q : { ...q, refreshOnOpen: on },
  )
}

export function duplicateQuery(d: DocumentDefinition, queryId: string): Result {
  const q = findQuery(d, queryId)
  if (!q || d.queries.length >= MAX_QUERIES) return { definition: d }
  const id = nextId(
    'q',
    d.queries.map((x) => x.id),
  )
  const copy: StoredQuery = {
    ...structuredClone(q),
    id,
    name: `${q.name} (copy)`.slice(0, MAX_NAME),
  }
  const at = d.queries.findIndex((x) => x.id === queryId)
  const queries = [...d.queries.slice(0, at + 1), copy, ...d.queries.slice(at + 1)]
  return { definition: { ...d, queries }, id }
}

/**
 * Removes a query. Blocks, merge keys and controls that referred to it lose
 * the reference, so the definition stays valid.
 */
export function removeQuery(d: DocumentDefinition, queryId: string): DocumentDefinition {
  if (!findQuery(d, queryId)) return d
  // A combined query cannot outlive an operand: it goes with it (and what used it).
  const users = d.queries.filter((q) => {
    const c = parseQuery(q.query)
    return c?.kind === 'combine' && (c.left === queryId || c.right === queryId)
  })
  return users.reduce((acc, q) => removeQuery(acc, q.id), removeOne(d, queryId))
}

function removeOne(d: DocumentDefinition, queryId: string): DocumentDefinition {
  return pruneMerged({
    ...d,
    // A filter on this query's result goes with it, so no filter points at a missing query.
    queries: d.queries
      .filter((q) => q.id !== queryId)
      .map((q) => {
        const query = withoutFiltersOn(q.query, queryId)
        return query === q.query ? q : { ...q, query }
      }),
    controls: d.controls?.map((c) => ({
      ...c,
      mappings: c.mappings?.filter((m) => m.queryId !== queryId),
    })),
    // A list of values read from this query is lost with it.
    ...(d.prompts
      ? {
          prompts: d.prompts.map((p) =>
            p.values?.kind === 'query' && p.values.queryId === queryId ? omit(p, ['values']) : p,
          ),
        }
      : {}),
    reports: d.reports.map((r) => ({
      ...r,
      // A page filter's list of values read from this query is lost with it.
      ...(r.pageFilters
        ? {
            pageFilters: r.pageFilters.map((f) =>
              f.valuesQueryId === queryId ? omit(f, ['valuesQueryId']) : f,
            ),
          }
        : {}),
      sections: r.sections?.map((s) => (s.queryId === queryId ? omit(s, ['queryId']) : s)),
      blocks: r.blocks.map((b) => {
        if (b.queryId !== queryId) return b
        return omit(b, ['queryId', 'assignment'])
      }),
    })),
  })
}

/**
 * Keeps merged dimensions valid after queries changed or went away: invalid
 * ones are dropped, and so is everything that used a dropped one (items of
 * blocks, sections) or a removed query (items of its columns).
 */
export function pruneMerged(d: DocumentDefinition): DocumentDefinition {
  const had = d.mergeKeys ?? []
  const keys = pruneKeys(had, d.queries)
  let next: DocumentDefinition = d
  if (had.length > 0 && keys.length !== had.length) next = { ...d, mergeKeys: keys }
  else if (had.length > 0 && JSON.stringify(keys) !== JSON.stringify(had))
    next = { ...d, mergeKeys: keys }
  const names = new Set(keys.map((k) => k.name))
  const queries = new Set(next.queries.map((q) => q.id))
  const live = (item: string) => {
    const ref = parseItem(item, undefined)
    return ref.kind === 'merged'
      ? names.has(ref.name)
      : item.startsWith('q:')
        ? queries.has(ref.queryId ?? '')
        : true
  }
  for (const r of next.reports) {
    for (const s of r.sections ?? []) {
      const ref = parseItem(s.dimension, undefined)
      if (ref.kind === 'merged' && !names.has(ref.name)) next = removeSection(next, r.id, s.id)
    }
  }
  return {
    ...next,
    reports: next.reports.map((r) => {
      const blocks = r.blocks.map((b) => {
        const slots = b.assignment
        if (!slots) return b
        const out: Record<string, unknown> = {}
        let hit = false
        for (const [k, v] of Object.entries(slots)) {
          if (Array.isArray(v) && v.some((x) => typeof x === 'string' && !live(x))) {
            out[k] = v.filter((x) => typeof x !== 'string' || live(x))
            hit = true
          } else out[k] = v
        }
        return hit ? writeSlotsClean(b, out) : b
      })
      return blocks.some((b, i) => b !== r.blocks[i]) ? { ...r, blocks } : r
    }),
  }
}

/** The block with an edited assignment; empty slots go, and with no data left, the query reference too. */
function writeSlotsClean(b: DocumentBlock, assignment: Record<string, unknown>): DocumentBlock {
  const kept = Object.fromEntries(
    Object.entries(assignment).filter(([, v]) => !Array.isArray(v) || v.length > 0),
  )
  const next: DocumentBlock = { ...b }
  delete next.assignment
  if (Object.keys(kept).length > 0) next.assignment = kept
  else delete next.queryId
  return next
}

// Data assignment.

/** The fields (result column names) assigned to a block, in slot order. */
export function assignedFields(
  b: Pick<DocumentBlock, 'assignment'> & Partial<BlockSpec>,
): string[] {
  const ids: readonly SlotId[] =
    b.type && b.kind ? slotsFor({ type: b.type, kind: b.kind }).map((s) => s.id) : SLOT_IDS
  const list = (id: string) => {
    const v = b.assignment?.[id]
    return Array.isArray(v) ? v.filter((x): x is string => typeof x === 'string') : []
  }
  // `fields` is also read on blocks whose kind has other slots: older documents hold it.
  return [...new Set([...ids, 'fields'].flatMap(list))]
}

/**
 * Adds an object of a query to a block, in its default slot (or `slot` at an
 * insertion `index`). A block takes data from one query: assigning from
 * another query starts the assignment over.
 */
export function assignField(
  d: DocumentDefinition,
  reportId: string,
  blockId: string,
  queryId: string,
  field: string,
  opts?: { slot?: SlotId; index?: number; classify?: Classify },
): DocumentDefinition {
  if (!findQuery(d, queryId)) return d
  return updateBlock(d, reportId, blockId, (b) => putField(b, queryId, field, opts))
}

export function unassignField(
  d: DocumentDefinition,
  reportId: string,
  blockId: string,
  field: string,
  classify?: Classify,
): DocumentDefinition {
  return updateBlock(d, reportId, blockId, (b) => removeField(b, field, classify))
}

export interface ObjectInfo {
  name: string
  kind: FieldKind
}

/**
 * Gives a new block sensible data from a query's objects: the first
 * dimension for rows or category and the first measure for values (a cross
 * table also takes the second dimension for columns, a form takes several).
 */
export function autoAssign(
  d: DocumentDefinition,
  reportId: string,
  blockId: string,
  queryId: string,
  objects: readonly ObjectInfo[],
): DocumentDefinition {
  const block = findBlock(d, reportId, blockId)
  if (!block) return d
  const classify: Classify = (_q, f) => objects.find((o) => o.name === f)?.kind
  const dims = objects.filter((o) => o.kind === 'dimension').map((o) => o.name)
  const measures = objects.filter((o) => o.kind === 'measure').map((o) => o.name)
  let pick: (string | undefined)[]
  if (block.type === 'cell') pick = [measures[0]]
  else if (block.type === 'table' && block.kind === 'form') {
    pick = [...dims.slice(0, 4), ...measures.slice(0, 4)]
  } else if (block.type === 'table' && block.kind === 'cross') {
    const named = [
      [dims[0], 'rows'],
      [dims[1], 'columns'],
      [measures[0], 'values'],
    ] as const
    return named.reduce<DocumentDefinition>(
      (acc, [f, slot]) =>
        f ? assignField(acc, reportId, blockId, queryId, f, { slot, classify }) : acc,
      d,
    )
  } else if (block.kind === 'scatter') pick = [dims[0], measures[0], measures[1]]
  else pick = [dims[0], measures[0]]
  return pick.reduce<DocumentDefinition>(
    (acc, f) => (f ? assignField(acc, reportId, blockId, queryId, f, { classify }) : acc),
    d,
  )
}

// Merged dimensions.

/** The first free name `<base>`, `<base> 2`, ... among the merged dimensions. */
function freeKeyName(d: DocumentDefinition, base: string): string {
  const taken = new Set((d.mergeKeys ?? []).map((k) => k.name.toLowerCase()))
  const root = base.trim().slice(0, MAX_NAME - 4) || 'Merged'
  let name = root
  for (let n = 2; taken.has(name.toLowerCase()); n++) name = `${root} ${String(n)}`
  return name
}

/**
 * Adds a merged dimension over fields of two or more queries (at most one per
 * query). Returns the definition unchanged when that is not possible.
 */
export function addMergeKey(
  d: DocumentDefinition,
  name: string,
  fields: readonly { queryId: string; field: string }[],
): Result {
  const unique = fields.filter(
    (f, i) =>
      findQuery(d, f.queryId) &&
      f.field !== '' &&
      fields.findIndex((x) => x.queryId === f.queryId) === i,
  )
  if (unique.length < 2 || (d.mergeKeys?.length ?? 0) >= MAX_MERGE_KEYS) return { definition: d }
  const final = freeKeyName(d, name)
  return {
    definition: { ...d, mergeKeys: [...(d.mergeKeys ?? []), { name: final, fields: unique }] },
    id: final,
  }
}

/** Removes a merged dimension and what used it (items of blocks, sections). */
export function removeMergeKey(d: DocumentDefinition, name: string): DocumentDefinition {
  if (!findKey(d.mergeKeys, name)) return d
  return pruneMerged({ ...d, mergeKeys: (d.mergeKeys ?? []).filter((k) => k.name !== name) })
}

/** Renames a merged dimension everywhere it is used. */
export function renameMergeKey(
  d: DocumentDefinition,
  name: string,
  to: string,
): DocumentDefinition {
  const next = to.trim().slice(0, MAX_NAME)
  if (!next || next === name || !findKey(d.mergeKeys, name)) return d
  if ((d.mergeKeys ?? []).some((k) => k.name.toLowerCase() === next.toLowerCase())) return d
  const from = mergedItem(name)
  const rename = (v: unknown) => (v === from ? mergedItem(next) : v)
  return {
    ...d,
    mergeKeys: (d.mergeKeys ?? []).map((k) => (k.name === name ? { ...k, name: next } : k)),
    reports: d.reports
      .map((r) => ({
        ...r,
        sections: r.sections?.map((s) =>
          s.dimension === from ? { ...s, dimension: mergedItem(next) } : s,
        ),
        blocks: r.blocks.map((b) => {
          if (!b.assignment) return b
          const entries = Object.entries(b.assignment).map(
            ([k, v]) => [k, Array.isArray(v) ? v.map(rename) : v] as const,
          )
          return { ...b, assignment: Object.fromEntries(entries) }
        }),
        // Sorts and rankings name the item too.
      }))
      .map((r) => ({
        ...r,
        blocks: r.blocks.map((b) => ({
          ...b,
          ...(b.sorts
            ? {
                sorts: b.sorts.map((s) => ({
                  ...s,
                  field: s.field === from ? mergedItem(next) : s.field,
                })),
              }
            : {}),
          ...(b.ranking?.measure === from
            ? { ranking: { ...b.ranking, measure: mergedItem(next) } }
            : {}),
        })),
      })),
  }
}

/** What a drag or tap puts in a block: a column of a query or a merged dimension. */
export type ObjectRef =
  | { queryId: string; field: string }
  | { merged: string }
  /** A document variable, as a calculated column. */
  | { variable: string }

/** Why an object was not put in a block: the block would need a merged dimension that covers this query. */
export interface Refusal {
  reason: 'needsMerge'
  /** The query the object belongs to (the query to merge with). */
  queryId: string
}

/** The queries a block takes data from, the primary one first. */
export const blockQueries = (d: DocumentDefinition, b: DocumentBlock) =>
  involvedQueries(assignedFields(b), b.queryId, d.mergeKeys)

/**
 * Puts an object in a block (like `assignField`), across queries. A block takes
 * objects of a second query only when it has a merged dimension that joins them,
 * in a slot; otherwise nothing changes and the refusal says which query is missing.
 */
export function assignObject(
  d: DocumentDefinition,
  reportId: string,
  blockId: string,
  ref: ObjectRef,
  opts: { slot?: SlotId; index?: number; classify?: Classify; queryId?: string } = {},
): { definition: DocumentDefinition; refused?: Refusal } {
  const block = findBlock(d, reportId, blockId)
  if (!block) return { definition: d }
  if ('variable' in ref) {
    if (!findVariable(d.variables, ref.variable)) return { definition: d }
    // A calculated column reads the block's own query; a block without one takes the given or first.
    const base =
      block.queryId ??
      (opts.queryId && findQuery(d, opts.queryId) ? opts.queryId : d.queries[0]?.id)
    if (!base) return { definition: d }
    const classify = opts.classify ? withItems(opts.classify) : undefined
    return {
      definition: updateBlock(d, reportId, blockId, (b) =>
        putField(b, base, variableItem(ref.variable), { ...opts, classify }),
      ),
    }
  }
  const classify = opts.classify ? withItems(opts.classify) : undefined
  const o = { ...opts, classify }
  const items = assignedFields(block)
  const primary = block.queryId
  const keyNames = items.filter(isMergedItem).map((i) => i.slice(2))
  const joined = keyNames.flatMap(
    (n) => findKey(d.mergeKeys, n)?.fields.map((f) => f.queryId) ?? [],
  )

  if ('merged' in ref) {
    const key = findKey(d.mergeKeys, ref.merged)
    if (!key) return { definition: d }
    const base = primary ?? key.fields[0]?.queryId
    if (!base) return { definition: d }
    if (
      primary !== undefined &&
      items.length > 0 &&
      !key.fields.some((f) => f.queryId === primary)
    ) {
      return { definition: d, refused: { reason: 'needsMerge', queryId: primary } }
    }
    const next = updateBlock(d, reportId, blockId, (b) =>
      putField(b, base, mergedItem(ref.merged), o),
    )
    return { definition: next }
  }
  if (!findQuery(d, ref.queryId)) return { definition: d }
  // A block without data takes the object's query; one with data of this query takes it as is.
  if (items.length === 0) {
    const next = updateBlock(d, reportId, blockId, (b) =>
      putField(omit(b, ['queryId']), ref.queryId, ref.field, o),
    )
    return { definition: next }
  }
  const queries = involvedQueries(items, primary, d.mergeKeys)
  if (primary === ref.queryId || queries.includes(ref.queryId) || joined.includes(ref.queryId)) {
    // Joined through a merged dimension of the block, or already part of the block.
    const next = updateBlock(d, reportId, blockId, (b) =>
      putField(b, primary ?? ref.queryId, itemFor(primary, ref.queryId, ref.field), o),
    )
    return { definition: next }
  }
  return { definition: d, refused: { reason: 'needsMerge', queryId: ref.queryId } }
}

// Variables.

export function addDocumentVariable(d: DocumentDefinition, name: string, formula: string): Result {
  const r = addVariable(d.variables, name, formula)
  return r.id ? { definition: { ...d, variables: r.variables }, id: r.id } : { definition: d }
}

const withVariables = (d: DocumentDefinition, variables: Variable[]): DocumentDefinition => {
  if (variables.length > 0) return { ...d, variables }
  const next: Partial<DocumentDefinition> = { ...d }
  delete next.variables
  return next as DocumentDefinition
}

export function editVariable(
  d: DocumentDefinition,
  id: string,
  patch: { name?: string; formula?: string },
): DocumentDefinition {
  const variables = updateVariable(d.variables, id, patch)
  return JSON.stringify(variables) === JSON.stringify(d.variables ?? [])
    ? d
    : withVariables(d, variables)
}

export function renameDocumentVariable(
  d: DocumentDefinition,
  id: string,
  name: string,
): DocumentDefinition {
  const variables = renameVariable(d.variables, id, name)
  return JSON.stringify(variables) === JSON.stringify(d.variables ?? [])
    ? d
    : withVariables(d, variables)
}

/** Deletes a variable and the calculated columns, sorts and rankings that used it. */
export function deleteVariable(d: DocumentDefinition, id: string): DocumentDefinition {
  if (!findVariable(d.variables, id)) return d
  const item = variableItem(id)
  const clean = (b: DocumentBlock): DocumentBlock => {
    let next = b
    if (next.assignment) {
      // Items of any slot, including legacy `fields` lists on blocks that have other slots.
      const assignment = Object.fromEntries(
        Object.entries(next.assignment).map(([k, v]) => [
          k,
          Array.isArray(v) ? v.filter((x) => x !== item) : v,
        ]),
      )
      next = writeSlotsClean(next, assignment)
    }
    if (next.sorts?.some((s) => s.field === item)) {
      const sorts = next.sorts.filter((s) => s.field !== item)
      next = { ...next, sorts }
      if (sorts.length === 0) delete next.sorts
    }
    if (next.ranking?.measure === item) {
      next = { ...next }
      delete next.ranking
    }
    return next
  }
  return withVariables(
    {
      ...d,
      reports: d.reports.map((r) => ({ ...r, blocks: r.blocks.map(clean) })),
    },
    removeVariable(d.variables, id),
  )
}

export { MAX_VARIABLES }
