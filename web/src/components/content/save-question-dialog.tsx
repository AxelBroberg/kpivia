// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { api, unwrap } from '@/api/client'
import { collectionsQueryOptions, type Question, type QuestionDefinition } from '@/api/content'
import { Field, FormError } from '@/components/auth/fields'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { formText } from '@/lib/form'

import { CollectionPicker } from './collection-picker'

interface SaveQuestionDialogProps {
  /** The query and chart settings to save. */
  definition: QuestionDefinition
  defaultName?: string
  /** Collection preselected in the picker. */
  collectionId?: string
  onClose: () => void
  onSaved?: (question: Question) => void
}

/**
 * Saves a query and its chart settings as a question. The explore screens
 * open this with the definition they built.
 */
export function SaveQuestionDialog({
  definition,
  defaultName = '',
  collectionId = '',
  onClose,
  onSaved,
}: SaveQuestionDialogProps) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const collections = useQuery(collectionsQueryOptions)
  const [target, setTarget] = useState(collectionId)
  const save = useMutation({
    mutationFn: async (body: { name: string; description: string }) =>
      unwrap(
        await api.POST('/api/v1/questions', {
          body: { ...body, definition, collectionId: target || null },
        }),
      ),
    onSuccess: async (question) => {
      toast.success(t('content.questionSaved', { name: question.name }))
      await queryClient.invalidateQueries({ queryKey: ['content', 'items'] })
      onSaved?.(question)
      onClose()
    },
  })

  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) onClose()
      }}
    >
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{t('content.saveQuestionTitle')}</DialogTitle>
          <DialogDescription>{t('content.saveQuestionDescription')}</DialogDescription>
        </DialogHeader>
        <form
          id="save-question-form"
          className="grid gap-4"
          onSubmit={(e) => {
            e.preventDefault()
            const form = new FormData(e.currentTarget)
            save.mutate({
              name: formText(form, 'name'),
              description: formText(form, 'description'),
            })
          }}
        >
          <FormError error={save.error} />
          <Field
            label={t('content.questionName')}
            name="name"
            required
            maxLength={200}
            defaultValue={defaultName}
          />
          <Field label={t('content.questionDescription')} name="description" maxLength={2000} />
          <CollectionPicker
            collections={collections.data ?? []}
            value={target}
            onChange={setTarget}
          />
          <p className="text-xs text-muted-foreground">{t('content.privateNote')}</p>
        </form>
        <DialogFooter>
          <Button variant="outline" onClick={onClose}>
            {t('content.cancel')}
          </Button>
          <Button type="submit" form="save-question-form" disabled={save.isPending}>
            {save.isPending ? t('content.working') : t('content.save')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
