// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

/**
 * Drill hierarchies of a document (ADR-0029): ordered lists of dimensions,
 * coarsest first, that a viewer drills down through. The hierarchies are part
 * of the definition; the drill itself (which values were tapped) is client
 * state of one block and is never saved. Mirrors internal/content/
 * document_hierarchies.go and the server's drill in internal/api/
 * document_drill.go. Pure and immutable, like the other edits.
 */

import { moveItem } from './dnd'
import { MAX_NAME, nextId, type DocumentBlock, type DocumentDefinition } from './model'

export const MAX_HIERARCHIES = 20
export const MAX_LEVELS = 10

export interface DocumentHierarchy {
  id: string
  name: string
  /** `model.field` references, coarsest first. */
  levels: string[]
}

export type DrillValue = string | number | boolean

/** The values tapped so far, one per level drilled through, from the query's own level. */
export interface Drill {
  hierarchyId: string
  values: DrillValue[]
}

export const hierarchiesOf = (d: Pick<DocumentDefinition, 'hierarchies'>) => d.hierarchies ?? []

const NAME_RE = /^[^.\s"]+\.[^\s"]+$/

/** Whether a field can be a level: a plain `model.field`, no merged dimension. */
export const isLevel = (field: string) =>
  field.length <= MAX_NAME && !field.startsWith('m:') && NAME_RE.test(field)

function put(d: DocumentDefinition, list: DocumentHierarchy[]): DocumentDefinition {
  const rest = Object.fromEntries(Object.entries(d).filter(([k]) => k !== 'hierarchies'))
  return (list.length > 0 ? { ...rest, hierarchies: list } : rest) as unknown as DocumentDefinition
}

/** A hierarchy name no other hierarchy uses. */
function freeName(list: readonly DocumentHierarchy[], wanted: string, except?: string): string {
  const base = (wanted.trim() || 'Hierarchy').slice(0, MAX_NAME - 4)
  const taken = new Set(list.filter((h) => h.id !== except).map((h) => h.name))
  let name = base
  for (let n = 2; taken.has(name); n++) name = `${base} ${String(n)}`
  return name
}

/** Adds a hierarchy of the given levels (distinct, at most MAX_LEVELS); the new id is returned. */
export function addHierarchy(
  d: DocumentDefinition,
  name: string,
  levels: readonly string[] = [],
): { definition: DocumentDefinition; id?: string } {
  const list = hierarchiesOf(d)
  if (list.length >= MAX_HIERARCHIES) return { definition: d }
  const id = nextId(
    'h',
    list.map((h) => h.id),
  )
  const clean = [...new Set(levels.filter(isLevel))].slice(0, MAX_LEVELS)
  return {
    definition: put(d, [...list, { id, name: freeName(list, name), levels: clean }]),
    id,
  }
}

const edit = (
  d: DocumentDefinition,
  id: string,
  fn: (h: DocumentHierarchy) => DocumentHierarchy,
): DocumentDefinition =>
  put(
    d,
    hierarchiesOf(d).map((h) => (h.id === id ? fn(h) : h)),
  )

export function renameHierarchy(d: DocumentDefinition, id: string, name: string) {
  const list = hierarchiesOf(d)
  return edit(d, id, (h) => ({ ...h, name: freeName(list, name, id) }))
}

export function removeHierarchy(d: DocumentDefinition, id: string) {
  return put(
    d,
    hierarchiesOf(d).filter((h) => h.id !== id),
  )
}

export function addLevel(d: DocumentDefinition, id: string, field: string) {
  return edit(d, id, (h) =>
    h.levels.length >= MAX_LEVELS || h.levels.includes(field) || !isLevel(field)
      ? h
      : { ...h, levels: [...h.levels, field] },
  )
}

export function removeLevel(d: DocumentDefinition, id: string, field: string) {
  return edit(d, id, (h) => ({ ...h, levels: h.levels.filter((l) => l !== field) }))
}

/** Moves a level to a new index (drag, or the up and down buttons). */
export function moveLevel(d: DocumentDefinition, id: string, from: number, to: number) {
  return edit(d, id, (h) =>
    from < 0 || from >= h.levels.length ? h : { ...h, levels: moveItem(h.levels, from, to) },
  )
}

/** A hierarchy needs two levels to be drilled; this says whether it can be saved. */
export const hierarchyReady = (h: DocumentHierarchy) => h.levels.length >= 2

/** Where a hierarchy meets a query: the one level the query groups by. */
export interface DrillPoint {
  hierarchy: DocumentHierarchy
  /** Index of the level the stored query groups by. */
  start: number
}

/**
 * The hierarchy a stored semantic query can be drilled through: it must group
 * by exactly one level of it (as the server requires) and have a level below.
 * The first such hierarchy wins.
 */
export function drillPoint(
  hierarchies: readonly DocumentHierarchy[],
  dimensions: readonly { field: string }[] | undefined,
): DrillPoint | undefined {
  const fields = (dimensions ?? []).map((x) => x.field)
  for (const hierarchy of hierarchies) {
    const hits = fields.filter((f) => hierarchy.levels.includes(f))
    const only = hits[0]
    if (hits.length !== 1 || only === undefined) continue
    const start = hierarchy.levels.indexOf(only)
    if (start < hierarchy.levels.length - 1) return { hierarchy, start }
  }
  return undefined
}

/** The level a drill shows: `start` plus the number of values. */
export const levelOf = (p: DrillPoint, drill: Drill | undefined) =>
  p.hierarchy.levels[p.start + (drill?.values.length ?? 0)]

/** Whether another level lies below what is shown. */
export const canDrillDown = (p: DrillPoint, drill: Drill | undefined) =>
  p.start + (drill?.values.length ?? 0) < p.hierarchy.levels.length - 1

/** Drills into a value of the level shown. */
export function drillDown(p: DrillPoint, drill: Drill | undefined, value: DrillValue): Drill {
  if (!canDrillDown(p, drill)) return drill ?? { hierarchyId: p.hierarchy.id, values: [] }
  return { hierarchyId: p.hierarchy.id, values: [...(drill?.values ?? []), value] }
}

/** One level up; undefined when back at the top. */
export function drillUp(drill: Drill | undefined): Drill | undefined {
  if (!drill || drill.values.length <= 1) return undefined
  return { ...drill, values: drill.values.slice(0, -1) }
}

/** Whether a result value can be sent as a drill value (text, finite number, boolean). */
export function drillable(value: unknown): value is DrillValue {
  return (
    (typeof value === 'string' && value !== '' && value.length <= 1000) ||
    (typeof value === 'number' && Number.isFinite(value)) ||
    typeof value === 'boolean'
  )
}

const swap = (names: unknown, from: string, to: string): unknown =>
  Array.isArray(names) ? (names as unknown[]).map((n) => (n === from ? to : n)) : names

/** The block as it reads once its `from` column is replaced by `to`: the assignment and sorts follow. */
export function remapBlock(block: DocumentBlock, from: string, to: string): DocumentBlock {
  if (from === to) return block
  const assignment = block.assignment
    ? Object.fromEntries(Object.entries(block.assignment).map(([k, v]) => [k, swap(v, from, to)]))
    : undefined
  return {
    ...block,
    ...(assignment ? { assignment } : {}),
    ...(block.sorts
      ? { sorts: block.sorts.map((s) => (s.field === from ? { ...s, field: to } : s)) }
      : {}),
  }
}

/** The name of a level for people: the dimension of `model.dimension`, as words. */
export const levelLabel = (field: string) => {
  const words = field.split('.').slice(1).join('.').replaceAll('_', ' ')
  return words.charAt(0).toUpperCase() + words.slice(1)
}
