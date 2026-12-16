// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

/**
 * Data assignment slots. A block takes its data in named slots (a cross table
 * has Rows, Columns and Values; a chart Category, Series and Values), stored
 * as `assignment.<slot>: string[]` of result column names. Everything here is
 * pure and works on one block; model.ts wraps it in document edits.
 */

import type { BlockSpec, DocumentBlock } from './model'

export type SlotId = 'fields' | 'rows' | 'columns' | 'values' | 'category' | 'series'
export type FieldKind = 'dimension' | 'measure'
export type Slots = Partial<Record<SlotId, string[]>>

/** Says what an object of a query is; unknown objects are accepted anywhere. */
export type Classify = (queryId: string, field: string) => FieldKind | undefined

export interface SlotDef {
  id: SlotId
  accepts: 'any' | FieldKind
  /** How many objects the slot holds; a full single slot is replaced by a drop. */
  max: number
}

export const SLOT_IDS: readonly SlotId[] = [
  'fields',
  'rows',
  'columns',
  'values',
  'category',
  'series',
]

const MANY = Number.POSITIVE_INFINITY

const SERIES_CHARTS = new Set(['column', 'bar', 'line', 'area', 'scatter'])

export function slotsFor(b: Pick<DocumentBlock, 'type' | 'kind'> | BlockSpec): SlotDef[] {
  if (b.type === 'table') {
    if (b.kind === 'cross') {
      return [
        { id: 'rows', accepts: 'dimension', max: MANY },
        { id: 'columns', accepts: 'dimension', max: MANY },
        { id: 'values', accepts: 'measure', max: 1 },
      ]
    }
    return [{ id: 'fields', accepts: 'any', max: MANY }]
  }
  if (b.type === 'chart') {
    const defs: SlotDef[] = [{ id: 'category', accepts: 'dimension', max: 1 }]
    if (SERIES_CHARTS.has(b.kind)) defs.push({ id: 'series', accepts: 'dimension', max: 1 })
    defs.push({ id: 'values', accepts: 'measure', max: b.kind === 'waterfall' ? 1 : MANY })
    return defs
  }
  if (b.kind === 'number') return [{ id: 'values', accepts: 'measure', max: 1 }]
  return []
}

/** Whether a block shows data: tables, charts and number cells do. */
export const takesData = (b: Pick<DocumentBlock, 'type' | 'kind'>) => slotsFor(b).length > 0

const strings = (v: unknown): string[] =>
  Array.isArray(v) ? v.filter((x): x is string => typeof x === 'string') : []

export const slotTakes = (def: SlotDef, kind: FieldKind | undefined) =>
  def.accepts === 'any' || kind === undefined || def.accepts === kind

/** The slot an object of the given kind goes to: the first that takes it and has room, else the first that takes it. */
export function pickSlot(
  defs: readonly SlotDef[],
  slots: Slots,
  kind: FieldKind | undefined,
): SlotId | undefined {
  const ok = defs.filter((d) => slotTakes(d, kind))
  return (ok.find((d) => (slots[d.id]?.length ?? 0) < d.max) ?? ok[0])?.id
}

/**
 * The slots of a block. An assignment written before slots existed
 * (`fields`) on a chart or cross table is sorted into slots by object kind.
 */
export function readSlots(b: DocumentBlock, classify?: Classify): Slots {
  const defs = slotsFor(b)
  const out: Slots = {}
  for (const d of defs) {
    const items = strings(b.assignment?.[d.id])
    if (items.length > 0) out[d.id] = items
  }
  const legacy = strings(b.assignment?.fields)
  if (legacy.length > 0 && !defs.some((d) => d.id === 'fields')) {
    for (const f of legacy) {
      const kind = b.queryId ? classify?.(b.queryId, f) : undefined
      const slot = pickSlot(defs, out, kind ?? 'dimension')
      const def = defs.find((d) => d.id === slot)
      if (slot && def && (out[slot]?.length ?? 0) < def.max) out[slot] = [...(out[slot] ?? []), f]
    }
  }
  return out
}

/** Every assigned object, in slot order. */
export function allFields(b: DocumentBlock, classify?: Classify): string[] {
  const slots = readSlots(b, classify)
  return slotsFor(b).flatMap((d) => slots[d.id] ?? [])
}

function omitKeys(o: Record<string, unknown>, keys: readonly string[]) {
  return Object.fromEntries(Object.entries(o).filter(([k]) => !keys.includes(k)))
}

