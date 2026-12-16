import { queryOptions } from '@tanstack/react-query'

import type { QueryResult, VizSettings, VizType } from '@/viz'

import { api, unwrap } from './client'
import type { components } from './schema.gen'

export type ContentItem = components['schemas']['ContentItem']
export type Dashboard = components['schemas']['Dashboard']
export type Question = components['schemas']['Question']
export type DashboardDefinition = components['schemas']['DashboardDefinition']

/**
 * Lists the items of one kind everywhere the caller can see them: the root
 * and every visible collection.
 */
export const contentListOptions = (kind: 'dashboard' | 'question') =>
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
}

/**
 * Runs a saved question for the viewer. Identical questions share one query
 * key, so a dashboard that shows the same question twice runs it once.
 * Today only SQL questions run; semantic ones wait for the semantic query
 * endpoint.
 */
export const questionRunOptions = (id: string) =>
  queryOptions({
    queryKey: ['question-run', id],
    queryFn: async ({ signal, client }): Promise<QuestionRun> => {
      const q = await client.query(questionOptions(id))
      const def = q.definition
      if (def.kind !== 'sql' || !def.dataSourceId || !def.sql) {
        throw new Error('unsupported-question')
      }
      const result = unwrap(
        await api.POST('/api/v1/queries', {
          body: { dataSourceId: def.dataSourceId, sql: def.sql, cache: 'use' },
          signal,
        }),
      )
      const viz = def.visualisation as { type?: VizType; settings?: VizSettings } | undefined
      return { result: result as unknown as QueryResult, type: viz?.type, settings: viz?.settings }
    },
    staleTime: 60_000,
  })
