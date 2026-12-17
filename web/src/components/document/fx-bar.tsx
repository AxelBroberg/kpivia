// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { Plus } from 'lucide-react'
import { useId, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { NativeSelect } from '@/components/ui/native-select'
import type { QueryResult } from '@/viz/types'

import { checkFormula, MAX_VARIABLE_FORMULA, type Variable } from './variables'

export const FX_INPUT_ID = 'document-fx-input'
const NEW = ''

interface Props {
  /** The selected block's calculated columns (variables it uses). */
  columns: readonly Variable[]
  /** All the document's variables, for references between formulas. */
  variables: readonly Variable[]
  /** The result to check names against; syntax only without one. */
  result: QueryResult | undefined
  /** The calculated column being edited; undefined is a new one. */
  targetId: string | undefined
  onTarget: (id: string | undefined) => void
  /** A valid formula for an existing variable (called as it is typed). */
  onEdit: (id: string, formula: string) => void
  /** A valid formula for a new calculated column on the block. */
  onCreate: (formula: string) => void
  disabled: boolean
  /** Called when the field gets or loses focus, to group the typing into one undo step. */
  onFocus: () => void
  onBlur: () => void
  /** Why nothing can be edited, as the field's placeholder. */
  placeholder: string
}

/**
 * The fx formula bar of a table, chart or number block: edits the formula of
 * one of the block's calculated columns, or writes a new one. A formula that
 * does not parse (or reads a column that is not there) shows its error under
 * the field and is not stored; nothing is evaluated until it is valid.
 */
export function FxBar({
  columns,
  variables,
  result,
  targetId,
  onTarget,
  onEdit,
  onCreate,
  disabled,
  onFocus,
  onBlur,
  placeholder,
}: Props) {
  const { t } = useTranslation()
  const target = columns.find((c) => c.id === targetId)
  const stored = target?.formula ?? ''
  const [draft, setDraft] = useState(stored)
  const selectId = useId()
  const errorId = useId()

  // The stored formula changed from elsewhere (undo, another column): show it.
  const [seen, setSeen] = useState(stored)
  if (seen !== stored) {
    setSeen(stored)
    setDraft(stored)
  }

  const status = draft === '' ? undefined : checkFormula(draft, variables, target?.id, result)
  const invalid = status !== undefined && !status.ok
  const creating = target === undefined

  const change = (value: string) => {
    setDraft(value)
    if (!target || value === '' || value === target.formula) return
    if (checkFormula(value, variables, target.id, result).ok) onEdit(target.id, value)
  }
  const create = () => {
    if (disabled || !creating || draft === '' || invalid) return
    onCreate(draft)
    setDraft('')
  }

  return (
    <div className="relative flex min-w-0 flex-1 items-center gap-2">
      {!disabled && (
        <>
          <label htmlFor={selectId} className="sr-only">
            {t('documents.fx.target')}
          </label>
          <NativeSelect
            id={selectId}
            className="h-11 w-56 shrink-0"
            value={target?.id ?? NEW}
            onChange={(e) => {
              onTarget(e.target.value === NEW ? undefined : e.target.value)
            }}
          >
            <option value={NEW}>{t('documents.fx.newColumn')}</option>
            {columns.map((c) => (
              <option key={c.id} value={c.id}>
                {c.name}
              </option>
            ))}
          </NativeSelect>
        </>
      )}
      <Input
        id={FX_INPUT_ID}
        aria-label={t('documents.editor.fx')}
        className="h-11 min-w-0 flex-1 font-mono"
        disabled={disabled}
        placeholder={placeholder}
        value={draft}
        maxLength={MAX_VARIABLE_FORMULA}
        aria-invalid={invalid}
        aria-describedby={errorId}
        autoComplete="off"
        spellCheck={false}
        onFocus={onFocus}
        onBlur={onBlur}
        onChange={(e) => {
          change(e.target.value)
        }}
        onKeyDown={(e) => {
          if (e.key === 'Enter') {
            e.preventDefault()
            create()
          }
        }}
      />
      {!disabled && creating && (
        <Button
          type="button"
          className="min-h-11 shrink-0"
          disabled={draft === '' || invalid}
          onClick={create}
        >
          <Plus aria-hidden="true" />
          <span className="max-xl:sr-only">{t('documents.fx.add')}</span>
        </Button>
      )}
      <div
        id={errorId}
        aria-live="polite"
        className="absolute top-full left-0 z-10 max-w-full rounded-b-md bg-background px-2 pb-1 text-xs empty:hidden"
      >
        {invalid && (
          <p role="alert" className="text-destructive">
            {status.message}
            {status.position !== undefined &&
              ` (${t('documents.variables.position', { position: status.position + 1 })})`}
          </p>
        )}
      </div>
    </div>
  )
}
