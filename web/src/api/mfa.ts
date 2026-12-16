// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { queryOptions } from '@tanstack/react-query'

import { api, unwrap } from './client'
import type { components } from './schema.gen'

export type MfaStatus = components['schemas']['MfaStatus']
export type MfaPolicy = components['schemas']['MfaPolicy']
export type MfaRequired = components['schemas']['MfaRequired']
export type Passkey = components['schemas']['Passkey']

export const mfaStatusQueryOptions = queryOptions({
  queryKey: ['auth', 'mfa'],
  queryFn: async ({ signal }) => unwrap(await api.GET('/api/v1/auth/mfa', { signal })),
})

export const passkeysQueryOptions = queryOptions({
  queryKey: ['auth', 'passkeys'],
  queryFn: async ({ signal }) => unwrap(await api.GET('/api/v1/auth/passkeys', { signal })),
})

export const mfaSettingsQueryOptions = queryOptions({
  queryKey: ['settings', 'mfa'],
  queryFn: async ({ signal }) => unwrap(await api.GET('/api/v1/settings/mfa', { signal })),
})
