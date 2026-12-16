// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { describe, expect, it } from 'vitest'

import { formulaStep } from './steps'
import { historyReducer, initialHistory } from './history'

describe('history', () => {
  it('undoes, redoes, reorders and toggles steps', () => {
    let s = historyReducer(initialHistory, {
      type: 'add',
      ids: ['a'],
      steps: [formulaStep('x', '1')],
    })
    s = historyReducer(s, { type: 'add', ids: ['b'], steps: [formulaStep('y', '2')] })
    s = historyReducer(s, { type: 'move', id: 'b', by: -1 })
    expect(s.steps.map((x) => x.id)).toEqual(['b', 'a'])
    s = historyReducer(s, { type: 'toggle', id: 'a' })
    expect(s.steps[1]?.disabled).toBe(true)
    s = historyReducer(historyReducer(s, { type: 'undo' }), { type: 'undo' })
    expect(s.steps.map((x) => x.id)).toEqual(['a', 'b'])
    expect(historyReducer(s, { type: 'redo' }).steps.map((x) => x.id)).toEqual(['b', 'a'])
  })

  it('keeps id and disabled state when a step is edited', () => {
    let s = historyReducer(initialHistory, {
      type: 'add',
      ids: ['a'],
      steps: [formulaStep('x', '1')],
    })
    s = historyReducer(s, { type: 'toggle', id: 'a' })
    s = historyReducer(s, { type: 'update', id: 'a', step: formulaStep('x', '2') })
    expect(s.steps[0]).toMatchObject({ id: 'a', disabled: true, formula: { expression: '2' } })
  })
})
