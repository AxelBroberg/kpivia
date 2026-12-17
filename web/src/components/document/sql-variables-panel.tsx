// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useTranslation } from 'react-i18next'

import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { NativeSelect } from '@/components/ui/native-select'

import type { SqlVariable } from './model'
import { compatiblePrompts, newPrompt, type DocumentPrompt } from './prompts'
import { zeroValue, type VariableType } from './sql-variables'

const TYPES: readonly VariableType[] = ['text', 'number', 'date', 'boolean']
const NEW_PROMPT = '+'

/** The variable without the given optional keys. */
const bare = (v: SqlVariable, ...keys: ('default' | 'prompt')[]): SqlVariable =>
  Object.fromEntries(
    Object.entries(v).filter(([k]) => !keys.some((x) => x === k)),
  ) as unknown as SqlVariable

interface Props {
  variables: readonly SqlVariable[]
  prompts: readonly DocumentPrompt[]
  onChange: (next: SqlVariable[]) => void
  onAddPrompt: (prompt: DocumentPrompt) => void
}

/**
 * The `{{name}}` variables a statement uses: type, default and the prompt that
 * asks the viewer when the document opens. The viewer only ever answers the
 * prompt; the statement and the type stay as stored.
 */
export function SqlVariablesPanel({ variables, prompts, onChange, onAddPrompt }: Props) {
  const { t } = useTranslation()
  if (variables.length === 0) return null
  const set = (name: string, fn: (v: SqlVariable) => SqlVariable) => {
    onChange(variables.map((v) => (v.name === name ? fn(v) : v)))
  }
  return (
    <fieldset className="grid gap-2 rounded-md border p-3" data-testid="sql-variables">
      <legend className="px-1 text-sm font-medium">{t('documents.sqlVars.title')}</legend>
      <p className="text-sm text-muted-foreground">
        {t('documents.sqlVars.hint', { example: '{{name}}' })}
      </p>
      <ul className="grid gap-3">
        {variables.map((v) => {
          const fitting = compatiblePrompts(prompts, v.type, false)
          const needsValue = v.default === undefined && !v.prompt
          return (
            <li
              key={v.name}
              className="grid items-start gap-2 min-[900px]:grid-cols-[8rem_9rem_minmax(0,1fr)_14rem]"
            >
              <span className="flex min-h-11 items-center font-mono text-sm break-all">
                {v.name}
              </span>
              <NativeSelect
                aria-label={t('documents.sqlVars.type', { name: v.name })}
                className="min-h-11 w-full"
                value={v.type}
                onChange={(e) => {
                  const type = TYPES.find((x) => x === e.target.value)
                  if (!type) return
                  // The default and the prompt were for the old type.
                  set(v.name, (x) => ({
                    ...bare(x, 'prompt', 'default'),
                    type,
                    default: zeroValue(type),
                  }))
                }}
              >
                {TYPES.map((x) => (
                  <option key={x} value={x}>
                    {t(`documents.sqlVars.types.${x}`)}
                  </option>
                ))}
              </NativeSelect>
              <div className="grid gap-1">
                <DefaultInput
                  variable={v}
                  onChange={(value) => {
                    set(v.name, (x) => ({
                      ...bare(x, 'default'),
                      ...(value === undefined ? {} : { default: value }),
                    }))
                  }}
                />
                {needsValue && (
                  <p role="alert" className="text-xs text-destructive">
                    {t('documents.sqlVars.needsValue', { name: v.name })}
                  </p>
                )}
              </div>
              <NativeSelect
                aria-label={t('documents.sqlVars.ask', { name: v.name })}
                className="min-h-11 w-full"
                value={v.prompt ?? ''}
                onChange={(e) => {
                  if (e.target.value === NEW_PROMPT) {
                    const made = newPrompt(prompts, { label: v.name, type: v.type })
                    if (!made) return
                    onAddPrompt(made)
                    set(v.name, (x) => ({ ...x, prompt: made.id }))
                    return
                  }
                  set(v.name, (x) => ({
                    ...bare(x, 'prompt'),
                    ...(e.target.value === '' ? {} : { prompt: e.target.value }),
                  }))
                }}
              >
                <option value="">{t('documents.sqlVars.askNone')}</option>
                {v.prompt && !prompts.some((p) => p.id === v.prompt) && (
                  <option value={v.prompt}>{t('documents.prompts.filter.missing')}</option>
                )}
                {fitting.map((p) => (
                  <option key={p.id} value={p.id}>
                    {t('documents.sqlVars.askWith', { label: p.label })}
                  </option>
                ))}
                <option value={NEW_PROMPT}>{t('documents.prompts.filter.newPrompt')}</option>
              </NativeSelect>
            </li>
          )
        })}
      </ul>
      <p className="text-xs text-muted-foreground">{t('documents.sqlVars.previewHint')}</p>
    </fieldset>
  )
}

function DefaultInput({
  variable: v,
  onChange,
}: {
  variable: SqlVariable
  onChange: (value: SqlVariable['default']) => void
}) {
  const { t } = useTranslation()
  const label = t('documents.sqlVars.default', { name: v.name })
  if (v.type === 'boolean') {
    return (
      <>
        <Label htmlFor={`sqlvar-${v.name}`} className="sr-only">
          {label}
        </Label>
        <NativeSelect
          id={`sqlvar-${v.name}`}
          className="min-h-11 w-full"
          value={v.default === true ? 'true' : 'false'}
          onChange={(e) => {
            onChange(e.target.value === 'true')
          }}
        >
          <option value="true">{t('documents.sqlVars.true')}</option>
          <option value="false">{t('documents.sqlVars.false')}</option>
        </NativeSelect>
      </>
    )
  }
  return (
    <>
      <Label htmlFor={`sqlvar-${v.name}`} className="sr-only">
        {label}
      </Label>
      <Input
        // A new type starts a new field: the default was reset for it.
        key={v.type}
        id={`sqlvar-${v.name}`}
        className="h-11"
        type={v.type === 'date' ? 'date' : 'text'}
        inputMode={v.type === 'number' ? 'decimal' : undefined}
        placeholder={t('documents.sqlVars.defaultPlaceholder')}
        maxLength={1000}
        defaultValue={v.default === undefined ? '' : String(v.default)}
        onChange={(e) => {
          const raw = e.target.value
          if (v.type === 'text') onChange(raw)
          else if (raw === '') onChange(undefined)
          else if (v.type === 'number') {
            const n = Number(raw)
            if (Number.isFinite(n)) onChange(n)
          } else onChange(raw)
        }}
      />
    </>
  )
}
