// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { describe, expect, it } from 'vitest'

import {
  addBlock,
  addMergeKey,
  addSection,
  assignObject,
  findBlock,
  removeMergeKey,
  removeQuery,
  renameMergeKey,
  setQuery,
  type DocumentDefinition,
} from './model'
import type { Classify } from './slots'

const sem = (...dims: string[]) => ({
  kind: 'semantic',
  measures: ['m.x'],
  dimensions: dims.map((field) => ({ field })),
})

function base(): DocumentDefinition {
  return {
    schemaVersion: 1,
    queries: [
      { id: 'q1', name: 'Sales', query: sem('region', 'year') },
      { id: 'q2', name: 'Budget', query: sem('area') },
      { id: 'q3', name: 'Stock', query: sem('site') },
    ],
    reports: [{ id: 'r1', name: 'R', layout: 'canvas', blocks: [] }],
  }
}

const classify: Classify = (_q, f) =>
  ['revenue', 'budget', 'units'].includes(f) ? 'measure' : 'dimension'

function withBlock(d: DocumentDefinition, kind = 'vertical', type: 'table' | 'chart' = 'table') {
  const r = addBlock(d, 'r1', { type, kind })
  return { d: r.definition, id: r.id ?? '' }
}

describe('merged dimension edits', () => {
  it('creates a merged dimension from fields of two queries with a unique name', () => {
    const r = addMergeKey(base(), 'Region', [
      { queryId: 'q1', field: 'region' },
      { queryId: 'q2', field: 'area' },
    ])
    expect(r.definition.mergeKeys).toHaveLength(1)
    const again = addMergeKey(r.definition, 'region', [
      { queryId: 'q1', field: 'year' },
      { queryId: 'q3', field: 'site' },
    ])
    expect(again.definition.mergeKeys?.map((k) => k.name)).toEqual(['Region', 'region 2'])
    // One query, or two fields of one query, is not a merge.
    expect(
      addMergeKey(base(), 'X', [{ queryId: 'q1', field: 'region' }]).definition.mergeKeys,
    ).toBeUndefined()
    expect(
      addMergeKey(base(), 'X', [
        { queryId: 'q1', field: 'region' },
        { queryId: 'q1', field: 'year' },
      ]).definition.mergeKeys,
    ).toBeUndefined()
  })

  it('stops at 20 merged dimensions', () => {
    let d = base()
    for (let i = 0; i < 25; i++) {
      d = addMergeKey(d, `K${String(i)}`, [
        { queryId: 'q1', field: 'region' },
        { queryId: 'q2', field: 'area' },
      ]).definition
    }
    expect(d.mergeKeys).toHaveLength(20)
  })

  it('renames and removes a merged dimension everywhere it is used', () => {
    let d = addMergeKey(base(), 'Region', [
      { queryId: 'q1', field: 'region' },
      { queryId: 'q2', field: 'area' },
    ]).definition
    const b = withBlock(d)
    d = assignObject(b.d, 'r1', b.id, { merged: 'Region' }, { classify }).definition
    d = addSection(d, 'r1', 'm:Region').definition
    const renamed = renameMergeKey(d, 'Region', 'Area')
    expect(renamed.mergeKeys?.[0]?.name).toBe('Area')
    expect(findBlock(renamed, 'r1', b.id)?.assignment).toEqual({ fields: ['m:Area'] })
    expect(renamed.reports[0]?.sections?.[0]?.dimension).toBe('m:Area')
    const removed = removeMergeKey(renamed, 'Area')
    expect(removed.mergeKeys).toEqual([])
    expect(findBlock(removed, 'r1', b.id)?.assignment).toBeUndefined()
    expect(removed.reports[0]?.sections).toEqual([])
  })

  it('drops merged dimensions when a query or its dimension goes away', () => {
    const d = addMergeKey(base(), 'Region', [
      { queryId: 'q1', field: 'region' },
      { queryId: 'q2', field: 'area' },
    ]).definition
    expect(removeQuery(d, 'q2').mergeKeys).toEqual([])
    expect(setQuery(d, 'q1', { ...sem('year'), kind: 'semantic' } as never).mergeKeys).toEqual([])
    expect(
      setQuery(d, 'q1', { ...sem('region'), kind: 'semantic' } as never).mergeKeys,
    ).toHaveLength(1)
  })
})

