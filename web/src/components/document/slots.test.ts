// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { describe, expect, it } from 'vitest'

import type { DocumentBlock } from './model'
import {
  allFields,
  convertAssignment,
  putField,
  readSlots,
  removeField,
  slotsFor,
  type Classify,
} from './slots'

const classify: Classify = (_q, f) =>
  ['revenue', 'orders'].includes(f) ? 'measure' : f === 'unknown' ? undefined : 'dimension'

const block = (
  type: DocumentBlock['type'],
  kind: string,
  extra: Partial<DocumentBlock> = {},
): DocumentBlock => ({ id: 'b1', type, kind, x: 0, y: 0, w: 100, h: 100, ...extra })

describe('slotsFor', () => {
  it('names the slots each kind has', () => {
    expect(slotsFor({ type: 'table', kind: 'vertical' }).map((s) => s.id)).toEqual(['fields'])
    expect(slotsFor({ type: 'table', kind: 'cross' }).map((s) => s.id)).toEqual([
      'rows',
      'columns',
      'values',
    ])
    expect(slotsFor({ type: 'chart', kind: 'column' }).map((s) => s.id)).toEqual([
      'category',
      'series',
      'values',
    ])
    expect(slotsFor({ type: 'chart', kind: 'pie' }).map((s) => s.id)).toEqual([
      'category',
      'values',
    ])
    expect(slotsFor({ type: 'cell', kind: 'number' }).map((s) => s.id)).toEqual(['values'])
    expect(slotsFor({ type: 'cell', kind: 'formula' })).toEqual([])
  })
})

describe('putField', () => {
  it('picks the default slot by object kind', () => {
    let b = block('chart', 'column')
    b = putField(b, 'q1', 'status', { classify })
    b = putField(b, 'q1', 'revenue', { classify })
    b = putField(b, 'q1', 'region', { classify })
    expect(readSlots(b)).toEqual({
      category: ['status'],
      series: ['region'],
      values: ['revenue'],
    })
    expect(b.queryId).toBe('q1')
  })

  it('moves an object between slots and reorders inside a slot', () => {
    let b = block('table', 'cross')
    b = putField(b, 'q1', 'status', { slot: 'rows', classify })
    b = putField(b, 'q1', 'region', { slot: 'rows', classify })
    b = putField(b, 'q1', 'region', { slot: 'columns', classify })
    expect(readSlots(b)).toEqual({ rows: ['status'], columns: ['region'] })
    b = putField(b, 'q1', 'year', { slot: 'rows', index: 0, classify })
    expect(readSlots(b).rows).toEqual(['year', 'status'])
    b = putField(b, 'q1', 'year', { slot: 'rows', index: 2, classify })
    expect(readSlots(b).rows).toEqual(['status', 'year'])
  })

  it('refuses a slot that does not take the object and replaces a full single slot', () => {
    const b = block('table', 'cross')
    expect(putField(b, 'q1', 'revenue', { slot: 'rows', classify })).toBe(b)
    expect(putField(b, 'q1', 'status', { slot: 'values', classify })).toBe(b)
    expect(putField(b, 'q1', 'status', { slot: 'nope' as never, classify })).toBe(b)
    let v = putField(b, 'q1', 'revenue', { slot: 'values', classify })
    v = putField(v, 'q1', 'orders', { slot: 'values', classify })
    expect(readSlots(v).values).toEqual(['orders'])
  })

  it('accepts unknown objects anywhere and leaves a repeated tap alone', () => {
    let b = block('table', 'vertical')
    b = putField(b, 'q1', 'unknown', { classify })
    expect(putField(b, 'q1', 'unknown', { classify })).toBe(b)
    expect(allFields(b)).toEqual(['unknown'])
  })

  it('starts over for another query and ignores blocks without slots', () => {
    let b = block('table', 'vertical')
    b = putField(b, 'q1', 'status')
    b = putField(b, 'q2', 'region')
    expect(b.queryId).toBe('q2')
    expect(allFields(b)).toEqual(['region'])
    const text = block('cell', 'blank')
    expect(putField(text, 'q1', 'status')).toBe(text)
  })

  it('keeps unrelated assignment keys', () => {
    const b = block('table', 'vertical', { assignment: { a: 1 } })
    expect(putField(b, 'q1', 'status').assignment).toEqual({ a: 1, fields: ['status'] })
  })
})

describe('removeField and legacy assignments', () => {
  it('removes from any slot and drops the query when nothing is left', () => {
    let b = block('chart', 'line')
    b = putField(b, 'q1', 'status', { classify })
    b = putField(b, 'q1', 'revenue', { classify })
    b = removeField(b, 'status')
    expect(readSlots(b)).toEqual({ values: ['revenue'] })
    b = removeField(b, 'revenue')
    expect(b.assignment).toBeUndefined()
    expect(b.queryId).toBeUndefined()
    expect(removeField(b, 'zz')).toBe(b)
  })

  it('sorts an old flat `fields` list of a chart into slots by object kind', () => {
    const b = block('chart', 'column', {
      queryId: 'q1',
      assignment: { fields: ['status', 'revenue'] },
    })
    expect(readSlots(b, classify)).toEqual({ category: ['status'], values: ['revenue'] })
    expect(readSlots(b)).toEqual({ category: ['status'], series: ['revenue'] })
  })
})

describe('convertAssignment', () => {
  const vertical = block('table', 'vertical', {
    queryId: 'q1',
    assignment: { fields: ['status', 'region', 'revenue'] },
  })

  it('maps a table to a cross table: first dimension rows, second columns, measure values', () => {
    const cross = convertAssignment(vertical, { type: 'table', kind: 'cross' }, classify)
    expect(readSlots({ ...cross, kind: 'cross' })).toEqual({
      rows: ['status'],
      columns: ['region'],
      values: ['revenue'],
    })
  })

  it('maps a cross table to a chart: rows to category, columns to series, values to values', () => {
    const cross = block('table', 'cross', {
      queryId: 'q1',
      assignment: { rows: ['status'], columns: ['region'], values: ['revenue'] },
    })
    const chart = convertAssignment(cross, { type: 'chart', kind: 'column' }, classify)
    expect(chart.assignment).toEqual({
      category: ['status'],
      series: ['region'],
      values: ['revenue'],
    })
    // A chart without a series slot drops the second dimension.
    const pie = convertAssignment(cross, { type: 'chart', kind: 'pie' }, classify)
    expect(pie.assignment).toEqual({ category: ['status'], values: ['revenue'] })
  })

  it('maps a chart back to a table list and to a number cell', () => {
    const chart = block('chart', 'line', {
      queryId: 'q1',
      assignment: { category: ['status'], values: ['revenue', 'orders'] },
    })
    expect(
      convertAssignment(chart, { type: 'table', kind: 'vertical' }, classify).assignment,
    ).toEqual({
      fields: ['status', 'revenue', 'orders'],
    })
    expect(convertAssignment(chart, { type: 'cell', kind: 'number' }, classify).assignment).toEqual(
      {
        values: ['revenue'],
      },
    )
  })

  it('keeps the order between tables that list their objects and drops data for a text cell', () => {
    const ordered = block('table', 'vertical', {
      queryId: 'q1',
      assignment: { fields: ['revenue', 'status'] },
    })
    expect(
      convertAssignment(ordered, { type: 'table', kind: 'horizontal' }, classify).assignment,
    ).toEqual({
      fields: ['revenue', 'status'],
    })
    const gone = convertAssignment(ordered, { type: 'cell', kind: 'blank' }, classify)
    expect(gone.assignment).toBeUndefined()
    expect(gone.queryId).toBeUndefined()
  })
})
