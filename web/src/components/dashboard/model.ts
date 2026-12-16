import type { components } from '@/api/schema.gen'

export type DashboardDefinition = components['schemas']['DashboardDefinition']
export type DashboardCard = components['schemas']['DashboardCard']
export type DashboardTab = components['schemas']['DashboardTab']

export const GRID_COLUMNS = 12
export const MAX_TABS = 20
export const MAX_CARDS = 200

/** A grid position as react-grid-layout reports it. */
export interface Placement {
  i: string
  x: number
  y: number
  w: number
  h: number
}

/** A fresh id for a tab or card. */
export function newId(): string {
  return crypto.randomUUID().replaceAll('-', '').slice(0, 12)
}

export function emptyDefinition(tabName: string): DashboardDefinition {
  return { schemaVersion: 1, tabs: [{ id: newId(), name: tabName }], cards: [] }
}

/** The first free row below every card on a tab. */
export function bottomOf(def: DashboardDefinition, tab: string): number {
  return def.cards.filter((c) => c.tab === tab).reduce((max, c) => Math.max(max, c.y + c.h), 0)
}

export function addCard(
  def: DashboardDefinition,
  tab: string,
  card: Pick<DashboardCard, 'type' | 'title' | 'questionId' | 'markdown' | 'inputTableId'>,
): DashboardDefinition {
  if (def.cards.length >= MAX_CARDS) return def
  const size =
    card.type === 'text'
      ? { w: 6, h: 3 }
      : card.type === 'input_form'
        ? { w: 4, h: 6 }
        : { w: 6, h: 6 }
  const next: DashboardCard = { ...card, id: newId(), tab, x: 0, y: bottomOf(def, tab), ...size }
  return { ...def, cards: [...def.cards, next] }
}

export function duplicateCard(def: DashboardDefinition, id: string): DashboardDefinition {
  const src = def.cards.find((c) => c.id === id)
  if (!src || def.cards.length >= MAX_CARDS) return def
  return { ...def, cards: [...def.cards, { ...src, id: newId(), x: 0, y: bottomOf(def, src.tab) }] }
}

export function removeCard(def: DashboardDefinition, id: string): DashboardDefinition {
  return { ...def, cards: def.cards.filter((c) => c.id !== id) }
}

export function updateCard(
  def: DashboardDefinition,
  id: string,
  patch: Partial<Pick<DashboardCard, 'title' | 'markdown'>>,
): DashboardDefinition {
  return { ...def, cards: def.cards.map((c) => (c.id === id ? { ...c, ...patch } : c)) }
}

/** Applies the positions reported by the grid to the cards of one tab. */
export function applyLayout(
  def: DashboardDefinition,
  tab: string,
  layout: readonly Placement[],
): DashboardDefinition {
  const byId = new Map(layout.map((p) => [p.i, p]))
  const cards = def.cards.map((c) => {
    const p = c.tab === tab ? byId.get(c.id) : undefined
    if (!p || (p.x === c.x && p.y === c.y && p.w === c.w && p.h === c.h)) return c
    return { ...c, x: p.x, y: p.y, w: p.w, h: p.h }
  })
  return cards.some((c, i) => c !== def.cards[i]) ? { ...def, cards } : def
}

export function addTab(def: DashboardDefinition, name: string): DashboardDefinition {
  if (def.tabs.length >= MAX_TABS) return def
  return { ...def, tabs: [...def.tabs, { id: newId(), name }] }
}

export function renameTab(def: DashboardDefinition, id: string, name: string): DashboardDefinition {
  return { ...def, tabs: def.tabs.map((t) => (t.id === id ? { ...t, name } : t)) }
}

/** Removes a tab and its cards. The last tab cannot be removed. */
export function removeTab(def: DashboardDefinition, id: string): DashboardDefinition {
  if (def.tabs.length <= 1) return def
  return {
    ...def,
    tabs: def.tabs.filter((t) => t.id !== id),
    cards: def.cards.filter((c) => c.tab !== id),
  }
}

export type DashboardFilterDef = NonNullable<DashboardDefinition['filters']>[number]
export const MAX_FILTERS = 20

export function addFilter(
  def: DashboardDefinition,
  filter: Omit<DashboardFilterDef, 'id'>,
): DashboardDefinition {
  const filters = def.filters ?? []
  if (filters.length >= MAX_FILTERS) return def
  return { ...def, filters: [...filters, { ...filter, id: newId() }] }
}

export function updateFilter(
  def: DashboardDefinition,
  filter: DashboardFilterDef,
): DashboardDefinition {
  return { ...def, filters: (def.filters ?? []).map((f) => (f.id === filter.id ? filter : f)) }
}

export function removeFilter(def: DashboardDefinition, id: string): DashboardDefinition {
  return { ...def, filters: (def.filters ?? []).filter((f) => f.id !== id) }
}

export type DashboardParameterDef = NonNullable<DashboardDefinition['parameters']>[number]
export const MAX_PARAMETERS = 20

export function addParameter(
  def: DashboardDefinition,
  param: Omit<DashboardParameterDef, 'id'>,
): DashboardDefinition {
  const parameters = def.parameters ?? []
  if (parameters.length >= MAX_PARAMETERS) return def
  return { ...def, parameters: [...parameters, { ...param, id: newId() }] }
}

export function updateParameter(
  def: DashboardDefinition,
  param: DashboardParameterDef,
): DashboardDefinition {
  return {
    ...def,
    parameters: (def.parameters ?? []).map((p) => (p.id === param.id ? param : p)),
  }
}

export function removeParameter(def: DashboardDefinition, id: string): DashboardDefinition {
  return { ...def, parameters: (def.parameters ?? []).filter((p) => p.id !== id) }
}
