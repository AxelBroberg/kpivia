// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

/**
 * Document definition (ADR-0029, schemaVersion 1) and the pure, immutable
 * edits the editor makes to it. The shapes and limits mirror the Go
 * validator in internal/content/document.go.
 */

export const MAX_REPORTS = 30
export const MAX_BLOCKS = 300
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
}

export interface DocumentSection {
  id: string
  dimension: string
  break?: boolean
  sort?: string
}

export interface DocumentReport {
  id: string
  name: string
  layout: 'canvas' | 'print'
  filters?: Record<string, unknown>[]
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
  mergeKeys?: { name: string; fields: { queryId: string; field: string }[] }[]
  controls?: {
    id: string
    label: string
    type: string
    op?: string
    default?: unknown
    mappings?: { queryId: string; field: string }[]
  }[]
  variables?: { id: string; name: string; formula: string }[]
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

const topZ = (r: DocumentReport) => r.blocks.reduce((m, b) => Math.max(m, b.z ?? 0), 0)
const bottomZ = (r: DocumentReport) => r.blocks.reduce((m, b) => Math.min(m, b.z ?? 0), 0)

/** Adds a block, cascaded so that new blocks do not hide each other, on top. */
export function addBlock(d: DocumentDefinition, reportId: string, spec: BlockSpec): Result {
  const report = findReport(d, reportId)
  if (!report || report.blocks.length >= MAX_BLOCKS || !isKind(spec.type, spec.kind)) {
    return { definition: d }
  }
  const id = nextId('b', blockIds(report))
  const step = (report.blocks.length % 10) * GRID * 2
  const block: DocumentBlock = {
    id,
    ...spec,
    x: GRID * 2 + step,
    y: GRID * 2 + step,
    ...DEFAULT_SIZE[spec.type],
    z: report.blocks.length === 0 ? 0 : topZ(report) + 1,
  }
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
 * Changes what a block is, keeping its place and size. Data assignment is
 * kept only between kinds of the same type; a formula only on cells.
 */
export function turnInto(
  d: DocumentDefinition,
  reportId: string,
  blockId: string,
  spec: BlockSpec,
): DocumentDefinition {
  if (!isKind(spec.type, spec.kind)) return d
  return updateBlock(d, reportId, blockId, (b) => {
    if (b.type === spec.type && b.kind === spec.kind) return b
    const next: DocumentBlock = { ...b, type: spec.type, kind: spec.kind }
    if (b.type !== spec.type) {
      delete next.assignment
      delete next.format
    }
    if (spec.type !== 'cell') {
      delete next.formula
      delete next.text
    } else if (spec.kind !== 'formula') {
      delete next.formula
    }
    return next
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

export function addSection(d: DocumentDefinition, reportId: string, dimension: string): Result {
  const report = findReport(d, reportId)
  const dim = dimension.trim().slice(0, MAX_NAME)
  if (!report || !dim) return { definition: d }
  const id = nextId(
    's',
    (report.sections ?? []).map((s) => s.id),
  )
  return {
    definition: updateReport(d, reportId, (r) => ({
      ...r,
      sections: [...(r.sections ?? []), { id, dimension: dim }],
    })),
    id,
  }
}

export function removeSection(
  d: DocumentDefinition,
  reportId: string,
  sectionId: string,
): DocumentDefinition {
  return updateReport(d, reportId, (r) => ({
    ...r,
    sections: (r.sections ?? []).filter((s) => s.id !== sectionId),
  }))
}

export function toggleSectionBreak(
  d: DocumentDefinition,
  reportId: string,
  sectionId: string,
): DocumentDefinition {
  return updateReport(d, reportId, (r) => ({
    ...r,
    sections: (r.sections ?? []).map((s) => (s.id === sectionId ? { ...s, break: !s.break } : s)),
  }))
}

// Structure tree.

export type TreeNode =
  | { kind: 'report'; id: string; label: string; children: TreeNode[] }
  | { kind: 'section'; id: string; label: string; children: TreeNode[] }
  | { kind: 'block'; id: string; label: string; block: DocumentBlock; children: TreeNode[] }

/** Reports > sections > blocks, as the structure panel shows it. */
export function documentTree(d: DocumentDefinition, reportId: string): TreeNode | undefined {
  const report = findReport(d, reportId)
  if (!report) return undefined
  const blocks: TreeNode[] = [...report.blocks]
    .sort((a, b) => (a.z ?? 0) - (b.z ?? 0) || a.y - b.y || a.x - b.x)
    .map((b) => ({ kind: 'block', id: b.id, label: b.id, block: b, children: [] }))
  const sections: TreeNode[] = (report.sections ?? []).map((s) => ({
    kind: 'section',
    id: s.id,
    label: s.dimension,
    children: [],
  }))
  return { kind: 'report', id: report.id, label: report.name, children: [...sections, ...blocks] }
}
