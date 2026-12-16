// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { describe, expect, it } from 'vitest'

import type { InputColumn } from '@/api/inputs'

import { draftFromValues, valuesFromDraft } from './input-values'

const cols: InputColumn[] = [
  { name: 'region', type: 'text', required: true, maxLength: 5, pattern: '[a-z]+' },
  { name: 'qty', type: 'integer', min: 1, max: 10 },
  { name: 'rate', type: 'number' },
  { name: 'ok', type: 'boolean' },
  { name: 'day', type: 'date' },
  { name: 'secret', type: 'text', restricted: true, required: true },
]

describe('input drafts', () => {
  it('types valid text and skips restricted columns', () => {
    const r = valuesFromDraft(cols, {
      region: 'north',
      qty: '3',
      rate: '1.5',
      ok: 'true',
      day: '2026-02-03',
    })
    expect(r.errors).toEqual({})
    expect(r.values).toEqual({ region: 'north', qty: 3, rate: 1.5, ok: true, day: '2026-02-03' })
  })

  it('reports what is wrong', () => {
    const r = valuesFromDraft(cols, { region: 'Northern', qty: '2.5', rate: 'x' })
    expect(r.errors).toEqual({ region: 'length', qty: 'type', rate: 'type' })
    expect(valuesFromDraft(cols, { region: '' }).errors.region).toBe('required')
    expect(valuesFromDraft(cols, { region: 'ab', qty: '11' }).errors.qty).toBe('range')
    expect(valuesFromDraft(cols, { region: 'AB' }).errors.region).toBe('pattern')
  })

  it('round-trips existing values', () => {
    expect(draftFromValues(cols, { region: 'north', qty: 3, ok: false })).toMatchObject({
      region: 'north',
      qty: '3',
      ok: 'false',
      rate: '',
    })
  })
})
