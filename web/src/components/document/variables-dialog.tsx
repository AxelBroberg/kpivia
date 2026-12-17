// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { Plus, Sigma, Trash2 } from 'lucide-react'
import { useId, useMemo, useRef, useState } from 'react'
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
import { Label } from '@/components/ui/label'
import { cn } from '@/lib/utils'
import type { QueryResult } from '@/viz/types'

import {
  addDocumentVariable,
  deleteVariable,
  editVariable,
  renameDocumentVariable,
  type DocumentDefinition,
} from './model'
import {
  checkFormula,
  MAX_VARIABLE_FORMULA,
  MAX_VARIABLE_NAME,
  MAX_VARIABLES,
  nameProblem,
} from './variables'

const FUNCTION_CHIPS = ['SUM', 'AVG', 'MIN', 'MAX', 'COUNT'] as const
const NEW = 'new'

interface Props {
  definition: DocumentDefinition
  /** A result to check the formula against and to offer columns from; syntax only without one. */
  result: QueryResult | undefined
  onCommit: (d: DocumentDefinition) => void
  onClose: () => void
  /** Open on this variable. */
  initialId?: string
}

/**
 * Creates, renames, edits and deletes the document's variables. Everything is a
 * tap target of at least 44 px; columns and aggregate functions insert into the
 * formula with one tap, so nothing needs the keyboard or the pointer to hover.
 */
