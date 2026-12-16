// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { describe, expect, it } from 'vitest'

import type { GridQuery, StepDraft } from './contract'
import { buildPivot, createLocalEngine, quickFormula } from './engine'
import { compile, FormulaError, FUNCTION_DOCS, parse } from './formula'
import { fromRows } from '@/viz/result'
import { at, must } from '@/grid/util'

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

const query = (steps: StepDraft[], extra: Partial<GridQuery> = {}): GridQuery => ({
  base: { model: 'orders' } as unknown as GridQuery['base'],
  steps: steps.map((s, i) => ({ ...s, id: `s${i}` })),
  offset: 0,
  totals: false,
  explain: false,
  ...extra,
})
const run = (steps: StepDraft[], extra?: Partial<GridQuery>) =>
  createLocalEngine(base).run(query(steps, extra))
const col = (r: Awaited<ReturnType<typeof run>>, name: string) =>
  must(r.result.data[r.result.columns.findIndex((c) => c.name === name)])

const formula = (name: string, expression: string): StepDraft => ({
  op: 'formula',
  formula: { name, expression, replace: false },
})
const filter = (expression: string): StepDraft => ({ op: 'filter', filter: { expression } })
const group = (
  by: string[],
  aggregates: { name: string; expression: string }[],
  subtotals = false,
): StepDraft => ({ op: 'group', group: { by, aggregates, subtotals } })
const bucket = (b: Parameters<typeof mkBucket>[0]): StepDraft => mkBucket(b)
function mkBucket(b: NonNullable<StepDraft['bucket']>): StepDraft {
  return { op: 'bucket', bucket: b }
}

