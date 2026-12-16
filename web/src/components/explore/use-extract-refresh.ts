// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { ApiError } from '@/api/client'
import { extractKeys, refreshExtract } from '@/api/extracts'

const deniedKey = ['extracts', 'refresh-denied'] as const

/** Queues refreshes of extracts by id. The API does not list the caller's permissions, so the
 * action stays visible until the server answers 403 (extracts.manage missing). */
export function useExtractRefresh() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const denied = queryClient.getQueryData<boolean>(deniedKey) === true
  const mutation = useMutation({
    mutationFn: async (ids: readonly string[]) => {
      await Promise.all(ids.map((id) => refreshExtract(id)))
    },
    onSuccess: async () => {
      toast.success(t('extracts.refreshRequested'))
      await queryClient.invalidateQueries({ queryKey: extractKeys.list() })
    },
    onError: (error) => {
      if (error instanceof ApiError && error.status === 403) {
        queryClient.setQueryData(deniedKey, true)
        toast.error(t('extracts.errors.forbidden'))
      } else if (error instanceof ApiError && error.status === 409) {
        toast.info(t('extracts.errors.busy'))
      } else {
        toast.error(t('extracts.errors.generic'))
      }
    },
  })
  return { denied, pending: mutation.isPending, refresh: mutation.mutate }
}
