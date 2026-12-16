// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useQuery } from '@tanstack/react-query'
import { useId, useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { questionQueryOptions, searchQueryOptions } from '@/api/content'
import { modelsQueryOptions } from '@/api/semantic'
import { BuilderControls } from '@/components/explore/query-builder'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import {
  type BuilderState,
  type SemanticQuery,
  buildFields,
  fromQuery,
  toQuery,
} from '@/lib/query-builder'

/**
 * Picks the report's dataset: build a semantic query with the visual builder
 * or start from a saved question.
 */
export function DatasetPicker({
  query,
  onChange,
}: {
  query: Record<string, unknown> | undefined
  onChange: (query: SemanticQuery) => void
}) {
  const { t } = useTranslation()
  const models = useQuery(modelsQueryOptions)
  const fields = useMemo(() => buildFields(models.data ?? []), [models.data])
  const byRef = useMemo(() => new Map(fields.map((f) => [f.ref, f])), [fields])
  const [state, setState] = useState<BuilderState>(() => fromQuery(query))

  const apply = (next: BuilderState) => {
    setState(next)
    const q = toQuery(next, byRef)
    if (q) onChange(q)
  }

  if (models.isPending) return <p className="text-xs text-muted-foreground">…</p>
  if (models.isError || fields.length === 0) {
    return <p className="text-xs text-muted-foreground">{t('reports.designer.noModels')}</p>
  }
  return (
    <div className="grid gap-3">
      <SavedQuestionPicker
        onPick={(q) => {
          apply(fromQuery(q))
        }}
      />
      <BuilderControls
        fields={fields}
        byRef={byRef}
        state={state}
        onChange={(patch) => {
          apply({ ...state, ...patch })
        }}
      />
    </div>
  )
}

function SavedQuestionPicker({ onPick }: { onPick: (query: SemanticQuery) => void }) {
  const { t } = useTranslation()
  const id = useId()
  const [text, setText] = useState('')
  const [picked, setPicked] = useState<string | undefined>()
  const q = text.trim()
  const results = useQuery({ ...searchQueryOptions(q), enabled: q.length >= 2 })
  const question = useQuery({
    ...questionQueryOptions(picked ?? ''),
    enabled: picked !== undefined,
  })
  const def = question.data?.definition
  const usable = def?.kind === 'semantic' && def.query !== undefined
  return (
    <div className="grid gap-1">
      <Label htmlFor={id} className="text-xs">
        {t('reports.designer.savedQuestion')}
      </Label>
      <Input
        id={id}
        className="h-11"
        value={text}
        placeholder={t('reports.designer.savedQuestionSearch')}
        onChange={(e) => {
          setText(e.target.value)
          setPicked(undefined)
        }}
      />
      {picked === undefined && (
        <ul className="grid gap-1">
          {(results.data ?? [])
            .filter((r) => r.type === 'question')
            .map((r) => (
              <li key={r.id}>
                <button
                  type="button"
                  className="min-h-11 w-full rounded-md border px-2 text-left text-sm"
                  onClick={() => {
                    setPicked(r.id)
                  }}
                >
                  {r.name}
                </button>
              </li>
            ))}
        </ul>
      )}
      {picked !== undefined && question.isSuccess && !usable && (
        <p role="alert" className="text-xs text-destructive">
          {t('reports.designer.savedQuestionNotSemantic')}
        </p>
      )}
      {picked !== undefined && usable && (
        <button
          type="button"
          className="min-h-11 rounded-md border px-2 text-sm"
          onClick={() => {
            onPick(def.query as SemanticQuery)
            setPicked(undefined)
            setText('')
          }}
        >
          {t('reports.designer.useQuestion', { name: question.data?.name ?? '' })}
        </button>
      )}
    </div>
  )
}