const scope = {
  rowCount: 3,
  columnNames: ['A', 'B', 'G', 'T'],
  column: (n: string) =>
    ({
      A: [1, 2, 3],
      B: [10, 0, null],
      G: ['x', 'y', 'x'],
      T: [3, 1, 2],
    })[n as 'A'],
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
  it('gives NULL for division by zero and recovers with IFERROR', () => {
    const r = ev('[A] / [B]')
    expect(r.errors).toBe(0)
    expect(r.values).toEqual([0.1, null, null])
    expect(ev('IFERROR([A] / [B], -1)').values).toEqual([0.1, -1, -1])
  })
  it('compares with NULL as NULL', () => {
    expect(ev('[B] > 5').values).toEqual([true, false, null])
    expect(ev('[B] = NULL').values).toEqual([null, null, null])
    expect(ev('ISBLANK([B])').values).toEqual([false, false, true])
  })
  it('supports AND, OR and NOT operators next to the functions', () => {
    expect(ev('A > 1 AND A < 3').values).toEqual([false, true, false])
    expect(ev('A = 1 OR A = 3 AND B = 0').values).toEqual([true, false, null])
    expect(ev('NOT A = 2').values).toEqual([true, false, true])
    expect(ev('not (A > 1)').values).toEqual([true, false, false])
    expect(ev('AND(A > 1, A < 3)').values).toEqual([false, true, false])
    expect(ev('[B] > 5 OR [A] = 3').values).toEqual([true, false, true])
    expect(ev('[B] > 5 AND [A] = 3').values).toEqual([false, false, null])
  })
  it('computes whole-table aggregates and BY aggregates', () => {
    expect(ev('SUM([A])').values).toEqual([6, 6, 6])
    expect(ev('[A] / SUM([A])').values[2]).toBe(0.5)
    expect(ev('SUM(A BY G)').values).toEqual([4, 2, 4])
    expect(ev('AVERAGE(A BY G)').values).toEqual([2, 2, 2])
    expect(ev('AVG(A)').values[0]).toBe(2)
    expect(ev('COUNT()').values[0]).toBe(3)
    expect(ev('COUNT(B BY G)').values).toEqual([1, 1, 1])
    expect(ev('COUNTD(G)').values[0]).toBe(2)
    expect(ev('MAX(A BY G)').values).toEqual([3, 2, 3])
    expect(ev('MEDIAN(A)').values[0]).toBe(2)
    expect(ev('SHARE(A BY G)').values).toEqual([0.25, 1, 0.75])
    expect(ev('SHARE(A)').values[2]).toBe(0.5)
  })
  it('computes conditional aggregates', () => {
    expect(ev('SUMIFS(A, G = "x")').values).toEqual([4, 4, 4])
    expect(ev('SUMIFS(A, G = "x", A > 1)').values[0]).toBe(3)
    expect(ev('COUNTIFS(G = "x")').values[0]).toBe(2)
    expect(ev('AVERAGEIFS(A, G = "x")').values[0]).toBe(2)
    expect(ev('MAXIFS(A, G = "x")').values[0]).toBe(3)
    expect(ev('MINIFS(A, G = "x")').values[0]).toBe(1)
    expect(ev('SUMIFS(A, A > 1 BY G)').values).toEqual([3, 2, 3])
  })
  it('runs window functions with ORDER BY and BY', () => {
    expect(ev('RUNNING_SUM(A)').values).toEqual([1, 3, 6])
    expect(ev('RUNNING_SUM(A ORDER BY T)').values).toEqual([6, 2, 5])
    expect(ev('RUNNING_SUM(A ORDER BY T BY G)').values).toEqual([4, 2, 3])
    expect(ev('RANK(A BY G)').values).toEqual([2, 1, 1])
    expect(ev('LAG(A, 1)').values).toEqual([null, 1, 2])
    expect(ev('LAG(A, 1 ORDER BY T)').values).toEqual([3, null, 2])
    expect(ev('PREVIOUS(A BY G)').values).toEqual([null, null, 1])
    expect(ev('MOVING_AVG(A, 2 ORDER BY T)').values).toEqual([2, 2, 2.5])
    expect(ev('QUANTILE_BUCKET(A, 2)').values).toEqual(['Q1', 'Q2', 'Q2'])
  })
  it('buckets numbers and picks values', () => {
    expect(ev('BUCKET(A, 2, 3)').values).toEqual(['under 2', '2 to 3', '3 and over'])
    expect(ev('IFS(A < 2, "lo", A < 3, "mid", TRUE, "hi")').values).toEqual(['lo', 'mid', 'hi'])
    expect(ev('SWITCH(G, "x", 1, 2)').values).toEqual([1, 2, 1])
  })
  it('gives helpful errors with positions and suggestions', () => {
    expect(() => ev('SUMM([A])')).toThrow(/Did you mean SUM/)
    expect(() => ev('[Aa]')).toThrow(/Did you mean \[A\]/)
    expect(() => ev('IF([A]')).toThrow(FormulaError)
    expect(() => ev('ROUND()')).toThrow(/expects 1 to 2/)
    expect(() => ev('SQRT(1 BY G)')).toThrow(/does not take BY/)
    expect(() => parse('1 +')).toThrow(/ends too early/)
    try {
      ev('1 + SUMM(A)')
    } catch (e) {
      expect(e).toBeInstanceOf(FormulaError)
      expect((e as FormulaError).position).toBe(4)
      expect((e as FormulaError).code).toBe('unknown_function')
      expect((e as FormulaError).suggestion).toBe('SUM')
    }
  })
  it('is lazy in IF and does not interpolate anything', () => {
    expect(ev('IF([A] > 1, "big", [A] / 0)').values.slice(1)).toEqual(['big', 'big'])
    expect(() => ev('[A]; DROP TABLE x')).toThrow(FormulaError)
  })
  it('documents the BY syntax and hides aliases', () => {
    expect(FUNCTION_DOCS.find((d) => d.name === 'SUM')?.signature).toBe('SUM(column [BY group, …])')
    expect(FUNCTION_DOCS.some((d) => d.name === 'AVG')).toBe(false)
  })
})

