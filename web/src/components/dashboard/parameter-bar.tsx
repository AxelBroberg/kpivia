// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'

import { type DashboardParameter, type ParameterValues, clampParameter } from './parameters'

function ParameterControl({
  param,
  value,
  onChange,
}: {
  param: DashboardParameter
  value: number
  onChange: (v: number) => void
}) {
  const [text, setText] = useState(String(value))
  const id = `parameter-${param.id}`
  const ranged = param.min !== undefined && param.max !== undefined
  const commit = (raw: string) => {
    const n = clampParameter(param, raw)
    if (n === undefined) setText(String(value))
    else {
      setText(String(n))
      if (n !== value) onChange(n)
    }
  }
  return (
    <div className="grid w-56 gap-1">
      <Label htmlFor={id} className="text-xs">
        {param.label}
      </Label>
      <div className="flex items-center gap-2">
        {ranged && (
          <input
            type="range"
            aria-label={param.label}
            className="min-w-0 flex-1"
            min={param.min}
            max={param.max}
            step={param.step ?? 'any'}
            value={value}
            onChange={(e) => {
              setText(e.currentTarget.value)
              commit(e.currentTarget.value)
            }}
          />
        )}
        <Input
          id={id}
          type="number"
          className="w-24"
          step={param.step ?? 'any'}
          min={param.min}
          max={param.max}
          value={text}
          onChange={(e) => {
            setText(e.currentTarget.value)
          }}
          onBlur={() => {
            commit(text)
          }}
          onKeyDown={(e) => {
            if (e.key === 'Enter') commit(text)
          }}
        />
      </div>
    </div>
  )
}

/** The what-if controls above a dashboard. Values are the viewer's, never stored. */
export function ParameterBar({
  params,
  values,
  onChange,
  onReset,
}: {
  params: readonly DashboardParameter[]
  values: ParameterValues
  onChange: (id: string, value: number) => void
  onReset: () => void
}) {
  const { t } = useTranslation()
  if (params.length === 0) return null
  const changed = params.some((p) => values[p.id] !== p.default)
  const key = JSON.stringify(values)
  return (
    <div
      role="group"
      aria-label={t('dashboards.parameters')}
      className="mb-4 flex flex-wrap items-end gap-3 rounded-lg border bg-card p-3"
    >
      {params.map((p) => (
        <ParameterControl
          key={`${p.id}-${key}`}
          param={p}
          value={values[p.id] ?? p.default}
          onChange={(v) => {
            onChange(p.id, v)
          }}
        />
      ))}
      <Button variant="ghost" size="sm" disabled={!changed} onClick={onReset}>
        {t('dashboards.parametersReset')}
      </Button>
    </div>
  )
}
