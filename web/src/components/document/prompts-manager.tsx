// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

/** Design mode: add, edit and delete the prompts of a document. */

import { useQuery } from '@tanstack/react-query'
import { Plus, Trash2 } from 'lucide-react'
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { modelsQueryOptions } from '@/api/semantic'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { NativeSelect } from '@/components/ui/native-select'
import { buildFields } from '@/lib/query-builder'
import { cn } from '@/lib/utils'

import type { DocumentDefinition } from './model'
import { PromptControl } from './prompt-controls'
import { useChoices } from './use-choices'
import {
  MAX_PROMPT_LABEL,
  MAX_PROMPTS,
  PROMPT_TYPES,
  addPrompt,
  eligibleParents,
  parseValue,
  promptUses,
  promptsOf,
  removePrompt,
  updatePrompt,
  valueText,
  type DocumentPrompt,
  type PromptSource,
  type PromptType,
  type PromptValue,
} from './prompts'
import { useCanQuery } from './use-results'

interface Props {
  definition: DocumentDefinition
  /** One undoable change of the definition. */
  onChange: (d: DocumentDefinition) => void
  onClose: () => void
  /** The prompt to show first. */
  initialId?: string
}

type SourceKind = 'none' | PromptSource['kind']

export function PromptsManager({ definition, onChange, onClose, initialId }: Props) {
  const { t } = useTranslation()
  const prompts = promptsOf(definition)
  const [selectedId, setSelectedId] = useState(initialId ?? prompts[0]?.id)
  const selected = prompts.find((p) => p.id === selectedId) ?? prompts[0]
  const atMax = prompts.length >= MAX_PROMPTS

  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) onClose()
      }}
    >
      <DialogContent className="max-h-[94dvh] grid-rows-[auto_minmax(0,1fr)] overflow-hidden sm:max-w-4xl">
        <DialogHeader className="flex-row items-center gap-3 text-left">
          <div className="min-w-0 flex-1">
            <DialogTitle>{t('documents.prompts.manageTitle')}</DialogTitle>
            <DialogDescription>{t('documents.prompts.manageBody')}</DialogDescription>
          </div>
          <Button className="min-h-11" onClick={onClose}>
            {t('documents.queries.done')}
          </Button>
        </DialogHeader>
        <div className="grid min-h-0 gap-4 min-[760px]:grid-cols-[14rem_minmax(0,1fr)]">
          <nav
            aria-label={t('documents.prompts.title')}
            className="flex min-h-0 flex-col gap-2 overflow-y-auto"
          >
            <ul className="grid gap-1">
              {prompts.map((p) => (
                <li key={p.id}>
                  <button
                    type="button"
                    aria-current={p.id === selected?.id ? 'true' : undefined}
                    onClick={() => {
                      setSelectedId(p.id)
                    }}
                    className={cn(
                      'flex min-h-11 w-full touch-manipulation items-center gap-2 rounded-md border px-2 text-left text-sm outline-none focus-visible:ring-[3px] focus-visible:ring-ring/50',
                      p.id === selected?.id
                        ? 'border-primary bg-primary/10 font-medium text-primary'
                        : 'hover:bg-accent',
                    )}
                  >
                    <span className="truncate">{p.label}</span>
                  </button>
                </li>
              ))}
            </ul>
            <Button
              variant="outline"
              className="min-h-11 justify-start"
              disabled={atMax}
              onClick={() => {
                const r = addPrompt(definition, { label: t('documents.prompts.newLabel') })
                onChange(r.definition)
                setSelectedId(r.id)
              }}
            >
              <Plus aria-hidden="true" />
              {t('documents.prompts.add')}
            </Button>
            <p className="text-xs text-muted-foreground">
              {t('documents.prompts.count', { used: prompts.length, max: MAX_PROMPTS })}
            </p>
          </nav>
          <div className="min-h-0 min-w-0 overflow-y-auto pr-1">
            {selected ? (
              <PromptForm
                key={selected.id}
                prompt={selected}
                definition={definition}
                onChange={onChange}
                onDeleted={() => {
                  setSelectedId(undefined)
                }}
              />
            ) : (
              <div className="rounded-lg border border-dashed p-6 text-sm">
                <p className="font-medium">{t('documents.prompts.empty')}</p>
                <p className="mt-1 text-muted-foreground">{t('documents.prompts.emptyBody')}</p>
              </div>
            )}
          </div>
        </div>
      </DialogContent>
    </Dialog>
  )
}

const asList = (d: DocumentPrompt['default']): PromptValue[] =>
  d === undefined ? [] : Array.isArray(d) ? d : [d]

