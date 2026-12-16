// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { FileText } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { createDocument } from '@/api/documents'
import { Button } from '@/components/ui/button'

import { isRunnable, type DocQuery } from './model'
import { documentFromQuery } from './question'

/** Opens what Explore holds as a one-query document; Explore itself is not changed. */
export function OpenAsDocument({ query, name }: { query: DocQuery | undefined; name: string }) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const create = useMutation({
    mutationFn: async () => {
      const definition = query && documentFromQuery(name, query)
      if (!definition) throw new Error('no query')
      return createDocument(name.slice(0, 200), definition)
    },
    onSuccess: async (doc) => {
      await queryClient.invalidateQueries({ queryKey: ['content', 'document'] })
      await navigate({ to: '/documents/$documentId', params: { documentId: doc.id } })
    },
    onError: () => toast.error(t('documents.fromQuestion.error')),
  })
  return (
    <Button
      variant="ghost"
      size="sm"
      disabled={!query || !isRunnable(query) || create.isPending}
      onClick={() => {
        create.mutate()
      }}
    >
      <FileText aria-hidden="true" />
      {t('documents.fromQuestion.openAs')}
    </Button>
  )
}
