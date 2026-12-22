// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { queryOptions } from '@tanstack/react-query'

import type { VizSettings, VizType } from '@/viz'
import { withModelFormats } from '@/viz/model-format'

import {
  type DashboardParameter,
  type ParameterValues,
  parametersFor,
} from '@/components/dashboard/parameters'
import {
  type DashboardFilter,
  type FilterValues,
  filterValues,
  semanticFiltersFor,
} from '@/components/dashboard/filters'

import { api, unwrap } from './client'
import { modelsQueryOptions, runSemanticQuery, type SemanticQuery } from './semantic'
import type { components } from './schema.gen'
import type { QueryResult } from './sql'

export type ContentItem = components['schemas']['ContentItem']
export type Dashboard = components['schemas']['Dashboard']
export type Question = components['schemas']['Question']
export type DashboardDefinition = components['schemas']['DashboardDefinition']

/**
 * Lists the items of one kind everywhere the caller can see them: the root
 * and every visible collection.
 */
export const contentListOptions = (kind: 'dashboard' | 'question' | 'app' | 'document') =>
  queryOptions({
    queryKey: ['content', kind],
    queryFn: async ({ signal }) => {
      const collections = unwrap(await api.GET('/api/v1/collections', { signal })).items
      const places: (string | undefined)[] = [undefined, ...collections.map((c) => c.id)]
      const lists = await Promise.all(
        places.map(async (collectionId) =>
          unwrap(
            await api.GET('/api/v1/content', {
              params: { query: { kind, collectionId } },
              signal,
            }),
          ).items.map((item) => item),
        ),
      )
      return lists.flat().sort((a, b) => a.name.localeCompare(b.name))
    },
  })

export const dashboardOptions = (id: string) =>
  queryOptions({
    queryKey: ['dashboard', id],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET('/api/v1/dashboards/{dashboardId}', {
          params: { path: { dashboardId: id } },
          signal,
        }),
      ),
  })

export type DashboardOffline = components['schemas']['DashboardOffline']

/** Whether this device may keep an encrypted offline snapshot of a dashboard (ADR-0030). */
export const dashboardOfflineOptions = (id: string) =>
  queryOptions({
    queryKey: ['dashboard-offline', id],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET('/api/v1/dashboards/{dashboardId}/offline', {
          params: { path: { dashboardId: id } },
          signal,
        }),
      ),
    staleTime: 5 * 60_000,
  })

export const questionOptions = (id: string) =>
  queryOptions({
    queryKey: ['question', id],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET('/api/v1/questions/{questionId}', {
          params: { path: { questionId: id } },
          signal,
        }),
      ),
    staleTime: 60_000,
  })

/** What a question card needs to draw: data plus how to show it. */
export interface QuestionRun {
  result: QueryResult
  type?: VizType
  settings?: VizSettings
  /** What the first dimension of a semantic question is: clicking a mark filters by it. */
  breakdown?: { modelId: string; field: string }
}

/** A question card of a saved dashboard, run by the server from what it has stored. */
export interface CardRef {
  dashboardId: string
  cardId: string
}

/**
 * Runs a saved question as the viewer through its own endpoint, which needs
 * only the right to read it (no `query.builder` or `query.sql`); the server
 * reads the stored query. No dashboard filters apply.
 */
export const questionViewOptions = (id: string) =>
  queryOptions({
    queryKey: ['question-view', id],
    queryFn: async ({ signal, client }): Promise<QuestionRun> => {
      const q = await client.query(questionOptions(id))
      const viz = q.definition.visualisation as
        { type?: VizType; settings?: VizSettings } | undefined
      const result = unwrap(
        await api.POST('/api/v1/questions/{questionId}/run', {
          params: { path: { questionId: id } },
          body: { cache: 'use' },
          signal,
        }),
      )
      return { result: result, type: viz?.type, settings: viz?.settings }
    },
    staleTime: 60_000,
  })

