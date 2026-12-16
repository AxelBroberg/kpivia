// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { NativeSelect } from '@/components/ui/native-select'

import { type DashboardFilter, type FilterValues, isListOp } from './filters'

/** Typed text is applied when the field loses focus or Enter is pressed. */
function FilterInput({
  filter,
  value,
  onCommit,
}: {
  filter: DashboardFilter
  value: string
  onCommit: (value: string) => void
}) {
  const { t } = useTranslation()
  const [text, setText] = useState(value)
  const id = `filter-${filter.id}`
  const hint =
    filter.op === 'between' ? t('dashboards.filterPairHint') : t('dashboards.filterListHint')

  if (filter.type === 'boolean') {
    return (
      <NativeSelect
        id={id}
        value={value}
        onChange={(e) => {
          onCommit(e.currentTarget.value)
        }}
      >
        <option value="">{t('dashboards.filterAny')}</option>
        <option value="true">true</option>
        <option value="false">false</option>
      </NativeSelect>
    )
  }
  const list = isListOp(filter.op)
  return (
    <Input
      id={id}
      type={filter.type === 'date' && !list ? 'date' : 'text'}
      inputMode={filter.type === 'number' && !list ? 'decimal' : undefined}
      placeholder={list ? hint : undefined}
      value={text}
      onChange={(e) => {
        setText(e.currentTarget.value)
      }}
      onBlur={() => {
        if (text !== value) onCommit(text)
      }}
      onKeyDown={(e) => {
        if (e.key === 'Enter' && text !== value) onCommit(text)
      }}
    />
  )
}

/** The filter widgets above a dashboard. */
export function FilterBar({
  filters,
  values,
  onChange,
  onClear,
}: {
  filters: readonly DashboardFilter[]
  values: FilterValues
  onChange: (id: string, value: string) => void
  onClear: () => void
}) {
  const { t } = useTranslation()
  if (filters.length === 0) return null
  return (
    <div
      role="group"
      aria-label={t('dashboards.filters')}
      className="mb-4 flex flex-wrap items-end gap-3 rounded-lg border bg-card p-3"
    >
      {filters.map((f) => (
        <div key={f.id} className="grid w-48 gap-1">
          <Label htmlFor={`filter-${f.id}`} className="text-xs">
            {f.label}
            <span className="font-normal text-muted-foreground">
              {' '}
              {t(
                `dashboards.filterOp${f.op.charAt(0).toUpperCase()}${f.op.slice(1)}` as 'dashboards.filterOpEq',
              )}
            </span>
          </Label>
          <FilterInput
            key={values[f.id] ?? ''}
            filter={f}
            value={values[f.id] ?? ''}
            onCommit={(v) => {
              onChange(f.id, v)
            }}
          />
        </div>
      ))}
      <Button variant="ghost" size="sm" onClick={onClear}>
        {t('dashboards.filterClear')}
      </Button>
    </div>
  )
}
