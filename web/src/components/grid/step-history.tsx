// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { ArrowDown, ArrowUp, DatabaseZap, Pencil, Trash2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import type { GridStep } from '@/grid/contract'
import { describeStep } from '@/grid/describe'
import { isEditable } from '@/grid/steps'
import { Button } from '@/components/ui/button'
import { cn } from '@/lib/utils'

interface Props {
  steps: GridStep[]
  error?: { stepId: string; message: string }
  pivot?: boolean
  onEditPivot: () => void
  onRemovePivot: () => void
  onEdit: (step: GridStep) => void
  onRemove: (id: string) => void
  onToggle: (id: string) => void
  /** Offered for groups that can be saved as a model dimension (server engine). */
  onSaveDimension?: (step: GridStep) => void
  onMove: (id: string, by: -1 | 1) => void
}

export function StepHistory({
  steps,
  error,
  pivot,
  onEditPivot,
  onRemovePivot,
  onEdit,
  onRemove,
  onToggle,
  onSaveDimension,
  onMove,
}: Props) {
  const { t } = useTranslation()
  return (
    <section aria-label={t('grid.steps.title')} className="space-y-2">
      <h2 className="text-sm font-semibold">{t('grid.steps.title')}</h2>
      <p className="text-xs text-muted-foreground">{t('grid.steps.source')}</p>
      {steps.length === 0 && (
        <p className="text-xs text-muted-foreground">{t('grid.steps.empty')}</p>
      )}
      <ol className="space-y-1.5">
        {steps.map((s, i) => {
          const failed = error?.stepId === s.id
          return (
            <li
              key={s.id}
              className={cn(
                'rounded-md border bg-card p-2 text-sm',
                !!s.disabled && 'opacity-60',
                failed && 'border-destructive',
              )}
            >
              <div className="flex items-start gap-2">
                <input
                  type="checkbox"
                  className="mt-1"
                  checked={!s.disabled}
                  onChange={() => {
                    onToggle(s.id)
                  }}
                  aria-label={`${t('grid.steps.toggle')}: ${describeStep(s, t)}`}
                />
                <span className={cn('min-w-0 flex-1 break-words', !!s.disabled && 'line-through')}>
                  {describeStep(s, t)}
                </span>
              </div>
              {failed && (
                <p role="alert" className="mt-1 text-xs text-destructive">
                  {t('grid.steps.failed', { message: error.message })}
                </p>
              )}
              <div className="mt-1 flex gap-0.5">
                <Button
                  variant="ghost"
                  size="icon-sm"
                  aria-label={`${t('grid.steps.moveUp')}: ${describeStep(s, t)}`}
                  disabled={i === 0}
                  onClick={() => {
                    onMove(s.id, -1)
                  }}
                >
                  <ArrowUp aria-hidden="true" />
                </Button>
                <Button
                  variant="ghost"
                  size="icon-sm"
                  aria-label={`${t('grid.steps.moveDown')}: ${describeStep(s, t)}`}
                  disabled={i === steps.length - 1}
                  onClick={() => {
                    onMove(s.id, 1)
                  }}
                >
                  <ArrowDown aria-hidden="true" />
                </Button>
                {isEditable(s) && (
                  <Button
                    variant="ghost"
                    size="icon-sm"
                    aria-label={`${t('grid.steps.edit')}: ${describeStep(s, t)}`}
                    onClick={() => {
                      onEdit(s)
                    }}
                  >
                    <Pencil aria-hidden="true" />
                  </Button>
                )}
                {onSaveDimension &&
                  s.op === 'bucket' &&
                  s.bucket?.method !== 'quantile' &&
                  s.bucket?.method !== 'topN' && (
                    <Button
                      variant="ghost"
                      size="icon-sm"
                      aria-label={`${t('grid.steps.saveDimension')}: ${describeStep(s, t)}`}
                      onClick={() => {
                        onSaveDimension(s)
                      }}
                    >
                      <DatabaseZap aria-hidden="true" />
                    </Button>
                  )}
                <Button
                  variant="ghost"
                  size="icon-sm"
                  aria-label={`${t('grid.steps.remove')}: ${describeStep(s, t)}`}
                  onClick={() => {
                    onRemove(s.id)
                  }}
                >
                  <Trash2 aria-hidden="true" />
                </Button>
              </div>
            </li>
          )
        })}
        {pivot && (
          <li className="rounded-md border bg-card p-2 text-sm">
            <span>{t('grid.steps.pivot')}</span>
            <div className="mt-1 flex gap-0.5">
              <Button
                variant="ghost"
                size="icon-sm"
                aria-label={`${t('grid.steps.edit')}: ${t('grid.steps.pivot')}`}
                onClick={onEditPivot}
              >
                <Pencil aria-hidden="true" />
              </Button>
              <Button
                variant="ghost"
                size="icon-sm"
                aria-label={`${t('grid.steps.remove')}: ${t('grid.steps.pivot')}`}
                onClick={onRemovePivot}
              >
                <Trash2 aria-hidden="true" />
              </Button>
            </div>
          </li>
        )}
      </ol>
    </section>
  )
}
