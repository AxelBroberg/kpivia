import { api, unwrap } from './client'

export const statusQueryOptions = {
  queryKey: ['system-status'],
  queryFn: async ({ signal }: { signal: AbortSignal }) =>
    unwrap(await api.GET('/api/v1/admin/status', { signal })),
  staleTime: 60_000,
}
