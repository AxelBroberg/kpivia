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

export type LicenseSeats = components['schemas']['LicenseSeats']

/** Seat usage for administrators (settings.manage); everyone else gets a 403. */
export const licenseSeatsQueryOptions = queryOptions({
  queryKey: ['license', 'seats'],
  queryFn: async ({ signal }) => unwrap(await api.GET('/api/v1/admin/license/seats', { signal })),
  staleTime: 5 * 60_000,
  retry: false,
})

export type LicenseAdmin = components['schemas']['LicenseAdmin']

/** The license as administrators see it (settings.manage). */
export const licenseAdminQueryOptions = queryOptions({
  queryKey: ['license', 'admin'],
  queryFn: async ({ signal }) => unwrap(await api.GET('/api/v1/admin/license', { signal })),
  retry: false,
})