function PromptForm({
  prompt,
  definition,
  onChange,
  onDeleted,
}: {
  prompt: DocumentPrompt
  definition: DocumentDefinition
  onChange: (d: DocumentDefinition) => void
  onDeleted: () => void
}) {
  const { t } = useTranslation()
  const canQuery = useCanQuery()
  const models = useQuery({ ...modelsQueryOptions, enabled: canQuery })
  const fields = useMemo(
    () => buildFields(models.data ?? []).filter((f) => f.kind === 'dimension'),
    [models.data],
  )
  const [label, setLabel] = useState(prompt.label)
  const patch = (p: Partial<Omit<DocumentPrompt, 'id'>>) => {
    onChange(updatePrompt(definition, prompt.id, p))
  }
  const kind: SourceKind = prompt.values?.kind ?? 'none'
  const uses = promptUses(definition, prompt.id)
  const choices = useChoices(prompt, definition)
  const parents = eligibleParents(promptsOf(definition), prompt)

  const setKind = (next: SourceKind) => {
    if (next === 'none') patch({ values: undefined })
    else if (next === 'static') patch({ values: { kind: 'static', items: [] } })
    else if (next === 'query') {
      const first = definition.queries[0]
      patch({ values: { kind: 'query', queryId: first?.id ?? '', column: '' } })
    } else patch({ values: { kind: 'field', model: '', field: '' } })
  }

  return (
    <div className="grid content-start gap-4" data-testid={`prompt-form-${prompt.id}`}>
      <div className="grid gap-1">
        <Label htmlFor="prompt-label">{t('documents.prompts.label')}</Label>
        <Input
          id="prompt-label"
          className="h-11"
          value={label}
          maxLength={MAX_PROMPT_LABEL}
          onChange={(e) => {
            setLabel(e.target.value)
          }}
          onBlur={() => {
            const next = label.trim()
            if (next && next !== prompt.label) patch({ label: next })
            else setLabel(prompt.label)
          }}
        />
      </div>
      <div className="flex flex-wrap items-end gap-4">
        <div className="grid gap-1">
          <Label htmlFor="prompt-type">{t('documents.prompts.type')}</Label>
          <NativeSelect
            id="prompt-type"
            className="w-44"
            value={prompt.type}
            onChange={(e) => {
              patch({ type: e.target.value as PromptType })
            }}
          >
            {PROMPT_TYPES.map((ty) => (
              <option key={ty} value={ty}>
                {t(`documents.prompts.type_${ty}` as never)}
              </option>
            ))}
          </NativeSelect>
        </div>
        <label className="flex min-h-11 items-center gap-3 text-sm">
          <input
            type="checkbox"
            className="size-5 accent-primary"
            checked={Boolean(prompt.multi)}
            disabled={prompt.type === 'boolean'}
            onChange={(e) => {
              patch({ multi: e.target.checked })
            }}
          />
          {t('documents.prompts.multi')}
        </label>
        <label className="flex min-h-11 items-center gap-3 text-sm">
          <input
            type="checkbox"
            className="size-5 accent-primary"
            checked={Boolean(prompt.optional)}
            onChange={(e) => {
              patch({ optional: e.target.checked })
            }}
          />
          {t('documents.prompts.optionalLabel')}
        </label>
      </div>

      <div className="grid gap-1">
        <Label htmlFor="prompt-source">{t('documents.prompts.source')}</Label>
        <NativeSelect
          id="prompt-source"
          className="w-full max-w-sm"
          value={kind}
          onChange={(e) => {
            setKind(e.target.value as SourceKind)
          }}
        >
          <option value="none">{t('documents.prompts.source_none')}</option>
          <option value="static">{t('documents.prompts.source_static')}</option>
          <option value="query">{t('documents.prompts.source_query')}</option>
          <option value="field">{t('documents.prompts.source_field')}</option>
        </NativeSelect>
        {prompt.values?.kind === 'static' && (
          <StaticItems
            key={`${prompt.type}:${JSON.stringify(prompt.values.items)}`}
            type={prompt.type}
            items={prompt.values.items}
            onChange={(items) => {
              patch({ values: { kind: 'static', items } })
            }}
          />
        )}
        {prompt.values?.kind === 'query' && (
          <div className="mt-1 flex flex-wrap items-end gap-3">
            <div className="grid gap-1">
              <Label htmlFor="prompt-list-query">{t('documents.prompts.listQuery')}</Label>
              <NativeSelect
                id="prompt-list-query"
                className="w-56"
                value={prompt.values.queryId}
                onChange={(e) => {
                  patch({ values: { kind: 'query', queryId: e.target.value, column: '' } })
                }}
              >
                {definition.queries.map((q) => (
                  <option key={q.id} value={q.id}>
                    {q.name}
                  </option>
                ))}
              </NativeSelect>
            </div>
            <div className="grid gap-1">
              <Label htmlFor="prompt-list-column">{t('documents.prompts.listColumn')}</Label>
              <Input
                id="prompt-list-column"
                className="h-11 w-56"
                defaultValue={prompt.values.column}
                maxLength={200}
                onBlur={(e) => {
                  if (prompt.values?.kind === 'query' && e.target.value !== prompt.values.column) {
                    patch({
                      values: {
                        kind: 'query',
                        queryId: prompt.values.queryId,
                        column: e.target.value.trim(),
                      },
                    })
                  }
                }}
              />
            </div>
            <p className="basis-full text-xs text-muted-foreground">
              {t('documents.prompts.listQueryHint')}
            </p>
          </div>
        )}
        {prompt.values?.kind === 'field' && (
          <div className="mt-1 grid gap-1">
            <Label htmlFor="prompt-list-field">{t('documents.prompts.listField')}</Label>
            <NativeSelect
              id="prompt-list-field"
              className="w-full max-w-sm"
              value={`${prompt.values.model}.${prompt.values.field}`}
              onChange={(e) => {
                const f = fields.find((x) => x.ref === e.target.value)
                if (f) patch({ values: { kind: 'field', model: f.model, field: f.name } })
              }}
            >
              <option value=".">{t('documents.prompts.pickField')}</option>
              {fields.map((f) => (
                <option key={f.ref} value={f.ref}>
                  {f.modelLabel}: {f.label}
                </option>
              ))}
            </NativeSelect>
            <p className="text-xs text-muted-foreground">{t('documents.prompts.listFieldHint')}</p>
            <Label htmlFor="prompt-depends-on" className="mt-2">
              {t('documents.prompts.dependsOn')}
            </Label>
            <NativeSelect
              id="prompt-depends-on"
              className="w-full max-w-sm"
              value={prompt.dependsOn ?? ''}
              onChange={(e) => {
                patch({ dependsOn: e.target.value === '' ? undefined : e.target.value })
              }}
            >
              <option value="">{t('documents.prompts.dependsOnNone')}</option>
              {parents.map((p) => (
                <option key={p.id} value={p.id}>
                  {p.label}
                </option>
              ))}
            </NativeSelect>
            <p className="text-xs text-muted-foreground">{t('documents.prompts.dependsOnHint')}</p>
          </div>
        )}
      </div>

      <div className="grid gap-1">
        <span id="prompt-default" className="text-sm font-medium">
          {t('documents.prompts.default')}
        </span>
        <PromptControl
          key={`${prompt.type}:${String(prompt.multi)}:${kind}:${String(prompt.default === undefined)}`}
          prompt={prompt}
          label={t('documents.prompts.defaultFor', { name: prompt.label })}
          values={asList(prompt.default)}
          choices={choices}
          onChange={(values) => {
            if (values.length === 0) patch({ default: undefined })
            else patch({ default: prompt.multi ? values : values[0] })
          }}
        />
        {prompt.default !== undefined && (
          <Button
            variant="ghost"
            className="min-h-11 w-fit"
            onClick={() => {
              patch({ default: undefined })
            }}
          >
            {t('documents.prompts.clearDefault')}
          </Button>
        )}
      </div>

      <div className="flex flex-wrap items-center gap-3 border-t pt-3">
        <Badge variant="outline">{t('documents.prompts.usedBy', { count: uses })}</Badge>
        <Button
          variant="outline"
          className="ml-auto min-h-11 text-destructive"
          aria-label={t('documents.prompts.delete', { name: prompt.label })}
          onClick={() => {
            onChange(removePrompt(definition, prompt.id))
            onDeleted()
          }}
        >
          <Trash2 aria-hidden="true" />
          {t('documents.prompts.deleteShort')}
        </Button>
      </div>
    </div>
  )
}

