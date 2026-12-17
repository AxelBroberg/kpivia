// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { mkdirSync, readFileSync, writeFileSync } from 'node:fs'
import { dirname, resolve } from 'node:path'

import { describe, expect, it } from 'vitest'

import type { Question } from '@/api/content'
import type { DashboardDefinition } from '@/components/dashboard/model'

import {
  COLUMN,
  dashboardToDocument,
  filterPrompt,
  MARGIN,
  promptDefault,
  ROW,
} from './from-dashboard'

const model = '0190f2f0-0000-7000-8000-0000000000b1'
const otherModel = '0190f2f0-0000-7000-8000-0000000000b2'
const item = {
  kind: 'question' as const,
  collectionId: null,
  description: '',
  version: 1,
  createdBy: 'u',
  updatedBy: 'u',
  createdAt: '2026-01-01T00:00:00Z',
  updatedAt: '2026-01-01T00:00:00Z',
}

const revenue: Question = {
  ...item,
  id: 'qs1',
  name: 'Revenue by month',
  definition: {
    kind: 'semantic',
    modelId: model,
    query: {
      measures: ['orders.revenue'],
      dimensions: [{ field: 'orders.ordered_at', grain: 'month' }],
      filters: [{ field: 'orders.status', op: 'eq', values: ['paid'] }],
    },
    visualisation: { type: 'line' },
  },
}
const kpi: Question = {
  ...item,
  id: 'qs2',
  name: 'Orders',
  definition: {
    kind: 'semantic',
    modelId: otherModel,
    query: { measures: ['stock.units'], dimensions: [] },
    visualisation: { type: 'kpi' },
  },
}
const sql: Question = {
  ...item,
  id: 'qs3',
  name: 'Raw',
  definition: { kind: 'sql', dataSourceId: 'ds1', sql: 'select 1 as n' },
}

const dashboard: DashboardDefinition = {
  schemaVersion: 1,
  tabs: [
    { id: 't1', name: 'Sales' },
    { id: 't2', name: 'Stock' },
  ],
  cards: [
    {
      id: 'c2',
      tab: 't1',
      type: 'question',
      questionId: 'qs2',
      title: 'Orders',
      x: 6,
      y: 0,
      w: 3,
      h: 3,
    },
    { id: 'c1', tab: 't1', type: 'question', questionId: 'qs1', x: 0, y: 0, w: 6, h: 6 },
    {
      id: 'c3',
      tab: 't1',
      type: 'text',
      title: 'Notes',
      markdown: 'Read me',
      x: 0,
      y: 6,
      w: 12,
      h: 2,
    },
    {
      id: 'c4',
      tab: 't2',
      type: 'question',
      questionId: 'qs3',
      title: 'Raw data',
      x: 0,
      y: 0,
      w: 4,
      h: 4,
    },
    { id: 'c5', tab: 't2', type: 'input_table', inputTableId: 'it1', x: 4, y: 0, w: 4, h: 4 },
  ],
  filters: [
    {
      id: 'f1',
      label: 'Region',
      type: 'text',
      op: 'in',
      default: ['north'],
      mappings: [{ modelId: model, field: 'orders.region' }],
    },
    {
      id: 'f2',
      label: 'Warehouse',
      type: 'text',
      op: 'eq',
      mappings: [{ modelId: '0190f2f0-0000-7000-8000-0000000000ff', field: 'x.y' }],
    },
  ],
  parameters: [{ id: 'p1', label: 'Growth', key: 'orders.growth', default: 1 }],
}

const questions = new Map<string, Question | undefined>([
  ['qs1', revenue],
  ['qs2', kpi],
  ['qs3', sql],
])
const run = (canAuthorSql: boolean, d = dashboard) =>
  dashboardToDocument({
    dashboard: d,
    questions,
    canAuthorSql,
    note: (s) => `skipped: ${s.map((x) => x.title).join(', ')}`,
  })

