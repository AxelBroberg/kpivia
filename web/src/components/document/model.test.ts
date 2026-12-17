// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { describe, expect, it } from 'vitest'

import {
  addBlock,
  addQuery,
  assignField,
  assignedFields,
  autoAssign,
  moveInStack,
  stackOrder,
  duplicateQuery,
  emptySql,
  isRunnable,
  MAX_QUERIES,
  parseQuery,
  removeQuery,
  renameQuery,
  semanticBody,
  setQuery,
  setRefreshOnOpen,
  unassignField,
  addReport,
  addSection,
  bringToFront,
  pageLayout,
  moveToSection,
  settleBlock,
  setBlockRanking,
  setBlockSort,
  setBlockSorts,
  setSectionDimension,
  setSectionSort,
  MAX_SECTIONS,
  SECTION_HEADER,
  DROP_STRIP,
  documentTree,
  duplicateBlock,
  emptyDocument,
  findBlock,
  MAX_BLOCKS,
  MAX_FORMULA,
  MAX_REPORTS,
  moveBlock,
  nextId,
  pasteBlock,
  removeBlock,
  removeReport,
  removeSection,
  renameReport,
  resizeBlock,
  sendToBack,
  setFormula,
  snap,
  toggleSectionBreak,
  turnInto,
  type DocumentDefinition,
} from './model'

const must = <T>(v: T | undefined): T => {
  if (v === undefined) throw new Error('expected a value')
  return v
}

const withBlocks = (...kinds: [string, string][]) => {
  let d = emptyDocument()
  for (const [type, kind] of kinds) {
    d = addBlock(d, 'r1', { type: type as 'table', kind }).definition
  }
  return d
}

describe('emptyDocument', () => {
  it('has one canvas report and no queries', () => {
    const d = emptyDocument()
    expect(d.schemaVersion).toBe(1)
    expect(d.queries).toEqual([])
    expect(d.reports).toHaveLength(1)
    expect(d.reports[0]).toMatchObject({ layout: 'canvas', blocks: [] })
  })
})

describe('nextId', () => {
  it('skips used ids', () => {
    expect(nextId('b', ['b1', 'b2'])).toBe('b3')
    expect(nextId('b', ['b2'])).toBe('b3')
    expect(nextId('b', ['b3', 'b2'])).toBe('b4')
    expect(nextId('b', [])).toBe('b1')
  })
})

describe('reports', () => {
  it('adds, renames and removes without mutating', () => {
    const d = emptyDocument()
    const frozen = JSON.stringify(d)
    const added = addReport(d)
    expect(JSON.stringify(d)).toBe(frozen)
    expect(added.id).toBe('r2')
    expect(added.definition.reports.map((r) => r.name)).toEqual(['Report 1', 'Report 2'])
    const renamed = renameReport(added.definition, 'r2', '  Detail  ')
    expect(renamed.reports[1]?.name).toBe('Detail')
    expect(removeReport(renamed, 'r1').reports.map((r) => r.id)).toEqual(['r2'])
  })

  it('keeps the last report and ignores empty names and unknown ids', () => {
    const d = emptyDocument()
    expect(removeReport(d, 'r1')).toBe(d)
    expect(removeReport(d, 'nope')).toBe(d)
    expect(renameReport(d, 'r1', '   ')).toBe(d)
    expect(renameReport(d, 'r1', 'Report 1')).toBe(d)
    expect(renameReport(d, 'nope', 'x')).toBe(d)
  })

  it('limits the count and name length', () => {
    let d = emptyDocument()
    for (let i = 0; i < MAX_REPORTS + 5; i++) d = addReport(d).definition
    expect(d.reports).toHaveLength(MAX_REPORTS)
    expect(new Set(d.reports.map((r) => r.id)).size).toBe(MAX_REPORTS)
    expect(renameReport(d, 'r1', 'x'.repeat(500)).reports[0]?.name).toHaveLength(200)
  })

  it('does not reuse the id of a removed report', () => {
    let d = addReport(emptyDocument()).definition
    d = addReport(d).definition
    d = removeReport(d, 'r2')
    expect(addReport(d).id).toBe('r4')
  })
})

