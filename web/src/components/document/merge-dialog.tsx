// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { ChevronDown, ChevronRight, Link2, Plus, Trash2, Wand2 } from 'lucide-react'
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { NativeSelect } from '@/components/ui/native-select'

import { MAX_MERGE_KEYS, suggestMerges, typeGroup, type MergeDimension } from './merge'
import {
  addMergeKey,
  MAX_NAME,
  removeMergeKey,
  renameMergeKey,
  type DocumentDefinition,
} from './model'
import { useMergeQueries } from './use-merge-queries'

/**
 * The list of merged dimensions with one-tap suggestions and a form to create
 * one: pick a dimension in two or more queries (of the same data type) and name
 * the merged dimension.
 */
export function MergeEditor({
  definition,
  onCommit,
  readOnly = false,
}: {
  definition: DocumentDefinition
  onCommit: (d: DocumentDefinition) => void
  readOnly?: boolean
}) {
  const { t } = useTranslation()
  const { queries, loading } = useMergeQueries(definition)
  const keys = useMemo(() => definition.mergeKeys ?? [], [definition.mergeKeys])
  const suggestions = useMemo(() => suggestMerges(queries, keys), [queries, keys])
  const nameOf = (id: string) => definition.queries.find((q) => q.id === id)?.name ?? id
  const atMax = keys.length >= MAX_MERGE_KEYS

  const [picks, setPicks] = useState<Record<string, string>>({})
  const [name, setName] = useState('')
  const chosen = queries.flatMap((q) => {
    const d = q.dimensions.find((x) => x.name === picks[q.id])
    return d ? [{ q, d }] : []
  })
  const group = chosen[0] ? typeGroup(chosen[0].d.type) : undefined
  const fits = (d: MergeDimension) => group === undefined || typeGroup(d.type) === group
  const ready = chosen.length >= 2 && !atMax
  const [open, setOpen] = useState<string | undefined>()

  const create = () => {
    const fields = chosen.map(({ q, d }) => ({ queryId: q.id, field: d.name }))
    const r = addMergeKey(definition, name.trim() || (chosen[0]?.d.label ?? ''), fields)
    if (r.definition === definition) return
    onCommit(r.definition)
    setPicks({})
    setName('')
  }

  if (definition.queries.length < 2) {
    return <p className="text-sm text-muted-foreground">{t('documents.merge.needQueries')}</p>
  }
  return (
    <div className="grid gap-4">
      <p className="text-sm text-muted-foreground">{t('documents.merge.intro')}</p>

      <section className="grid gap-2" aria-label={t('documents.merge.title')}>
        <h3 className="text-xs font-semibold tracking-wide text-muted-foreground uppercase">
          {t('documents.merge.title')}
        </h3>
        {keys.length === 0 ? (
          <p className="rounded-md border border-dashed p-3 text-sm text-muted-foreground">
            {t('documents.merge.none')}
          </p>
        ) : (
          <ul className="grid gap-1">
            {keys.map((k) => (
              <li key={k.name} className="grid gap-1 rounded-md border bg-card p-1">
                <div className="flex items-center gap-1">
                  <Link2 aria-hidden="true" className="ml-2 size-4 shrink-0 text-primary" />
                  <KeyName
                    name={k.name}
                    readOnly={readOnly}
                    onRename={(to) => {
                      onCommit(renameMergeKey(definition, k.name, to))
                    }}
                  />
                  <Button
                    variant="ghost"
                    size="icon"
                    className="size-11 shrink-0"
                    aria-expanded={open === k.name}
                    aria-label={t('documents.merge.showSources', { name: k.name })}
                    onClick={() => {
                      setOpen(open === k.name ? undefined : k.name)
                    }}
                  >
                    {open === k.name ? (
                      <ChevronDown aria-hidden="true" />
                    ) : (
                      <ChevronRight aria-hidden="true" />
                    )}
                  </Button>
                  <Button
                    variant="ghost"
                    size="icon"
                    className="size-11 shrink-0"
                    disabled={readOnly}
                    aria-label={t('documents.merge.remove', { name: k.name })}
                    onClick={() => {
                      onCommit(removeMergeKey(definition, k.name))
                    }}
                  >
                    <Trash2 aria-hidden="true" />
                  </Button>
                </div>
                {open === k.name && (
                  <ul
                    aria-label={t('documents.merge.sources', { name: k.name })}
                    className="grid gap-0.5 px-3 pb-2 text-sm text-muted-foreground"
                  >
                    {k.fields.map((f) => (
                      <li key={f.queryId}>
                        {t('documents.merge.sourceLine', {
                          query: nameOf(f.queryId),
                          field: f.field,
                        })}
                      </li>
                    ))}
                  </ul>
                )}
              </li>
            ))}
          </ul>
        )}
        {atMax && (
          <p className="text-xs text-muted-foreground">
            {t('documents.merge.max', { max: MAX_MERGE_KEYS })}
          </p>
        )}
      </section>

      {!readOnly && suggestions.length > 0 && !atMax && (
        <section className="grid gap-2" aria-label={t('documents.merge.suggestions')}>
          <h3 className="text-xs font-semibold tracking-wide text-muted-foreground uppercase">
            {t('documents.merge.suggestions')}
          </h3>
          <ul className="grid gap-1">
            {suggestions.map((s) => (
              <li key={s.name}>
                <Button
                  variant="outline"
                  className="h-auto min-h-11 w-full justify-start py-2 text-left whitespace-normal"
                  onClick={() => {
                    onCommit(addMergeKey(definition, s.name, s.fields).definition)
                  }}
                >
                  <Wand2 aria-hidden="true" />
                  {t('documents.merge.suggestion', {
                    name: s.name,
                    queries: s.fields.map((f) => nameOf(f.queryId)).join(', '),
                  })}
                </Button>
              </li>
            ))}
          </ul>
        </section>
      )}

      {!readOnly && (
        <section className="grid gap-3 rounded-md border p-3" aria-label={t('documents.merge.new')}>
          <h3 className="text-xs font-semibold tracking-wide text-muted-foreground uppercase">
            {t('documents.merge.new')}
          </h3>
          {loading && (
            <p role="status" className="text-xs text-muted-foreground">
              {t('documents.merge.loading')}
            </p>
          )}
          {queries.map((q) => (
            <label key={q.id} className="grid gap-1 text-sm">
              <span className="font-medium">{t('documents.merge.pick', { query: q.name })}</span>
              <NativeSelect
                className="h-11"
                value={picks[q.id] ?? ''}
                onChange={(e) => {
                  setPicks((p) => ({ ...p, [q.id]: e.target.value }))
                }}
              >
                <option value="">{t('documents.merge.pickNone')}</option>
                {q.dimensions.filter(fits).map((d) => (
                  <option key={d.name} value={d.name}>
                    {d.label}
                  </option>
                ))}
              </NativeSelect>
            </label>
          ))}
          <p className="text-xs text-muted-foreground">{t('documents.merge.sameType')}</p>
          <label className="grid gap-1 text-sm">
            <span className="font-medium">{t('documents.merge.name')}</span>
            <Input
              className="h-11"
              value={name}
              maxLength={MAX_NAME}
              placeholder={chosen[0]?.d.label ?? ''}
              onChange={(e) => {
                setName(e.target.value)
              }}
            />
          </label>
          <Button className="min-h-11 justify-start" disabled={!ready} onClick={create}>
            <Plus aria-hidden="true" />
            {t('documents.merge.add')}
          </Button>
          {chosen.length < 2 && (
            <p className="text-xs text-muted-foreground">{t('documents.merge.needTwo')}</p>
          )}
        </section>
      )}
    </div>
  )
}

