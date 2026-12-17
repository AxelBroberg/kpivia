// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

/**
 * Pure logic of the pointer-event drag and drop of the document editor (the
 * React side is in dnd.tsx). HTML5 drag events do not fire on touch screens,
 * so everything is built on pointer events and these small functions.
 */

import type { BlockSpec } from './model'

/** What a drag carries. */
export type DragPayload =
  | { type: 'spec'; spec: BlockSpec }
  | { type: 'object'; queryId: string; field: string }
  /** A merged dimension of the document (see merge.ts). */
  | { type: 'merged'; name: string }
  /** A document variable (see variables.ts), used as a calculated column. */
  | { type: 'variable'; id: string }
  | { type: 'column'; blockId: string; field: string }
  | { type: 'slot'; blockId: string; slot: string; field: string }
  | { type: 'tree'; blockId: string }
  /** An object of the query panel's tree, or a result object being reordered. */
  | { type: 'field'; field: string; from?: 'tree' | 'result' }

/** An object of a query or a merged dimension: what the data panel hands out. */
export const isObjectDrag = (p: DragPayload) =>
  p.type === 'object' || p.type === 'merged' || p.type === 'variable'

export interface Point {
  x: number
  y: number
}

export interface Box {
  left: number
  top: number
  right: number
  bottom: number
}

/** A mouse or pen starts a drag after this many pixels. */
export const DRAG_THRESHOLD = 5
/** A finger must hold this long to start a drag; moving sooner scrolls. */
export const LONG_PRESS_MS = 250
/** Movement that cancels a pending long press (the finger meant to scroll). */
export const LONG_PRESS_SLOP = 10
/** Distance from a scroll container's edge where it starts to scroll. */
export const EDGE = 48
export const MAX_SCROLL_SPEED = 24

export const distance = (a: Point, b: Point) => Math.hypot(a.x - b.x, a.y - b.y)

export const boxContains = (box: Box, p: Point) =>
  p.x >= box.left && p.x <= box.right && p.y >= box.top && p.y <= box.bottom

const area = (b: Box) => Math.max(0, b.right - b.left) * Math.max(0, b.bottom - b.top)

export interface TargetBox {
  id: string
  box: Box
  /** Higher wins over a target of lower priority that also contains the point. */
  priority?: number
  /** Whether the target takes what is being dragged. */
  accepts: boolean
}

/** The target under the point: highest priority, then the smallest box. */
export function pickTarget(targets: readonly TargetBox[], p: Point): string | undefined {
  let best: TargetBox | undefined
  for (const t of targets) {
    if (!t.accepts || !boxContains(t.box, p)) continue
    if (!best) {
      best = t
      continue
    }
    const tp = t.priority ?? 0
    const bp = best.priority ?? 0
    if (tp > bp || (tp === bp && area(t.box) < area(best.box))) best = t
  }
  return best?.id
}

/** How far to scroll a container this frame for a pointer near its edges. */
export function autoScrollStep(
  box: Box,
  p: Point,
  edge = EDGE,
  maxSpeed = MAX_SCROLL_SPEED,
): { dx: number; dy: number } {
  const axis = (v: number, lo: number, hi: number) => {
    if (v < lo + edge) return -Math.round(maxSpeed * Math.min(1, (lo + edge - v) / edge))
    if (v > hi - edge) return Math.round(maxSpeed * Math.min(1, (v - (hi - edge)) / edge))
    return 0
  }
  if (!boxContains(box, p)) return { dx: 0, dy: 0 }
  return { dx: axis(p.x, box.left, box.right), dy: axis(p.y, box.top, box.bottom) }
}

/**
 * Where the pointer would insert among sibling boxes laid out along an axis:
 * an index from 0 (before the first) to boxes.length (after the last).
 */
export function insertIndex(boxes: readonly Box[], p: Point, axis: 'x' | 'y'): number {
  let index = 0
  boxes.forEach((b, i) => {
    const mid = axis === 'x' ? (b.left + b.right) / 2 : (b.top + b.bottom) / 2
    if ((axis === 'x' ? p.x : p.y) > mid) index = i + 1
  })
  return index
}

/** Moves the item at `from` so that it sits where insertion index `to` (in the original list) points. */
export function moveItem<T>(list: readonly T[], from: number, to: number): T[] {
  if (from < 0 || from >= list.length) return [...list]
  const item = list[from] as T
  const without = list.filter((_, i) => i !== from)
  const at = Math.min(Math.max(to > from ? to - 1 : to, 0), without.length)
  return [...without.slice(0, at), item, ...without.slice(at)]
}

/** A client point as page coordinates (the page's own box and the container's scroll are already in `origin`). */
export const toPage = (p: Point, origin: Point): Point => ({ x: p.x - origin.x, y: p.y - origin.y })

/** The same drag payload, compared by value. */
export function samePayload(a: DragPayload | undefined, b: DragPayload | undefined): boolean {
  return JSON.stringify(a) === JSON.stringify(b)
}