describe('addBlock', () => {
  it('adds a valid block with geometry and growing z', () => {
    const d = withBlocks(['table', 'vertical'], ['chart', 'pie'])
    const [a, b] = d.reports[0]?.blocks ?? []
    expect(a).toMatchObject({ id: 'b1', type: 'table', kind: 'vertical', z: 0 })
    expect(b).toMatchObject({ id: 'b2', type: 'chart', kind: 'pie', z: 1 })
    for (const blk of [a, b]) {
      for (const k of ['x', 'y', 'w', 'h'] as const) {
        expect(blk?.[k]).toBeGreaterThanOrEqual(0)
      }
    }
    expect(a?.x).not.toBe(b?.x)
  })

  it('places new blocks where they do not cover an existing one', () => {
    const d = withBlocks(
      ['table', 'vertical'],
      ['cell', 'number'],
      ['chart', 'pie'],
      ['table', 'cross'],
    )
    const blocks = d.reports[0]?.blocks ?? []
    for (const a of blocks) {
      for (const b of blocks) {
        if (a === b) continue
        const apart = a.x >= b.x + b.w || b.x >= a.x + a.w || a.y >= b.y + b.h || b.y >= a.y + a.h
        expect(apart).toBe(true)
      }
    }
  })

  it('refuses a kind that does not fit the type, and unknown reports', () => {
    const d = emptyDocument()
    expect(addBlock(d, 'r1', { type: 'chart', kind: 'vertical' }).definition).toBe(d)
    expect(addBlock(d, 'nope', { type: 'table', kind: 'vertical' }).definition).toBe(d)
  })

  it('stops at the block limit', () => {
    let d = emptyDocument()
    for (let i = 0; i < MAX_BLOCKS + 3; i++) {
      d = addBlock(d, 'r1', { type: 'cell', kind: 'blank' }).definition
    }
    expect(d.reports[0]?.blocks).toHaveLength(MAX_BLOCKS)
  })

  it('accepts every kind of the validator', () => {
    let d = emptyDocument()
    const all: [string, string][] = [
      ...['vertical', 'horizontal', 'cross', 'form'].map((k): [string, string] => ['table', k]),
      ...['column', 'line', 'bar', 'area', 'combined', 'scatter', 'waterfall', 'pie'].map(
        (k): [string, string] => ['chart', k],
      ),
      ...['blank', 'number', 'formula'].map((k): [string, string] => ['cell', k]),
    ]
    for (const [type, kind] of all) {
      d = addBlock(d, 'r1', { type: type as 'table', kind }).definition
    }
    expect(d.reports[0]?.blocks).toHaveLength(15)
  })
})

describe('remove and duplicate', () => {
  it('removes a block and ignores unknown ids', () => {
    const d = withBlocks(['table', 'vertical'], ['cell', 'blank'])
    expect(removeBlock(d, 'r1', 'b1').reports[0]?.blocks.map((b) => b.id)).toEqual(['b2'])
    expect(removeBlock(d, 'r1', 'zz')).toBe(d)
  })

  it('duplicates with a new id, offset and on top, without sharing objects', () => {
    let d = withBlocks(['chart', 'line'])
    const r0 = must(d.reports[0])
    d = {
      ...d,
      reports: [{ ...r0, blocks: [{ ...must(r0.blocks[0]), assignment: { rows: ['a'] } }] }],
    }
    const r = duplicateBlock(d, 'r1', 'b1')
    expect(r.id).toBe('b2')
    const [orig, copy] = r.definition.reports[0]?.blocks ?? []
    expect(copy).toMatchObject({ kind: 'line', x: (orig?.x ?? 0) + 16, y: (orig?.y ?? 0) + 16 })
    expect(copy?.z).toBeGreaterThan(orig?.z ?? 0)
    expect(copy?.assignment).toEqual({ rows: ['a'] })
    expect(copy?.assignment).not.toBe(orig?.assignment)
    expect(duplicateBlock(d, 'r1', 'zz').definition).toBe(d)
  })

  it('pastes a block copied from another report', () => {
    const src = must(findBlock(withBlocks(['table', 'form']), 'r1', 'b1'))
    const d = addReport(emptyDocument()).definition
    const r = pasteBlock(d, 'r2', src)
    expect(r.id).toBe('b1')
    expect(findBlock(r.definition, 'r2', 'b1')).toMatchObject({ kind: 'form' })
  })
})

