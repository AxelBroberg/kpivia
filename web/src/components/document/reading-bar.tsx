// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { ListFilter } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'

import type { Answers, DocumentPrompt } from './prompts'
import { answerSummary } from './reading-mode'

/**
 * The page filters of Reading mode: one button per prompt showing its current
 * answer; any of them opens the prompts dialog to change the answers. Targets
 * are at least 44 px so it works by touch.
 */
export function ReadingBar({
  prompts,
  answers,
  onOpen,
}: {
  prompts: readonly DocumentPrompt[]
  answers: Answers
  onOpen: () => void
}) {
  const { t } = useTranslation()
  if (prompts.length === 0) return null
  return (
    <div
      role="group"
      aria-label={t('documents.reading.filters')}
      className="flex flex-wrap items-center gap-1"
    >
      {prompts.map((p) => (
        <Button
          key={p.id}
          variant="outline"
          className="min-h-11 min-w-11"
          title={t('documents.reading.filtersHint')}
          onClick={onOpen}
        >
          <ListFilter aria-hidden="true" />
          <span className="font-medium">{p.label}</span>
          <span className="text-muted-foreground">
            {answerSummary(p, answers) ?? t('documents.reading.all')}
          </span>
        </Button>
      ))}
    </div>
  )
}
