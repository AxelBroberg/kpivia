// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { queryOptions } from '@tanstack/react-query'

import { api, unwrap } from './client'
import type { components } from './schema.gen'

export type SamlProvider = components['schemas']['SamlProvider']
export type SamlProviderInput = components['schemas']['SamlProviderInput']
export type SamlCertificate = components['schemas']['SamlCertificate']
export type SamlMetadataImportResult = components['schemas']['SamlMetadataImportResult']

export const samlProvidersQueryOptions = queryOptions({
  queryKey: ['settings', 'saml', 'providers'],
  queryFn: async ({ signal }) =>
    unwrap(await api.GET('/api/v1/settings/saml/providers', { signal })).items,
})

/** URL that starts a SAML sign-in; the browser navigates to it (a redirect chain follows). */
export function samlStartUrl(providerId: string, redirect?: string): string {
  const base = `/api/v1/auth/saml/${encodeURIComponent(providerId)}/start`
  return redirect ? `${base}?redirect=${encodeURIComponent(redirect)}` : base
}
