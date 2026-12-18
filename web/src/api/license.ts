// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { queryOptions } from '@tanstack/react-query'

import { api, ApiError, unwrap } from './client'
import type { components } from './schema.gen'

export type LicenseStatus = components['schemas']['LicenseStatus']

/** The edition and the paid features that are on; the server enforces them, this only shapes the UI. */
export const licenseQueryOptions = queryOptions({
  queryKey: ['license'],
  queryFn: async ({ signal }) => unwrap(await api.GET('/api/v1/license', { signal })),
  staleTime: 5 * 60_000,
})

/** True for the 403 problem a gated endpoint answers with (code `feature_locked`). */
export function isFeatureLocked(error: unknown): boolean {
  return (
    error instanceof ApiError &&
    error.status === 403 &&
    (error.problem as { code?: string } | undefined)?.code === 'feature_locked'
  )
}
