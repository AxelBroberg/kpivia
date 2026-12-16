// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useQuery } from '@tanstack/react-query'
import { Pencil, Plus, Trash2, X } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { modelsQueryOptions } from '@/api/semantic'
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
import { Label } from '@/components/ui/label'
import { NativeSelect } from '@/components/ui/native-select'

import {
  type DashboardFilter,
  FILTER_OPS,
  FILTER_TYPES,
  type FilterOp,
  type FilterType,
} from './filters'
import type { DashboardFilterDef } from './model'

type Draft = Omit<DashboardFilterDef, 'id'> & { id?: string }

const opKey = (op: FilterOp) =>
  `dashboards.filterOp${op.charAt(0).toUpperCase()}${op.slice(1)}` as 'dashboards.filterOpEq'
const typeKey = (type: FilterType) =>
  `dashboards.filterType${type.charAt(0).toUpperCase()}${type.slice(1)}` as 'dashboards.filterTypeText'

/** Lists the dashboard's filters and edits one at a time. */
export function FilterEditorDialog({
  filters,
  onAdd,
  onUpdate,
  onRemove,
  onClose,
}: {
  filters: readonly DashboardFilter[]
  onAdd: (f: Omit<DashboardFilterDef, 'id'>) => void
  onUpdate: (f: DashboardFilterDef) => void
  onRemove: (id: string) => void
  onClose: () => void
}) {
  const { t } = useTranslation()
  const [draft, setDraft] = useState<Draft>()

  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) onClose()
      }}
    >
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{t('dashboards.editFilters')}</DialogTitle>
          <DialogDescription>{t('dashboards.filterMappingsHint')}</DialogDescription>
        </DialogHeader>
        {draft ? (
          <FilterForm
            draft={draft}
            onCancel={() => {
              setDraft(undefined)
            }}
            onSave={(d) => {
              if (d.id) onUpdate({ ...d, id: d.id })
              else onAdd(d)
              setDraft(undefined)
            }}
          />
        ) : (
          <>
            {filters.length === 0 && (
              <p className="text-sm text-muted-foreground">{t('dashboards.noFilters')}</p>
            )}
            <ul className="grid gap-1">
              {filters.map((f) => (
                <li key={f.id} className="flex items-center gap-1">
                  <span className="min-w-0 flex-1 truncate text-sm">
                    {f.label} <span className="text-muted-foreground">{t(opKey(f.op))}</span>
                  </span>
                  <Button
                    variant="ghost"
                    size="icon-sm"
                    aria-label={t('dashboards.filterEdit', { name: f.label })}
                    onClick={() => {
                      setDraft(f)
                    }}
                  >
                    <Pencil aria-hidden="true" />
                  </Button>
                  <Button
                    variant="ghost"
                    size="icon-sm"
                    aria-label={t('dashboards.filterRemove', { name: f.label })}
                    onClick={() => {
                      onRemove(f.id)
                    }}
                  >
                    <Trash2 aria-hidden="true" />
                  </Button>
                </li>
              ))}
            </ul>
            <DialogFooter>
              <Button
                variant="outline"
                onClick={() => {
                  setDraft({ label: '', type: 'text', op: 'eq', mappings: [] })
                }}
              >
                <Plus aria-hidden="true" />
                {t('dashboards.addFilter')}
              </Button>
              <Button onClick={onClose}>{t('dashboards.shareDone')}</Button>
            </DialogFooter>
          </>
        )}
      </DialogContent>
    </Dialog>
  )
}

