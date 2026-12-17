// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { createContext, useContext } from 'react'

import type { QuestionRun } from '@/api/dashboards'

import { defaultValues } from './filters'
import type { DashboardFilter, FilterValues } from './filters'
import { defaultParameterValues } from './parameters'
import type { DashboardParameter, ParameterValues } from './parameters'

export interface Recorder {
  record: (cardId: string, run: QuestionRun) => void
}

export const RecorderContext = createContext<Recorder | undefined>(undefined)

/** Where a card hands its result to be saved, or undefined when this dashboard is not saved offline. */
export function useOfflineRecorder(): Recorder | undefined {
  return useContext(RecorderContext)
}

/**
 * True when the viewer sees the dashboard as saved: default filter and
 * parameter values. Only that view is kept, so a copy never shows a filtered
 * result as if it were the whole.
 */
export function isDefaultView(
  filters: readonly DashboardFilter[],
  values: FilterValues,
  parameters: readonly DashboardParameter[],
  parameterValues: ParameterValues,
): boolean {
  const same = (a: object, b: object) => JSON.stringify(sorted(a)) === JSON.stringify(sorted(b))
  return (
    same(defaultValues(filters), values) &&
    same(defaultParameterValues(parameters), parameterValues)
  )
}

function sorted(o: object): [string, unknown][] {
  return Object.entries(o).sort(([a], [b]) => a.localeCompare(b))
}