export function VariablesDialog({ definition, result, onCommit, onClose, initialId }: Props) {
  const { t } = useTranslation()
  const variables = useMemo(() => definition.variables ?? [], [definition.variables])
  const [selected, setSelected] = useState<string>(
    initialId && variables.some((v) => v.id === initialId) ? initialId : NEW,
  )
  const current = variables.find((v) => v.id === selected)
  const [name, setName] = useState(current?.name ?? '')
  const [formula, setFormula] = useState(current?.formula ?? '')
  const formulaRef = useRef<HTMLInputElement>(null)
  const nameId = useId()
  const formulaId = useId()
  const errorId = useId()
  const atMax = variables.length >= MAX_VARIABLES && !current

  const pick = (id: string) => {
    const v = variables.find((x) => x.id === id)
    setSelected(id)
    setName(v?.name ?? '')
    setFormula(v?.formula ?? '')
  }

  const problem = nameProblem(name, variables, current?.id)
  const status = checkFormula(formula, variables, current?.id, result)
  const unchanged = current?.name === name && current.formula === formula
  const canSave = !problem && status.ok && !unchanged && !atMax

  const names = useMemo(() => {
    const cols = (result?.columns ?? []).map((c) => c.label ?? c.name)
    return [
      ...new Set([...cols, ...variables.filter((v) => v.id !== current?.id).map((v) => v.name)]),
    ]
  }, [result, variables, current?.id])

  const insert = (text: string) => {
    const el = formulaRef.current
    const at = el?.selectionStart ?? formula.length
    const end = el?.selectionEnd ?? at
    const next = `${formula.slice(0, at)}${text}${formula.slice(end)}`
    if (next.length > MAX_VARIABLE_FORMULA) return
    setFormula(next)
    const caret = at + text.length
    requestAnimationFrame(() => {
      el?.focus()
      el?.setSelectionRange(caret, caret)
    })
  }

  const save = () => {
    if (!canSave) return
    if (!current) {
      const r = addDocumentVariable(definition, name, formula)
      if (!r.id) return
      onCommit(r.definition)
      setSelected(r.id)
      return
    }
    let d = definition
    if (name !== current.name) d = renameDocumentVariable(d, current.id, name)
    if (formula !== current.formula) d = editVariable(d, current.id, { formula })
    onCommit(d)
  }

  const remove = () => {
    if (!current) return
    onCommit(deleteVariable(definition, current.id))
    pick(NEW)
  }

  return (
    <Dialog
      open
      onOpenChange={(o) => {
        if (!o) onClose()
      }}
    >
      <DialogContent className="max-h-[90dvh] overflow-y-auto sm:max-w-2xl">
        <DialogHeader>
          <DialogTitle>{t('documents.variables.dialogTitle')}</DialogTitle>
          <DialogDescription>{t('documents.variables.intro')}</DialogDescription>
        </DialogHeader>

        <div className="grid gap-4 sm:grid-cols-[14rem_1fr]">
          <nav aria-label={t('documents.variables.title')} className="grid content-start gap-1">
            <ul className="grid gap-1">
              {variables.map((v) => (
                <li key={v.id}>
                  <Button
                    variant={selected === v.id ? 'secondary' : 'ghost'}
                    className="min-h-11 w-full justify-start"
                    aria-pressed={selected === v.id}
                    onClick={() => {
                      pick(v.id)
                    }}
                  >
                    <Sigma aria-hidden="true" />
                    <span className="truncate">{v.name}</span>
                  </Button>
                </li>
              ))}
            </ul>
            <Button
              variant={selected === NEW ? 'secondary' : 'outline'}
              className="min-h-11 justify-start"
              aria-pressed={selected === NEW}
              disabled={variables.length >= MAX_VARIABLES}
              onClick={() => {
                pick(NEW)
              }}
            >
              <Plus aria-hidden="true" />
              {t('documents.variables.new')}
            </Button>
            {variables.length >= MAX_VARIABLES && (
              <p className="text-xs text-muted-foreground">
                {t('documents.variables.limit', { max: MAX_VARIABLES })}
              </p>
            )}
          </nav>

          <form
            className="grid content-start gap-3"
            aria-label={t(current ? 'documents.variables.edit' : 'documents.variables.new')}
            onSubmit={(e) => {
              e.preventDefault()
              save()
            }}
          >
            <div className="grid gap-1">
              <Label htmlFor={nameId}>{t('documents.variables.name')}</Label>
              <Input
                id={nameId}
                className="h-11"
                value={name}
                maxLength={MAX_VARIABLE_NAME}
                aria-invalid={name !== '' && problem !== undefined}
                aria-describedby={name !== '' && problem ? `${nameId}-err` : undefined}
                autoComplete="off"
                onChange={(e) => {
                  setName(e.target.value)
                }}
              />
              {name !== '' && problem && (
                <p id={`${nameId}-err`} role="alert" className="text-xs text-destructive">
                  {t(`documents.variables.nameProblem.${problem}`)}
                </p>
              )}
            </div>

            <div className="grid gap-1">
              <Label htmlFor={formulaId}>
                <span aria-hidden="true" className="mr-1 font-mono italic">
                  fx
                </span>
                {t('documents.variables.formula')}
              </Label>
              <Input
                id={formulaId}
                ref={formulaRef}
                className="h-11 font-mono"
                value={formula}
                maxLength={MAX_VARIABLE_FORMULA}
                placeholder={t('documents.variables.placeholder')}
                autoComplete="off"
                spellCheck={false}
                aria-invalid={formula !== '' && !status.ok}
                aria-describedby={errorId}
                onChange={(e) => {
                  setFormula(e.target.value)
                }}
              />
              <div id={errorId} aria-live="polite" className="min-h-5 text-xs">
                {formula !== '' && !status.ok && (
                  <p role="alert" className="text-destructive">
                    {status.message}
                    {status.position !== undefined &&
                      ` (${t('documents.variables.position', { position: status.position + 1 })})`}
                  </p>
                )}
                {status.ok && formula !== '' && (
                  <p className="text-muted-foreground">
                    {t(
                      status.aggregate
                        ? 'documents.variables.validAggregate'
                        : 'documents.variables.valid',
                    )}
                  </p>
                )}
              </div>
            </div>

            <div
              className="grid gap-1"
              role="group"
              aria-label={t('documents.variables.functions')}
            >
              <p className="text-xs font-semibold text-muted-foreground">
                {t('documents.variables.functions')}
              </p>
              <div className="flex flex-wrap gap-1">
                {FUNCTION_CHIPS.map((f) => (
                  <Button
                    key={f}
                    type="button"
                    variant="outline"
                    className="min-h-11 font-mono"
                    onClick={() => {
                      insert(`${f}(`)
                    }}
                  >
                    {f}
                  </Button>
                ))}
              </div>
            </div>

            {names.length > 0 && (
              <div
                className="grid gap-1"
                role="group"
                aria-label={t('documents.variables.columns')}
              >
                <p className="text-xs font-semibold text-muted-foreground">
                  {t('documents.variables.columns')}
                </p>
                <div className={cn('flex max-h-32 flex-wrap gap-1 overflow-y-auto')}>
                  {names.map((n) => (
                    <Button
                      key={n}
                      type="button"
                      variant="outline"
                      className="min-h-11"
                      onClick={() => {
                        insert(`[${n}]`)
                      }}
                    >
                      {n}
                    </Button>
                  ))}
                </div>
              </div>
            )}

            <div className="flex flex-wrap gap-2">
              <Button type="submit" className="min-h-11" disabled={!canSave}>
                {t(current ? 'documents.variables.save' : 'documents.variables.create')}
              </Button>
              {current && (
                <Button type="button" variant="outline" className="min-h-11" onClick={remove}>
                  <Trash2 aria-hidden="true" />
                  {t('documents.variables.delete')}
                </Button>
              )}
            </div>
          </form>
        </div>

        <Button className="min-h-11" onClick={onClose}>
          {t('documents.variables.done')}
        </Button>
      </DialogContent>
    </Dialog>
  )
}
