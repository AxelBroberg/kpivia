// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { describe, expect, it } from 'vitest'

import { fromPanelQuery, leafFilters, toStoredQuery, type PanelState } from '@/lib/query-panel'
import type { BuilderField } from '@/lib/query-builder'

import { emptyDocument, removeQuery, type DocumentDefinition } from './model'
import {
  addPrompt,
  answerFits,
  answersFromSearch,
  applyPrompts,
  appendPrompt,
  cascadeFilter,
  compatiblePrompts,
  eligibleParents,
  normalizeDependencies,
  pruneAnswer,
  defaultAnswers,
  MAX_PROMPTS,
  newPrompt,
  parseValue,
  promptPayload,
  promptTypeOf,
  promptUses,
  queryPromptIds,
  removePrompt,
  searchWithAnswers,
  unanswered,
  updatePrompt,
  type DocumentPrompt,
} from './prompts'

const text = (over: Partial<DocumentPrompt> = {}): DocumentPrompt => ({
  id: 'p1',
  label: 'Region',
  type: 'text',
  ...over,
})
const number = (over: Partial<DocumentPrompt> = {}): DocumentPrompt => ({
  id: 'p2',
  label: 'Year',
  type: 'number',
  optional: true,
  ...over,
})
const multi = text({ id: 'p3', label: 'Regions', multi: true })

const query = {
  kind: 'semantic',
  measures: ['sales.total'],
  filters: [
    { field: 'sales.region', op: 'eq', prompt: 'p1' },
    { field: 'sales.year', op: 'gte', prompt: 'p2' },
    { field: 'sales.area', op: 'in', prompt: 'p3' },
    { field: 'sales.kept', op: 'eq', values: ['x'] },
  ],
}

function doc(): DocumentDefinition {
  return {
    ...emptyDocument(),
    prompts: [text(), number(), multi],
    queries: [{ id: 'q1', name: 'Sales', query }],
  }
}

describe('values and answers', () => {
  it('types what is typed', () => {
    expect(parseValue('number', ' 12.5 ')).toBe(12.5)
    expect(parseValue('number', '1e999')).toBeUndefined()
    expect(parseValue('number', '')).toBeUndefined()
    expect(parseValue('date', '2026-02-03')).toBe('2026-02-03')
    expect(parseValue('date', '03/02/2026')).toBeUndefined()
    expect(parseValue('boolean', 'true')).toBe(true)
    expect(parseValue('boolean', 'yes')).toBeUndefined()
    expect(parseValue('text', 'a b')).toBe('a b')
    expect(parseValue('text', 'a'.repeat(1001))).toBeUndefined()
    expect(promptTypeOf('integer')).toBe('number')
    expect(promptTypeOf('timestamptz')).toBe('date')
    expect(promptTypeOf('string')).toBe('text')
    expect(promptTypeOf('boolean')).toBe('boolean')
  })

  it('checks answers against type and multi', () => {
    expect(answerFits(text(), ['a'])).toBe(true)
    expect(answerFits(text(), ['a', 'b'])).toBe(false)
    expect(answerFits(multi, ['a', 'b'])).toBe(true)
    expect(answerFits(text(), [])).toBe(false)
    expect(answerFits(text(), undefined)).toBe(false)
    expect(answerFits(number(), ['1'])).toBe(false)
    expect(answerFits(number(), [1])).toBe(true)
    expect(
      answerFits(
        multi,
        Array.from({ length: 1001 }, (_, i) => String(i)),
      ),
    ).toBe(false)
  })

  it('finds required prompts that lack an answer', () => {
    const ps = [text(), number(), multi]
    expect(unanswered(ps, {}).map((p) => p.id)).toEqual(['p1', 'p3'])
    expect(unanswered(ps, { p1: ['a'], p3: ['x'] })).toEqual([])
    expect(unanswered(ps, { p1: ['a'] }, new Set(['p1']))).toEqual([])
    expect(unanswered(ps, {}, new Set(['p2']))).toEqual([])
  })

  it('starts from defaults, single or multi', () => {
    const ps = [
      text({ default: 'North' }),
      number(),
      text({ id: 'p4', multi: true, default: ['a', 'b'] }),
    ]
    expect(defaultAnswers(ps)).toEqual({ p1: ['North'], p4: ['a', 'b'] })
  })

  it('reads and writes answers in the URL', () => {
    const ps = [text(), number(), multi]
    const got = answersFromSearch(
      ps,
      new URLSearchParams('p.p1=a&p.p2=7&p.p3=x&p.p3=y&p.zz=1&p.p2=bad&other=1'),
    )
    // The single prompt keeps one value; invalid entries are ignored.
    expect(got).toEqual({ p1: ['a'], p2: [7], p3: ['x', 'y'] })
    const search = searchWithAnswers('?keep=1&p.p1=old', ps, { p1: ['n'], p3: ['x', 'y'] })
    expect(new URLSearchParams(search).getAll('p.p3')).toEqual(['x', 'y'])
    expect(new URLSearchParams(search).getAll('p.p1')).toEqual(['n'])
    expect(new URLSearchParams(search).get('keep')).toBe('1')
    expect(searchWithAnswers('?p.p1=old', ps, {})).toBe('')
  })
})

