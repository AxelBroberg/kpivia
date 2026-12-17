// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { describe, expect, it } from 'vitest'

import type { DocumentDefinition, SqlVariable } from './model'
import { parseQuery } from './model'
import {
  promptPayload,
  promptUses,
  queryPromptIds,
  removePrompt,
  type DocumentPrompt,
} from './prompts'
import { adHocSql, previewParams, reconcileVariables, zeroValue } from './sql-variables'

const prompts: DocumentPrompt[] = [
  { id: 'p1', label: 'Year', type: 'number', default: 2026 },
  { id: 'p2', label: 'Regions', type: 'text', multi: true },
]

describe('reconcileVariables', () => {
  it('declares new names as text, keeps what was set and drops unused ones', () => {
    const min: SqlVariable = { name: 'min', type: 'number', default: 3, prompt: 'p1' }
    const out = reconcileVariables('select {{ a }}, {{min}}, {{a}}', [
      min,
      { name: 'gone', type: 'text', default: '' },
    ])
    expect(out).toEqual([{ name: 'a', type: 'text', default: '' }, min])
    expect(out?.[1]).toBe(min)
  })

  it('returns the same list when nothing changed, and nothing without variables', () => {
    const list: SqlVariable[] = [{ name: 'a', type: 'text', default: 'x' }]
    expect(reconcileVariables('select {{a}}', list)).toBe(list)
    expect(reconcileVariables('select 1', list)).toBeUndefined()
    expect(reconcileVariables('select 1', undefined)).toBeUndefined()
  })
})

describe('previews and ad hoc statements', () => {
  const vars: SqlVariable[] = [
    { name: 'year', type: 'number', prompt: 'p1' },
    { name: 'name', type: 'text', default: "O'Brien" },
    { name: 'on', type: 'boolean', default: true },
  ]

  it('previews with the default, else the default of the prompt', () => {
    expect(previewParams(vars, prompts)).toEqual({
      year: { type: 'number', value: '2026' },
      name: { type: 'text', value: "O'Brien" },
      on: { type: 'boolean', value: 'true' },
    })
  })

  it('writes an edited statement out from answers, then defaults, as escaped literals', () => {
    const sql = 'select {{year}}, {{name}}, {{on}}'
    expect(adHocSql(sql, vars, prompts, { p1: [2020] })).toBe("select 2020, 'O''Brien', TRUE")
    expect(adHocSql(sql, vars, prompts, {})).toBe("select 2026, 'O''Brien', TRUE")
    expect(adHocSql('select 1', undefined, [], {})).toBe('select 1')
  })

  it('refuses a value that does not fit the type', () => {
    const v: SqlVariable[] = [{ name: 'n', type: 'number', prompt: 'p1' }]
    expect(adHocSql('select {{n}}', v, prompts, { p1: ['1; drop table t'] })).toBeUndefined()
    expect(adHocSql('select {{n}}', [{ name: 'n', type: 'number' }], [], {})).toBeUndefined()
  })

  it('zero values fit their type', () => {
    expect(zeroValue('number')).toBe(0)
    expect(zeroValue('boolean')).toBe(false)
    expect(zeroValue('text')).toBe('')
    expect(zeroValue('date', new Date('2026-03-04T10:00:00Z'))).toBe('2026-03-04')
  })
})

describe('SQL variables and prompts', () => {
  const sql = {
    kind: 'sql',
    dataSourceId: 'd',
    sql: 'select {{year}}, {{b}}',
    variables: [
      { name: 'year', type: 'number', default: 1, prompt: 'p1' },
      { name: 'b', type: 'boolean', default: false },
    ],
  }

  it('asks the prompts its variables name, and sends the answered ones', () => {
    expect([...queryPromptIds(sql)]).toEqual(['p1'])
    expect(promptPayload(sql, prompts, { p1: [2025], p2: ['x'] })).toEqual([
      { id: 'p1', values: [2025] },
    ])
    expect(promptPayload(sql, prompts, {})).toEqual([])
  })

  it('keeps variables, and only variables, through parseQuery', () => {
    expect(parseQuery(sql)).toEqual(sql)
    expect(parseQuery({ kind: 'sql', dataSourceId: 'd', sql: 'select 1', variables: [] })).toEqual({
      kind: 'sql',
      dataSourceId: 'd',
      sql: 'select 1',
    })
  })

  it('counts them as uses and unbinds them when a prompt is removed', () => {
    const d = {
      schemaVersion: 1,
      prompts,
      queries: [{ id: 'q', name: 'Q', query: sql }],
      reports: [],
    } as unknown as DocumentDefinition
    expect(promptUses(d, 'p1')).toBe(1)
    const next = removePrompt(d, 'p1')
    expect(next.queries[0]?.query.variables).toEqual([
      { name: 'year', type: 'number', default: 1 },
      { name: 'b', type: 'boolean', default: false },
    ])
    expect(promptUses(next, 'p1')).toBe(0)
  })
})