describe('moveBlock and resizeBlock', () => {
  const d = withBlocks(['table', 'vertical'])

  it('moves and clamps to the valid range', () => {
    expect(findBlock(moveBlock(d, 'r1', 'b1', 100.4, 50), 'r1', 'b1')).toMatchObject({
      x: 100,
      y: 50,
    })
    expect(findBlock(moveBlock(d, 'r1', 'b1', -10, 1e9), 'r1', 'b1')).toMatchObject({
      x: 0,
      y: 100000,
    })
    expect(findBlock(moveBlock(d, 'r1', 'b1', Number.NaN, 0), 'r1', 'b1')?.x).toBe(0)
  })

  it('returns the same document when nothing changes', () => {
    const b = must(findBlock(d, 'r1', 'b1'))
    expect(moveBlock(d, 'r1', 'b1', b.x, b.y)).toBe(d)
    expect(resizeBlock(d, 'r1', 'b1', b.w, b.h)).toBe(d)
    expect(moveBlock(d, 'r1', 'zz', 1, 1)).toBe(d)
  })

  it('resizes with a minimum size', () => {
    expect(findBlock(resizeBlock(d, 'r1', 'b1', 500, 300), 'r1', 'b1')).toMatchObject({
      w: 500,
      h: 300,
    })
    expect(findBlock(resizeBlock(d, 'r1', 'b1', 1, -5), 'r1', 'b1')).toMatchObject({
      w: 24,
      h: 24,
    })
  })

  it('snaps to the grid', () => {
    expect(snap(13)).toBe(16)
    expect(snap(11)).toBe(8)
    expect(snap(13, 0)).toBe(13)
    expect(snap(13, 5)).toBe(15)
  })
})

describe('z order', () => {
  const d = withBlocks(['cell', 'blank'], ['cell', 'blank'], ['cell', 'blank'])
  const z = (def: DocumentDefinition, id: string) => findBlock(def, 'r1', id)?.z

  it('brings to front and sends to back', () => {
    const front = bringToFront(d, 'r1', 'b1')
    expect(z(front, 'b1')).toBeGreaterThan(Math.max(z(front, 'b2') ?? 0, z(front, 'b3') ?? 0))
    const back = sendToBack(d, 'r1', 'b3')
    expect(z(back, 'b3')).toBeLessThan(Math.min(z(back, 'b1') ?? 0, z(back, 'b2') ?? 0))
  })

  it('is a no-op for the block already there, a lone block and unknown ids', () => {
    expect(bringToFront(d, 'r1', 'b3')).toBe(d)
    expect(sendToBack(d, 'r1', 'b1')).toBe(d)
    const one = withBlocks(['cell', 'blank'])
    expect(bringToFront(one, 'r1', 'b1')).toBe(one)
    expect(sendToBack(one, 'r1', 'b1')).toBe(one)
    expect(bringToFront(d, 'r1', 'zz')).toBe(d)
  })

  it('may go below zero', () => {
    expect(z(sendToBack(sendToBack(d, 'r1', 'b2'), 'r1', 'b3'), 'b3')).toBeLessThan(0)
  })
})

