import type { Cell, ColumnType, QueryResult } from '@/viz/types'

/**
 * Draft of the spreadsheet `GridQuery` / `GridResult` contract (epic #152).
 *
 * The M1 engine thread owns the OpenAPI definition; until it lands this file
 * is the UI's view of it, and `GridEngine` is the only seam the UI talks to.
 * When the generated types arrive, replace these declarations with aliases of
 * `components['schemas']['Grid*']` and keep the rest of the module unchanged.
 *
 * A query is a source plus an ordered list of steps. Every user action in the
 * grid appends one step; the whole list compiles to a single query on the
 * server, so policies (ADR-0007) always apply.
 */

export type Aggregate = 'sum' | 'avg' | 'count' | 'countd' | 'min' | 'max' | 'median'
export type CompareOp = '=' | '!=' | '>' | '>=' | '<' | '<=' | 'contains' | 'blank' | 'notblank'
export type QuickCalc =
  'running_sum' | 'pct_total' | 'diff_prev' | 'pct_change' | 'rank' | 'moving_avg'

export interface AggregateSpec {
  fn: Aggregate
  column: string
  /** Name of the resulting column. */
  as: string
}

export interface FilterStep {
  kind: 'filter'
  column: string
  op: CompareOp
  value?: Cell
}
export interface SortStep {
  kind: 'sort'
  column: string
  dir: 'asc' | 'desc'
}
export interface FormulaStep {
  kind: 'formula'
  name: string
  /** Excel-style, without the leading `=`. */
  formula: string
}
/** Group a numeric column into ranges: fixed width, custom edges or quantiles. */
export interface BucketStep {
  kind: 'bucket'
  column: string
  name: string
  method: 'width' | 'edges' | 'quantile'
  width?: number
  edges?: number[]
  quantiles?: number
}
/** Create groups by hand-picking values ("North + East" becomes "Nordic"). */
export interface GroupValuesStep {
  kind: 'group'
  column: string
  name: string
  groups: { label: string; values: string[] }[]
  /** Label for values in no group; omitted keeps the original value. */
  other?: string
}
/** Create groups from conditions, first match wins (a custom CASE). */
export interface CasesStep {
  kind: 'cases'
  name: string
  cases: { when: string; label: string }[]
  otherwise: string
}
export interface SummarizeStep {
  kind: 'summarize'
  by: string[]
  aggregates: AggregateSpec[]
  /** Append a grand total row. */
  grandTotal?: boolean
}
/** Keep the top or bottom N rows, optionally within each group. */
export interface TopNStep {
  kind: 'topn'
  column: string
  n: number
  dir: 'top' | 'bottom'
  by?: string
}
export interface QuickCalcStep {
  kind: 'quick'
  calc: QuickCalc
  column: string
  name: string
  by?: string
}
export interface HideStep {
  kind: 'hide'
  column: string
}
export interface PivotStep {
  kind: 'pivot'
  rows: string[]
  columns: string[]
  value: { fn: Aggregate; column: string }
  show: 'value' | 'pct_row' | 'pct_col' | 'pct_total'
  totals: boolean
}

export type GridStepBody =
  | FilterStep
  | SortStep
  | FormulaStep
  | BucketStep
  | GroupValuesStep
  | CasesStep
  | SummarizeStep
  | TopNStep
  | QuickCalcStep
  | HideStep
  | PivotStep

export type GridStep = GridStepBody & {
  /** Client-generated identifier, stable across edits and reordering. */
  id: string
  /** Optional user-given name shown in the history. */
  label?: string
  /** Disabled steps stay in the history but are skipped. */
  enabled: boolean
}

export interface GridSource {
  /** Semantic model or table the grid starts from. */
  kind: 'model' | 'table' | 'sample'
  id: string
}

export interface GridQuery {
  source: GridSource
  steps: GridStep[]
  /** Server-side paging for large results. */
  offset?: number
  limit?: number
}

export interface GridStepError {
  stepId: string
  message: string
  /** Character offset inside the step's formula, when known. */
  position?: number
}

export interface GridResult {
  result: QueryResult
  /** Rows before paging; the grid virtualises over this. */
  totalRows: number
  /** Set when a step failed; the result is the state before that step. */
  error?: GridStepError
  /** Cells that evaluated to an error per added column. */
  warnings?: { stepId: string; message: string }[]
}

export interface GridEngine {
  run(query: GridQuery, signal?: AbortSignal): Promise<GridResult>
}

export type { Cell, ColumnType, QueryResult }
