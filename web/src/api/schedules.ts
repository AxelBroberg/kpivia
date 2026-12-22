// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { queryOptions } from '@tanstack/react-query'

import { api, ApiError, expectOk, unwrap } from './client'
import type { components } from './schema.gen'

export type Subscription = components['schemas']['Subscription']
export type SubscriptionInput = components['schemas']['SubscriptionInput']
export type SubscriptionRecipient = components['schemas']['SubscriptionRecipient']
export type SubscriptionRun = components['schemas']['SubscriptionRun']
export type Alert = components['schemas']['Alert']
export type AlertInput = components['schemas']['AlertInput']
export type AlertCondition = components['schemas']['AlertCondition']
export type AlertEvent = components['schemas']['AlertEvent']
export type Follow = components['schemas']['Follow']
export type FollowInput = components['schemas']['FollowInput']
export type DigestFrequency = components['schemas']['DigestFrequency']
export type DigestPreferences = components['schemas']['DigestPreferences']
export type DeliveryChannel = components['schemas']['DeliveryChannel']
export type DeliveryChannelInput = components['schemas']['DeliveryChannelInput']
export type RefreshJob = components['schemas']['RefreshJob']
export type RefreshJobInput = components['schemas']['RefreshJobInput']
export type ScheduleSettings = components['schemas']['ScheduleSettings']
export type ScheduleRule = components['schemas']['ScheduleRule']

export const scheduleKeys = {
  all: ['schedules'] as const,
  settings: () => [...scheduleKeys.all, 'settings'] as const,
  subscriptions: () => [...scheduleKeys.all, 'subscriptions'] as const,
  runs: (id: string) => [...scheduleKeys.all, 'subscriptions', id, 'runs'] as const,
  alerts: () => [...scheduleKeys.all, 'alerts'] as const,
  history: (id: string) => [...scheduleKeys.all, 'alerts', id, 'history'] as const,
  follows: () => [...scheduleKeys.all, 'follows'] as const,
  channels: () => [...scheduleKeys.all, 'channels'] as const,
  jobs: () => [...scheduleKeys.all, 'jobs'] as const,
}

export const scheduleSettingsQueryOptions = queryOptions({
  queryKey: scheduleKeys.settings(),
  queryFn: async ({ signal }) => unwrap(await api.GET('/api/v1/schedule/settings', { signal })),
  staleTime: 5 * 60 * 1000,
})

export const subscriptionsQueryOptions = queryOptions({
  queryKey: scheduleKeys.subscriptions(),
  queryFn: async ({ signal }) => unwrap(await api.GET('/api/v1/subscriptions', { signal })).items,
})

export const subscriptionRunsQueryOptions = (id: string) =>
  queryOptions({
    queryKey: scheduleKeys.runs(id),
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET('/api/v1/subscriptions/{subscriptionId}/runs', {
          params: { path: { subscriptionId: id } },
          signal,
        }),
      ).items,
  })

export const followsQueryOptions = queryOptions({
  queryKey: scheduleKeys.follows(),
  queryFn: async ({ signal }) => unwrap(await api.GET('/api/v1/follows', { signal })).items,
})

export const alertsQueryOptions = queryOptions({
  queryKey: scheduleKeys.alerts(),
  queryFn: async ({ signal }) => unwrap(await api.GET('/api/v1/alerts', { signal })).items,
})

export const alertHistoryQueryOptions = (id: string) =>
  queryOptions({
    queryKey: scheduleKeys.history(id),
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET('/api/v1/alerts/{alertId}/history', {
          params: { path: { alertId: id } },
          signal,
        }),
      ).items,
  })

export const channelsQueryOptions = queryOptions({
  queryKey: scheduleKeys.channels(),
  queryFn: async ({ signal }) =>
    unwrap(await api.GET('/api/v1/delivery-channels', { signal })).items,
})

/** Administrators only: a 403 here means the caller lacks schedules.admin. */
export const refreshJobsQueryOptions = queryOptions({
  queryKey: scheduleKeys.jobs(),
  queryFn: async ({ signal }) => unwrap(await api.GET('/api/v1/refresh-jobs', { signal })).items,
  retry: false,
})

/** True for an ApiError with the given HTTP status. */
export function hasStatus(error: unknown, status: number): boolean {
  return error instanceof ApiError && error.status === status
}

export { expectOk }

/** The recipient fields the server accepts, without read-only ones. */
export function recipientInput(r: SubscriptionRecipient): SubscriptionRecipient {
  if (r.kind === 'user') return { kind: 'user', userId: r.userId }
  if (r.kind === 'email') return { kind: 'email', email: r.email }
  return { kind: 'channel', channelId: r.channelId }
}

export function subscriptionToInput(s: Subscription): SubscriptionInput {
  return {
    name: s.name,
    targetKind: s.targetKind,
    targetId: s.targetId,
    ...(s.rule ? { rule: s.rule } : { cron: s.cron }),
    timezone: s.timezone,
    format: s.format,
    message: s.message,
    sendAsOwner: s.sendAsOwner,
    enabled: s.enabled,
    recipients: s.recipients.map(recipientInput),
  }
}

export function followToInput(f: Follow): FollowInput {
  return {
    name: f.name,
    measure: f.measure,
    timeDimension: f.timeDimension,
    filters: f.filters,
    segments: f.segments,
    dimensions: f.dimensions,
    frequency: f.frequency,
    hour: f.hour,
    timezone: f.timezone,
    sendAsOwner: f.sendAsOwner,
    enabled: f.enabled,
    recipients: f.recipients.map(recipientInput),
  }
}

export function alertToInput(a: Alert): AlertInput {
  return {
    name: a.name,
    targetKind: a.targetKind,
    targetId: a.targetId,
    ...(a.targetBlock ? { targetBlock: a.targetBlock } : {}),
    condition: a.condition,
    ...(a.rule ? { rule: a.rule } : { cron: a.cron }),
    timezone: a.timezone,
    repeatMinutes: a.repeatMinutes,
    notifyOnRecovery: a.notifyOnRecovery,
    sendAsOwner: a.sendAsOwner,
    enabled: a.enabled,
    recipients: a.recipients.map(recipientInput),
  }
}

export function jobToInput(j: RefreshJob): RefreshJobInput {
  return {
    name: j.name,
    kind: j.kind,
    targetId: j.targetId,
    cron: j.cron,
    timezone: j.timezone,
    enabled: j.enabled,
    ...(j.kind === 'cache_warm'
      ? { warmUserIds: j.warmUserIds, cacheTtlMinutes: j.cacheTtlMinutes }
      : {
          ...(j.destSourceId ? { destSourceId: j.destSourceId } : {}),
          destTable: j.destTable,
          retentionDays: j.retentionDays,
        }),
  }
}

/** Saved questions the caller can open, matching q (best first, at most 50). */
export const questionChoicesQueryOptions = (q: string) =>
  queryOptions({
    queryKey: ['content', 'search', 'questions', q],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET('/api/v1/search', {
          params: { query: { q, types: ['question'], limit: 50 } },
          signal,
        }),
      ).items,
    staleTime: 15_000,
  })
