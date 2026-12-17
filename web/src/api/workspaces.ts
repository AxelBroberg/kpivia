// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { queryOptions } from '@tanstack/react-query'

import { api, unwrap } from './client'
import type { components } from './schema.gen'

export type Workspace = components['schemas']['Workspace']
export type WorkspaceList = components['schemas']['WorkspaceList']

export const workspacesQueryOptions = queryOptions({
  queryKey: ['workspaces'],
  queryFn: async ({ signal }) => unwrap(await api.GET('/api/v1/workspaces', { signal })),
  retry: false,
})

export const workspaceUsersQueryOptions = queryOptions({
  queryKey: ['workspaces', 'users'],
  queryFn: async ({ signal }) => unwrap(await api.GET('/api/v1/users', { signal })),
  retry: false,
})