describe('dashboardToDocument', () => {
  const out = run(true)

  it('makes one canvas report per tab', () => {
    expect(out.definition.schemaVersion).toBe(1)
    expect(out.definition.reports.map((r) => [r.id, r.name, r.layout])).toEqual([
      ['r1', 'Sales', 'canvas'],
      ['r2', 'Stock', 'canvas'],
    ])
  })

  it('copies each question as a query, with the block kind of its chart type', () => {
    expect(out.definition.queries.map((q) => q.name)).toEqual([
      'Revenue by month',
      'Raw data',
      'Orders',
    ])
    const [r1] = out.definition.reports
    const line = r1?.blocks.find((b) => b.type === 'chart')
    expect(line?.kind).toBe('line')
    expect(line?.queryId).toBeDefined()
    expect(r1?.blocks.find((b) => b.kind === 'number')).toBeDefined()
    // The saved question's own filter is kept next to the prompt filter.
    const q1 = out.definition.queries[0]?.query as { filters: unknown[] }
    expect(q1.filters[0]).toEqual({ field: 'orders.status', op: 'eq', values: ['paid'] })
  })

  it('lays blocks out from the card grid positions', () => {
    const r1 = out.definition.reports[0]
    const line = r1?.blocks.find((b) => b.kind === 'line')
    expect(line?.x).toBe(MARGIN)
    // The question's name heads the card; the block takes the rest, and the width follows the columns.
    expect(r1?.blocks.find((b) => b.text === 'Revenue by month')).toMatchObject({
      x: MARGIN,
      y: MARGIN,
    })
    expect(line?.w).toBe(6 * COLUMN - 8)
    expect((line?.y ?? 0) + (line?.h ?? 0)).toBe(MARGIN + 6 * ROW - 8)
    const number = r1?.blocks.find((b) => b.kind === 'number')
    expect(number?.x).toBe(MARGIN + 6 * COLUMN)
    // A titled card gets a heading above its block.
    const heading = r1?.blocks.find((b) => b.text === 'Orders')
    expect(heading).toMatchObject({ x: number?.x, y: MARGIN })
    expect(number?.y).toBeGreaterThan(MARGIN)
    // Every coordinate is on the canvas grid.
    for (const b of r1?.blocks ?? [])
      expect([b.x % 8, b.y % 8, b.w % 8, b.h % 8]).toEqual([0, 0, 0, 0])
  })

  it('turns text cards into cells holding their text', () => {
    const text = out.definition.reports[0]?.blocks.find((b) => b.text?.includes('Read me'))
    expect(text).toMatchObject({ type: 'cell', kind: 'blank', text: 'Notes\n\nRead me' })
  })

  it('turns a filter into an optional prompt bound to the queries whose model it maps', () => {
    expect(out.prompts).toBe(1)
    expect(out.definition.prompts).toEqual([
      { id: 'p1', label: 'Region', type: 'text', optional: true, multi: true, default: ['north'] },
    ])
    const q1 = out.definition.queries[0]?.query as { filters: Record<string, unknown>[] }
    expect(q1.filters).toContainEqual({ field: 'orders.region', op: 'in', prompt: 'p1' })
    // Another model, no mapping: that query is not filtered.
    const q2 = out.definition.queries[1]?.query as { filters?: unknown[] }
    expect(q2.filters).toBeUndefined()
    expect(out.unmappedFilters).toEqual(['Warehouse'])
    expect(out.unmappedParameters).toEqual(['Growth'])
  })

  it('skips input cards and says so in a note on the report', () => {
    expect(out.skipped.map((s) => [s.cardId, s.reason])).toEqual([['c5', 'input']])
    const note = out.definition.reports[1]?.blocks.find((b) => b.text?.startsWith('skipped:'))
    expect(note?.text).toBe('skipped: ')
  })

  it('keeps SQL cards for authors and skips them without query.sql', () => {
    expect(out.definition.queries.some((q) => q.query.kind === 'sql')).toBe(true)
    const sqlBlock = out.definition.reports[1]?.blocks.find((b) => b.type === 'table')
    expect(sqlBlock?.queryId).toBe('q2')
    const without = run(false)
    expect(without.definition.queries.some((q) => q.query.kind === 'sql')).toBe(false)
    expect(without.skipped.map((s) => [s.title, s.reason])).toEqual([
      ['Raw data', 'sql'],
      ['', 'input'],
    ])
    expect(JSON.stringify(without.definition)).not.toContain('select 1')
    expect(without.definition.reports[1]?.blocks.some((b) => b.text?.includes('Raw data'))).toBe(
      true,
    )
  })

  it('skips cards whose question could not be read', () => {
    const gone = dashboardToDocument({
      dashboard,
      questions: new Map(),
      canAuthorSql: true,
    })
    expect(gone.skipped.filter((s) => s.reason === 'question')).toHaveLength(3)
    expect(gone.prompts).toBe(0)
    expect(gone.definition.prompts).toBeUndefined()
  })

  it('shares one query between cards of the same question and respects the query limit', () => {
    const twice: DashboardDefinition = {
      ...dashboard,
      cards: [
        { id: 'a', tab: 't1', type: 'question', questionId: 'qs1', x: 0, y: 0, w: 4, h: 4 },
        { id: 'b', tab: 't1', type: 'question', questionId: 'qs1', x: 4, y: 0, w: 4, h: 4 },
      ],
    }
    const r = run(true, twice)
    expect(r.definition.queries).toHaveLength(1)
    expect(r.definition.reports[0]?.blocks.map((b) => b.queryId).filter(Boolean)).toEqual([
      'q1',
      'q1',
    ])
    const many = new Map<string, Question | undefined>()
    const cards = Array.from({ length: 22 }, (_, i) => {
      many.set(`m${String(i)}`, { ...revenue, id: `m${String(i)}` })
      return {
        id: `c${String(i)}`,
        tab: 't1',
        type: 'question' as const,
        questionId: `m${String(i)}`,
        x: 0,
        y: i,
        w: 2,
        h: 1,
      }
    })
    const big = dashboardToDocument({
      dashboard: { ...dashboard, cards, filters: [] },
      questions: many,
      canAuthorSql: true,
    })
    expect(big.definition.queries).toHaveLength(20)
    expect(big.skipped.map((s) => s.reason)).toEqual(['limit', 'limit'])
  })

  it('does not change the dashboard it reads', () => {
    const before = JSON.stringify(dashboard)
    run(true)
    expect(JSON.stringify(dashboard)).toBe(before)
  })
})

