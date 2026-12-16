// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import type { GridStep, StepDraft } from './contract'

export interface HistoryState {
  steps: GridStep[]
  past: GridStep[][]
  future: GridStep[][]
}

export type HistoryAction =
  | { type: 'add'; steps: StepDraft[]; ids: string[] }
  | { type: 'update'; id: string; step: StepDraft }
  | { type: 'remove'; id: string }
  | { type: 'toggle'; id: string }
  | { type: 'move'; id: string; by: -1 | 1 }
  | { type: 'undo' }
  | { type: 'redo' }

export const initialHistory: HistoryState = { steps: [], past: [], future: [] }

const commit = (s: HistoryState, steps: GridStep[]): HistoryState => ({
  steps,
  past: [...s.past, s.steps].slice(-100),
  future: [],
})

export function historyReducer(s: HistoryState, a: HistoryAction): HistoryState {
  switch (a.type) {
    case 'add':
      return commit(s, [
        ...s.steps,
        ...a.steps.map((step, i): GridStep => ({
          ...step,
          id: a.ids[i] ?? `s_${s.steps.length + i}`,
        })),
      ])
    case 'update':
      return commit(
        s,
        s.steps.map((x) =>
          x.id === a.id ? { ...a.step, id: x.id, label: x.label, disabled: x.disabled } : x,
        ),
      )
    case 'remove':
      return commit(
        s,
        s.steps.filter((x) => x.id !== a.id),
      )
    case 'toggle':
      return commit(
        s,
        s.steps.map((x) => (x.id === a.id ? { ...x, disabled: !x.disabled } : x)),
      )
    case 'move': {
      const i = s.steps.findIndex((x) => x.id === a.id)
      const j = i + a.by
      const from = s.steps[i]
      const to = s.steps[j]
      if (!from || !to) return s
      const next = [...s.steps]
      next[i] = to
      next[j] = from
      return commit(s, next)
    }
    case 'undo': {
      const prev = s.past.at(-1)
      return prev ? { steps: prev, past: s.past.slice(0, -1), future: [s.steps, ...s.future] } : s
    }
    case 'redo': {
      const [next, ...rest] = s.future
      return next ? { steps: next, past: [...s.past, s.steps], future: rest } : s
    }
  }
}

let counter = 0
/** Step ids must match ^[a-z][a-z0-9_]{0,62}$ and be unique within the query. */
export const newStepId = () => `s_${Date.now().toString(36)}${(counter++).toString(36)}`
