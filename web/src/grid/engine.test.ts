import { describe, expect, it } from 'vitest'

import type { GridStep, GridStepBody } from './contract'
import { createLocalEngine } from './engine'
import { compile, FormulaError, parse } from './formula'
import { historyReducer, initialHistory } from './history'
import { fromRows } from '@/viz/result'
import { at } from '@/grid/util'

const base = fromRows(
  [
    { name: 'Region', type: 'string' },
    { name: 'Revenue', type: 'integer' },
    { name: 'Date', type: 'date' },
  ],
  [
    ['N', 50, '2026-01-15'],
    ['N', 300, '2026-02-10'],
    ['S', 700, '2026-02-20'],
    ['S', 100, '2026-03-01'],
    ['E', 900, '2026-03-05'],
  ],
)
const step = (s: GridStepBody, i = 1): GridStep => ({ ...s, id: `s${i}`, enabled: true })
const run = (...steps: GridStepBody[]) =>
  createLocalEngine(base).run({
    source: { kind: 'sample', id: 'x' },
    steps: steps.map((s, i) => step(s, i)),
  })
const col = (r: Awaited<ReturnType<typeof run>>, name: string) =>
  r.result.data[r.result.columns.findIndex((c) => c.name === name)]

const scope = {
  rowCount: 3,
  columnNames: ['A', 'B'],
  column: (n: string) => ({ A: [1, 2, 3], B: [10, 0, null] })[n as 'A'],
}
const ev = (f: string) => compile(f, scope).evaluate()

describe('formulas', () => {
  it('does arithmetic with precedence, percent and text join', () => {
    expect(ev('=1 + 2 * 3').values[0]).toBe(7)
    expect(ev('[A] * 50%').values).toEqual([0.5, 1, 1.5])
    expect(ev('2 ^ 3 ^ 2').values[0]).toBe(512)
    expect(ev('"a" & [A]').values[0]).toBe('a1')
  })
  it('treats bare words as columns and blank as blank', () => {
    expect(ev('A + B').values).toEqual([11, 2, null])
  })
  it('reports division by zero per cell and recovers with IFERROR', () => {
    const r = ev('[A] / [B]')
    expect(r.errors).toBe(1)
    expect(ev('IFERROR([A] / [B], -1)').values).toEqual([0.1, -1, -1])
  })
  it('computes aggregates and per-group aggregates', () => {
    expect(ev('SUM([A])').values).toEqual([6, 6, 6])
    expect(ev('[A] / SUM([A])').values[2]).toBe(0.5)
  })
  it('gives helpful errors with suggestions', () => {
    expect(() => ev('SUMM([A])')).toThrow(/Did you mean SUM/)
    expect(() => ev('[Aa]')).toThrow(/Did you mean \[A\]/)
    expect(() => ev('IF([A]')).toThrow(FormulaError)
    expect(() => ev('ROUND()')).toThrow(/expects 1 to 2/)
    expect(() => parse('1 +')).toThrow(/ends too early/)
  })
  it('is lazy in IF and does not interpolate anything', () => {
    expect(ev('IF([A] > 1, "big", [A] / 0)').values.slice(1)).toEqual(['big', 'big'])
    expect(() => ev('[A]; DROP TABLE x')).toThrow(FormulaError)
  })
})

