import type { GridStep, GridStepBody } from './contract'
import { at } from '@/grid/util'

export interface HistoryState {
  steps: GridStep[]
  past: GridStep[][]
  future: GridStep[][]
}

export type HistoryAction =
  | { type: 'add'; step: GridStepBody; id: string }
  | { type: 'update'; id: string; step: GridStepBody }
  | { type: 'remove'; id: string }
  | { type: 'toggle'; id: string }
  | { type: 'rename'; id: string; label: string }
  | { type: 'move'; id: string; by: -1 | 1 }
  | { type: 'reset'; steps: GridStep[] }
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
      return commit(s, [...s.steps, { ...a.step, id: a.id, enabled: true }])
    case 'update':
      return commit(
        s,
        s.steps.map((x) =>
          x.id === a.id ? { ...a.step, id: x.id, label: x.label, enabled: x.enabled } : x,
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
        s.steps.map((x) => (x.id === a.id ? { ...x, enabled: !x.enabled } : x)),
      )
    case 'rename':
      return commit(
        s,
        s.steps.map((x) => (x.id === a.id ? { ...x, label: a.label || undefined } : x)),
      )
    case 'move': {
      const i = s.steps.findIndex((x) => x.id === a.id)
      const j = i + a.by
      if (i < 0 || j < 0 || j >= s.steps.length) return s
      const next = [...s.steps]
      ;[next[i], next[j]] = [at(next, j), at(next, i)]
      return commit(s, next)
    }
    case 'reset':
      return commit(s, a.steps)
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
export const newStepId = () => `s${Date.now().toString(36)}${(counter++).toString(36)}`