describe('turnInto', () => {
  it('changes kind within a type and keeps the assignment', () => {
    let d = withBlocks(['chart', 'column'])
    const r0 = must(d.reports[0])
    d = {
      ...d,
      reports: [{ ...r0, blocks: [{ ...must(r0.blocks[0]), assignment: { a: 1 } }] }],
    }
    const t = turnInto(d, 'r1', 'b1', { type: 'chart', kind: 'pie' })
    expect(findBlock(t, 'r1', 'b1')).toMatchObject({ kind: 'pie', assignment: { a: 1 }, x: 16 })
  })

  it('drops the assignment and formula when the type changes', () => {
    let d = withBlocks(['cell', 'formula'])
    d = setFormula(d, 'r1', 'b1', '=1+1')
    const t = turnInto(d, 'r1', 'b1', { type: 'table', kind: 'cross' })
    const b = findBlock(t, 'r1', 'b1')
    expect(b).toMatchObject({ type: 'table', kind: 'cross' })
    expect(b).not.toHaveProperty('formula')
    expect(b).not.toHaveProperty('assignment')
  })

  it('drops the formula when a formula cell becomes a number cell', () => {
    const d = setFormula(withBlocks(['cell', 'formula']), 'r1', 'b1', '=1')
    expect(
      findBlock(turnInto(d, 'r1', 'b1', { type: 'cell', kind: 'number' }), 'r1', 'b1'),
    ).not.toHaveProperty('formula')
  })

  it('refuses invalid kinds and keeps identity when unchanged', () => {
    const d = withBlocks(['table', 'vertical'])
    expect(turnInto(d, 'r1', 'b1', { type: 'chart', kind: 'vertical' })).toBe(d)
    expect(turnInto(d, 'r1', 'b1', { type: 'table', kind: 'vertical' })).toBe(d)
    expect(turnInto(d, 'r1', 'zz', { type: 'table', kind: 'form' })).toBe(d)
  })
})

describe('setFormula', () => {
  it('sets a formula on a cell and makes a formula cell', () => {
    const d = withBlocks(['cell', 'number'])
    const f = setFormula(d, 'r1', 'b1', '=Sum([Revenue])')
    expect(findBlock(f, 'r1', 'b1')).toMatchObject({ kind: 'formula', formula: '=Sum([Revenue])' })
  })

  it('ignores non-cells, unchanged values and unknown ids; truncates long ones', () => {
    const t = withBlocks(['table', 'vertical'])
    expect(setFormula(t, 'r1', 'b1', '=1')).toBe(t)
    const c = withBlocks(['cell', 'blank'])
    expect(setFormula(c, 'r1', 'b1', '')).toBe(c)
    expect(setFormula(c, 'r1', 'zz', '=1')).toBe(c)
    const long = setFormula(c, 'r1', 'b1', 'x'.repeat(MAX_FORMULA + 50))
    expect(findBlock(long, 'r1', 'b1')?.formula).toHaveLength(MAX_FORMULA)
  })
})

describe('sections and tree', () => {
  it('adds, breaks and removes sections', () => {
    const a = addSection(emptyDocument(), 'r1', ' Region ')
    expect(a.id).toBe('s1')
    expect(a.definition.reports[0]?.sections).toEqual([{ id: 's1', dimension: 'Region' }])
    const b = toggleSectionBreak(a.definition, 'r1', 's1')
    expect(b.reports[0]?.sections?.[0]?.break).toBe(true)
    expect(toggleSectionBreak(b, 'r1', 's1').reports[0]?.sections?.[0]?.break).toBe(false)
    expect(removeSection(b, 'r1', 's1').reports[0]?.sections).toEqual([])
    const d = emptyDocument()
    expect(addSection(d, 'r1', '  ').definition).toBe(d)
  })

  it('builds reports > sections > blocks ordered by z', () => {
    let d = addSection(
      withBlocks(['table', 'vertical'], ['cell', 'blank']),
      'r1',
      'Region',
    ).definition
    d = bringToFront(d, 'r1', 'b1')
    const tree = documentTree(d, 'r1')
    expect(tree?.kind).toBe('report')
    expect(tree?.children.map((c) => `${c.kind}:${c.id}`)).toEqual([
      'section:s1',
      'block:b2',
      'block:b1',
    ])
    expect(documentTree(d, 'zz')).toBeUndefined()
  })
})

describe('validator parity', () => {
  it('produces ids matching the server pattern and unique per report', () => {
    let d = emptyDocument()
    for (let i = 0; i < 20; i++) d = addBlock(d, 'r1', { type: 'cell', kind: 'blank' }).definition
    d = addReport(d).definition
    const ids = d.reports.flatMap((r) => [r.id, ...r.blocks.map((b) => b.id)])
    for (const id of ids) expect(id).toMatch(/^[a-zA-Z0-9_-]{1,64}$/)
    expect(new Set(d.reports[0]?.blocks.map((b) => b.id)).size).toBe(20)
  })
})

