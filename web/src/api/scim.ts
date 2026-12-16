// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { queryOptions } from '@tanstack/react-query'

import { api, unwrap } from './client'
import type { components } from './schema.gen'

export type ScimSettings = components['schemas']['ScimSettings']
export type ScimSettingsInput = components['schemas']['ScimSettingsInput']

export const scimSettingsQueryOptions = queryOptions({
  queryKey: ['settings', 'scim'],
  queryFn: async ({ signal }) => unwrap(await api.GET('/api/v1/settings/scim', { signal })),
})
