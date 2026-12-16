// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import type { Aggregate, GridStep, QuickCalc, StepDraft } from './contract'
import { quickFormula, type QuickOptions } from './engine'

/** Column reference in formula text; brackets always work, even for names with spaces. */
export const ref = (name: string) => `[${name}]`

/** Quoted text literal, with embedded quotes doubled. */
export const text = (v: string) => `"${v.replace(/"/g, '""')}"`

const AGG_FN: Record<Aggregate, string> = {
  sum: 'SUM',
  avg: 'AVERAGE',
  count: 'COUNT',
  countd: 'COUNTD',
  min: 'MIN',
  max: 'MAX',
  median: 'MEDIAN',
}

export const aggExpr = (fn: Aggregate, column: string) => `${AGG_FN[fn]}(${ref(column)})`

/** Reads back `SUM([Revenue])` into its parts so a group step can be edited. */
export function parseAgg(expression: string): { fn: Aggregate; column: string } | null {
  const m = /^([A-Z]+)\(\[(.+)\]\)$/.exec(expression)
  const fn = (Object.entries(AGG_FN) as [Aggregate, string][]).find(([, n]) => n === m?.[1])?.[0]
  return m && fn ? { fn, column: m[2] ?? '' } : null
}

export const quickStep = (
  calc: QuickCalc,
  column: string,
  name: string,
  options: QuickOptions = {},
): StepDraft => ({
  op: 'formula',
  formula: { name, expression: quickFormula(calc, column, options), replace: false },
})

export const hideStep = (all: string[], column: string): StepDraft => ({
  op: 'select',
  select: { columns: all.filter((c) => c !== column).map((name) => ({ name })) },
})

export const formulaStep = (name: string, expression: string): StepDraft => ({
  op: 'formula',
  formula: { name, expression, replace: false },
})

export const filterStep = (expression: string): StepDraft => ({
  op: 'filter',
  filter: { expression },
})

/** Whether the step opens a dialog when edited (the rest are formulas shown as text). */
export const isEditable = (s: GridStep) =>
  s.op === 'filter' || s.op === 'group' || s.op === 'bucket' || s.op === 'topN' || s.op === 'pivot'