describe('queries', () => {
  const withBlock = () => {
    const q = addQuery(emptyDocument(), 'Sales')
    const b = addBlock(q.definition, 'r1', { type: 'table', kind: 'vertical' })
    return { d: b.definition, q: q.id ?? '', b: b.id ?? '' }
  }

  it('adds, renames, duplicates and limits queries', () => {
    let d = emptyDocument()
    const a = addQuery(d)
    d = a.definition
    expect(d.queries[0]).toMatchObject({ id: 'q1', name: 'Query 1' })
    expect(parseQuery(d.queries[0]?.query ?? {})).toMatchObject({ kind: 'semantic' })
    d = renameQuery(d, 'q1', '  Revenue  ')
    expect(d.queries[0]?.name).toBe('Revenue')
    expect(renameQuery(d, 'q1', '   ')).toBe(d)
    const copy = duplicateQuery(d, 'q1')
    expect(copy.definition.queries.map((q) => q.name)).toEqual(['Revenue', 'Revenue (copy)'])
    expect(copy.id).toBe('q2')
    let full = emptyDocument()
    for (let i = 0; i < MAX_QUERIES + 3; i++) full = addQuery(full).definition
    expect(full.queries).toHaveLength(MAX_QUERIES)
    expect(duplicateQuery(full, 'q1').definition).toBe(full)
  })

  it('stores the typed union as an opaque object and reads it back', () => {
    let d = addQuery(emptyDocument()).definition
    d = setQuery(d, 'q1', { kind: 'sql', dataSourceId: 'ds', sql: 'select 1' })
    expect(d.queries[0]?.query).toEqual({ kind: 'sql', dataSourceId: 'ds', sql: 'select 1' })
    const sql = parseQuery(d.queries[0]?.query ?? {})
    expect(sql && isRunnable(sql)).toBe(true)
    expect(isRunnable(emptySql('ds'))).toBe(false)
    d = setQuery(d, 'q1', { kind: 'semantic', measures: ['m.a'], dimensions: [], limit: 5 })
    const sem = parseQuery(d.queries[0]?.query ?? {})
    expect(sem?.kind).toBe('semantic')
    if (sem?.kind === 'semantic')
      expect(semanticBody(sem)).toEqual({ measures: ['m.a'], dimensions: [], limit: 5 })
    // A stored query without the discriminator is a semantic query.
    expect(parseQuery({ measures: ['m.a'] })?.kind).toBe('semantic')
    expect(parseQuery({ kind: 'other' })).toBeUndefined()
    expect(setRefreshOnOpen(d, 'q1', true).queries[0]?.refreshOnOpen).toBe(true)
  })

  it('assigns objects to a block and starts over for another query', () => {
    const { d, q, b } = withBlock()
    let next = assignField(d, 'r1', b, q, 'status')
    next = assignField(next, 'r1', b, q, 'revenue')
    next = assignField(next, 'r1', b, q, 'status')
    const block = findBlock(next, 'r1', b)
    expect(block?.queryId).toBe(q)
    expect(assignedFields(block ?? { assignment: undefined })).toEqual(['status', 'revenue'])

    const other = addQuery(next, 'Other')
    const switched = assignField(other.definition, 'r1', b, other.id ?? '', 'x')
    expect(assignedFields(findBlock(switched, 'r1', b) ?? {})).toEqual(['x'])
    expect(assignField(d, 'r1', b, 'missing', 'x')).toBe(d)

    const removed = unassignField(unassignField(next, 'r1', b, 'status'), 'r1', b, 'revenue')
    expect(findBlock(removed, 'r1', b)?.queryId).toBeUndefined()
    expect(findBlock(removed, 'r1', b)?.assignment).toBeUndefined()
  })

  it('assigns a measure to a number cell but no data to other cells', () => {
    const q = addQuery(emptyDocument())
    const text = addBlock(q.definition, 'r1', { type: 'cell', kind: 'blank' })
    expect(assignField(text.definition, 'r1', text.id ?? '', 'q1', 'a')).toBe(text.definition)
    const num = addBlock(q.definition, 'r1', { type: 'cell', kind: 'number' })
    const next = assignField(num.definition, 'r1', num.id ?? '', 'q1', 'revenue')
    expect(findBlock(next, 'r1', num.id ?? '')).toMatchObject({
      queryId: 'q1',
      assignment: { values: ['revenue'] },
    })
  })

  it('deleting a query clears what referred to it', () => {
    const { d, q, b } = withBlock()
    const assigned = assignField(d, 'r1', b, q, 'status')
    const gone = removeQuery(assigned, q)
    expect(gone.queries).toEqual([])
    const block = findBlock(gone, 'r1', b)
    expect(block?.queryId).toBeUndefined()
    expect(block?.assignment).toBeUndefined()
  })
})