describe('grid steps', () => {
  it('sums by group with a grand total', async () => {
    const r = await run({
      kind: 'summarize',
      by: ['Region'],
      aggregates: [{ fn: 'sum', column: 'Revenue', as: 'Total' }],
      grandTotal: true,
    })
    expect(col(r, 'Region')).toEqual(['N', 'S', 'E', 'Total'])
    expect(col(r, 'Total')).toEqual([350, 800, 900, 2050])
  })
  it('thresholds into groups, then aggregates per group', async () => {
    const r = await run(
      { kind: 'bucket', column: 'Revenue', name: 'Band', method: 'edges', edges: [100, 500] },
      {
        kind: 'summarize',
        by: ['Band'],
        aggregates: [{ fn: 'count', column: 'Revenue', as: 'Orders' }],
      },
    )
    expect(col(r, 'Band')).toEqual(['<100', '100–500', '500+'])
    expect(col(r, 'Orders')).toEqual([1, 2, 2])
  })
  it('buckets by width and quantile', async () => {
    expect(
      col(
        await run({ kind: 'bucket', column: 'Revenue', name: 'B', method: 'width', width: 500 }),
        'B',
      ),
    ).toEqual(['0–500', '0–500', '500–1000', '0–500', '500–1000'])
    const q = await run({
      kind: 'bucket',
      column: 'Revenue',
      name: 'B',
      method: 'quantile',
      quantiles: 2,
    })
    expect(new Set(col(q, 'B'))).toEqual(new Set(['Q1', 'Q2']))
  })
  it('keeps groups whose total passes a threshold (HAVING)', async () => {
    const r = await run(
      {
        kind: 'summarize',
        by: ['Region'],
        aggregates: [{ fn: 'sum', column: 'Revenue', as: 'Total' }],
      },
      { kind: 'filter', column: 'Total', op: '>', value: 500 },
    )
    expect(col(r, 'Region')).toEqual(['S', 'E'])
  })
  it('flags rows against their group and keeps top N per group', async () => {
    const f = await run({
      kind: 'formula',
      name: 'Below',
      formula: '[Revenue] < GROUPAVG([Revenue], [Region])',
    })
    expect(col(f, 'Below')).toEqual([true, false, false, true, false])
    const t = await run({ kind: 'topn', column: 'Revenue', n: 1, dir: 'top', by: 'Region' })
    expect(col(t, 'Revenue')).toEqual([300, 700, 900])
  })
  it('creates manual and conditional groups', async () => {
    const g = await run({
      kind: 'group',
      column: 'Region',
      name: 'Zone',
      groups: [{ label: 'Nordic', values: ['N', 'S'] }],
      other: 'Rest',
    })
    expect(col(g, 'Zone')).toEqual(['Nordic', 'Nordic', 'Nordic', 'Nordic', 'Rest'])
    const c = await run({
      kind: 'cases',
      name: 'Tier',
      cases: [{ when: '[Revenue] >= 700', label: 'High' }],
      otherwise: 'Low',
    })
    expect(col(c, 'Tier')).toEqual(['Low', 'Low', 'High', 'Low', 'High'])
  })
  it('runs quick calculations and pivots', async () => {
    const q = await run({ kind: 'quick', calc: 'running_sum', column: 'Revenue', name: 'Run' })
    expect(col(q, 'Run')).toEqual([50, 350, 1050, 1150, 2050])
    const p = await run({
      kind: 'pivot',
      rows: ['Region'],
      columns: ['Date'],
      value: { fn: 'sum', column: 'Revenue' },
      show: 'pct_total',
      totals: true,
    })
    expect(p.result.columns.at(-1)?.name).toBe('Total')
    expect(col(p, 'Total')?.at(-1)).toBe(1)
  })
  it('stops at a failing step and reports it', async () => {
    const r = await run(
      { kind: 'formula', name: 'x', formula: 'NOPE([Revenue])' },
      { kind: 'sort', column: 'Revenue', dir: 'asc' },
    )
    expect(r.error?.stepId).toBe('s0')
    expect(r.result.columns).toHaveLength(3)
  })
  it('pages results', async () => {
    const r = await createLocalEngine(base).run({
      source: { kind: 'sample', id: 'x' },
      steps: [],
      offset: 1,
      limit: 2,
    })
    expect(r.totalRows).toBe(5)
    expect(r.result.rowCount).toBe(2)
  })
})

describe('history', () => {
  it('undoes, redoes, reorders and toggles', () => {
    let s = historyReducer(initialHistory, {
      type: 'add',
      id: 'a',
      step: { kind: 'hide', column: 'x' },
    })
    s = historyReducer(s, { type: 'add', id: 'b', step: { kind: 'hide', column: 'y' } })
    s = historyReducer(s, { type: 'move', id: 'b', by: -1 })
    expect(s.steps.map((x) => x.id)).toEqual(['b', 'a'])
    s = historyReducer(s, { type: 'toggle', id: 'a' })
    expect(at(s.steps, 1).enabled).toBe(false)
    s = historyReducer(historyReducer(s, { type: 'undo' }), { type: 'undo' })
    expect(s.steps.map((x) => x.id)).toEqual(['a', 'b'])
    expect(historyReducer(s, { type: 'redo' }).steps.map((x) => x.id)).toEqual(['b', 'a'])
  })
})
