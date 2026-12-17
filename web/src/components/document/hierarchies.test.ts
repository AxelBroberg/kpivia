// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { describe, expect, it } from 'vitest'

import {
  MAX_HIERARCHIES,
  MAX_LEVELS,
  addHierarchy,
  addLevel,
  canDrillDown,
  drillDown,
  drillPoint,
  drillUp,
  drillable,
  hierarchiesOf,
  isLevel,
  levelOf,
  moveLevel,
  remapBlock,
  removeHierarchy,
  removeLevel,
  renameHierarchy,
  type DocumentHierarchy,
} from './hierarchies'
import { emptyDocument, type DocumentBlock } from './model'

const geo: DocumentHierarchy = {
  id: 'h1',
  name: 'Geography',
  levels: ['s.region', 's.country', 's.city'],
}

describe('hierarchy edits', () => {
  it('adds, renames, extends, reorders and removes, keeping names unique and the definition tidy', () => {
    const d0 = emptyDocument()
    const a = addHierarchy(d0, 'Geo', ['s.region', 's.country', 's.region', 'bad', 'm:x'])
    expect(a.id).toBe('h1')
    expect(hierarchiesOf(a.definition)[0]?.levels).toEqual(['s.region', 's.country'])
    const b = addHierarchy(a.definition, 'Geo')
    expect(hierarchiesOf(b.definition).map((h) => h.name)).toEqual(['Geo', 'Geo 2'])
    expect(b.id).toBe('h2')

    let d = addLevel(b.definition, 'h2', 's.city')
    d = addLevel(d, 'h2', 's.city') // already a level
    d = addLevel(d, 'h2', 'nope') // not model.field
    expect(hierarchiesOf(d)[1]?.levels).toEqual(['s.city'])
    d = addLevel(addLevel(d, 'h2', 's.a'), 'h2', 's.b')
    // Down moves a level one place: the target is the insert position.
    d = moveLevel(d, 'h2', 0, 3)
    expect(hierarchiesOf(d)[1]?.levels).toEqual(['s.a', 's.b', 's.city'])
    d = moveLevel(d, 'h2', 2, 0)
    expect(hierarchiesOf(d)[1]?.levels).toEqual(['s.city', 's.a', 's.b'])
    d = moveLevel(d, 'h2', 9, 0) // out of range: unchanged
    expect(hierarchiesOf(d)[1]?.levels).toEqual(['s.city', 's.a', 's.b'])
    d = removeLevel(d, 'h2', 's.a')
    expect(hierarchiesOf(d)[1]?.levels).toEqual(['s.city', 's.b'])
    d = renameHierarchy(d, 'h2', 'Geo') // taken by h1
    expect(hierarchiesOf(d)[1]?.name).toBe('Geo 2')
    d = renameHierarchy(d, 'h2', 'Places')
    expect(hierarchiesOf(d)[1]?.name).toBe('Places')
    d = removeHierarchy(removeHierarchy(d, 'h1'), 'h2')
    expect('hierarchies' in d).toBe(false)
  })

  it('stops at the limits', () => {
    let d = emptyDocument()
    for (let i = 0; i < MAX_HIERARCHIES + 2; i++) d = addHierarchy(d, `H${String(i)}`).definition
    expect(hierarchiesOf(d)).toHaveLength(MAX_HIERARCHIES)
    let e = addHierarchy(emptyDocument(), 'Long').definition
    for (let i = 0; i < MAX_LEVELS + 3; i++) e = addLevel(e, 'h1', `s.f${String(i)}`)
    expect(hierarchiesOf(e)[0]?.levels).toHaveLength(MAX_LEVELS)
  })

  it('knows what a level looks like', () => {
    expect(isLevel('orders.region')).toBe(true)
    expect(isLevel('region')).toBe(false)
    expect(isLevel('m:Region')).toBe(false)
    expect(isLevel('a b.c')).toBe(false)
    expect(isLevel(`a.${'c'.repeat(200)}`)).toBe(false)
  })
})

describe('drilling', () => {
  it('finds the point where a query meets a hierarchy', () => {
    const p = drillPoint([geo], [{ field: 's.kind' }, { field: 's.country' }])
    expect(p?.start).toBe(1)
    expect(drillPoint([geo], [{ field: 's.kind' }])).toBeUndefined()
    // Two levels grouped, or already at the last level: nothing to drill.
    expect(drillPoint([geo], [{ field: 's.region' }, { field: 's.city' }])).toBeUndefined()
    expect(drillPoint([geo], [{ field: 's.city' }])).toBeUndefined()
    expect(drillPoint([], [{ field: 's.region' }])).toBeUndefined()
    expect(drillPoint([geo], undefined)).toBeUndefined()
  })

  it('goes down one level per value and up again', () => {
    const p = drillPoint([geo], [{ field: 's.region' }])
    if (!p) throw new Error('no point')
    expect(levelOf(p, undefined)).toBe('s.region')
    expect(canDrillDown(p, undefined)).toBe(true)
    const one = drillDown(p, undefined, 'North')
    expect(one).toEqual({ hierarchyId: 'h1', values: ['North'] })
    expect(levelOf(p, one)).toBe('s.country')
    const two = drillDown(p, one, 'SE')
    expect(two.values).toEqual(['North', 'SE'])
    expect(levelOf(p, two)).toBe('s.city')
    expect(canDrillDown(p, two)).toBe(false)
    // At the bottom a further drill changes nothing.
    expect(drillDown(p, two, 'Umeå')).toBe(two)
    expect(drillUp(two)).toEqual({ hierarchyId: 'h1', values: ['North'] })
    expect(drillUp(one)).toBeUndefined()
    expect(drillUp(undefined)).toBeUndefined()
  })

  it('sends only plain values', () => {
    expect(drillable('North')).toBe(true)
    expect(drillable(0)).toBe(true)
    expect(drillable(false)).toBe(true)
    for (const v of ['', null, undefined, NaN, Infinity, {}, [], 'x'.repeat(1001)])
      expect(drillable(v)).toBe(false)
  })

  it('maps a block onto the level shown', () => {
    const block: DocumentBlock = {
      id: 'b1',
      type: 'table',
      kind: 'vertical',
      x: 0,
      y: 0,
      w: 1,
      h: 1,
      assignment: { fields: ['s.region', 's.total'], category: ['s.region'] },
      sorts: [{ field: 's.region', dir: 'asc' }],
    }
    const r = remapBlock(block, 's.region', 's.country')
    expect(r.assignment).toEqual({ fields: ['s.country', 's.total'], category: ['s.country'] })
    expect(r.sorts).toEqual([{ field: 's.country', dir: 'asc' }])
    expect(block.assignment?.fields).toEqual(['s.region', 's.total'])
    expect(remapBlock(block, 's.region', 's.region')).toBe(block)
  })
})
