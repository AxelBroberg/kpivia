// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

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
  patch: Partial<Pick<DashboardCard, 'title' | 'markdown' | 'textStyle'>>,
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

export type ArrangeAction =
  'up' | 'down' | 'left' | 'right' | 'wider' | 'narrower' | 'taller' | 'shorter'

function sharesColumn(a: Placement, b: Placement): boolean {
  return a.x < b.x + b.w && b.x < a.x + a.w
}

const MIN_CARD_W = 2
const MIN_CARD_H = 2
const MAX_CARD_H = 40

/**
 * Moves or resizes one card by a step, then packs the tab upwards as the
 * grid does. The tap-and-keyboard alternative to dragging and resizing
 * (WCAG 2.5.7), so touch and keyboard users can lay a dashboard out too.
 */
export function arrangeCard(
  cards: readonly Placement[],
  id: string,
  action: ArrangeAction,
): Placement[] {
  const target = cards.find((c) => c.i === id)
  if (!target) return [...cards]
  let { x, w, h } = target
  // Rank used to order cards while packing; a moved card wins ties.
  let rank = target.y
  switch (action) {
    case 'up': {
      // Just ahead of the nearest card above that shares a column.
      const above = cards.filter((c) => c.i !== id && c.y < target.y && sharesColumn(c, target))
      if (above.length > 0) rank = Math.max(...above.map((c) => c.y)) - 0.5
      break
    }
    case 'down': {
      // Just behind the nearest card below that shares a column.
      const below = cards.filter((c) => c.i !== id && c.y > target.y && sharesColumn(c, target))
      if (below.length > 0) rank = Math.min(...below.map((c) => c.y)) + 0.5
      break
    }
    case 'left':
      x = Math.max(0, x - 1)
      break
    case 'right':
      x = Math.min(GRID_COLUMNS - w, x + 1)
      break
    case 'wider':
      w = Math.min(GRID_COLUMNS, w + 1)
      x = Math.min(x, GRID_COLUMNS - w)
      break
    case 'narrower':
      w = Math.max(MIN_CARD_W, w - 1)
      break
    case 'taller':
      h = Math.min(MAX_CARD_H, h + 1)
      break
    case 'shorter':
      h = Math.max(MIN_CARD_H, h - 1)
      break
  }
  const ranked = cards
    .map((c) => (c.i === id ? { ...c, x, w, h, rank } : { ...c, rank: c.y }))
    .sort((a, b) => a.rank - b.rank || a.x - b.x)
  const placed: Placement[] = []
  for (const card of ranked) {
    let y = 0
    // The lowest row at which the card overlaps nothing already placed.
    for (const other of placed) {
      const overlapsX = card.x < other.x + other.w && other.x < card.x + card.w
      if (overlapsX) y = Math.max(y, other.y + other.h)
    }
    placed.push({ i: card.i, x: card.x, y, w: card.w, h: card.h })
  }
  return cards.map((c) => placed.find((p) => p.i === c.i) ?? c)
}

/** Cards in reading order: top to bottom, then left to right. */
export function readingOrder<T extends { x: number; y: number }>(cards: readonly T[]): T[] {
  return [...cards].sort((a, b) => a.y - b.y || a.x - b.x)
}

/**
 * Swaps a card with its neighbour in reading order, which is the order a
 * narrow screen stacks them in, and packs the grid again.
 */
export function moveInReadingOrder(
  cards: readonly Placement[],
  id: string,
  direction: 'up' | 'down',
): Placement[] {
  const order = readingOrder(cards)
  const i = order.findIndex((c) => c.i === id)
  const j = direction === 'up' ? i - 1 : i + 1
  const a = order[i]
  const b = order[j]
  if (!a || !b) return [...cards]
  const moved = cards.map((c) =>
    c.i === a.i ? { ...c, x: b.x, y: b.y } : c.i === b.i ? { ...c, x: a.x, y: a.y } : c,
  )
  // Pack: each card drops to the lowest row it fits, in reading order.
  const placed: Placement[] = []
  for (const card of readingOrder(moved)) {
    let y = 0
    for (const other of placed) {
      if (card.x < other.x + other.w && other.x < card.x + card.w)
        y = Math.max(y, other.y + other.h)
    }
    placed.push({ ...card, y })
  }
  return cards.map((c) => placed.find((p) => p.i === c.i) ?? c)
}
