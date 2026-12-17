// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { queryOptions } from '@tanstack/react-query'

import type { GridEngine } from '@/grid/contract'
import type { components } from './schema.gen'
import { api, unwrap } from './client'

export type GridFormulaCheck = components['schemas']['GridFormulaCheck']
export type GridFormulaCheckRequest = components['schemas']['GridFormulaCheckRequest']

/** The server engine: policy-enforced, computed in the database or DuckDB. */
export function createServerEngine(): GridEngine {
  return {
    async run(query, signal) {
      return unwrap(await api.POST('/api/v1/grid/query', { body: query, signal }))
    },
  }
}

export async function checkGridFormula(body: GridFormulaCheckRequest, signal?: AbortSignal) {
  return unwrap(await api.POST('/api/v1/grid/formulas/check', { body, signal }))
}

/** Function library with signatures and examples; changes with `version`. */
export const gridFunctionsQueryOptions = queryOptions({
  queryKey: ['grid', 'functions'],
  queryFn: async ({ signal }) => unwrap(await api.GET('/api/v1/grid/functions', { signal })),
  staleTime: 10 * 60 * 1000,
})

export type GridSaveDimensionRequest = components['schemas']['GridSaveDimensionRequest']

/** Adds a group made in the grid to a semantic model as a dimension (audited, versioned). */
export async function saveGroupAsDimension(body: GridSaveDimensionRequest) {
  return unwrap(await api.POST('/api/v1/grid/groups/dimension', { body }))
}