/**
 * Runs the question of a card of the saved dashboard on the server
 * (`POST /dashboards/{id}/cards/{id}/run`, permission `content.read`). Only the
 * values the viewer chose go over the wire, as filter and parameter IDs; the
 * server reads the question and the dashboard's definitions itself, so this
 * needs neither `query.builder` nor `query.sql`.
 */
async function runCard(
  ref: CardRef,
  filters: readonly DashboardFilter[],
  values: FilterValues,
  params: readonly DashboardParameter[],
  paramValues: ParameterValues,
  signal: AbortSignal,
): Promise<QueryResult> {
  const setFilters = filters.flatMap((f) => {
    const v = filterValues(f, values[f.id])
    return v ? [{ id: f.id, values: v }] : []
  })
  const setParams = params.flatMap((p) => {
    const v = paramValues[p.id]
    return v !== undefined && v !== p.default ? [{ id: p.id, value: v }] : []
  })
  return unwrap(
    await api.POST('/api/v1/dashboards/{dashboardId}/cards/{cardId}/run', {
      params: { path: { dashboardId: ref.dashboardId, cardId: ref.cardId } },
      body: {
        cache: 'use',
        ...(setFilters.length > 0 ? { filters: setFilters } : {}),
        ...(setParams.length > 0 ? { parameters: setParams } : {}),
      },
      signal,
    }),
  )
}

/**
 * Runs a saved question for the viewer. With `card` (a question card of a
 * saved dashboard) the server runs it, see `runCard`. Without it, for the
 * dashboard editor's preview of unsaved changes, SQL questions run as written. Semantic
 * questions run through the semantic query endpoint (the viewer's own row and
 * column policies apply) with the dashboard filters that map a field of the
 * question's model added. The query key holds the filters that apply, so
 * identical questions with identical filters run and cache once.
 */
export const questionRunOptions = (
  id: string,
  filters: readonly DashboardFilter[] = [],
  values: FilterValues = {},
  params: readonly DashboardParameter[] = [],
  paramValues: ParameterValues = {},
  card?: CardRef,
) =>
  queryOptions({
    queryKey: [
      'question-run',
      card ? [card.dashboardId, card.cardId] : null,
      id,
      filters.map((f) => [f.id, f.op, f.mappings, values[f.id] ?? '']),
      params.map((p) => [p.key, paramValues[p.id] ?? p.default]),
    ],
    queryFn: async ({ signal, client }): Promise<QuestionRun> => {
      const q = await client.query(questionOptions(id))
      const def = q.definition
      const viz = def.visualisation as { type?: VizType; settings?: VizSettings } | undefined
      const first =
        def.kind === 'semantic'
          ? (def.query as SemanticQuery | undefined)?.dimensions?.[0]
          : undefined
      const breakdown =
        def.modelId && first ? { modelId: def.modelId, field: first.field } : undefined
      if (card) {
        const result = await runCard(card, filters, values, params, paramValues, signal)
        return { result, type: viz?.type, settings: viz?.settings, breakdown }
      }
      let result: unknown
      if (def.kind === 'sql' && def.dataSourceId && def.sql) {
        result = unwrap(
          await api.POST('/api/v1/queries', {
            body: { dataSourceId: def.dataSourceId, sql: def.sql, cache: 'use' },
            signal,
          }),
        )
      } else if (def.kind === 'semantic' && def.modelId && def.query) {
        const base = def.query as SemanticQuery
        const extra = semanticFiltersFor(filters, values, def.modelId)
        const parameters = parametersFor(params, paramValues, base)
        const query: SemanticQuery = {
          ...base,
          filters: [...(base.filters ?? []), ...extra],
          ...(parameters ? { parameters } : {}),
        }
        const [run, models] = await Promise.all([
          runSemanticQuery(query, signal),
          client.query(modelsQueryOptions).catch(() => []),
        ])
        result = withModelFormats(
          run,
          models.map((m) => m.model),
        )
      } else {
        throw new Error('unsupported-question')
      }
      return { result: result as QueryResult, type: viz?.type, settings: viz?.settings, breakdown }
    },
    staleTime: 60_000,
  })