/** The items of a static list, one per line: `value` or `value | label`. */
function StaticItems({
  type,
  items,
  onChange,
}: {
  type: PromptType
  items: { value: PromptValue; label?: string }[]
  onChange: (items: { value: PromptValue; label?: string }[]) => void
}) {
  const { t } = useTranslation()
  const toText = (list: typeof items) =>
    list
      .map((i) => (i.label ? `${valueText(i.value)} | ${i.label}` : valueText(i.value)))
      .join('\n')
  const [text, setText] = useState(() => toText(items))
  return (
    <div className="mt-1 grid gap-1">
      <Label htmlFor="prompt-items">{t('documents.prompts.items')}</Label>
      <textarea
        id="prompt-items"
        rows={5}
        className="w-full rounded-md border border-input bg-transparent p-2 font-mono text-sm outline-none focus-visible:border-ring focus-visible:ring-[3px] focus-visible:ring-ring/50"
        value={text}
        onChange={(e) => {
          setText(e.target.value)
        }}
        onBlur={() => {
          onChange(parse(text, type))
        }}
      />
      <p className="text-xs text-muted-foreground">{t('documents.prompts.itemsHint')}</p>
    </div>
  )
}

function parse(text: string, type: PromptType) {
  const out: { value: PromptValue; label?: string }[] = []
  const seen = new Set<PromptValue>()
  for (const line of text.split('\n')) {
    const [raw = '', ...rest] = line.split('|')
    const value = parseValue(type, type === 'text' ? raw.trim() : raw)
    const label = rest.join('|').trim()
    if (value === undefined || seen.has(value)) continue
    seen.add(value)
    out.push(label ? { value, label: label.slice(0, 200) } : { value })
  }
  return out.slice(0, 1000)
}
