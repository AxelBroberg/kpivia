import { infiniteQueryOptions, queryOptions } from '@tanstack/react-query'

import { api, unwrap } from './client'
import type { components, paths } from './schema.gen'

export type Role = components['schemas']['Role']
export type Group = components['schemas']['Group']
export type Principal = components['schemas']['Principal']
export type Permission = components['schemas']['Permission']
export type AuditEvent = components['schemas']['AuditEvent']
export type AuditVerification = components['schemas']['AuditVerification']
export type AuditFilter = NonNullable<paths['/api/v1/audit/events']['get']['parameters']['query']>

export const permissionsQueryOptions = queryOptions({
  queryKey: ['access', 'permissions'],
  queryFn: async ({ signal }) =>
    unwrap(await api.GET('/api/v1/permissions', { signal })).permissions,
  staleTime: Infinity,
})

export const rolesQueryOptions = queryOptions({
  queryKey: ['access', 'roles'],
  queryFn: async ({ signal }) => unwrap(await api.GET('/api/v1/roles', { signal })).roles,
})

export const roleAssignmentsQueryOptions = (roleKey: string) =>
  queryOptions({
    queryKey: ['access', 'roles', roleKey, 'assignments'],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET('/api/v1/roles/{roleKey}/assignments', {
          params: { path: { roleKey } },
          signal,
        }),
      ).principals,
  })

export const groupsQueryOptions = queryOptions({
  queryKey: ['access', 'groups'],
  queryFn: async ({ signal }) => unwrap(await api.GET('/api/v1/groups', { signal })).groups,
})

export const groupMembersQueryOptions = (groupId: string) =>
  queryOptions({
    queryKey: ['access', 'groups', groupId, 'members'],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET('/api/v1/groups/{groupId}/members', {
          params: { path: { groupId } },
          signal,
        }),
      ).userIds,
  })

/** Pages of audit events matching filter, oldest first, 100 at a time. */
export const auditEventsQueryOptions = (filter: AuditFilter) =>
  infiniteQueryOptions({
    queryKey: ['audit', 'events', filter],
    queryFn: async ({ pageParam, signal }) =>
      unwrap(
        await api.GET('/api/v1/audit/events', {
          params: { query: { ...filter, after: pageParam, limit: 100 } },
          signal,
        }),
      ),
    initialPageParam: 0,
    getNextPageParam: (page) => page.nextAfter,
  })

/** Removes empty strings so they are not sent as filters. */
export function compactFilter(filter: AuditFilter): AuditFilter {
  return Object.fromEntries(Object.entries(filter).filter(([, v]) => v !== ''))
}

export type Setting = components['schemas']['Setting']

export const settingsQueryOptions = queryOptions({
  queryKey: ['admin', 'settings'],
  queryFn: async ({ signal }) => unwrap(await api.GET('/api/v1/settings', { signal })).items,
})