function FilterForm({
  draft,
  onSave,
  onCancel,
}: {
  draft: Draft
  onSave: (d: Draft) => void
  onCancel: () => void
}) {
  const { t } = useTranslation()
  const models = useQuery(modelsQueryOptions)
  const [f, setF] = useState<Draft>(draft)
  const fieldsOf = (modelId: string) => {
    const m = models.data?.find((x) => x.id === modelId)
    return (m?.model.dimensions ?? []).map((d) => `${m?.model.name ?? ''}.${d.name}`)
  }
  const valid = f.label.trim() !== '' && f.mappings.every((m) => m.modelId !== '' && m.field !== '')

  return (
    <form
      className="grid gap-3"
      onSubmit={(e) => {
        e.preventDefault()
        if (valid) onSave({ ...f, label: f.label.trim() })
      }}
    >
      <div className="grid gap-1">
        <Label htmlFor="flt-label">{t('dashboards.filterLabel')}</Label>
        <Input
          id="flt-label"
          value={f.label}
          maxLength={100}
          onChange={(e) => {
            setF({ ...f, label: e.currentTarget.value })
          }}
        />
      </div>
      <div className="grid grid-cols-2 gap-3">
        <div className="grid gap-1">
          <Label htmlFor="flt-type">{t('dashboards.filterType')}</Label>
          <NativeSelect
            id="flt-type"
            value={f.type}
            onChange={(e) => {
              const type = e.currentTarget.value as FilterType
              const op = FILTER_OPS[type].includes(f.op) ? f.op : FILTER_OPS[type][0]
              setF({ ...f, type, op: op ?? 'eq' })
            }}
          >
            {FILTER_TYPES.map((x) => (
              <option key={x} value={x}>
                {t(typeKey(x))}
              </option>
            ))}
          </NativeSelect>
        </div>
        <div className="grid gap-1">
          <Label htmlFor="flt-op">{t('dashboards.filterOp')}</Label>
          <NativeSelect
            id="flt-op"
            value={f.op}
            onChange={(e) => {
              setF({ ...f, op: e.currentTarget.value as FilterOp })
            }}
          >
            {FILTER_OPS[f.type].map((x) => (
              <option key={x} value={x}>
                {t(opKey(x))}
              </option>
            ))}
          </NativeSelect>
        </div>
      </div>
      <fieldset className="grid gap-2">
        <legend className="mb-1 text-sm font-medium">{t('dashboards.filterMappings')}</legend>
        {f.mappings.map((m, i) => (
          <div key={m.modelId + String(i)} className="flex items-end gap-2">
            <div className="grid flex-1 gap-1">
              <Label htmlFor={`flt-model-${String(i)}`} className="text-xs">
                {t('dashboards.filterModel')}
              </Label>
              <NativeSelect
                id={`flt-model-${String(i)}`}
                value={m.modelId}
                onChange={(e) => {
                  const mappings = f.mappings.map((x, j) =>
                    j === i ? { modelId: e.currentTarget.value, field: '' } : x,
                  )
                  setF({ ...f, mappings })
                }}
              >
                <option value="">{t('dashboards.filterChoose')}</option>
                {(models.data ?? [])
                  .filter((x) => x.id === m.modelId || !f.mappings.some((y) => y.modelId === x.id))
                  .map((x) => (
                    <option key={x.id} value={x.id}>
                      {x.model.label ?? x.model.name}
                    </option>
                  ))}
              </NativeSelect>
            </div>
            <div className="grid flex-1 gap-1">
              <Label htmlFor={`flt-field-${String(i)}`} className="text-xs">
                {t('dashboards.filterField')}
              </Label>
              <NativeSelect
                id={`flt-field-${String(i)}`}
                value={m.field}
                disabled={m.modelId === ''}
                onChange={(e) => {
                  const mappings = f.mappings.map((x, j) =>
                    j === i ? { ...x, field: e.currentTarget.value } : x,
                  )
                  setF({ ...f, mappings })
                }}
              >
                <option value="">{t('dashboards.filterChoose')}</option>
                {fieldsOf(m.modelId).map((x) => (
                  <option key={x} value={x}>
                    {x}
                  </option>
                ))}
              </NativeSelect>
            </div>
            <Button
              type="button"
              variant="ghost"
              size="icon-sm"
              aria-label={t('dashboards.removeMapping')}
              onClick={() => {
                setF({ ...f, mappings: f.mappings.filter((_, j) => j !== i) })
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
          className="w-fit"
          onClick={() => {
            setF({ ...f, mappings: [...f.mappings, { modelId: '', field: '' }] })
          }}
        >
          <Plus aria-hidden="true" />
          {t('dashboards.addMapping')}
        </Button>
      </fieldset>
      <DialogFooter>
        <Button type="button" variant="outline" onClick={onCancel}>
          {t('dashboards.cancel')}
        </Button>
        <Button type="submit" disabled={!valid}>
          {t('dashboards.filterSave')}
        </Button>
      </DialogFooter>
    </form>
  )
}
