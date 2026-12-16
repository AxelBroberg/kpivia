// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

/**
 * Document definition (ADR-0029, schemaVersion 1) and the pure, immutable
 * edits the editor makes to it. The shapes and limits mirror the Go
 * validator in internal/content/document.go.
 */

import type { SemanticQuery } from '@/lib/query-builder'

import { moveItem, type Point } from './dnd'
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
} from './slots'

export { takesData }

export const MAX_REPORTS = 30
export const MAX_QUERIES = 20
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
export function addBlock(
  d: DocumentDefinition,
  reportId: string,
  spec: BlockSpec,
  at?: Point,
): Result {
  const report = findReport(d, reportId)
  if (!report || report.blocks.length >= MAX_BLOCKS || !isKind(spec.type, spec.kind)) {
    return { definition: d }
  }
  const id = nextId('b', blockIds(report))
  const step = (report.blocks.length % 10) * GRID * 2
  const block: DocumentBlock = {
    id,
    ...spec,
    x: at ? geom(snap(at.x)) : GRID * 2 + step,
    y: at ? geom(snap(at.y)) : GRID * 2 + step,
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
  | { kind: 'block'; id: string; label: string; block: DocumentBlock; children: TreeNode[] }

/** Reports > sections > blocks, as the structure panel shows it. */
export function documentTree(d: DocumentDefinition, reportId: string): TreeNode | undefined {
  const report = findReport(d, reportId)
  if (!report) return undefined
  const blocks: TreeNode[] = stackOrder(report).map((b) => ({
    kind: 'block',
    id: b.id,
    label: b.id,
    block: b,
    children: [],
  }))
  const sections: TreeNode[] = (report.sections ?? []).map((s) => ({
    kind: 'section',
    id: s.id,
    label: s.dimension,
    children: [],
  }))
  return { kind: 'report', id: report.id, label: report.name, children: [...sections, ...blocks] }
}

// Queries.

/**
 * A stored query: a semantic (builder) query or SQL on a data source. The
 * definition keeps it as an opaque object (ADR-0029); this is its typed shape.
 */
export type DocQuery =
  ({ kind: 'semantic' } & SemanticQuery) | { kind: 'sql'; dataSourceId: string; sql: string }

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
    }
  }
  // Documents written before the discriminator existed hold a bare semantic query.
  if (raw.kind === 'semantic' || raw.kind === undefined) return { ...raw, kind: 'semantic' }
  return undefined
}

/** Whether a query has what it needs to run. */
export function isRunnable(q: DocQuery): boolean {
  if (q.kind === 'sql') return q.dataSourceId !== '' && q.sql.trim() !== ''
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
  return updateQuery(d, queryId, (q) => ({ ...q, query: { ...query } }))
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
  return {
    ...d,
    queries: d.queries.filter((q) => q.id !== queryId),
    mergeKeys: d.mergeKeys?.map((m) => ({
      ...m,
      fields: m.fields.filter((f) => f.queryId !== queryId),
    })),
    controls: d.controls?.map((c) => ({
      ...c,
      mappings: c.mappings?.filter((m) => m.queryId !== queryId),
    })),
    reports: d.reports.map((r) => ({
      ...r,
      blocks: r.blocks.map((b) => {
        if (b.queryId !== queryId) return b
        return omit(b, ['queryId', 'assignment'])
      }),
    })),
  }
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
