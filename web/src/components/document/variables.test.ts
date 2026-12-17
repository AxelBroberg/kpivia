// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { describe, expect, it } from 'vitest'

import type { QueryResult } from '@/viz/types'

import {
  addDocumentVariable,
  assignObject,
  deleteVariable,
  emptyDocument,
  findBlock,
  addBlock,
  renameDocumentVariable,
  type DocumentDefinition,
} from './model'
import {
  checkFormula,
  itemVariables,
  nameProblem,
  renameVariable,
  updateVariable,
  variableItem,
  withVariables,
  type Variable,
} from './variables'

const result: QueryResult = {
  columns: [
    { name: 'region', type: 'string', label: 'Region', semantic: { role: 'dimension' } },
    { name: 'revenue', type: 'decimal', label: 'Revenue', semantic: { role: 'measure' } },
    { name: 'units', type: 'integer', label: 'Units', semantic: { role: 'measure' } },
  ],
  data: [
    ['north', 'south', 'east'],
    [100, 60, 30],
    [4, 3, 0],
  ],
  rowCount: 3,
  truncated: false,
}

const v = (id: string, name: string, formula: string): Variable => ({ id, name, formula })
const col = (r: QueryResult, name: string) => r.data[r.columns.findIndex((c) => c.name === name)]

describe('evaluating variables', () => {
  it('evaluates a row-level formula over the result rows, by column name or label', () => {
    const out = withVariables(result, [v('a', 'Price', '[revenue] / [units]')], ['a'])
    expect(out.errors.size).toBe(0)
    // Division by zero is empty, not a crash.
    expect(col(out.result, 'v:a')).toEqual([25, 20, null])
    const col2 = out.result.columns.at(-1)
    expect(col2).toMatchObject({ name: 'v:a', label: 'Price', semantic: { role: 'measure' } })
    const byLabel = withVariables(result, [v('a', 'Price', '[Revenue] / [Units]')], ['a'])
    expect(col(byLabel.result, 'v:a')).toEqual([25, 20, null])
  })

  it('supports SUM, AVG, MIN, MAX and COUNT as aggregates over the whole result', () => {
    const vars = [
      v('s', 'Total', 'SUM([revenue])'),
      v('a', 'Mean', 'AVG([revenue])'),
      v('lo', 'Low', 'MIN([revenue])'),
      v('hi', 'High', 'MAX([revenue])'),
      v('n', 'Rows', 'COUNT([revenue])'),
      v('share', 'Share', '[revenue] / SUM([revenue])'),
    ]
    const out = withVariables(result, vars, ['s', 'a', 'lo', 'hi', 'n', 'share'])
    expect(out.errors.size).toBe(0)
    expect(col(out.result, 'v:s')).toEqual([190, 190, 190])
    expect(col(out.result, 'v:a')?.[0]).toBeCloseTo(63.333, 2)
    expect(col(out.result, 'v:lo')).toEqual([30, 30, 30])
    expect(col(out.result, 'v:hi')).toEqual([100, 100, 100])
    expect(col(out.result, 'v:n')).toEqual([3, 3, 3])
    expect([...out.aggregates].sort()).toEqual(['a', 'hi', 'lo', 'n', 's'])
    expect(col(out.result, 'v:share')?.[0]).toBeCloseTo(100 / 190)
  })

  it('lets a formula read another variable by name', () => {
    const vars = [v('p', 'Price', '[revenue] / [units]'), v('d', 'Double', '[Price] * 2')]
    const out = withVariables(result, vars, ['d'])
    expect(out.errors.size).toBe(0)
    expect(col(out.result, 'v:d')).toEqual([50, 40, null])
  })

  it('reports an unknown column, a syntax error and a circle without throwing', () => {
    const vars = [
      v('bad', 'Bad', '[nope] + 1'),
      v('syn', 'Syntax', '[revenue] +'),
      v('c1', 'First', '[Second] + 1'),
      v('c2', 'Second', '[First] + 1'),
      v('dep', 'Dependent', '[Bad] * 2'),
    ]
    const out = withVariables(result, vars, ['bad', 'syn', 'c1', 'dep'])
    expect(out.errors.get('bad')?.message).toMatch(/nope/)
    expect(out.errors.get('syn')?.message).toBeTruthy()
    expect(out.errors.get('c1')?.message).toMatch(/refers to itself/)
    expect(out.errors.get('dep')?.message).toMatch(/Bad/)
    // The block keeps its shape: the failed columns are empty.
    expect(col(out.result, 'v:bad')).toEqual([null, null, null])
    expect(out.result.columns).toHaveLength(3 + 4)
  })

  it('never evaluates code: script-like text is only a syntax or name error', () => {
    const g = globalThis as unknown as { pwned?: boolean }
    const out = withVariables(
      result,
      [
        v('x', 'X', '(() => { globalThis.pwned = true })()'),
        v('y', 'Y', 'constructor("return 1")()'),
      ],
      ['x', 'y'],
    )
    expect(out.errors.size).toBe(2)
    expect(g.pwned).toBeUndefined()
  })

  it('leaves the result alone when no variable is used', () => {
    const out = withVariables(result, [v('a', 'A', '1')], [])
    expect(out.result).toBe(result)
  })

  it('does not change result columns that share a name with a variable', () => {
    const out = withVariables(result, [v('a', 'revenue', '[units]')], ['a'])
    expect(col(out.result, 'revenue')).toEqual([100, 60, 30])
  })
})

