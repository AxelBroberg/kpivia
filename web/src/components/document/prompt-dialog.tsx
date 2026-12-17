// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

/**
 * The questions of a document, asked when it opens and on every refresh. The
 * last answers are filled in; an optional prompt can be skipped, which drops
 * the filters that use it; required prompts block the run until answered.
 */

import { useEffect, useId, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'

import type { DocumentDefinition } from './model'
import { PromptControl } from './prompt-controls'
import { useChoices } from './use-choices'
import {
  answerFits,
  pruneAnswer,
  unanswered,
  type Answers,
  type DocumentPrompt,
  type PromptValue,
} from './prompts'

interface Props {
  prompts: readonly DocumentPrompt[]
  /** The last answers, filled in again. */
  answers: Answers
  definition: DocumentDefinition
  onSubmit: (answers: Answers) => void
  onCancel: () => void
}

/** Answers a prompt starts with: the last one, or false for a switch that has none. */
function startAnswers(prompts: readonly DocumentPrompt[], answers: Answers): Answers {
  const out: Answers = {}
  for (const p of prompts) {
    const a = answers[p.id]
    if (a && answerFits(p, a)) out[p.id] = a
    else if (p.type === 'boolean' && !p.optional) out[p.id] = [false]
  }
  return out
}

export function PromptDialog({ prompts, answers, definition, onSubmit, onCancel }: Props) {
  const { t } = useTranslation()
  const [draft, setDraft] = useState<Answers>(() => startAnswers(prompts, answers))
  // Optional prompts without an answer start skipped.
  const [skipped, setSkipped] = useState<ReadonlySet<string>>(
    () => new Set(prompts.filter((p) => p.optional && !answers[p.id]).map((p) => p.id)),
  )
  const missing = unanswered(prompts, draft)
  const hint = useId()

  const set = (id: string, values: PromptValue[]) => {
    setDraft((d) => ({ ...d, [id]: values }))
  }
  const submit = () => {
    if (missing.length > 0) return
    const out: Answers = {}
    for (const p of prompts) {
      const a = draft[p.id]
      if (!skipped.has(p.id) && a && answerFits(p, a)) out[p.id] = a
    }
    onSubmit(out)
  }

  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) onCancel()
      }}
    >
      <DialogContent
        className="max-h-[92dvh] grid-rows-[auto_minmax(0,1fr)_auto] overflow-hidden sm:max-w-2xl"
        aria-describedby={hint}
      >
        <DialogHeader>
          <DialogTitle>{t('documents.prompts.title')}</DialogTitle>
          <DialogDescription id={hint}>{t('documents.prompts.description')}</DialogDescription>
        </DialogHeader>
        <form
          id="prompt-form"
          className="grid min-h-0 content-start gap-5 overflow-y-auto pr-1"
          onSubmit={(e) => {
            e.preventDefault()
            submit()
          }}
        >
          {prompts.map((p) => (
            <PromptField
              key={p.id}
              prompt={p}
              definition={definition}
              values={draft[p.id] ?? []}
              parentValues={p.dependsOn === undefined ? undefined : draft[p.dependsOn]}
              skipped={skipped.has(p.id)}
              onChange={(v) => {
                set(p.id, v)
              }}
              onSkip={(skip) => {
                setSkipped((s) => {
                  const next = new Set(s)
                  if (skip) next.add(p.id)
                  else next.delete(p.id)
                  return next
                })
              }}
            />
          ))}
        </form>
        <DialogFooter className="items-center gap-2 sm:justify-between">
          <p role="status" className="text-sm text-muted-foreground">
            {missing.length > 0 ? t('documents.prompts.remaining', { count: missing.length }) : ''}
          </p>
          <div className="flex gap-2">
            <Button type="button" variant="outline" className="min-h-11" onClick={onCancel}>
              {t('documents.prompts.cancel')}
            </Button>
            <Button
              type="submit"
              form="prompt-form"
              className="min-h-11"
              disabled={missing.length > 0}
            >
              {t('documents.prompts.run')}
            </Button>
          </div>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

function PromptField({
  prompt,
  definition,
  values,
  parentValues,
  skipped,
  onChange,
  onSkip,
}: {
  prompt: DocumentPrompt
  definition: DocumentDefinition
  values: PromptValue[]
  /** The answer of the prompt this one depends on (cascading). */
  parentValues?: PromptValue[]
  skipped: boolean
  onChange: (values: PromptValue[]) => void
  onSkip: (skip: boolean) => void
}) {
  const { t } = useTranslation()
  const choices = useChoices(prompt, definition, parentValues)
  const labelId = useId()
  // A cascading answer that the narrowed list no longer offers is cleared.
  useEffect(() => {
    if (!prompt.dependsOn || choices?.status !== 'ready' || values.length === 0) return
    const kept = pruneAnswer(
      values,
      choices.items.map((c) => c.value),
    )
    if (kept.length !== values.length) onChange(kept)
  }, [prompt.dependsOn, choices, values, onChange])
  return (
    <fieldset
      className="grid gap-2 rounded-lg border p-3"
      data-testid={`prompt-${prompt.id}`}
      aria-labelledby={labelId}
    >
      <div className="flex min-h-11 flex-wrap items-center gap-2">
        <span id={labelId} className="text-sm font-medium">
          {prompt.label}
        </span>
        <Badge variant={prompt.optional ? 'outline' : 'secondary'}>
          {t(prompt.optional ? 'documents.prompts.optional' : 'documents.prompts.required')}
        </Badge>
        {prompt.multi && <Badge variant="outline">{t('documents.prompts.several')}</Badge>}
        {prompt.optional && (
          <Button
            type="button"
            variant={skipped ? 'default' : 'outline'}
            className="ml-auto min-h-11"
            aria-pressed={skipped}
            aria-label={t('documents.prompts.skipFor', { name: prompt.label })}
            onClick={() => {
              onSkip(!skipped)
            }}
          >
            {t(skipped ? 'documents.prompts.skipped' : 'documents.prompts.skip')}
          </Button>
        )}
      </div>
      {skipped ? (
        <p className="text-sm text-muted-foreground">{t('documents.prompts.skippedNote')}</p>
      ) : (
        <PromptControl
          prompt={prompt}
          label={prompt.label}
          values={values}
          onChange={onChange}
          choices={choices}
        />
      )}
    </fieldset>
  )
}
