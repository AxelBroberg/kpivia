// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

/**
 * The controls a prompt is answered with, by type: a text, number or date
 * input, a switch for true or false, chips for a prompt that takes several
 * values, and a searchable pick list when the prompt has a list of values. The
 * same controls edit a prompt's default in design mode.
 */

import { Plus, X } from 'lucide-react'
import { useId, useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { cn } from '@/lib/utils'

import {
  MAX_PROMPT_VALUES,
  parseValue,
  valueText,
  type DocumentPrompt,
  type PromptType,
  type PromptValue,
} from './prompts'
import type { Choices } from './use-choices'

const SHOWN = 200

interface ControlProps {
  prompt: Pick<DocumentPrompt, 'type' | 'multi' | 'values'>
  /** What names the control for assistive technology. */
  label: string
  values: PromptValue[]
  onChange: (values: PromptValue[]) => void
  choices?: Choices
  disabled?: boolean
}

/** The control a prompt is answered with. */
export function PromptControl(props: ControlProps) {
  const { prompt, choices } = props
  if (prompt.values && choices) return <ChoicePicker {...props} choices={choices} />
  if (prompt.type === 'boolean') return <BooleanSwitch {...props} />
  return prompt.multi ? <MultiInput {...props} /> : <SingleInput {...props} />
}

const HTML_TYPE: Record<PromptType, string> = {
  text: 'text',
  number: 'number',
  date: 'date',
  boolean: 'text',
}

function SingleInput({ prompt, label, values, onChange, disabled }: ControlProps) {
  // The text stays as typed ("1." or "-") while the answer follows once it is a value.
  const [text, setText] = useState(values[0] === undefined ? '' : valueText(values[0]))
  return (
    <Input
      aria-label={label}
      type={HTML_TYPE[prompt.type]}
      step={prompt.type === 'number' ? 'any' : undefined}
      inputMode={prompt.type === 'number' ? 'decimal' : undefined}
      maxLength={prompt.type === 'text' ? 1000 : undefined}
      disabled={disabled}
      className="h-11 w-full"
      value={text}
      onChange={(e) => {
        setText(e.target.value)
        const v = parseValue(prompt.type, e.target.value)
        onChange(v === undefined ? [] : [v])
      }}
    />
  )
}

function Chips({
  values,
  onRemove,
  disabled,
}: {
  values: PromptValue[]
  onRemove: (v: PromptValue) => void
  disabled?: boolean
}) {
  const { t } = useTranslation()
  if (values.length === 0) return null
  return (
    <ul className="flex flex-wrap gap-1.5">
      {values.map((v) => (
        <li key={String(v)}>
          <button
            type="button"
            disabled={disabled}
            aria-label={t('documents.prompts.removeValue', { value: valueText(v) })}
            onClick={() => {
              onRemove(v)
            }}
            className="inline-flex min-h-11 touch-manipulation items-center gap-1.5 rounded-full border bg-secondary px-3 text-sm outline-none focus-visible:ring-[3px] focus-visible:ring-ring/50"
          >
            <span className="max-w-48 truncate">{valueText(v)}</span>
            <X aria-hidden="true" className="size-4" />
          </button>
        </li>
      ))}
    </ul>
  )
}

function MultiInput({ prompt, label, values, onChange, disabled }: ControlProps) {
  const { t } = useTranslation()
  const [text, setText] = useState('')
  const add = () => {
    const v = parseValue(prompt.type, text)
    if (v === undefined) return
    if (!values.includes(v) && values.length < MAX_PROMPT_VALUES) onChange([...values, v])
    setText('')
  }
  return (
    <div className="grid gap-2">
      <Chips
        values={values}
        disabled={disabled}
        onRemove={(v) => {
          onChange(values.filter((x) => x !== v))
        }}
      />
      <div className="flex gap-2">
        <Input
          aria-label={label}
          type={HTML_TYPE[prompt.type]}
          step={prompt.type === 'number' ? 'any' : undefined}
          inputMode={prompt.type === 'number' ? 'decimal' : undefined}
          disabled={disabled}
          className="h-11 min-w-0 flex-1"
          value={text}
          onChange={(e) => {
            setText(e.target.value)
          }}
          onKeyDown={(e) => {
            if (e.key === 'Enter') {
              e.preventDefault()
              add()
            }
          }}
        />
        <Button
          type="button"
          variant="outline"
          className="min-h-11"
          disabled={(disabled ?? false) || parseValue(prompt.type, text) === undefined}
          onClick={add}
        >
          <Plus aria-hidden="true" />
          {t('documents.prompts.addValue')}
        </Button>
      </div>
    </div>
  )
}

function BooleanSwitch({ label, values, onChange, disabled }: ControlProps) {
  const { t } = useTranslation()
  const on = values[0] === true
  return (
    <button
      type="button"
      role="switch"
      aria-checked={on}
      aria-label={label}
      disabled={disabled}
      onClick={() => {
        onChange([!on])
      }}
      className="inline-flex min-h-11 touch-manipulation items-center gap-3 rounded-md px-1 outline-none focus-visible:ring-[3px] focus-visible:ring-ring/50 disabled:opacity-50"
    >
      <span
        aria-hidden="true"
        className={cn(
          'relative h-7 w-12 shrink-0 rounded-full border transition-colors',
          on ? 'bg-primary' : 'bg-muted',
        )}
      >
        <span
          className={cn(
            'absolute top-0.5 size-5 rounded-full bg-background shadow transition-[left]',
            on ? 'left-6' : 'left-0.5',
          )}
        />
      </span>
      <span className="text-sm">{t(on ? 'documents.prompts.yes' : 'documents.prompts.no')}</span>
    </button>
  )
}

/** A searchable pick list: radio rows for one value, check rows and chips for several. */
function ChoicePicker({
  prompt,
  label,
  values,
  onChange,
  choices,
  disabled,
}: ControlProps & { choices: Choices }) {
  const { t } = useTranslation()
  const [search, setSearch] = useState('')
  const name = useId()
  const q = search.trim().toLowerCase()
  const matching = useMemo(
    () => choices.items.filter((c) => q === '' || c.label.toLowerCase().includes(q)),
    [choices.items, q],
  )
  const selected = (v: PromptValue) => values.includes(v)
  const toggle = (v: PromptValue) => {
    if (!prompt.multi) onChange([v])
    else if (selected(v)) onChange(values.filter((x) => x !== v))
    else if (values.length < MAX_PROMPT_VALUES) onChange([...values, v])
  }
  return (
    <div className="grid gap-2" data-testid="choice-picker">
      {prompt.multi && (
        <Chips
          values={values}
          disabled={disabled}
          onRemove={(v) => {
            onChange(values.filter((x) => x !== v))
          }}
        />
      )}
      <Input
        type="search"
        aria-label={t('documents.prompts.search', { name: label })}
        placeholder={t('documents.prompts.searchPlaceholder')}
        className="h-11"
        disabled={disabled}
        value={search}
        onChange={(e) => {
          setSearch(e.target.value)
        }}
      />
      {choices.status === 'loading' && (
        <p role="status" className="text-sm text-muted-foreground">
          {t('documents.prompts.loadingChoices')}
        </p>
      )}
      {choices.status === 'error' && (
        <p role="alert" className="text-sm text-destructive">
          {t('documents.prompts.choicesError')}
        </p>
      )}
      {choices.status === 'ready' && matching.length === 0 && (
        <p className="text-sm text-muted-foreground">{t('documents.prompts.noChoices')}</p>
      )}
      <div
        role={prompt.multi ? 'group' : 'radiogroup'}
        aria-label={label}
        hidden={matching.length === 0}
      >
        <ul className="grid max-h-56 gap-0.5 overflow-y-auto rounded-md border p-1">
          {matching.slice(0, SHOWN).map((c) => (
            <li key={String(c.value)}>
              <label className="flex min-h-11 cursor-pointer touch-manipulation items-center gap-3 rounded px-2 text-sm hover:bg-accent has-[:checked]:bg-primary/10 has-[:focus-visible]:ring-[3px] has-[:focus-visible]:ring-ring/50">
                <input
                  type={prompt.multi ? 'checkbox' : 'radio'}
                  name={name}
                  className="size-5 accent-primary"
                  disabled={disabled}
                  checked={selected(c.value)}
                  onChange={() => {
                    toggle(c.value)
                  }}
                />
                <span className="min-w-0 truncate">{c.label}</span>
              </label>
            </li>
          ))}
        </ul>
      </div>
      {matching.length > SHOWN && (
        <p className="text-xs text-muted-foreground">
          {t('documents.prompts.refineSearch', { shown: SHOWN, count: matching.length })}
        </p>
      )}
    </div>
  )
}