describe('grid steps', () => {
  it('adds, replaces and filters', async () => {
    const r = await run([
      formula('Double', 'Revenue * 2'),
      { op: 'formula', formula: { name: 'Double', expression: 'Revenue * 3', replace: true } },
      filter('Region = "S" OR Double > 2000'),
    ])
    expect(col(r, 'Double')).toEqual([2100, 300, 2700])
    expect(r.steps.map((s) => [s.status, s.rowCount])).toEqual([
      ['ok', 5],
      ['ok', 5],
      ['ok', 3],
    ])
    expect(r.columns.find((c) => c.name === 'Double')).toMatchObject({
      origin: 'formula',
      stepId: 's1',
      expression: 'Revenue * 3',
    })
    expect(r.columns.find((c) => c.name === 'Region')?.origin).toBe('base')
  })
  it('skips disabled steps', async () => {
    const r = await run([{ ...formula('X', 'Revenue'), disabled: true }, formula('Y', 'Revenue')])
    expect(r.result.columns.map((c) => c.name)).toEqual(['Region', 'Revenue', 'Date', 'Y'])
    expect(r.steps.map((s) => s.status)).toEqual(['disabled', 'ok'])
  })
  it('sums by group with a grand total', async () => {
    const r = await run([group(['Region'], [{ name: 'Total', expression: 'SUM(Revenue)' }])], {
      totals: true,
    })
    expect(col(r, 'Region')).toEqual(['N', 'S', 'E', 'Total'])
    expect(col(r, 'Total')).toEqual([350, 800, 900, 2050])
    expect(r.rowKinds?.map((k) => k.kind)).toEqual(['data', 'data', 'data', 'grandTotal'])
    expect(r.totalRows).toBe(3)
    expect(r.columns.map((c) => [c.origin, c.isGroup])).toEqual([
      ['group', true],
      ['aggregate', undefined],
    ])
  })
  it('computes ratios of aggregates and conditional aggregates per group', async () => {
    const r = await run([
      group(
        ['Region'],
        [
          { name: 'Orders', expression: 'COUNT()' },
          { name: 'Big', expression: 'SUMIFS(Revenue, Revenue >= 300)' },
          { name: 'Avg', expression: 'SUM(Revenue) / COUNT()' },
        ],
      ),
    ])
    expect(col(r, 'Orders')).toEqual([2, 2, 1])
    expect(col(r, 'Big')).toEqual([300, 700, 900])
    expect(col(r, 'Avg')).toEqual([175, 400, 900])
  })
  it('adds subtotals per leading prefix', async () => {
    const r = await run(
      [
        formula('Year', 'YEAR(Date)'),
        formula('Month', 'MONTH(Date)'),
        group(['Month', 'Region'], [{ name: 'Total', expression: 'SUM(Revenue)' }], true),
      ],
      { totals: true },
    )
    expect(col(r, 'Total')).toEqual([50, 50, 300, 700, 1000, 100, 900, 1000, 2050])
    expect(r.rowKinds?.map((k) => k.kind)).toEqual([
      'data',
      'subtotal',
      'data',
      'data',
      'subtotal',
      'data',
      'data',
      'subtotal',
      'grandTotal',
    ])
    expect(col(r, 'Region')[1]).toBeNull()
  })
  it('thresholds into groups, then aggregates per group', async () => {
    const r = await run([
      bucket({
        name: 'Band',
        column: 'Revenue',
        method: 'edges',
        edges: { edges: [100, 500], rightClosed: false },
      }),
      group(['Band'], [{ name: 'Orders', expression: 'COUNT()' }]),
    ])
    expect(col(r, 'Band')).toEqual(['under 100', '100 to 500', '500 and over'])
    expect(col(r, 'Orders')).toEqual([1, 2, 2])
    expect(r.columns[0]).toMatchObject({ origin: 'group', isGroup: true })
  })
  it('buckets by custom labels and closed right edges', async () => {
    const r = await run([
      bucket({
        name: 'B',
        column: 'Revenue',
        method: 'edges',
        edges: { edges: [100, 500], labels: ['S', 'M', 'L'], rightClosed: true },
      }),
    ])
    expect(col(r, 'B')).toEqual(['S', 'M', 'L', 'S', 'L'])
    expect(r.columns.at(-1)).toMatchObject({ origin: 'bucket', isGroup: true })
  })
  it('buckets by width and quantile', async () => {
    const w = await run([
      bucket({ name: 'B', column: 'Revenue', method: 'width', width: { size: 500 } }),
    ])
    expect(col(w, 'B')).toEqual(['0 to 500', '0 to 500', '500 to 1000', '0 to 500', '500 to 1000'])
    const q = await run([
      bucket({ name: 'B', column: 'Revenue', method: 'quantile', quantile: { count: 2 } }),
    ])
    expect(new Set(col(q, 'B'))).toEqual(new Set(['Q1', 'Q2']))
  })
  it('creates manual, conditional, date and top-N buckets', async () => {
    const v = await run([
      bucket({
        name: 'Zone',
        column: 'Region',
        method: 'values',
        values: { groups: [{ label: 'Nordic', values: ['N', 'S'] }], otherwise: 'Rest' },
      }),
    ])
    expect(col(v, 'Zone')).toEqual(['Nordic', 'Nordic', 'Nordic', 'Nordic', 'Rest'])
    const c = await run([
      bucket({
        name: 'Tier',
        method: 'conditions',
        conditions: { tiers: [{ when: 'Revenue >= 700', label: 'High' }], otherwise: 'Low' },
      }),
    ])
    expect(col(c, 'Tier')).toEqual(['Low', 'Low', 'High', 'Low', 'High'])
    const d = await run([
      bucket({
        name: 'M',
        column: 'Date',
        method: 'dateParts',
        dateParts: { part: 'month', fiscalYearStartMonth: 1 },
      }),
    ])
    expect(col(d, 'M')).toEqual([1, 2, 2, 3, 3])
    const t = await run([
      bucket({
        name: 'Top',
        column: 'Region',
        method: 'topN',
        topN: { n: 1, by: 'SUM(Revenue)', ascending: false, otherLabel: 'Other' },
      }),
    ])
    expect(col(t, 'Top')).toEqual(['Other', 'Other', 'Other', 'Other', 'E'])
  })
  it('keeps groups whose total passes a threshold (HAVING)', async () => {
    const r = await run([
      {
        op: 'keepGroups',
        keepGroups: { by: ['Region'], condition: 'SUM(Revenue) > 500 AND COUNT() >= 2' },
      },
    ])
    expect(col(r, 'Revenue')).toEqual([700, 100])
    expect(r.result.columns).toHaveLength(3)
  })
  it('filters after a group step', async () => {
    const r = await run([
      group(['Region'], [{ name: 'Total', expression: 'SUM(Revenue)' }]),
      filter('Total > 500'),
    ])
    expect(col(r, 'Region')).toEqual(['S', 'E'])
  })
  it('flags rows against their group and keeps top N per group', async () => {
    const f = await run([formula('Below', 'Revenue < AVERAGE(Revenue BY Region)')])
    expect(col(f, 'Below')).toEqual([true, false, false, true, false])
    const t = await run([
      {
        op: 'topN',
        topN: { n: 1, rankBy: 'Revenue', by: ['Region'], ascending: false, ties: 'rowNumber' },
      },
    ])
    expect(col(t, 'Revenue')).toEqual([300, 700, 900])
    const all = await run([
      { op: 'topN', topN: { n: 2, rankBy: 'Revenue', by: [], ascending: true, ties: 'rowNumber' } },
    ])
    expect(col(all, 'Revenue')).toEqual([50, 100])
  })
  it('keeps ties with rank and exactly n with rowNumber', async () => {
    const tied = createLocalEngine(fromRows([{ name: 'v', type: 'integer' }], [[5], [5], [3], [1]]))
    const go = (ties: 'rank' | 'rowNumber') =>
      tied.run(query([{ op: 'topN', topN: { n: 1, rankBy: 'v', by: [], ascending: false, ties } }]))
    expect(at((await go('rank')).result.data, 0)).toEqual([5, 5])
    expect(at((await go('rowNumber')).result.data, 0)).toEqual([5])
  })
  it('selects, renames and reorders columns', async () => {
    const r = await run([
      { op: 'select', select: { columns: [{ name: 'Revenue', as: 'Sales' }, { name: 'Region' }] } },
    ])
    expect(r.result.columns.map((c) => c.name)).toEqual(['Sales', 'Region'])
    expect(r.columns[0]?.origin).toBe('base')
    expect(col(r, 'Sales')[0]).toBe(50)
  })
  it('sorts the final result with nulls last', async () => {
    const r = await run([formula('X', 'IF(Revenue > 100, Revenue, NULL)')], {
      sort: [{ column: 'X', desc: true }],
    })
    expect(col(r, 'X')).toEqual([900, 700, 300, null, null])
    const s = await run([], { sort: [{ column: 'Region' }, { column: 'Revenue', desc: true }] })
    expect(col(s, 'Revenue')).toEqual([900, 300, 50, 700, 100])
  })
  it('runs quick calculations', async () => {
    expect(quickFormula('running_sum', 'Revenue', { by: 'Region', order: 'Date' })).toBe(
      'RUNNING_SUM([Revenue] ORDER BY [Date] BY [Region])',
    )
    expect(quickFormula('pct_total', 'Revenue', { by: 'Region', order: 'Date' })).toBe(
      'SHARE([Revenue] BY [Region])',
    )
    expect(quickFormula('diff_prev', 'Revenue', { order: 'Date' })).toBe(
      '[Revenue] - LAG([Revenue] ORDER BY [Date])',
    )
    expect(quickFormula('pct_change', 'Revenue', { order: 'Date' })).toBe(
      '([Revenue] - LAG([Revenue] ORDER BY [Date])) / LAG([Revenue] ORDER BY [Date])',
    )
    expect(quickFormula('rank', 'Revenue', { by: 'Region' })).toBe('RANK([Revenue] BY [Region])')
    expect(quickFormula('moving_avg', 'Revenue', { order: 'Date' })).toBe(
      'MOVING_AVG([Revenue], 3 ORDER BY [Date])',
    )
    const r = await run([
      formula('Run', quickFormula('running_sum', 'Revenue', { order: 'Date' })),
      formula('Share', quickFormula('pct_total', 'Revenue', { by: 'Region' })),
      formula('Diff', quickFormula('diff_prev', 'Revenue', { order: 'Date' })),
      formula('Rank', quickFormula('rank', 'Revenue')),
    ])
    expect(col(r, 'Run')).toEqual([50, 350, 1050, 1150, 2050])
    expect(col(r, 'Share')[0]).toBeCloseTo(50 / 350)
    expect(col(r, 'Diff')).toEqual([null, 250, 400, -600, 800])
    expect(col(r, 'Rank')).toEqual([5, 3, 2, 4, 1])
  })
  it('pivots a result', () => {
    const p = buildPivot(base, {
      rows: ['Region'],
      columns: ['Date'],
      value: { fn: 'sum', column: 'Revenue' },
      show: 'pct_total',
      totals: true,
    })
    expect(p.columns.at(-1)?.name).toBe('Total')
    expect(p.data.at(-1)?.at(-1)).toBe(1)
    const flat = buildPivot(base, {
      rows: ['Region'],
      columns: [],
      value: { fn: 'avg', column: 'Revenue' },
      show: 'value',
      totals: true,
    })
    expect(flat.columns.map((c) => c.name)).toEqual(['Region', 'Revenue'])
    expect(flat.data[1]).toEqual([175, 400, 900, 2050 / 5])
  })
  it('stops at a failing step and reports it', async () => {
    const r = await run([
      formula('ok', 'Revenue'),
      formula('x', 'NOPE(Revenue)'),
      filter('Revenue > 1'),
      { ...filter('Revenue > 1'), disabled: true },
    ])
    expect(r.steps.map((s) => s.status)).toEqual(['ok', 'error', 'skipped', 'disabled'])
    expect(r.steps[1]?.error).toMatchObject({
      severity: 'error',
      code: 'unknown_function',
      field: 'expression',
      start: 0,
    })
    expect(r.result.columns.map((c) => c.name)).toEqual(['Region', 'Revenue', 'Date', 'ok'])
    const u = await run([formula('x', 'Revnue * 2')])
    expect(u.steps[0]?.error).toMatchObject({ code: 'unknown_column', suggestion: 'Revenue' })
    const g = await run([group(['Nope'], [])])
    expect(g.steps[0]?.error).toMatchObject({ code: 'unknown_column', field: 'by' })
    const dup = await run([formula('Region', 'Revenue')])
    expect(dup.steps[0]?.error?.code).toBe('step')
  })
  it('pages results', async () => {
    const r = await run([], { offset: 1, limit: 2 })
    expect(r.totalRows).toBe(5)
    expect(r.result.rowCount).toBe(2)
    expect(col(r, 'Revenue')).toEqual([300, 700])
  })
})