describe('prompt filters of a query', () => {
  it('lists the prompts a query uses; SQL uses none', () => {
    expect([...queryPromptIds(query)].sort()).toEqual(['p1', 'p2', 'p3'])
    expect(queryPromptIds({ kind: 'sql', sql: 'select 1', filters: [{ prompt: 'p1' }] }).size).toBe(
      0,
    )
  })

  it('substitutes answers as typed filters and drops unanswered ones', () => {
    const out = applyPrompts(query, doc().prompts ?? [], { p1: ['North'], p3: ['a', 'b'] })
    expect(out.filters).toEqual([
      { field: 'sales.region', op: 'eq', values: ['North'] },
      { field: 'sales.area', op: 'in', values: ['a', 'b'] },
      { field: 'sales.kept', op: 'eq', values: ['x'] },
    ])
    const none = applyPrompts(
      { kind: 'semantic', filters: [{ field: 'a', op: 'eq', prompt: 'p1' }] },
      [text()],
      {},
    )
    expect(none).not.toHaveProperty('filters')
    // Without prompt filters the very same query is returned.
    const plain = { kind: 'semantic', filters: [{ field: 'a', op: 'eq', values: [1] }] }
    expect(applyPrompts(plain, [text()], {})).toBe(plain)
  })

  it('finds and substitutes prompts inside filter groups, dropping empty groups', () => {
    const grouped = {
      kind: 'semantic',
      measures: ['sales.total'],
      where: {
        op: 'or',
        filters: [
          { field: 'sales.region', op: 'eq', prompt: 'p1' },
          { op: 'and', filters: [{ field: 'sales.year', op: 'gte', prompt: 'p2' }] },
          { field: 'sales.kept', op: 'ends_with', values: ['x'] },
        ],
      },
    }
    expect([...queryPromptIds(grouped)].sort()).toEqual(['p1', 'p2'])
    expect(applyPrompts(grouped, doc().prompts ?? [], { p1: ['North'] }).where).toEqual({
      op: 'or',
      filters: [
        { field: 'sales.region', op: 'eq', values: ['North'] },
        { field: 'sales.kept', op: 'ends_with', values: ['x'] },
      ],
    })
    const onlyOptional = {
      kind: 'semantic',
      where: { op: 'and', filters: [{ field: 'sales.year', op: 'gte', prompt: 'p2' }] },
    }
    expect(applyPrompts(onlyOptional, [number()], {})).not.toHaveProperty('where')
    expect(promptPayload(grouped, doc().prompts ?? [], { p1: ['North'], p2: [2026] })).toHaveLength(
      2,
    )
  })

  it('sends the run endpoint only the answers of prompts the query uses', () => {
    const answers = { p1: ['North'], p2: [2026], zz: ['x'] }
    expect(promptPayload({ filters: [{ prompt: 'p1' }] }, doc().prompts ?? [], answers)).toEqual([
      { id: 'p1', values: ['North'] },
    ])
    expect(promptPayload({ filters: [{ field: 'a' }] }, doc().prompts ?? [], answers)).toEqual([])
    // An answer that does not fit is not sent.
    expect(promptPayload({ filters: [{ prompt: 'p2' }] }, [number()], { p2: ['x'] })).toEqual([])
  })
})

