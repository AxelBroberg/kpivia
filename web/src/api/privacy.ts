// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { queryOptions } from '@tanstack/react-query'

import { api, unwrap } from './client'
import type { components } from './schema.gen'

export type PrivacyInventory = components['schemas']['PrivacyInventory']
export type PrivacyCategory = components['schemas']['PrivacyCategory']

export const privacyInventoryQueryOptions = queryOptions({
  queryKey: ['privacy', 'inventory'],
  queryFn: async ({ signal }) => unwrap(await api.GET('/api/v1/privacy/inventory', { signal })),
})

/** Downloads are plain links: the session cookie authorises them. */
export const personalDataExportUrl = (userId: string) =>
  `/api/v1/users/${encodeURIComponent(userId)}/data-export`
export const ownDataExportUrl = '/api/v1/auth/data-export'
export const privacyTemplateUrl = (template: 'ropa' | 'dpia') =>
  `/api/v1/privacy/templates/${template}`
