import { describe, expect, it } from 'vitest'

import {
  addCard,
  addFilter,
  removeFilter,
  updateFilter,
  addTab,
  applyLayout,
  duplicateCard,
  emptyDefinition,
  MAX_TABS,
  removeCard,
  removeTab,
  renameTab,
  updateCard,
} from './model'

function at<T>(list: readonly T[], i = 0): T {
  const v = list[i]
  if (v === undefined) throw new Error('missing item')
  return v
}

const q = '0190f2f0-0000-7000-8000-000000000001'

describe('dashboard model', () => {
  it('stacks new cards below existing ones', () => {
    let def = emptyDefinition('Overview')
    const tab = at(def.tabs).id
    def = addCard(def, tab, { type: 'text', markdown: 'hi' })
    def = addCard(def, tab, { type: 'question', questionId: q })
    expect(def.cards.map((c) => [c.y, c.h])).toEqual([
      [0, 3],
      [3, 6],
    ])
  })

  it('duplicates, edits and removes cards', () => {
    let def = emptyDefinition('A')
    const tab = at(def.tabs).id
    def = addCard(def, tab, { type: 'text', markdown: 'one' })
    const id = at(def.cards).id
    def = duplicateCard(def, id)
    expect(def.cards).toHaveLength(2)
    expect(at(def.cards, 1).id).not.toBe(id)
    expect(at(def.cards, 1).markdown).toBe('one')
    def = updateCard(def, id, { title: 'T' })
    expect(at(def.cards).title).toBe('T')
    def = removeCard(def, id)
    expect(def.cards).toHaveLength(1)
  })

  it('applies a layout only to the given tab and keeps identity when nothing moved', () => {
    let def = emptyDefinition('A')
    const tab = at(def.tabs).id
    def = addCard(def, tab, { type: 'text', markdown: 'x' })
    const c = at(def.cards)
    expect(applyLayout(def, tab, [{ i: c.id, x: c.x, y: c.y, w: c.w, h: c.h }])).toBe(def)
    const moved = applyLayout(def, tab, [{ i: c.id, x: 2, y: 4, w: 3, h: 2 }])
    expect(at(moved.cards)).toMatchObject({ x: 2, y: 4, w: 3, h: 2 })
    expect(applyLayout(def, 'other', [{ i: c.id, x: 9, y: 9, w: 1, h: 1 }])).toBe(def)
  })

  it('manages tabs', () => {
    let def = emptyDefinition('A')
    const first = at(def.tabs).id
    expect(removeTab(def, first)).toBe(def)
    def = addTab(def, 'B')
    const second = at(def.tabs, 1).id
    def = addCard(def, second, { type: 'text', markdown: 'b' })
    def = renameTab(def, second, 'Renamed')
    expect(at(def.tabs, 1).name).toBe('Renamed')
    def = removeTab(def, second)
    expect(def.tabs).toHaveLength(1)
    expect(def.cards).toHaveLength(0)
    for (let i = 0; i < MAX_TABS + 2; i++) def = addTab(def, `t${String(i)}`)
    expect(def.tabs).toHaveLength(MAX_TABS)
  })

  it('adds, edits and removes filters', () => {
    let def = emptyDefinition('A')
    def = addFilter(def, { label: 'Region', type: 'text', op: 'eq', mappings: [] })
    const f = at(def.filters ?? [])
    expect(f.id).not.toBe('')
    def = updateFilter(def, { ...f, label: 'Country' })
    expect(at(def.filters ?? []).label).toBe('Country')
    def = removeFilter(def, f.id)
    expect(def.filters).toEqual([])
  })
})
