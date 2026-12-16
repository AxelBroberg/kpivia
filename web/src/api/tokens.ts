// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { queryOptions } from '@tanstack/react-query'

import { api, unwrap } from './client'
import type { components } from './schema.gen'

export type APIToken = components['schemas']['APIToken']
export type NewAPIToken = components['schemas']['NewAPIToken']
export type ServiceAccount = components['schemas']['ServiceAccount']
export type CreateAPITokenRequest = components['schemas']['CreateAPITokenRequest']

/** Whose tokens: the signed-in user's, or a service account's. */
export type TokenOwner = { kind: 'me' } | { kind: 'serviceAccount'; id: string }

export function tokensQueryOptions(owner: TokenOwner) {
  return queryOptions({
    queryKey: owner.kind === 'me' ? ['tokens', 'me'] : ['tokens', 'serviceAccount', owner.id],
    queryFn: async ({ signal }): Promise<APIToken[]> =>
      owner.kind === 'me'
        ? unwrap(await api.GET('/api/v1/tokens', { signal }))
        : unwrap(
            await api.GET('/api/v1/service-accounts/{serviceAccountId}/tokens', {
              params: { path: { serviceAccountId: owner.id } },
              signal,
            }),
          ),
  })
}

export async function createToken(
  owner: TokenOwner,
  body: CreateAPITokenRequest,
): Promise<NewAPIToken> {
  return owner.kind === 'me'
    ? unwrap(await api.POST('/api/v1/tokens', { body }))
    : unwrap(
        await api.POST('/api/v1/service-accounts/{serviceAccountId}/tokens', {
          params: { path: { serviceAccountId: owner.id } },
          body,
        }),
      )
}

export async function revokeToken(tokenId: string) {
  const result = await api.DELETE('/api/v1/tokens/{tokenId}', { params: { path: { tokenId } } })
  if (result.response.status !== 204) unwrap(result)
}

export const scopesQueryOptions = queryOptions({
  queryKey: ['tokens', 'scopes'],
  queryFn: async ({ signal }) => unwrap(await api.GET('/api/v1/tokens/scopes', { signal })),
  staleTime: Infinity,
})

export const serviceAccountsQueryOptions = queryOptions({
  queryKey: ['serviceAccounts'],
  queryFn: async ({ signal }) => unwrap(await api.GET('/api/v1/service-accounts', { signal })),
})