describe('drag and drop edits', () => {
  const objects = [
    { name: 'status', kind: 'dimension' as const },
    { name: 'region', kind: 'dimension' as const },
    { name: 'revenue', kind: 'measure' as const },
    { name: 'orders', kind: 'measure' as const },
  ]
  const withQuery = () => addQuery(emptyDocument(), 'Sales').definition

  it('adds a block at a dropped position, snapped to the grid', () => {
    const r = addBlock(emptyDocument(), 'r1', { type: 'chart', kind: 'pie' }, { x: 301, y: 99 })
    expect(findBlock(r.definition, 'r1', r.id ?? '')).toMatchObject({ x: 304, y: 96 })
    const negative = addBlock(
      emptyDocument(),
      'r1',
      { type: 'cell', kind: 'number' },
      { x: -50, y: 3 },
    )
    expect(findBlock(negative.definition, 'r1', negative.id ?? '')).toMatchObject({ x: 0, y: 0 })
  })

  it('gives a new block its first dimension and first measure', () => {
    const cases: [[string, string], Record<string, string[]>][] = [
      [['table', 'vertical'], { fields: ['status', 'revenue'] }],
      [['chart', 'column'], { category: ['status'], values: ['revenue'] }],
      [['table', 'cross'], { rows: ['status'], columns: ['region'], values: ['revenue'] }],
      [['cell', 'number'], { values: ['revenue'] }],
      [['chart', 'scatter'], { category: ['status'], values: ['revenue', 'orders'] }],
    ]
    for (const [[type, kind], expected] of cases) {
      const r = addBlock(withQuery(), 'r1', { type: type as 'table', kind })
      const d = autoAssign(r.definition, 'r1', r.id ?? '', 'q1', objects)
      expect(findBlock(d, 'r1', r.id ?? '')?.assignment).toEqual(expected)
    }
  })

  it('keeps the data when a block turns into another kind and back', () => {
    const r = addBlock(withQuery(), 'r1', { type: 'table', kind: 'vertical' })
    const id = r.id ?? ''
    const classify = (_q: string, f: string) => objects.find((o) => o.name === f)?.kind
    let d = assignField(r.definition, 'r1', id, 'q1', 'status', { classify })
    d = assignField(d, 'r1', id, 'q1', 'revenue', { classify })
    d = turnInto(d, 'r1', id, { type: 'table', kind: 'cross' }, classify)
    expect(findBlock(d, 'r1', id)?.assignment).toEqual({ rows: ['status'], values: ['revenue'] })
    d = turnInto(d, 'r1', id, { type: 'chart', kind: 'bar' }, classify)
    expect(findBlock(d, 'r1', id)?.assignment).toEqual({
      category: ['status'],
      values: ['revenue'],
    })
    d = turnInto(d, 'r1', id, { type: 'table', kind: 'form' }, classify)
    expect(findBlock(d, 'r1', id)).toMatchObject({
      kind: 'form',
      queryId: 'q1',
      assignment: { fields: ['status', 'revenue'] },
    })
  })

  it('reorders the stack and renumbers z', () => {
    let d = withBlocks(['table', 'vertical'], ['chart', 'pie'], ['cell', 'blank'])
    const ids = () => stackOrder(must(d.reports[0])).map((b) => b.id)
    expect(ids()).toEqual(['b1', 'b2', 'b3'])
    d = moveInStack(d, 'r1', 'b3', 0)
    expect(ids()).toEqual(['b3', 'b1', 'b2'])
    d = moveInStack(d, 'r1', 'b3', 3)
    expect(ids()).toEqual(['b1', 'b2', 'b3'])
    expect(moveInStack(d, 'r1', 'b2', 2)).toBe(d)
    expect(moveInStack(d, 'r1', 'zz', 0)).toBe(d)
    expect(findBlock(d, 'r1', 'b3')?.z).toBe(2)
  })
})

