// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { queryOptions } from '@tanstack/react-query'

import { api, unwrap } from './client'
import type { components } from './schema.gen'

export type UsageReport = components['schemas']['UsageReport']
export type AccessReview = components['schemas']['AccessReview']
export type AccessReviewEntry = components['schemas']['AccessReviewEntry']

export const usageQueryOptions = (days: number) =>
  queryOptions({
    queryKey: ['governance', 'usage', days],
    queryFn: async ({ signal }) =>
      unwrap(await api.GET('/api/v1/governance/usage', { params: { query: { days } }, signal })),
  })

export const accessReviewQueryOptions = (inactiveDays: number) =>
  queryOptions({
    queryKey: ['governance', 'access-review', inactiveDays],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET('/api/v1/governance/access-review', {
          params: { query: { inactiveDays } },
          signal,
        }),
      ),
  })

/** The CSV download of the access review (a plain link; the session cookie authorises it). */
export const accessReviewCsvUrl = (inactiveDays: number) =>
  `/api/v1/governance/access-review.csv?inactiveDays=${String(inactiveDays)}`
