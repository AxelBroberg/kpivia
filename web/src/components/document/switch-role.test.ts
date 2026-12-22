// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { describe, expect, it } from 'vitest'

import {
  addBlock,
  addQuery,
  assignField,
  emptyDocument,
  findBlock,
  findQuery,
  switchObjectRole,
  type BlockSpec,
  type DocumentDefinition,
} from './model'
import type { Classify } from './slots'

const classify: Classify = (_q, f) => (f === 's.region' ? 'dimension' : 'measure')

function setup(spec: BlockSpec, fields: string[]) {
  const q = addQuery(emptyDocument(), 'Sales', {
    kind: 'semantic',
    dimensions: [{ field: 's.region' }],
    measures: ['s.year', 's.amount'],
  })
  const b = addBlock(q.definition, 'r1', spec)
  const definition = fields.reduce<DocumentDefinition>(
    (d, f) => assignField(d, 'r1', b.id ?? '', q.id ?? '', f, { classify }),
    b.definition,
  )
  return { definition, queryId: q.id ?? '', blockId: b.id ?? '' }
}

describe('switchObjectRole', () => {
  it('moves a measure to the dimensions, and a chart value to a free dimension slot', () => {
    const s = setup({ type: 'chart', kind: 'column' }, ['s.region', 's.year', 's.amount'])
    const next = switchObjectRole(s.definition, s.queryId, 's.year', classify)
    expect(findQuery(next, s.queryId)?.query).toMatchObject({
      dimensions: [{ field: 's.region' }, { field: 's.year' }],
      measures: ['s.amount'],
    })
    expect(findBlock(next, 'r1', s.blockId)?.assignment).toEqual({
      category: ['s.region'],
      series: ['s.year'],
      values: ['s.amount'],
    })
  })

  it('leaves a table as it is', () => {
    const s = setup({ type: 'table', kind: 'vertical' }, ['s.region', 's.year'])
    const next = switchObjectRole(s.definition, s.queryId, 's.year', classify)
    expect(findBlock(next, 'r1', s.blockId)?.assignment).toEqual({
      fields: ['s.region', 's.year'],
    })
  })

  it('takes the object out of a number cell, which only shows values', () => {
    const s = setup({ type: 'cell', kind: 'number' }, ['s.year'])
    const next = switchObjectRole(s.definition, s.queryId, 's.year', classify)
    expect(findBlock(next, 'r1', s.blockId)?.assignment).toBeUndefined()
  })

  it('goes back to a measure', () => {
    const s = setup({ type: 'chart', kind: 'column' }, ['s.region', 's.year'])
    const there = switchObjectRole(s.definition, s.queryId, 's.year', classify)
    const asDimension: Classify = (q, f) => (f === 's.year' ? 'dimension' : classify(q, f))
    const back = switchObjectRole(there, s.queryId, 's.year', asDimension)
    expect(findQuery(back, s.queryId)?.query).toMatchObject({
      dimensions: [{ field: 's.region' }],
      measures: ['s.amount', 's.year'],
    })
    expect(findBlock(back, 'r1', s.blockId)?.assignment).toEqual({
      category: ['s.region'],
      values: ['s.year'],
    })
  })
})