describe('sections over a query', () => {
  const base = () => {
    const q = addQuery(emptyDocument(), 'Sales')
    let d = addSection(q.definition, 'r1', 'orders.region', q.id).definition
    d = addBlock(d, 'r1', { type: 'table', kind: 'vertical' }, { x: 16, y: 16 }, 's1').definition
    d = addBlock(d, 'r1', { type: 'cell', kind: 'blank' }, { x: 16, y: 16 }).definition
    return d
  }

  it('stores the query and the section a block repeats in, and ignores unknown ones', () => {
    const d = base()
    expect(d.reports[0]?.sections).toEqual([
      { id: 's1', dimension: 'orders.region', queryId: 'q1' },
    ])
    expect(findBlock(d, 'r1', 'b1')?.sectionId).toBe('s1')
    expect(findBlock(d, 'r1', 'b2')?.sectionId).toBeUndefined()
    const none = addBlock(d, 'r1', { type: 'cell', kind: 'blank' }, undefined, 'zz')
    expect(findBlock(none.definition, 'r1', none.id ?? '')?.sectionId).toBeUndefined()
    expect(
      addSection(d, 'r1', 'x', 'unknown').definition.reports[0]?.sections?.[1]?.queryId,
    ).toBeUndefined()
  })

  it('limits the sections of a report', () => {
    let d = emptyDocument()
    for (let i = 0; i < MAX_SECTIONS + 2; i++) d = addSection(d, 'r1', `d${String(i)}`).definition
    expect(d.reports[0]?.sections).toHaveLength(MAX_SECTIONS)
  })

  it('changes the dimension and order of a section', () => {
    let d = setSectionDimension(base(), 'r1', 's1', 'orders.country', 'q1')
    expect(d.reports[0]?.sections?.[0]?.dimension).toBe('orders.country')
    expect(setSectionDimension(d, 'r1', 's1', '  ', 'q1')).toBe(d)
    d = setSectionSort(d, 'r1', 's1', 'desc')
    expect(d.reports[0]?.sections?.[0]?.sort).toBe('desc')
    expect(
      'sort' in (setSectionSort(d, 'r1', 's1', undefined).reports[0]?.sections?.[0] ?? {}),
    ).toBe(false)
  })

  it('shows blocks under their section in the structure tree', () => {
    const tree = documentTree(base(), 'r1')
    expect(tree?.children.map((c) => `${c.kind}:${c.id}`)).toEqual(['section:s1', 'block:b2'])
    const section = tree?.children[0]
    expect(section?.children.map((c) => c.id)).toEqual(['b1'])
  })

  it('lays the bands out below the free blocks and the drop strip', () => {
    const r = must(findReportOf(base()))
    const free = pageLayout(r, { strip: false })
    expect(free.headerHeight).toBe(16 + 64 + 16)
    const lay = pageLayout(r, { strip: true })
    expect(lay.bands[0]?.top).toBe(lay.headerHeight + DROP_STRIP)
    // The band holds its block (y 16 + 220) and a 16 px margin below the header row.
    expect(lay.bands[0]?.height).toBe(SECTION_HEADER + 16 + 220 + 16)
    expect(pageLayout(r, { strip: true, repeats: { s1: 3 } }).bands[0]?.height).toBe(
      3 * (SECTION_HEADER + 16 + 220 + 16),
    )
    expect(pageLayout(r, { headerHeight: 500 }).headerHeight).toBe(500)
  })

  it('moves a block between the page and a section, keeping it on screen where it can', () => {
    let d = base()
    const lay = pageLayout(must(findReportOf(d)), { strip: true })
    // Out: below the free blocks.
    d = moveToSection(d, 'r1', 'b1', undefined)
    expect(findBlock(d, 'r1', 'b1')?.sectionId).toBeUndefined()
    expect(findBlock(d, 'r1', 'b1')?.y).toBe(88)
    expect(moveToSection(d, 'r1', 'b1', undefined)).toBe(d)
    // In: from the free area to the band; y is relative to the band's content.
    d = moveBlock(d, 'r1', 'b2', 8, lay.bands[0]?.top ? lay.bands[0].top + SECTION_HEADER + 40 : 0)
    const r = must(findReportOf(d))
    d = moveToSection(d, 'r1', 'b2', 's1', pageLayout(r, { strip: true }))
    expect(findBlock(d, 'r1', 'b2')?.sectionId).toBe('s1')
    expect(moveToSection(d, 'r1', 'b2', 'nope')).toBe(d)
  })

  it('settles a dragged free block into the band it was dropped over', () => {
    let d = base()
    const frozen = pageLayout(must(findReportOf(d)), { strip: true })
    const top = frozen.bands[0]?.top ?? 0
    d = moveBlock(d, 'r1', 'b2', 24, top + SECTION_HEADER + 24)
    const settled = settleBlock(d, 'r1', 'b2', frozen)
    const b = findBlock(settled, 'r1', 'b2')
    expect(b?.sectionId).toBe('s1')
    expect(b?.y).toBe(24)
    expect(b?.x).toBe(24)
    // Over the page header: stays free.
    const stay = moveBlock(d, 'r1', 'b2', 24, 8)
    expect(settleBlock(stay, 'r1', 'b2', frozen)).toBe(stay)
  })

  it('keeps the blocks of a removed section on the page', () => {
    const d = removeSection(base(), 'r1', 's1')
    expect(d.reports[0]?.sections).toEqual([])
    expect(findBlock(d, 'r1', 'b1')?.sectionId).toBeUndefined()
  })

  it('drops a removed query from sections', () => {
    const d = removeQuery(base(), 'q1')
    expect(d.reports[0]?.sections?.[0]?.queryId).toBeUndefined()
  })
})

