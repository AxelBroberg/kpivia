// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { queryOptions } from '@tanstack/react-query'

import { api, expectOk, unwrap } from './client'
import type { components } from './schema.gen'

export type DataApp = components['schemas']['DataApp']
export type DataAppDefinition = components['schemas']['DataAppDefinition']
export type DataAppAction = components['schemas']['DataAppAction']
export type AppRequest = components['schemas']['AppRequest']
export type AppRequestEvent = components['schemas']['AppRequestEvent']

export const dataAppOptions = (id: string) =>
  queryOptions({
    queryKey: ['data-app', id],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET('/api/v1/data-apps/{appId}', { params: { path: { appId: id } }, signal }),
      ),
  })

/** The caller's role keys in an app; display only, the server decides. */
export const dataAppViewerOptions = (id: string) =>
  queryOptions({
    queryKey: ['data-app', id, 'viewer'],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET('/api/v1/data-apps/{appId}/viewer', {
          params: { path: { appId: id } },
          signal,
        }),
      ).roles,
  })

export const appRequestsOptions = (id: string, state?: AppRequest['state']) =>
  queryOptions({
    queryKey: ['data-app', id, 'requests', state ?? 'all'],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET('/api/v1/data-apps/{appId}/requests', {
          params: { path: { appId: id }, query: { state, limit: 100 } },
          signal,
        }),
      ).items,
    refetchInterval: 30_000,
  })

export const appRequestEventsOptions = (id: string, requestId: string) =>
  queryOptions({
    queryKey: ['data-app', id, 'requests', requestId, 'events'],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET('/api/v1/data-apps/{appId}/requests/{requestId}/events', {
          params: { path: { appId: id, requestId } },
          signal,
        }),
      ).items,
  })

export async function submitAppRequest(
  appId: string,
  body: { actionId: string; rowId: string; comment?: string },
): Promise<AppRequest> {
  return unwrap(
    await api.POST('/api/v1/data-apps/{appId}/requests', {
      params: { path: { appId } },
      body,
    }),
  )
}

export async function actOnAppRequest(
  appId: string,
  requestId: string,
  body: { actionId: string; comment?: string; assignee?: string },
): Promise<AppRequest> {
  return unwrap(
    await api.POST('/api/v1/data-apps/{appId}/requests/{requestId}/actions', {
      params: { path: { appId, requestId } },
      body,
    }),
  )
}

/** True when a visibleTo list shows something to a person with these roles. */
export function visibleTo(list: readonly string[] | undefined, roles: readonly string[]): boolean {
  return !list || list.length === 0 || roles.some((r) => list.includes(r))
}

export type DataAppWebhookStatus = components['schemas']['DataAppWebhookStatus']

export const appWebhooksOptions = (id: string) =>
  queryOptions({
    queryKey: ['data-app', id, 'webhooks'],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET('/api/v1/data-apps/{appId}/webhooks', {
          params: { path: { appId: id } },
          signal,
        }),
      ).items,
  })

/** Creates a new signing secret; the returned value is shown once. */
export async function rotateWebhookSecret(appId: string, webhookId: string): Promise<string> {
  return unwrap(
    await api.PUT('/api/v1/data-apps/{appId}/webhooks/{webhookId}/secret', {
      params: { path: { appId, webhookId } },
    }),
  ).secret
}

export async function clearWebhookSecret(appId: string, webhookId: string): Promise<void> {
  expectOk(
    await api.DELETE('/api/v1/data-apps/{appId}/webhooks/{webhookId}/secret', {
      params: { path: { appId, webhookId } },
    }),
  )
}
