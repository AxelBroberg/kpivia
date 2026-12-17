// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { Plus, Trash2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { NativeSelect } from '@/components/ui/native-select'
import type { StatusRole } from '@/viz/palette'
import { newRule } from '@/viz/new-rule'
import type { ConditionalRule, Operator, ThresholdRule } from '@/viz/settings'
import type { ResultColumn } from '@/viz/types'

const OPERATORS: readonly (Operator | 'between' | 'isNull')[] = [
  '>',
  '>=',
  '<',
  '<=',
  '=',
  '!=',
  'between',
  'isNull',
]
const STATUSES: readonly StatusRole[] = ['good', 'warning', 'serious', 'critical']
const KINDS = ['threshold', 'scale', 'bar'] as const

function withoutSecondValue(rule: ThresholdRule): ThresholdRule {
  return Object.fromEntries(
    Object.entries(rule).filter(([k]) => k !== 'value2'),
  ) as unknown as ThresholdRule
}

/**
 * Edits conditional formatting rules for tables, grids and reports: colour
 * a cell by a threshold, shade a column on a scale or draw data bars. Every
 * control is a labelled field at least 44 px tall on touch screens.
 */
export function RulesEditor({
  columns,
  rules,
  onChange,
  thresholdOnly = false,
  emptyText,
  wholeRow = true,
}: {
  columns: readonly ResultColumn[]
  rules: readonly ConditionalRule[]
  onChange: (next: ConditionalRule[]) => void
  /** Only colour by condition on the given columns: no scales, data bars or whole-row rules (charts). */
  thresholdOnly?: boolean
  /** Replaces the text shown when there are no rules. */
  emptyText?: string
  /** Offer "Colour the whole row" on threshold rules; off where there are no rows to colour. */
  wholeRow?: boolean
}) {
  const { t } = useTranslation()
  const first = columns[0]?.name
  const update = (i: number, rule: ConditionalRule) => {
    onChange(rules.map((r, j) => (j === i ? rule : r)))
  }
  return (
    <fieldset className="grid gap-3 rounded-lg border p-3">
      <legend className="px-1 text-sm font-medium">{t('format.rules.title')}</legend>
      {rules.length === 0 && (
        <p className="text-sm text-muted-foreground">{emptyText ?? t('format.rules.empty')}</p>
      )}
      {rules.map((rule, i) => {
        const id = `rule-${i}`
        return (
          <div key={i} className="grid gap-3 rounded-md border p-3 sm:grid-cols-2">
            {!thresholdOnly && (
              <div className="grid gap-1">
                <Label htmlFor={`${id}-kind`}>{t('format.rules.kind')}</Label>
                <NativeSelect
                  id={`${id}-kind`}
                  value={rule.kind}
                  onChange={(e) => {
                    const kind = KINDS.find((k) => k === e.target.value)
                    if (kind) update(i, newRule(kind, rule.column))
                  }}
                >
                  {KINDS.map((k) => (
                    <option key={k} value={k}>
                      {t(`format.rules.kinds.${k}`)}
                    </option>
                  ))}
                </NativeSelect>
              </div>
            )}
            <div className="grid gap-1">
              <Label htmlFor={`${id}-column`}>{t('format.rules.column')}</Label>
              <NativeSelect
                id={`${id}-column`}
                value={rule.column}
                onChange={(e) => {
                  update(i, { ...rule, column: e.target.value })
                }}
              >
                {columns.map((c) => (
                  <option key={c.name} value={c.name}>
                    {c.label ?? c.name}
                  </option>
                ))}
              </NativeSelect>
            </div>
            {rule.kind === 'threshold' && (
              <>
                <div className="grid gap-1">
                  <Label htmlFor={`${id}-op`}>{t('format.rules.operator')}</Label>
                  <NativeSelect
                    id={`${id}-op`}
                    value={rule.operator}
                    onChange={(e) => {
                      const operator = OPERATORS.find((o) => o === e.target.value)
                      if (operator) update(i, { ...rule, operator })
                    }}
                  >
                    {OPERATORS.map((o) => (
                      <option key={o} value={o}>
                        {t(`format.rules.ops.${o}`)}
                      </option>
                    ))}
                  </NativeSelect>
                </div>
                {rule.operator !== 'isNull' && (
                  <div className="grid gap-1">
                    <Label htmlFor={`${id}-value`}>{t('format.rules.value')}</Label>
                    <Input
                      id={`${id}-value`}
                      inputMode="decimal"
                      value={rule.value ?? ''}
                      onChange={(e) => {
                        const n = Number(e.target.value)
                        update(i, {
                          ...rule,
                          value: e.target.value === '' || Number.isNaN(n) ? e.target.value : n,
                        })
                      }}
                    />
                  </div>
                )}
                {rule.operator === 'between' && (
                  <div className="grid gap-1">
                    <Label htmlFor={`${id}-value2`}>{t('format.rules.value2')}</Label>
                    <Input
                      id={`${id}-value2`}
                      inputMode="decimal"
                      value={rule.value2 ?? ''}
                      onChange={(e) => {
                        const n = Number(e.target.value)
                        const base = withoutSecondValue(rule)
                        update(
                          i,
                          e.target.value === '' || Number.isNaN(n) ? base : { ...rule, value2: n },
                        )
                      }}
                    />
                  </div>
                )}
                <div className="grid gap-1">
                  <Label htmlFor={`${id}-status`}>{t('format.rules.status')}</Label>
                  <NativeSelect
                    id={`${id}-status`}
                    value={rule.status ?? 'critical'}
                    onChange={(e) => {
                      const status = STATUSES.find((s) => s === e.target.value)
                      if (status) update(i, { ...rule, status })
                    }}
                  >
                    {STATUSES.map((s) => (
                      <option key={s} value={s}>
                        {t(`format.rules.statuses.${s}`)}
                      </option>
                    ))}
                  </NativeSelect>
                </div>
                {!thresholdOnly && wholeRow && (
                  <label className="flex min-h-11 items-center gap-2 text-sm">
                    <input
                      type="checkbox"
                      className="size-5"
                      checked={rule.wholeRow ?? false}
                      onChange={(e) => {
                        update(i, { ...rule, wholeRow: e.target.checked })
                      }}
                    />
                    {t('format.rules.wholeRow')}
                  </label>
                )}
              </>
            )}
            {rule.kind === 'scale' && (
              <div className="grid gap-1">
                <Label htmlFor={`${id}-scale`}>{t('format.rules.scale')}</Label>
                <NativeSelect
                  id={`${id}-scale`}
                  value={rule.scale}
                  onChange={(e) => {
                    update(i, {
                      ...rule,
                      scale: e.target.value === 'diverging' ? 'diverging' : 'sequential',
                    })
                  }}
                >
                  <option value="sequential">{t('format.rules.sequential')}</option>
                  <option value="diverging">{t('format.rules.diverging')}</option>
                </NativeSelect>
              </div>
            )}
            <div className="flex items-end sm:col-span-2">
              <Button
                variant="outline"
                onClick={() => {
                  onChange(rules.filter((_, j) => j !== i))
                }}
              >
                <Trash2 aria-hidden="true" />
                {t('format.rules.remove')}
              </Button>
            </div>
          </div>
        )
      })}
      <div>
        <Button
          variant="outline"
          disabled={!first}
          onClick={() => {
            if (first) onChange([...rules, newRule('threshold', first)])
          }}
        >
          <Plus aria-hidden="true" />
          {t('format.rules.add')}
        </Button>
      </div>
    </fieldset>
  )
}
