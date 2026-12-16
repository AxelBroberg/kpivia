// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { ChevronDown, X } from 'lucide-react'
import { useId, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { NativeSelect } from '@/components/ui/native-select'
import { cn } from '@/lib/utils'
import type { Aggregate } from '@/grid/contract'
import { isNumericType } from '@/viz/result'
import type { QueryResult } from '@/viz/types'

export type ShowAs = 'normal' | 'percentOfRow' | 'percentOfColumn' | 'percentOfTotal'

export interface PivotValue {
  column: string
  fn: Aggregate
  showAs: ShowAs
}

export interface PivotLayout {
  rows: string[]
  columns: string[]
  values: PivotValue[]
}

const AGG_OPTIONS: Aggregate[] = ['sum', 'avg', 'count', 'countd', 'min', 'max', 'median']
const SHOW = [
  { value: 'normal', key: 'grid.dialog.showValue' },
  { value: 'percentOfRow', key: 'grid.dialog.showRow' },
  { value: 'percentOfColumn', key: 'grid.dialog.showCol' },
  { value: 'percentOfTotal', key: 'grid.dialog.showTotal' },
] as const satisfies readonly { value: ShowAs; key: string }[]

type Zone = 'rows' | 'columns'

interface Props {
  fields: QueryResult['columns']
  layout: PivotLayout
  onChange: (layout: PivotLayout) => void
}

/**
 * Pivot field layout: fields drag between the field list, Rows and Columns,
 * or are added from the select next to each zone (keyboard and screen readers).
 * Several row and column fields make a multi-level pivot.
 */
export function PivotBuilder({ fields, layout, onChange }: Props) {
  const { t } = useTranslation()
  const id = useId()
  const [over, setOver] = useState<Zone | 'fields' | null>(null)
  const used = new Set([...layout.rows, ...layout.columns])
  const free = fields.filter((f) => !used.has(f.name))

  const place = (name: string, to: Zone | 'fields') => {
    const rows = layout.rows.filter((n) => n !== name)
    const columns = layout.columns.filter((n) => n !== name)
    if (to === 'rows') rows.push(name)
    if (to === 'columns') columns.push(name)
    onChange({ ...layout, rows, columns })
  }

  const dropOn = (to: Zone | 'fields') => (e: React.DragEvent) => {
    e.preventDefault()
    setOver(null)
    const name = e.dataTransfer.getData('text/plain')
    if (name && fields.some((f) => f.name === name)) place(name, to)
  }
  const target = (to: Zone | 'fields') => ({
    onDragOver: (e: React.DragEvent) => {
      e.preventDefault()
      setOver(to)
    },
    onDragLeave: () => {
      setOver(null)
    },
    onDrop: dropOn(to),
  })

  const chip = (name: string, remove?: () => void) => (
    // Drag is a pointer shortcut; the Add to selects and remove buttons are the keyboard path.
    // eslint-disable-next-line jsx-a11y/no-static-element-interactions
    <span
      key={name}
      draggable
      onDragStart={(e) => {
        e.dataTransfer.setData('text/plain', name)
      }}
      className="inline-flex cursor-grab items-center gap-1 rounded-md border bg-background px-2 py-0.5 text-sm pointer-coarse:py-2"
      data-field={name}
    >
      {name}
      {!remove && (
        <DropdownMenu>
          <DropdownMenuTrigger asChild>
            <button
              type="button"
              className="rounded-sm p-0.5 hover:bg-muted pointer-coarse:-my-2 pointer-coarse:-mr-2 pointer-coarse:p-3"
              aria-label={t('grid.dialog.pivotMoveField', { name })}
            >
              <ChevronDown aria-hidden="true" className="size-3" />
            </button>
          </DropdownMenuTrigger>
          <DropdownMenuContent align="start">
            <DropdownMenuItem
              onSelect={() => {
                place(name, 'rows')
              }}
            >
              {t('grid.dialog.pivotAddTo', { zone: t('grid.dialog.pivotRows') })}
            </DropdownMenuItem>
            <DropdownMenuItem
              onSelect={() => {
                place(name, 'columns')
              }}
            >
              {t('grid.dialog.pivotAddTo', { zone: t('grid.dialog.pivotColumns') })}
            </DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
      )}
      {remove && (
        <button
          type="button"
          className="rounded-sm p-0.5 hover:bg-muted pointer-coarse:-my-2 pointer-coarse:-mr-2 pointer-coarse:p-3"
          aria-label={t('grid.dialog.pivotRemove', { name })}
          onClick={remove}
        >
          <X aria-hidden="true" className="size-3" />
        </button>
      )}
    </span>
  )

  const zone = (z: Zone, label: string, names: string[]) => (
    <div
      className={cn(
        'min-h-16 space-y-2 rounded-md border border-dashed p-2',
        over === z && 'bg-muted',
      )}
      role="group"
      aria-label={label}
      {...target(z)}
    >
      <p className="text-xs font-medium">{label}</p>
      <div className="flex flex-wrap gap-1">
        {names.length === 0 && (
          <span className="text-xs text-muted-foreground">{t('grid.dialog.pivotDropHint')}</span>
        )}
        {names.map((n) =>
          chip(n, () => {
            place(n, 'fields')
          }),
        )}
      </div>
      <NativeSelect
        aria-label={t('grid.dialog.pivotAddTo', { zone: label })}
        value=""
        onChange={(e) => {
          if (e.target.value) place(e.target.value, z)
        }}
      >
        <option value="">{t('grid.dialog.pivotAddTo', { zone: label })}</option>
        {fields
          .filter((f) => !names.includes(f.name))
          .map((f) => (
            <option key={f.name} value={f.name}>
              {f.name}
            </option>
          ))}
      </NativeSelect>
    </div>
  )

  const setValue = (i: number, patch: Partial<PivotValue>) => {
    onChange({
      ...layout,
      values: layout.values.map((v, j) => (j === i ? { ...v, ...patch } : v)),
    })
  }
  const numeric = fields.find((f) => isNumericType(f.type))?.name ?? fields[0]?.name ?? ''

  return (
    <div className="space-y-3">
      <div
        className={cn('space-y-1 rounded-md border p-2', over === 'fields' && 'bg-muted')}
        role="group"
        aria-label={t('grid.dialog.pivotFields')}
        {...target('fields')}
      >
        <p className="text-xs font-medium">{t('grid.dialog.pivotFields')}</p>
        <div className="flex flex-wrap gap-1">{free.map((f) => chip(f.name))}</div>
      </div>
      <div className="grid gap-2 sm:grid-cols-2">
        {zone('rows', t('grid.dialog.pivotRows'), layout.rows)}
        {zone('columns', t('grid.dialog.pivotColumns'), layout.columns)}
      </div>
      <div className="space-y-2" role="group" aria-label={t('grid.dialog.pivotValues')}>
        <p className="text-xs font-medium">{t('grid.dialog.pivotValues')}</p>
        {layout.values.map((v, i) => (
          <div key={i} className="flex flex-wrap items-center gap-2">
            <NativeSelect
              aria-label={`${t('grid.dialog.pivotValue')} ${String(i + 1)}`}
              value={v.fn}
              onChange={(e) => {
                setValue(i, { fn: e.target.value as Aggregate })
              }}
            >
              {AGG_OPTIONS.map((a) => (
                <option key={a} value={a}>
                  {t(`grid.agg.${a}`)}
                </option>
              ))}
            </NativeSelect>
            <NativeSelect
              aria-label={`${t('grid.dialog.column')} ${String(i + 1)}`}
              value={v.column}
              onChange={(e) => {
                setValue(i, { column: e.target.value })
              }}
            >
              {fields.map((f) => (
                <option key={f.name} value={f.name}>
                  {f.name}
                </option>
              ))}
            </NativeSelect>
            <NativeSelect
              aria-label={`${t('grid.dialog.show')} ${String(i + 1)}`}
              value={v.showAs}
              onChange={(e) => {
                setValue(i, { showAs: e.target.value as ShowAs })
              }}
            >
              {SHOW.map((s) => (
                <option key={s.value} value={s.value}>
                  {t(s.key)}
                </option>
              ))}
            </NativeSelect>
            <Button
              type="button"
              variant="ghost"
              size="icon"
              aria-label={t('grid.dialog.pivotRemove', {
                name: `${t('grid.dialog.pivotValue')} ${String(i + 1)}`,
              })}
              disabled={layout.values.length === 1}
              onClick={() => {
                onChange({ ...layout, values: layout.values.filter((_, j) => j !== i) })
              }}
            >
              <X aria-hidden="true" />
            </Button>
          </div>
        ))}
        <Button
          type="button"
          variant="outline"
          size="sm"
          id={`${id}-add`}
          onClick={() => {
            onChange({
              ...layout,
              values: [...layout.values, { column: numeric, fn: 'sum', showAs: 'normal' }],
            })
          }}
        >
          {t('grid.dialog.pivotAddValue')}
        </Button>
      </div>
    </div>
  )
}
