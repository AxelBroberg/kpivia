// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { isMeasure } from '@/viz/result'
import type { QueryResult } from '@/viz/types'

import type { Classify } from './slots'

export interface DataObject {
  /** The result column name; what a block's assignment stores. */
  name: string
  label: string
  kind: 'dimension' | 'measure'
}

/** The objects of a query result: dimension or measure by the model's role, else by column type. */
export function objectsOf(result: QueryResult | undefined): DataObject[] {
  return (result?.columns ?? []).map((c) => ({
    name: c.name,
    label: c.label ?? c.name,
    kind: isMeasure(c) ? 'measure' : 'dimension',
  }))
}

/** Says dimension or measure from the result's own columns. */
export const classifyIn =
  (result: QueryResult): Classify =>
  (_q, field) => {
    const c = result.columns.find((x) => x.name === field)
    return c ? (isMeasure(c) ? 'measure' : 'dimension') : undefined
  }
