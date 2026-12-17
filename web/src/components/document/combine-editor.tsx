// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { TriangleAlert } from 'lucide-react'
import { useId, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { NativeSelect } from '@/components/ui/native-select'

import {
  addCombination,
  columnsOf,
  combineProblem,
  operandChoices,
  partnersOf,
  suggestOperands,
} from './combine'
import { COMBINE_OPS, MAX_NAME, type CombineOp, type DocumentDefinition } from './model'

export interface CombineValue {
  op: CombineOp
  left: string
  right: string
}

const OP_KEY = {
  union: 'opUnion',
  union_all: 'opUnionAll',
  intersect: 'opIntersect',
  except: 'opExcept',
} as const

/**
 * The form of a combined query: the operation, two operand queries (the
 * second is limited to queries with the same columns as the first) and the
 * columns they share. `selfId` is the combined query being edited, so that it
 * is not offered as its own operand.
 */
export function CombineForm({
  definition,
  value,
  selfId,
  onChange,
}: {
  definition: DocumentDefinition
  value: CombineValue
  selfId?: string
  onChange: (next: CombineValue) => void
}) {
  const { t } = useTranslation()
  const uid = useId()
  const lefts = operandChoices(definition, selfId)
  const rights = value.left ? partnersOf(definition, value.left, selfId) : []
  const shape = value.left ? columnsOf(definition, value.left) : undefined
  const sameShape = value.right !== '' && rights.some((r) => r.query.id === value.right)
  // A saved combination is judged as the server will judge it.
  const problem = selfId ? combineProblem(definition, selfId) : undefined

  return (
    <div className="grid gap-3">
      <div className="grid gap-1">
        <label htmlFor={`${uid}-op`} className="text-sm font-medium">
          {t('documents.combine.operation')}
        </label>
        <NativeSelect
          id={`${uid}-op`}
          className="min-h-11"
          value={value.op}
          onChange={(e) => {
            onChange({ ...value, op: e.target.value as CombineOp })
          }}
        >
          {COMBINE_OPS.map((op) => (
            <option key={op} value={op}>
              {t(`documents.combine.${OP_KEY[op]}`)}
            </option>
          ))}
        </NativeSelect>
      </div>
      <div className="grid gap-3 sm:grid-cols-2">
        <div className="grid gap-1">
          <label htmlFor={`${uid}-left`} className="text-sm font-medium">
            {t('documents.combine.first')}
          </label>
          <NativeSelect
            id={`${uid}-left`}
            className="min-h-11"
            value={value.left}
            onChange={(e) => {
              const left = e.target.value
              // The second query must fit the first: keep it if it does, else the first that does.
              const fits = left ? partnersOf(definition, left, selfId) : []
              const keep = fits.some((p) => p.query.id === value.right)
              const right = keep
                ? value.right
                : (fits.find((p) => p.query.id !== left)?.query.id ?? '')
              onChange({ ...value, left, right })
            }}
          >
            <option value="">{t('documents.combine.pick')}</option>
            {lefts.map((c) => (
              <option key={c.query.id} value={c.query.id}>
                {c.query.name}
              </option>
            ))}
          </NativeSelect>
        </div>
        <div className="grid gap-1">
          <label htmlFor={`${uid}-right`} className="text-sm font-medium">
            {t('documents.combine.second')}
          </label>
          <NativeSelect
            id={`${uid}-right`}
            className="min-h-11"
            value={value.right}
            disabled={value.left === ''}
            onChange={(e) => {
              onChange({ ...value, right: e.target.value })
            }}
          >
            <option value="">{t('documents.combine.pickSecond')}</option>
            {rights.map((c) => (
              <option key={c.query.id} value={c.query.id}>
                {c.query.name}
              </option>
            ))}
          </NativeSelect>
        </div>
      </div>
      {shape && sameShape ? (
        <section aria-label={t('documents.combine.columns')} className="grid gap-1">
          <h3 className="text-sm font-medium">{t('documents.combine.columns')}</h3>
          <ul className="grid gap-0.5 text-sm" data-testid="combine-columns">
            {shape.map((c) => (
              <li key={`${c.kind}:${c.name}`} className="flex flex-wrap items-center gap-2">
                <span className="font-mono text-xs">{c.name}</span>
                <span className="text-xs text-muted-foreground">
                  {t(
                    c.kind === 'dimension'
                      ? 'documents.combine.dimension'
                      : 'documents.combine.measure',
                  )}
                </span>
              </li>
            ))}
          </ul>
        </section>
      ) : (
        <p className="text-sm text-muted-foreground">{t('documents.combine.pickBoth')}</p>
      )}
      {problem && (
        <p
          role="alert"
          className="flex items-start gap-2 rounded-md border border-destructive/40 p-2 text-sm text-destructive"
        >
          <TriangleAlert aria-hidden="true" className="mt-0.5 size-4 shrink-0" />
          {t(`documents.combine.problem.${problem}`)}
        </p>
      )}
    </div>
  )
}

/** The dialog behind "Combine queries…" in the query panel: makes a combined query. */
export function CombineDialog({
  definition,
  onCreate,
  onClose,
}: {
  definition: DocumentDefinition
  onCreate: (next: DocumentDefinition, id: string) => void
  onClose: () => void
}) {
  const { t } = useTranslation()
  const [value, setValue] = useState<CombineValue>(() => ({
    op: 'union',
    ...(suggestOperands(definition) ?? { left: '', right: '' }),
  }))
  const nameOf = (id: string) => definition.queries.find((q) => q.id === id)?.name ?? id
  const defaultName = t('documents.combine.defaultName', {
    left: nameOf(value.left),
    right: nameOf(value.right),
  })
  const [name, setName] = useState('')
  const fits = partnersOf(definition, value.left).some((p) => p.query.id === value.right)
  const ready = value.left !== '' && value.right !== '' && fits
  const nameId = useId()

  return (
    <Dialog
      open
      onOpenChange={(o) => {
        if (!o) onClose()
      }}
    >
      <DialogContent className="max-w-xl">
        <DialogHeader>
          <DialogTitle>{t('documents.combine.title')}</DialogTitle>
          <DialogDescription>{t('documents.combine.intro')}</DialogDescription>
        </DialogHeader>
        <div className="grid gap-4">
          <CombineForm definition={definition} value={value} onChange={setValue} />
          <div className="grid gap-1">
            <label htmlFor={nameId} className="text-sm font-medium">
              {t('documents.combine.name')}
            </label>
            <Input
              id={nameId}
              className="h-11"
              value={name}
              maxLength={MAX_NAME}
              placeholder={ready ? defaultName : ''}
              onChange={(e) => {
                setName(e.target.value)
              }}
            />
          </div>
        </div>
        <DialogFooter>
          <Button variant="outline" className="min-h-11" onClick={onClose}>
            {t('documents.combine.cancel')}
          </Button>
          <Button
            className="min-h-11"
            disabled={!ready}
            onClick={() => {
              const r = addCombination(definition, name.trim() || defaultName, value)
              if (!r.id) return
              onCreate(r.definition, r.id)
              onClose()
            }}
          >
            {t('documents.combine.create')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