/** The name of a merged dimension, renamed when the field is left. */
function KeyName({
  name,
  readOnly,
  onRename,
}: {
  name: string
  readOnly: boolean
  onRename: (to: string) => void
}) {
  const { t } = useTranslation()
  const [draft, setDraft] = useState(name)
  return (
    <Input
      className="h-11 min-w-0 flex-1"
      aria-label={t('documents.merge.rename', { name })}
      value={draft}
      maxLength={MAX_NAME}
      disabled={readOnly}
      onChange={(e) => {
        setDraft(e.target.value)
      }}
      onBlur={() => {
        if (draft.trim() && draft.trim() !== name) onRename(draft)
        // Whether it took (a taken name does not), show what the document holds.
        setDraft(name)
      }}
    />
  )
}

/** The merge editor in a dialog, opened from the data panel or the query panel. */
export function MergeDialog({
  definition,
  onCommit,
  onClose,
  readOnly,
}: {
  definition: DocumentDefinition
  onCommit: (d: DocumentDefinition) => void
  onClose: () => void
  readOnly?: boolean
}) {
  const { t } = useTranslation()
  return (
    <Dialog
      open
      onOpenChange={(o) => {
        if (!o) onClose()
      }}
    >
      <DialogContent className="max-h-[90dvh] overflow-y-auto sm:max-w-xl">
        <DialogHeader>
          <DialogTitle>{t('documents.merge.dialogTitle')}</DialogTitle>
          <DialogDescription className="sr-only">{t('documents.merge.intro')}</DialogDescription>
        </DialogHeader>
        <MergeEditor definition={definition} onCommit={onCommit} readOnly={readOnly} />
        <Button className="min-h-11" onClick={onClose}>
          {t('documents.merge.done')}
        </Button>
      </DialogContent>
    </Dialog>
  )
}
