import { queryOptions } from '@tanstack/react-query'

import { api, unwrap } from './client'

export const versionQueryOptions = queryOptions({
  queryKey: ['version'],
  queryFn: async ({ signal }) => unwrap(await api.GET('/api/v1/version', { signal })),
  staleTime: 5 * 60 * 1000,
})