describe('filter defaults', () => {
  const f = (over: Record<string, unknown>) =>
    ({ id: 'f', label: 'F', type: 'text', op: 'eq', mappings: [], ...over }) as never
  it('fits the default to the prompt type and operator or drops it', () => {
    expect(promptDefault(f({ type: 'number', default: '12' }))).toBe(12)
    expect(promptDefault(f({ type: 'number', default: 'abc' }))).toBeUndefined()
    expect(promptDefault(f({ type: 'boolean', default: 'true' }))).toBe(true)
    expect(promptDefault(f({ op: 'in', default: 'a' }))).toEqual(['a'])
    expect(promptDefault(f({ type: 'number', op: 'between', default: [1] }))).toBeUndefined()
    expect(promptDefault(f({ type: 'number', op: 'between', default: [1, 5] }))).toEqual([1, 5])
    expect(promptDefault(f({ default: undefined }))).toBeUndefined()
  })
  it('makes list operators multi prompts, never a boolean one', () => {
    expect(filterPrompt(f({ op: 'not_in' }), 'p1').multi).toBe(true)
    expect(filterPrompt(f({ type: 'boolean' }), 'p1').multi).toBeUndefined()
    expect(filterPrompt(f({ label: '  ' }), 'p9').label).toBe('p9')
  })
})

describe('golden definition', () => {
  // The same file is validated by the Go validator (internal/content/document_fixture_test.go),
  // so a converted dashboard is known to be storable. Regenerate with UPDATE_GOLDEN=1.
  it('matches the fixture the server tests validate', () => {
    const file = resolve(process.cwd(), '../internal/content/testdata/document_from_dashboard.json')
    const actual = `${JSON.stringify(dashboardToDocument({ dashboard, questions, canAuthorSql: true }).definition, null, 2)}\n`
    if (process.env.UPDATE_GOLDEN) {
      mkdirSync(dirname(file), { recursive: true })
      writeFileSync(file, actual)
    }
    expect(readFileSync(file, 'utf8')).toBe(actual)
  })
})
