// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { queryOptions } from '@tanstack/react-query'

import { api, unwrap } from './client'
import type { components } from './schema.gen'

export type Branding = components['schemas']['Branding']
export type BrandingInput = components['schemas']['BrandingInput']

export const brandingQueryOptions = queryOptions({
  queryKey: ['branding'],
  queryFn: async ({ signal }) => unwrap(await api.GET('/api/v1/branding', { signal })),
  staleTime: 5 * 60_000,
  retry: false,
})

export const brandingLogoUrl = (version: number) => `/api/v1/branding/logo?v=${String(version)}`