describe('assignObject across queries', () => {
  const merged = () =>
    addMergeKey(base(), 'Region', [
      { queryId: 'q1', field: 'region' },
      { queryId: 'q2', field: 'area' },
    ]).definition

  it('behaves as before for objects of one query', () => {
    const b = withBlock(base())
    const r = assignObject(b.d, 'r1', b.id, { queryId: 'q1', field: 'region' }, { classify })
    const r2 = assignObject(
      r.definition,
      'r1',
      b.id,
      { queryId: 'q1', field: 'revenue' },
      { classify },
    )
    const block = findBlock(r2.definition, 'r1', b.id)
    expect(block?.queryId).toBe('q1')
    expect(block?.assignment).toEqual({ fields: ['region', 'revenue'] })
    expect(r2.refused).toBeUndefined()
  })

  it('refuses an object of a second query without a merged dimension, naming the query', () => {
    const b = withBlock(merged())
    const one = assignObject(b.d, 'r1', b.id, { queryId: 'q1', field: 'region' }, { classify })
    const r = assignObject(
      one.definition,
      'r1',
      b.id,
      { queryId: 'q2', field: 'budget' },
      { classify },
    )
    expect(r.refused).toEqual({ reason: 'needsMerge', queryId: 'q2' })
    expect(r.definition).toBe(one.definition)
  })

  it('takes a measure of another query once a merged dimension is in the block', () => {
    const b = withBlock(merged())
    let d = assignObject(b.d, 'r1', b.id, { merged: 'Region' }, { classify }).definition
    d = assignObject(d, 'r1', b.id, { queryId: 'q1', field: 'revenue' }, { classify }).definition
    const r = assignObject(d, 'r1', b.id, { queryId: 'q2', field: 'budget' }, { classify })
    expect(r.refused).toBeUndefined()
    const block = findBlock(r.definition, 'r1', b.id)
    expect(block?.queryId).toBe('q1')
    expect(block?.assignment).toEqual({ fields: ['m:Region', 'revenue', 'q:q2:budget'] })
    // A query that is not merged is still refused.
    const third = assignObject(
      r.definition,
      'r1',
      b.id,
      { queryId: 'q3', field: 'units' },
      { classify },
    )
    expect(third.refused?.queryId).toBe('q3')
  })

  it('puts a merged dimension in a dimension slot and a second query measure in values on a chart', () => {
    const b = withBlock(merged(), 'column', 'chart')
    let d = assignObject(b.d, 'r1', b.id, { merged: 'Region' }, { classify }).definition
    d = assignObject(d, 'r1', b.id, { queryId: 'q2', field: 'budget' }, { classify }).definition
    d = assignObject(d, 'r1', b.id, { queryId: 'q1', field: 'revenue' }, { classify }).definition
    const block = findBlock(d, 'r1', b.id)
    expect(block?.assignment?.category).toEqual(['m:Region'])
    expect(block?.assignment?.values).toContain('q:q2:budget')
    expect(block?.assignment?.values).toContain('revenue')
  })

  it('refuses a merged dimension that does not cover the block query', () => {
    const b = withBlock(merged())
    const d = assignObject(
      b.d,
      'r1',
      b.id,
      { queryId: 'q3', field: 'site' },
      { classify },
    ).definition
    const r = assignObject(d, 'r1', b.id, { merged: 'Region' }, { classify })
    expect(r.refused).toEqual({ reason: 'needsMerge', queryId: 'q3' })
  })
})
