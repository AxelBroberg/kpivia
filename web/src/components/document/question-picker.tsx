// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { questionsQueryOptions } from '@/api/documents'
import { questionQueryOptions, type Question } from '@/api/content'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'

import { questionQuery } from './question'

interface Props {
  onClose: () => void
  /** The chosen question; its query is copied, the question stays as it is. */
  onPick: (question: Question) => void
}

/** Lists the saved questions the user can read and hands one over. */
export function QuestionPicker({ onClose, onPick }: Props) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const list = useQuery(questionsQueryOptions)
  const [search, setSearch] = useState('')
  const [busy, setBusy] = useState<string | undefined>()
  const needle = search.trim().toLowerCase()
  const shown = (list.data ?? []).filter(
    (q) => needle === '' || q.name.toLowerCase().includes(needle),
  )

  const pick = async (id: string) => {
    setBusy(id)
    try {
      const question = await queryClient.query(questionQueryOptions(id))
      if (!questionQuery(question.definition)) {
        toast.error(t('documents.queries.pickUnsupported'))
        return
      }
      onPick(question)
      onClose()
    } catch {
      toast.error(t('documents.queries.pickError'))
    } finally {
      setBusy(undefined)
    }
  }

  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) onClose()
      }}
    >
      <DialogContent className="max-h-[85dvh] grid-rows-[auto_auto_minmax(0,1fr)_auto] overflow-hidden">
        <DialogHeader>
          <DialogTitle>{t('documents.queries.pickTitle')}</DialogTitle>
          <DialogDescription>{t('documents.queries.pickBody')}</DialogDescription>
        </DialogHeader>
        <Input
          type="search"
          className="h-11"
          aria-label={t('documents.queries.pickFind')}
          placeholder={t('documents.queries.pickFind')}
          value={search}
          onChange={(e) => {
            setSearch(e.target.value)
          }}
        />
        <div className="min-h-0 overflow-y-auto">
          {list.isPending ? (
            <p role="status" className="p-2 text-sm text-muted-foreground">
              {t('documents.queries.pickLoading')}
            </p>
          ) : list.isError ? (
            <p role="alert" className="p-2 text-sm text-destructive">
              {t('documents.queries.pickError')}
            </p>
          ) : shown.length === 0 ? (
            <p className="p-2 text-sm text-muted-foreground">{t('documents.queries.pickEmpty')}</p>
          ) : (
            <ul className="grid gap-1" aria-label={t('documents.queries.pickTitle')}>
              {shown.map((q) => (
                <li key={q.id}>
                  <button
                    type="button"
                    disabled={busy !== undefined}
                    aria-label={t('documents.queries.pickAdd', { name: q.name })}
                    onClick={() => {
                      void pick(q.id)
                    }}
                    className="flex min-h-11 w-full touch-manipulation items-center gap-2 rounded-md border px-3 text-left text-sm outline-none hover:bg-accent focus-visible:ring-[3px] focus-visible:ring-ring/50 disabled:opacity-50"
                  >
                    <span className="truncate">{q.name}</span>
                  </button>
                </li>
              ))}
            </ul>
          )}
        </div>
        <div className="flex justify-end">
          <Button variant="outline" className="min-h-11" onClick={onClose}>
            {t('documents.queries.pickCancel')}
          </Button>
        </div>
      </DialogContent>
    </Dialog>
  )
}
