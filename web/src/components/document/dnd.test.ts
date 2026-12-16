// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { describe, expect, it } from 'vitest'

import {
  autoScrollStep,
  boxContains,
  distance,
  insertIndex,
  moveItem,
  pickTarget,
  samePayload,
  toPage,
  type Box,
} from './dnd'

const box = (left: number, top: number, right: number, bottom: number): Box => ({
  left,
  top,
  right,
  bottom,
})

describe('pickTarget', () => {
  const targets = [
    { id: 'page', box: box(0, 0, 1000, 800), accepts: true },
    { id: 'block', box: box(100, 100, 400, 300), accepts: true, priority: 1 },
    { id: 'header', box: box(100, 100, 400, 140), accepts: true, priority: 2 },
  ]

  it('prefers the highest priority, then the smallest box', () => {
    expect(pickTarget(targets, { x: 150, y: 120 })).toBe('header')
    expect(pickTarget(targets, { x: 150, y: 200 })).toBe('block')
    expect(pickTarget(targets, { x: 700, y: 500 })).toBe('page')
    const same = [
      { id: 'big', box: box(0, 0, 100, 100), accepts: true },
      { id: 'small', box: box(10, 10, 20, 20), accepts: true },
    ]
    expect(pickTarget(same, { x: 15, y: 15 })).toBe('small')
  })

  it('skips targets that do not accept the drag and misses outside every box', () => {
    const t = targets.map((x) => (x.id === 'header' ? { ...x, accepts: false } : x))
    expect(pickTarget(t, { x: 150, y: 120 })).toBe('block')
    expect(pickTarget(targets, { x: 2000, y: 2000 })).toBeUndefined()
    expect(pickTarget([], { x: 1, y: 1 })).toBeUndefined()
  })
})

describe('autoScrollStep', () => {
  const area = box(0, 0, 400, 300)
  it('scrolls toward the edge the pointer is near, faster the closer it is', () => {
    expect(autoScrollStep(area, { x: 200, y: 150 })).toEqual({ dx: 0, dy: 0 })
    const near = autoScrollStep(area, { x: 200, y: 290 })
    const edge = autoScrollStep(area, { x: 200, y: 299 })
    expect(near.dy).toBeGreaterThan(0)
    expect(edge.dy).toBeGreaterThan(near.dy)
    expect(autoScrollStep(area, { x: 5, y: 150 }).dx).toBeLessThan(0)
    expect(autoScrollStep(area, { x: 200, y: 4 }).dy).toBeLessThan(0)
    expect(autoScrollStep(area, { x: 399, y: 150 }).dx).toBeGreaterThan(0)
  })

  it('does not scroll for a pointer outside the container', () => {
    expect(autoScrollStep(area, { x: 500, y: 500 })).toEqual({ dx: 0, dy: 0 })
  })
})

describe('insertIndex and moveItem', () => {
  const row = [box(0, 0, 100, 40), box(100, 0, 200, 40), box(200, 0, 300, 40)]
  it('finds the insertion index along an axis', () => {
    expect(insertIndex(row, { x: 10, y: 5 }, 'x')).toBe(0)
    expect(insertIndex(row, { x: 60, y: 5 }, 'x')).toBe(1)
    expect(insertIndex(row, { x: 160, y: 5 }, 'x')).toBe(2)
    expect(insertIndex(row, { x: 290, y: 5 }, 'x')).toBe(3)
    expect(insertIndex([box(0, 0, 10, 10), box(0, 10, 10, 20)], { x: 0, y: 18 }, 'y')).toBe(2)
  })

  it('moves an item to an insertion index of the original list', () => {
    expect(moveItem(['a', 'b', 'c', 'd'], 0, 3)).toEqual(['b', 'c', 'a', 'd'])
    expect(moveItem(['a', 'b', 'c', 'd'], 3, 1)).toEqual(['a', 'd', 'b', 'c'])
    expect(moveItem(['a', 'b', 'c'], 1, 1)).toEqual(['a', 'b', 'c'])
    expect(moveItem(['a', 'b', 'c'], 0, 3)).toEqual(['b', 'c', 'a'])
    expect(moveItem(['a', 'b'], 5, 0)).toEqual(['a', 'b'])
  })
})

describe('geometry helpers', () => {
  it('measures distance, containment and page coordinates', () => {
    expect(distance({ x: 0, y: 0 }, { x: 3, y: 4 })).toBe(5)
    expect(boxContains(box(0, 0, 10, 10), { x: 10, y: 10 })).toBe(true)
    expect(boxContains(box(0, 0, 10, 10), { x: 11, y: 5 })).toBe(false)
    expect(toPage({ x: 150, y: 90 }, { x: 100, y: 40 })).toEqual({ x: 50, y: 50 })
  })

  it('compares payloads by value', () => {
    expect(samePayload({ type: 'tree', blockId: 'b1' }, { type: 'tree', blockId: 'b1' })).toBe(true)
    expect(samePayload({ type: 'tree', blockId: 'b1' }, undefined)).toBe(false)
  })
})
