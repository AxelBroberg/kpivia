// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { queryOptions } from '@tanstack/react-query'

import { api, expectOk, unwrap } from '@/api/client'
import type { QuestionRun } from '@/api/dashboards'
import type { DashboardFilter, FilterValues } from '@/components/dashboard/filters'
import { filterValues } from '@/components/dashboard/filters'
import type { DashboardParameter, ParameterValues } from '@/components/dashboard/parameters'
import type { QueryResult, VizSettings, VizType } from '@/viz'

/** What a public link needs to run the cards of its dashboard. */
export interface PublicLinkRef {
  secret: string
  /** The unlock token of a password-protected link. */
  unlock?: string
  /** How each question card is drawn, by card id. */
  visualisations: Record<string, { type?: VizType; settings?: VizSettings } | undefined>
}

const unlockHeader = (unlock: string | undefined) =>
  unlock ? { 'X-Public-Link-Unlock': unlock } : {}

export const publicDashboardOptions = (secret: string, unlock?: string) =>
  queryOptions({
    queryKey: ['public-dashboard', secret, unlock ?? ''],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET('/api/v1/public/links/{secret}', {
          params: { path: { secret }, header: unlockHeader(unlock) },
          signal,
        }),
      ),
    retry: false,
    staleTime: 60_000,
  })

export async function unlockPublicLink(secret: string, password: string) {
  return unwrap(
    await api.POST('/api/v1/public/links/{secret}/unlock', {
      params: { path: { secret } },
      body: { password },
    }),
  )
}

/** Runs a card of a publicly linked dashboard; the server acts as the link's creator. */
export const publicCardRunOptions = (
  ref: PublicLinkRef,
  cardId: string,
  filters: readonly DashboardFilter[],
  values: FilterValues,
  params: readonly DashboardParameter[],
  paramValues: ParameterValues,
) =>
  queryOptions({
    queryKey: [
      'public-card-run',
      ref.secret,
      cardId,
      filters.map((f) => [f.id, f.op, values[f.id] ?? '']),
      params.map((p) => [p.key, paramValues[p.id] ?? p.default]),
    ],
    queryFn: async ({ signal }): Promise<QuestionRun> => {
      const setFilters = filters.flatMap((f) => {
        const v = filterValues(f, values[f.id])
        return v ? [{ id: f.id, values: v }] : []
      })
      const setParams = params.flatMap((p) => {
        const v = paramValues[p.id]
        return v !== undefined && v !== p.default ? [{ id: p.id, value: v }] : []
      })
      const result = unwrap(
        await api.POST('/api/v1/public/links/{secret}/cards/{cardId}/run', {
          params: {
            path: { secret: ref.secret, cardId },
            header: unlockHeader(ref.unlock),
          },
          body: {
            cache: 'use',
            ...(setFilters.length > 0 ? { filters: setFilters } : {}),
            ...(setParams.length > 0 ? { parameters: setParams } : {}),
          },
          signal,
        }),
      ) as QueryResult
      const viz = ref.visualisations[cardId]
      return { result, type: viz?.type, settings: viz?.settings }
    },
    retry: false,
    staleTime: 60_000,
  })

// Managing the links of a dashboard (needs manage access).

export const publicLinksOptions = (dashboardId: string) =>
  queryOptions({
    queryKey: ['public-links', dashboardId],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET('/api/v1/dashboards/{dashboardId}/public-links', {
          params: { path: { dashboardId } },
          signal,
        }),
      ),
  })

export async function createPublicLink(
  dashboardId: string,
  body: { expiresAt: string; password?: string },
) {
  return unwrap(
    await api.POST('/api/v1/dashboards/{dashboardId}/public-links', {
      params: { path: { dashboardId } },
      body,
    }),
  )
}

export async function revokePublicLink(dashboardId: string, linkId: string) {
  expectOk(
    await api.DELETE('/api/v1/dashboards/{dashboardId}/public-links/{linkId}', {
      params: { path: { dashboardId, linkId } },
    }),
  )
}