/** The block with these slots stored; with none left, the query reference goes too. */
export function writeSlots(b: DocumentBlock, slots: Slots): DocumentBlock {
  const rest = omitKeys(b.assignment ?? {}, SLOT_IDS)
  const filled = Object.fromEntries(
    SLOT_IDS.flatMap((id) => {
      const items = slots[id]
      return items && items.length > 0 ? [[id, items]] : []
    }),
  )
  const assignment = { ...rest, ...filled }
  const next: DocumentBlock = { ...b }
  delete next.assignment
  delete next.queryId
  if (Object.keys(assignment).length > 0) next.assignment = assignment
  if (Object.keys(filled).length > 0 && b.queryId) next.queryId = b.queryId
  return next
}

/**
 * Puts an object in a slot (the default one when none is given) at an
 * insertion index. An object already assigned moves; an object of another
 * query starts the assignment over. Returns the block unchanged when the slot
 * does not exist or does not take the object.
 */
export function putField(
  b: DocumentBlock,
  queryId: string,
  field: string,
  opts: { slot?: SlotId; index?: number; classify?: Classify } = {},
): DocumentBlock {
  const defs = slotsFor(b)
  if (defs.length === 0) return b
  const kind = opts.classify?.(queryId, field)
  const same = b.queryId === queryId
  const current = same ? readSlots(b, opts.classify) : {}
  // Tapping or dropping an object a block already has changes nothing.
  if (opts.slot === undefined && opts.index === undefined) {
    if (defs.some((d) => current[d.id]?.includes(field))) return b
  }
  const slot = opts.slot ?? pickSlot(defs, current, kind)
  const def = defs.find((d) => d.id === slot)
  if (!slot || !def || !slotTakes(def, kind)) return b

  const next: Slots = {}
  let index = opts.index
  for (const d of defs) {
    const items = current[d.id] ?? []
    const at = items.indexOf(field)
    if (at >= 0 && d.id === slot && index !== undefined && index > at) index -= 1
    next[d.id] = items.filter((f) => f !== field)
  }
  const items = next[slot] ?? []
  const insertAt = Math.min(Math.max(index ?? items.length, 0), items.length)
  let merged = [...items.slice(0, insertAt), field, ...items.slice(insertAt)]
  if (merged.length > def.max) {
    merged = def.max === 1 ? [field] : merged.slice(0, def.max)
  }
  next[slot] = merged
  const moved = { ...b, queryId }
  const result = writeSlots(moved, next)
  return sameAssignment(result, b) ? b : result
}

function sameAssignment(a: DocumentBlock, b: DocumentBlock) {
  return a.queryId === b.queryId && JSON.stringify(a.assignment) === JSON.stringify(b.assignment)
}

/** Removes an object from every slot of the block. */
export function removeField(b: DocumentBlock, field: string, classify?: Classify): DocumentBlock {
  const slots = readSlots(b, classify)
  let found = false
  const next: Slots = {}
  for (const d of slotsFor(b)) {
    const items = slots[d.id] ?? []
    if (items.includes(field)) found = true
    next[d.id] = items.filter((f) => f !== field)
  }
  // A legacy `fields` list on a chart is rewritten into slots by this edit.
  return found ? writeSlots(b, next) : b
}

/**
 * The assignment of a block as it should be after it turns into `spec`: the
 * data is kept where the kinds have a place for it (rows and category,
 * columns and series, values), and what has no place is dropped.
 */
export function convertAssignment(
  b: DocumentBlock,
  spec: BlockSpec,
  classify?: Classify,
): DocumentBlock {
  const from = readSlots(b, classify)
  const defs = slotsFor(spec)
  // Between tables that list their objects the order stays as the user made it.
  if (from.fields && defs.some((d) => d.id === 'fields'))
    return writeSlots(b, { fields: from.fields })
  let rows: string[] = [...(from.rows ?? from.category ?? [])]
  let cols: string[] = [...(from.columns ?? from.series ?? [])]
  const measures: string[] = [...(from.values ?? [])]
  if (from.fields) {
    const dims: string[] = []
    for (const f of from.fields) {
      const kind = b.queryId ? classify?.(b.queryId, f) : undefined
      if (kind === 'measure') measures.push(f)
      else dims.push(f)
    }
    rows = [dims[0], ...dims.slice(2)].filter((x): x is string => x !== undefined)
    cols = dims[1] ? [dims[1]] : []
  }
  const to: Slots = {}
  const give = (id: SlotId, items: string[]) => {
    const def = defs.find((d) => d.id === id)
    if (def && items.length > 0) to[id] = items.slice(0, def.max)
  }
  give('fields', [...rows, ...cols, ...measures])
  give('rows', rows)
  give('columns', cols)
  if (defs.some((d) => d.id === 'category')) {
    give('category', rows.slice(0, 1))
    // A second dimension is the series when the chart has one.
    give('series', cols.length > 0 ? cols : rows.slice(1, 2))
  }
  give('values', measures)
  return writeSlots(b, to)
}
