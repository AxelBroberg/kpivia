// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { describe, expect, it } from 'vitest'

import { emptyDocument } from './model'
import {
  addPageFilter,
  applicableFilters,
  applyPageFilters,
  controlsFor,
  effectiveValues,
  exportPageFilters,
  pageAnswersFromSearch,
  pageFilterPayload,
  pageFiltersOf,
  removePageFilter,
  searchWithPageAnswers,
  setPageFilters,
  updatePageFilter,
  valuesSummary,
  type PageFilter,
} from './page-filters'

const region: PageFilter = {
  id: 'f1',
  field: 'sales.region',
  op: 'in',
  type: 'text',
  control: 'multiselect',
  value: ['North'],
}
const year: PageFilter = { id: 'f2', field: 'sales.year', op: 'gte', type: 'number', value: [2025] }
const span: PageFilter = {
  id: 'f3',
  field: 'sales.day',
  op: 'between',
  type: 'date',
  control: 'daterange',
}
const other: PageFilter = { id: 'f4', field: 'stock.site', op: 'eq', type: 'text', control: 'text' }
const all = [region, year, span, other]

const sales = {
  kind: 'semantic',
  measures: ['sales.total'],
  filters: [{ field: 'sales.x', op: 'eq', values: [1] }],
}

describe('page filter values', () => {
  it('uses the answer of a filter with a control, else the author value, and ignores answers that do not fit', () => {
    expect(effectiveValues(region, {})).toEqual(['North'])
    expect(effectiveValues(region, { f1: ['South', 'East'] })).toEqual(['South', 'East'])
    // A fixed filter cannot be answered.
    expect(effectiveValues(year, { f2: [1900] })).toEqual([2025])
    // The wrong type or arity falls back to the author's value, or to none.
    expect(effectiveValues(region, { f1: [3] })).toEqual(['North'])
    expect(effectiveValues(span, { f3: ['2026-01-01'] })).toBeUndefined()
    expect(effectiveValues(span, { f3: ['2026-01-01', '2026-02-01'] })).toEqual([
      '2026-01-01',
      '2026-02-01',
    ])
    expect(effectiveValues(other, {})).toBeUndefined()
  })

  it('summarises values for a chip', () => {
    expect(valuesSummary(undefined)).toBeUndefined()
    expect(valuesSummary(['a', 'b'])).toBe('a, b')
    expect(valuesSummary(['a', 'b'], true)).toBe('a – b')
    expect(valuesSummary(['a', 'b', 'c', 'd'])).toBe('a, b, c +1')
  })

  it('offers the controls that fit an operator and type', () => {
    expect(controlsFor('text', 'in')).toEqual(['multiselect'])
    expect(controlsFor('date', 'between')).toEqual(['daterange'])
    expect(controlsFor('number', 'between')).toEqual([])
    expect(controlsFor('text', 'contains')).toEqual(['dropdown', 'text'])
    expect(controlsFor('boolean', 'eq')).toEqual(['dropdown'])
  })
})

describe('applying page filters to a query', () => {
  it('adds the conditions of the filters of the query models, after its own filters, and never touches SQL or other models', () => {
    expect(applicableFilters(sales, all).map((f) => f.id)).toEqual(['f1', 'f2', 'f3'])
    expect(applicableFilters({ kind: 'sql', sql: 'select 1' }, all)).toEqual([])
    expect(applicableFilters({ kind: 'semantic', measures: ['x.y'] }, all)).toEqual([])
    const got = applyPageFilters(sales, all, { f1: ['South'] })
    expect(got.filters).toEqual([
      { field: 'sales.x', op: 'eq', values: [1] },
      { field: 'sales.region', op: 'in', values: ['South'] },
      { field: 'sales.year', op: 'gte', values: [2025] },
    ])
    // The stored query is not changed; a query nothing applies to is returned as it is.
    expect(sales.filters).toHaveLength(1)
    const stock = { kind: 'semantic', measures: ['x.y'] }
    expect(applyPageFilters(stock, all, {})).toBe(stock)
    // A model is found in dimensions, filters and sorts as well.
    expect(
      applicableFilters({ kind: 'semantic', dimensions: [{ field: 'stock.site' }] }, all),
    ).toEqual([other])
    expect(applicableFilters({ kind: 'semantic', sort: [{ field: 'stock.site' }] }, all)).toEqual([
      other,
    ])
  })

  it('sends only answers to filters with a control that apply to the query', () => {
    const answers = { f1: ['South'], f2: [1990], f3: ['2026-01-01'], f4: ['Gothenburg'] }
    expect(pageFilterPayload(sales, all, answers)).toEqual([{ id: 'f1', values: ['South'] }])
    expect(exportPageFilters(all, answers)).toEqual([
      { id: 'f1', values: ['South'] },
      { id: 'f4', values: ['Gothenburg'] },
    ])
  })
})