describe('editing prompts', () => {
  it('adds with a free id and a label, up to the limit', () => {
    const r = addPrompt(emptyDocument(), { label: ' Region ', type: 'text' })
    expect(r.definition.prompts).toEqual([{ id: 'p1', label: 'Region', type: 'text' }])
    const again = addPrompt(r.definition)
    expect(again.id).toBe('p2')
    expect(again.definition.prompts?.[1]?.label).toBe('Prompt 2')
    let d = emptyDocument()
    for (let i = 0; i < MAX_PROMPTS; i++) d = addPrompt(d).definition
    expect(d.prompts).toHaveLength(MAX_PROMPTS)
    expect(addPrompt(d).id).toBeUndefined()
    expect(newPrompt(d.prompts ?? [])).toBeUndefined()
    expect(appendPrompt(d, text({ id: 'zz' }))).toBe(d)
  })

  it('changing the type drops a default that no longer fits; multi converts it', () => {
    let d: DocumentDefinition = {
      ...emptyDocument(),
      prompts: [
        text({ default: 'a', values: { kind: 'static' as const, items: [{ value: 'a' }] } }),
      ],
    }
    d = updatePrompt(d, 'p1', { multi: true })
    expect(d.prompts?.[0]?.default).toEqual(['a'])
    d = updatePrompt(d, 'p1', { multi: false })
    expect(d.prompts?.[0]?.default).toBe('a')
    d = updatePrompt(d, 'p1', { type: 'number' })
    expect(d.prompts?.[0]).not.toHaveProperty('default')
    // A static list of text is no list of numbers.
    expect(d.prompts?.[0]).not.toHaveProperty('values')
    d = updatePrompt(d, 'p1', { type: 'boolean', multi: true })
    expect(d.prompts?.[0]?.multi).toBe(false)
    expect(updatePrompt(d, 'missing', { label: 'x' })).toBe(d)
  })

  it('deleting a prompt removes the filters that asked it', () => {
    const d = removePrompt(doc(), 'p1')
    expect(d.prompts?.map((p) => p.id)).toEqual(['p2', 'p3'])
    expect(queryPromptIds(d.queries[0]?.query ?? {})).toEqual(new Set(['p2', 'p3']))
    expect(promptUses(doc(), 'p1')).toBe(1)
    const last = removePrompt(removePrompt(removePrompt(doc(), 'p1'), 'p2'), 'p3')
    expect(last).not.toHaveProperty('prompts')
    expect(last.queries[0]?.query.filters).toEqual([
      { field: 'sales.kept', op: 'eq', values: ['x'] },
    ])
  })

  it('removing a query unsets lists of values that read from it', () => {
    const d: DocumentDefinition = {
      ...doc(),
      prompts: [text({ values: { kind: 'query', queryId: 'q1', column: 'region' } })],
    }
    expect(removeQuery(d, 'q1').prompts?.[0]).not.toHaveProperty('values')
  })

  it('offers the prompts that fit a filter', () => {
    const ps = [text(), number(), multi]
    expect(compatiblePrompts(ps, 'text', false).map((p) => p.id)).toEqual(['p1'])
    expect(compatiblePrompts(ps, 'text', true).map((p) => p.id)).toEqual(['p3'])
    expect(compatiblePrompts(ps, 'date', false)).toEqual([])
  })
})

