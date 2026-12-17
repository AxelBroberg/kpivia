// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

/**
 * "Ask a question" box of the query designer. It only appears when an
 * administrator has turned the AI assistant on. The answer is a semantic query
 * that replaces the designer's query; nothing runs until the person runs it, and
 * they can edit it first.
 */

import { useMutation, useQuery } from '@tanstack/react-query'
import { Sparkles } from 'lucide-react'
import { useId, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { aiStatusQueryOptions, askAiQuestion } from '@/api/ai'
import { FormError } from '@/components/auth/fields'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import type { SemanticQuery } from '@/lib/query-builder'

const MAX_QUESTION = 1000

export function AskAssistant({ onQuery }: { onQuery: (query: SemanticQuery) => void }) {
  const { t } = useTranslation()
  const status = useQuery(aiStatusQueryOptions)
  const [question, setQuestion] = useState('')
  const inputId = useId()
  const hintId = useId()
  const ask = useMutation({
    mutationFn: askAiQuestion,
    onSuccess: (answer) => {
      onQuery(answer.query)
    },
  })

  if (!status.data?.enabled) return null
  const trimmed = question.trim()

  return (
    <form
      className="grid gap-2 rounded-lg border bg-card p-3"
      aria-label={t('documents.queryPanel.ask.title')}
      onSubmit={(e) => {
        e.preventDefault()
        if (trimmed && !ask.isPending) ask.mutate(trimmed)
      }}
    >
      <label htmlFor={inputId} className="flex items-center gap-1.5 text-sm font-semibold">
        <Sparkles className="size-4" aria-hidden />
        {t('documents.queryPanel.ask.title')}
      </label>
      <div className="flex gap-2">
        <Input
          id={inputId}
          value={question}
          maxLength={MAX_QUESTION}
          placeholder={t('documents.queryPanel.ask.placeholder')}
          aria-describedby={hintId}
          onChange={(e) => {
            setQuestion(e.target.value)
          }}
        />
        <Button type="submit" disabled={!trimmed || ask.isPending}>
          {ask.isPending
            ? t('documents.queryPanel.ask.asking')
            : t('documents.queryPanel.ask.button')}
        </Button>
      </div>
      <p id={hintId} className="text-xs text-muted-foreground">
        {t('documents.queryPanel.ask.privacy', { provider: status.data.provider ?? '' })}
      </p>
      {ask.isError && <FormError error={ask.error} />}
      {ask.isSuccess && ask.data.explanation && (
        <p role="status" className="text-sm">
          {ask.data.explanation}
        </p>
      )}
    </form>
  )
}