describe('page filter answers in the address', () => {
  it('reads and writes f.<id> entries, keeping other parameters', () => {
    const search = new URLSearchParams(
      'mode=read&f.f1=South&f.f1=East&f.f2=1990&f.f3=2026-01-01&f.f3=2026-02-01&f.f9=x',
    )
    expect(pageAnswersFromSearch(all, search)).toEqual({
      f1: ['South', 'East'],
      f3: ['2026-01-01', '2026-02-01'],
    })
    expect(searchWithPageAnswers('?mode=read&p.q=1&f.f1=old', all, { f1: ['a b'], f2: [1] })).toBe(
      '?mode=read&p.q=1&f.f1=a+b',
    )
    expect(searchWithPageAnswers('?f.f1=old', all, {})).toBe('')
  })
})

describe('page filter edits', () => {
  it('adds filters with document-unique ids and a first operator and control that fit', () => {
    let d = emptyDocument()
    d = { ...d, reports: [...d.reports, { id: 'r2', name: 'Two', layout: 'canvas', blocks: [] }] }
    const a = addPageFilter(d, 'r1', 'sales.region', 'text')
    expect(a.id).toBe('f1')
    const b = addPageFilter(a.definition, 'r2', 'sales.day', 'date')
    expect(b.id).toBe('f2')
    const first = pageFiltersOf(b.definition.reports[0])[0]
    expect(first).toEqual({
      id: 'f1',
      field: 'sales.region',
      op: 'eq',
      type: 'text',
      control: 'dropdown',
    })
    // No model part, no filter.
    expect(addPageFilter(d, 'r1', 'region', 'text').definition).toBe(d)
  })

  it('drops what no longer fits when the operator or type changes, and removes empty lists', () => {
    let d = addPageFilter(emptyDocument(), 'r1', 'sales.region', 'text').definition
    d = updatePageFilter(d, 'r1', 'f1', { value: ['North'] })
    d = updatePageFilter(d, 'r1', 'f1', { op: 'in' })
    expect(pageFiltersOf(d.reports[0])[0]).toMatchObject({
      op: 'in',
      control: 'multiselect',
      value: ['North'],
    })
    // A list value does not fit a single-value operator that takes a number.
    d = updatePageFilter(d, 'r1', 'f1', { type: 'number', field: 'sales.year' })
    expect(pageFiltersOf(d.reports[0])[0]).toMatchObject({ type: 'number', op: 'in' })
    expect(pageFiltersOf(d.reports[0])[0]?.value).toBeUndefined()
    d = updatePageFilter(d, 'r1', 'f1', { op: 'between' })
    expect(pageFiltersOf(d.reports[0])[0]?.control).toBeUndefined()
    d = updatePageFilter(d, 'r1', 'f1', { label: 'Year ' })
    expect(pageFiltersOf(d.reports[0])[0]?.label).toBe('Year ')
    d = updatePageFilter(d, 'r1', 'f1', { label: '  ' })
    expect(pageFiltersOf(d.reports[0])[0]?.label).toBeUndefined()
    d = removePageFilter(d, 'r1', 'f1')
    expect(d.reports[0]).not.toHaveProperty('pageFilters')
  })

  it('saves a filter without values the server would refuse', () => {
    const d = setPageFilters(emptyDocument(), 'r1', [
      { ...span, value: ['2026-01-01'] },
      { ...region, value: ['a'] },
    ])
    const list = pageFiltersOf(d.reports[0])
    expect(list[0]?.value).toBeUndefined()
    expect(list[1]?.value).toEqual(['a'])
  })
})
