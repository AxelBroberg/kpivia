// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { describe, expect, it } from 'vitest'

import { applyParams, findParams } from './sql-params'

describe('findParams', () => {
  it('lists each name once, in order', () => {
    expect(findParams('select {{a}}, {{ b }}, {{a}} from t where x = {{c_1}}')).toEqual([
      'a',
      'b',
      'c_1',
    ])
  })

  it('ignores things that are not names', () => {
    expect(findParams('select {{1a}}, {{}}, { {a} }')).toEqual([])
  })
})

describe('applyParams', () => {
  it('substitutes literals for every type', () => {
    const result = applyParams('select * from t where n = {{n}} and d >= {{d}} and s = {{s}}', {
      n: { type: 'number', value: ' -4.5 ' },
      d: { type: 'date', value: '2026-01-31' },
      s: { type: 'text', value: "O'Brien" },
    })
    expect(result).toEqual({
      ok: true,
      sql: "select * from t where n = -4.5 and d >= '2026-01-31' and s = 'O''Brien'",
    })
  })

  it('never lets a value change the statement', () => {
    expect(
      applyParams('select {{n}}', { n: { type: 'number', value: '1; drop table t' } }),
    ).toEqual({
      ok: false,
      name: 'n',
      error: 'invalid',
    })
    expect(
      applyParams('select {{d}}', { d: { type: 'date', value: "2026-01-01'--" } }),
    ).toMatchObject({
      ok: false,
      error: 'invalid',
    })
    expect(
      applyParams('select {{s}}', { s: { type: 'text', value: "x\\' or 1=1 --" } }),
    ).toMatchObject({
      ok: false,
      error: 'invalid',
    })
  })

  it('reports missing values', () => {
    expect(applyParams('select {{a}}', {})).toEqual({ ok: false, name: 'a', error: 'missing' })
  })

  it('writes booleans as TRUE or FALSE and refuses anything else', () => {
    expect(applyParams('select {{b}}', { b: { type: 'boolean', value: 'true' } })).toEqual({
      ok: true,
      sql: 'select TRUE',
    })
    expect(applyParams('select {{b}}', { b: { type: 'boolean', value: '1 or 1=1' } })).toEqual({
      ok: false,
      name: 'b',
      error: 'invalid',
    })
  })

  it('leaves statements without variables alone', () => {
    expect(applyParams('select 1', {})).toEqual({ ok: true, sql: 'select 1' })
  })
})
