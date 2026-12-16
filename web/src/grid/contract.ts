// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import type { components } from '@/api/schema.gen'
import type { Cell, ColumnType, QueryResult } from '@/viz/types'

/**
 * The spreadsheet contract is defined in `api/openapi.yaml` (ADR-0013) and
 * generated into `schema.gen.ts`. The UI only talks to a `GridEngine`: the
 * server engine (`POST /api/v1/grid/query`, 501 until it lands) or the
 * in-memory mock in `engine.ts`, which implements the same request and
 * response shapes on sample data.
 */
type S = components['schemas']

export type GridQuery = S['GridQuery']
export type GridStep = S['GridStep']
export type GridResult = S['GridResult']
export type GridColumn = S['GridColumn']
export type GridDiagnostic = S['GridDiagnostic']
export type GridStepStatus = S['GridStepStatus']
export type GridPivotInfo = S['GridPivotInfo']
export type GridBucketStep = S['GridBucketStep']
export type GridFunction = S['GridFunction']

export type GridOp = GridStep['op']
/** A step before the history gives it an id. */
export type StepDraft = Omit<GridStep, 'id'>

export interface GridEngine {
  run(query: GridQuery, signal?: AbortSignal): Promise<GridResult>
}

export type Aggregate = 'sum' | 'avg' | 'count' | 'countd' | 'min' | 'max' | 'median'
export type QuickCalc =
  'running_sum' | 'pct_total' | 'diff_prev' | 'pct_change' | 'rank' | 'moving_avg' | 'ytd' | 'yoy'

/** Pivot is a client-side view over the current result (the contract has no pivot step yet). */
export interface PivotView {
  rows: string[]
  columns: string[]
  value: { fn: Aggregate; column: string }
  show: 'value' | 'pct_row' | 'pct_col' | 'pct_total'
  totals: boolean
}

export type { Cell, ColumnType, QueryResult }