describe('sorting and ranking a block', () => {
  const base = () => addBlock(emptyDocument(), 'r1', { type: 'table', kind: 'vertical' }).definition

  it('adds sorts in order, flips a direction in place and clears', () => {
    let d = setBlockSort(base(), 'r1', 'b1', 'a', 'asc')
    d = setBlockSort(d, 'r1', 'b1', 'b', 'desc')
    d = setBlockSort(d, 'r1', 'b1', 'a', 'desc')
    expect(findBlock(d, 'r1', 'b1')?.sorts).toEqual([
      { field: 'a', dir: 'desc' },
      { field: 'b', dir: 'desc' },
    ])
    d = setBlockSort(d, 'r1', 'b1', 'a', undefined)
    d = setBlockSort(d, 'r1', 'b1', 'b', undefined)
    expect('sorts' in (findBlock(d, 'r1', 'b1') ?? {})).toBe(false)
  })

  it('replaces the sorts and caps them', () => {
    const many = Array.from({ length: 14 }, (_, i) => ({
      field: `f${String(i)}`,
      dir: 'asc' as const,
    }))
    expect(findBlock(setBlockSorts(base(), 'r1', 'b1', many), 'r1', 'b1')?.sorts).toHaveLength(10)
  })

  it('sets and clears a ranking, clamping N', () => {
    let d = setBlockRanking(base(), 'r1', 'b1', { measure: 'revenue', n: 5000, order: 'top' })
    expect(findBlock(d, 'r1', 'b1')?.ranking).toEqual({ measure: 'revenue', n: 1000, order: 'top' })
    d = setBlockRanking(d, 'r1', 'b1', { measure: 'revenue', n: 0, order: 'bottom' })
    expect(findBlock(d, 'r1', 'b1')?.ranking?.n).toBe(1)
    d = setBlockRanking(d, 'r1', 'b1', undefined)
    expect('ranking' in (findBlock(d, 'r1', 'b1') ?? {})).toBe(false)
  })
})

const findReportOf = (d: DocumentDefinition) => d.reports[0]