describe('checking a formula', () => {
  const vars = [v('p', 'Price', '[revenue] / [units]')]
  it('accepts valid formulas and says whether they aggregate', () => {
    expect(checkFormula('[Revenue] * 2', vars, undefined, result)).toMatchObject({
      ok: true,
      aggregate: false,
    })
    expect(checkFormula('SUM([Revenue])', vars, undefined, result)).toMatchObject({
      ok: true,
      aggregate: true,
    })
  })
  it('gives the position of a syntax error', () => {
    const s = checkFormula('[Revenue] +', vars, undefined, result)
    expect(s.ok).toBe(false)
    if (!s.ok) expect(s.message).toBeTruthy()
  })
  it('checks only the syntax without a result', () => {
    expect(checkFormula('[Whatever] + 1', vars, undefined).ok).toBe(true)
    expect(checkFormula('((', vars, undefined).ok).toBe(false)
  })
  it('reports unknown names and self reference against a result', () => {
    const unknown = checkFormula('[Nope]', vars, undefined, result)
    expect(unknown.ok).toBe(false)
    const self = checkFormula('[Price] + 1', vars, 'p', result)
    expect(self.ok).toBe(false)
  })
  it('refuses a formula over the limit', () => {
    expect(checkFormula('1+'.repeat(1001), vars, undefined, result).ok).toBe(false)
  })
})

describe('variable edits', () => {
  it('validates names like the server does', () => {
    const vars = [v('a', 'Margin', '1')]
    expect(nameProblem('', vars)).toBe('empty')
    expect(nameProblem('a[b]', vars)).toBe('brackets')
    expect(nameProblem(' pad', vars)).toBe('padded')
    expect(nameProblem('margin', vars)).toBe('taken')
    expect(nameProblem('Margin', vars, 'a')).toBeUndefined()
    expect(nameProblem('x'.repeat(201), vars)).toBe('long')
  })

  it('renames a variable and the references to it in other formulas', () => {
    const vars = [v('a', 'Margin', '[revenue] - 1'), v('b', 'Double', '[margin] * 2')]
    const next = renameVariable(vars, 'a', 'Profit')
    expect(next[0]?.name).toBe('Profit')
    expect(next[1]?.formula).toBe('[Profit] * 2')
    expect(renameVariable(vars, 'a', 'Double')).toEqual(vars)
  })

  it('updates a formula and ignores one that is too long or a taken name', () => {
    const vars = [v('a', 'A', '1'), v('b', 'B', '2')]
    expect(updateVariable(vars, 'a', { formula: '3' })[0]?.formula).toBe('3')
    expect(updateVariable(vars, 'a', { name: 'B' })).toEqual(vars)
    expect(updateVariable(vars, 'a', { formula: 'x'.repeat(2001) })).toEqual(vars)
  })

  it('finds the variables a block uses', () => {
    const vars = [v('a', 'A', '1'), v('b', 'B', '2')]
    expect(itemVariables(['region', variableItem('b'), 'v:gone'], vars)).toEqual([vars[1]])
  })
})

describe('variables in the document model', () => {
  function withBlock(): { d: DocumentDefinition; id: string } {
    let d: DocumentDefinition = {
      ...emptyDocument(),
      queries: [{ id: 'q1', name: 'Sales', query: { kind: 'semantic' } }],
    }
    const added = addBlock(d, 'r1', { type: 'table', kind: 'vertical' })
    d = added.definition
    return { d, id: added.id ?? '' }
  }

  it('adds, renames and deletes a variable', () => {
    const r = addDocumentVariable(emptyDocument(), 'Margin', '[a] - [b]')
    expect(r.id).toBe('v1')
    expect(r.definition.variables).toEqual([{ id: 'v1', name: 'Margin', formula: '[a] - [b]' }])
    expect(addDocumentVariable(r.definition, 'margin', '1').id).toBeUndefined()
    const renamed = renameDocumentVariable(r.definition, 'v1', 'Profit')
    expect(renamed.variables?.[0]?.name).toBe('Profit')
    expect(deleteVariable(renamed, 'v1').variables).toBeUndefined()
  })

  it('puts a variable in a block as a calculated column, and a block without data takes the first query', () => {
    const { d, id } = withBlock()
    const added = addDocumentVariable(d, 'Margin', '[a] - [b]')
    const placed = assignObject(added.definition, 'r1', id, { variable: added.id ?? '' })
    const block = findBlock(placed.definition, 'r1', id)
    expect(block?.queryId).toBe('q1')
    expect(block?.assignment).toEqual({ fields: ['v:v1'] })
    // A second tap changes nothing.
    const again = assignObject(placed.definition, 'r1', id, { variable: 'v1' })
    expect(again.definition).toBe(placed.definition)
    // An unknown variable changes nothing.
    expect(assignObject(d, 'r1', id, { variable: 'zz' }).definition).toBe(d)
  })

  it('deleting a variable removes its columns, sorts and rankings from every block', () => {
    const { d, id } = withBlock()
    const added = addDocumentVariable(d, 'Margin', '1')
    let next = assignObject(added.definition, 'r1', id, { variable: 'v1' }).definition
    next = {
      ...next,
      reports: next.reports.map((r) => ({
        ...r,
        blocks: r.blocks.map((b) => ({
          ...b,
          sorts: [{ field: 'v:v1', dir: 'asc' as const }],
          ranking: { measure: 'v:v1', n: 3, order: 'top' as const },
        })),
      })),
    }
    const cleaned = deleteVariable(next, 'v1')
    const block = findBlock(cleaned, 'r1', id)
    expect(block?.assignment).toBeUndefined()
    expect(block?.queryId).toBeUndefined()
    expect(block?.sorts).toBeUndefined()
    expect(block?.ranking).toBeUndefined()
    expect(cleaned.variables).toBeUndefined()
  })
})