describe('filter rows bound to a prompt', () => {
  const field = (ref: string): BuilderField => ({
    ref,
    model: 'sales',
    modelLabel: 'Sales',
    name: ref.split('.')[1] ?? ref,
    label: ref,
    kind: 'dimension',
    type: 'string',
    grains: [],
  })
  const fields = new Map([field('sales.region')].map((f) => [f.ref, f]))

  it('round trips a prompt filter through the panel state', () => {
    const q = {
      measures: ['sales.total'],
      dimensions: [],
      filters: [{ field: 'sales.region', op: 'eq', prompt: 'p1' }],
    } as never
    const state = fromPanelQuery(q)
    expect(leafFilters(state.filters)[0]?.prompt).toBe('p1')
    expect(toStoredQuery(state, fields).filters).toEqual([
      { field: 'sales.region', op: 'eq', prompt: 'p1' },
    ])
    // It is complete without typed values, and ignores them if there are some.
    const typed: PanelState = {
      ...state,
      filters: state.filters.map((f) => ({ ...f, values: ['x'] })),
    }
    expect(toStoredQuery(typed, fields).filters).toEqual([
      { field: 'sales.region', op: 'eq', prompt: 'p1' },
    ])
  })
})

describe('cascading prompts', () => {
  const list = (id: string, model: string, field: string, extra: object = {}) => ({
    id,
    label: id,
    type: 'text' as const,
    values: { kind: 'field' as const, model, field },
    ...extra,
  })
  const country = list('p1', 'sales', 'country')
  const city = list('p2', 'sales', 'city', { dependsOn: 'p1' })

  it('narrows the list by the parent answer as an equality or in filter on its field', () => {
    expect(cascadeFilter(city, [country, city], ['SE'])).toEqual({
      field: 'sales.country',
      op: 'eq',
      values: ['SE'],
    })
    const many = list('p1', 'sales', 'country', { multi: true })
    expect(cascadeFilter(city, [many, city], ['SE', "x'; DROP TABLE t;--"])).toEqual({
      field: 'sales.country',
      op: 'in',
      // Values are carried as data, never as text of a query.
      values: ['SE', "x'; DROP TABLE t;--"],
    })
  })

  it('does not narrow without a parent, a usable answer or a field list', () => {
    expect(cascadeFilter(country, [country, city], ['SE'])).toBeUndefined()
    expect(cascadeFilter(city, [country, city], undefined)).toBeUndefined()
    expect(cascadeFilter(city, [country, city], [])).toBeUndefined()
    expect(cascadeFilter(city, [country, city], [3])).toBeUndefined()
    expect(cascadeFilter(city, [{ ...country, values: undefined }, city], ['SE'])).toBeUndefined()
    expect(cascadeFilter({ ...city, dependsOn: 'zz' }, [country, city], ['SE'])).toBeUndefined()
  })

  it('offers only parents of the same model that do not already depend on the prompt', () => {
    const other = list('p3', 'hr', 'team')
    const third = list('p4', 'sales', 'shop', { dependsOn: 'p2' })
    const all = [country, city, other, third]
    expect(eligibleParents(all, country).map((p) => p.id)).toEqual([])
    expect(eligibleParents(all, city).map((p) => p.id)).toEqual(['p1'])
    expect(eligibleParents(all, third).map((p) => p.id)).toEqual(['p1', 'p2'])
    expect(eligibleParents(all, { ...city, values: undefined })).toEqual([])
  })

  it('drops a dependency when its parent goes, changes model or would loop', () => {
    expect(normalizeDependencies([city])[0]).not.toHaveProperty('dependsOn')
    const loop = [list('a', 'm', 'x', { dependsOn: 'b' }), list('b', 'm', 'y', { dependsOn: 'a' })]
    expect(normalizeDependencies(loop).filter((p) => p.dependsOn)).toHaveLength(0)
    const d = { ...emptyDocument(), prompts: [country, city] }
    expect(removePrompt(d, 'p1').prompts?.[0]).not.toHaveProperty('dependsOn')
    const moved = updatePrompt(d, 'p2', { values: { kind: 'field', model: 'hr', field: 'team' } })
    expect(moved.prompts?.[1]).not.toHaveProperty('dependsOn')
    const kept = updatePrompt(d, 'p1', { label: 'Land' })
    expect(kept.prompts?.[1]?.dependsOn).toBe('p1')
  })

  it('keeps only the answers that the narrowed list still offers', () => {
    expect(pruneAnswer(['Oslo', 'Paris'], ['Paris', 'Rome'])).toEqual(['Paris'])
    expect(pruneAnswer(['Oslo'], ['Paris'])).toEqual([])
  })
})
