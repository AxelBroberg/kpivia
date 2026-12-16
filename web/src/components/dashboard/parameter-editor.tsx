// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useQuery } from '@tanstack/react-query'
import { Pencil, Plus, Trash2 } from 'lucide-react'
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

import type { DashboardParameter } from './parameters'

type Draft = Omit<DashboardParameter, 'id'> & { id?: string }

/** Lists the dashboard's what-if parameters and edits one at a time. */
export function ParameterEditorDialog({
  params,
  onAdd,
  onUpdate,
  onRemove,
  onClose,
}: {
  params: readonly DashboardParameter[]
  onAdd: (p: Omit<DashboardParameter, 'id'>) => void
  onUpdate: (p: DashboardParameter) => void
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
          <DialogTitle>{t('dashboards.editParameters')}</DialogTitle>
          <DialogDescription>{t('dashboards.parametersHint')}</DialogDescription>
        </DialogHeader>
        {draft ? (
          <ParameterForm
            draft={draft}
            taken={params.filter((p) => p.id !== draft.id).map((p) => p.key)}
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
            {params.length === 0 && (
              <p className="text-sm text-muted-foreground">{t('dashboards.noParameters')}</p>
            )}
            <ul className="grid gap-1">
              {params.map((p) => (
                <li key={p.id} className="flex items-center gap-1">
                  <span className="min-w-0 flex-1 truncate text-sm">
                    {p.label} <span className="text-muted-foreground">{p.key}</span>
                  </span>
                  <Button
                    variant="ghost"
                    size="icon-sm"
                    aria-label={t('dashboards.parameterEdit', { name: p.label })}
                    onClick={() => {
                      setDraft(p)
                    }}
                  >
                    <Pencil aria-hidden="true" />
                  </Button>
                  <Button
                    variant="ghost"
                    size="icon-sm"
                    aria-label={t('dashboards.parameterRemove', { name: p.label })}
                    onClick={() => {
                      onRemove(p.id)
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
                  setDraft({ label: '', key: '', default: 0 })
                }}
              >
                <Plus aria-hidden="true" />
                {t('dashboards.addParameter')}
              </Button>
              <Button onClick={onClose}>{t('dashboards.shareDone')}</Button>
            </DialogFooter>
          </>
        )}
      </DialogContent>
    </Dialog>
  )
}

const num = (v: string): number | undefined =>
  v.trim() === '' || !Number.isFinite(Number(v)) ? undefined : Number(v)

function ParameterForm({
  draft,
  taken,
  onSave,
  onCancel,
}: {
  draft: Draft
  taken: string[]
  onSave: (d: Draft) => void
  onCancel: () => void
}) {
  const { t } = useTranslation()
  const models = useQuery(modelsQueryOptions)
  const [p, setP] = useState<Draft>(draft)
  // Every parameter a model declares, as model.name.
  const declared = (models.data ?? []).flatMap((m) =>
    (m.model.parameters ?? []).map((x) => ({ key: `${m.model.name}.${x.name}`, x })),
  )
  const valid =
    p.label.trim() !== '' &&
    p.key !== '' &&
    !taken.includes(p.key) &&
    (p.min === undefined || p.max === undefined || p.min <= p.max) &&
    (p.min === undefined || p.default >= p.min) &&
    (p.max === undefined || p.default <= p.max) &&
    (p.step === undefined || p.step > 0)
  const field = (
    id: string,
    label: string,
    value: number | undefined,
    set: (n?: number) => void,
  ) => (
    <div className="grid gap-1">
      <Label htmlFor={id}>{label}</Label>
      <Input
        id={id}
        type="number"
        step="any"
        value={value ?? ''}
        onChange={(e) => {
          set(num(e.currentTarget.value))
        }}
      />
    </div>
  )
  return (
    <form
      className="grid gap-3"
      onSubmit={(e) => {
        e.preventDefault()
        if (valid) onSave({ ...p, label: p.label.trim() })
      }}
    >
      <div className="grid gap-1">
        <Label htmlFor="par-key">{t('dashboards.parameterKey')}</Label>
        <NativeSelect
          id="par-key"
          value={p.key}
          onChange={(e) => {
            const hit = declared.find((d) => d.key === e.currentTarget.value)
            setP({
              ...p,
              key: e.currentTarget.value,
              label: p.label !== '' ? p.label : (hit?.x.label ?? hit?.x.name ?? ''),
              default: hit?.x.default ?? p.default,
              min: hit?.x.min,
              max: hit?.x.max,
            })
          }}
        >
          <option value="">{t('dashboards.filterChoose')}</option>
          {declared.map((d) => (
            <option key={d.key} value={d.key} disabled={taken.includes(d.key)}>
              {d.key}
            </option>
          ))}
        </NativeSelect>
      </div>
      <div className="grid gap-1">
        <Label htmlFor="par-label">{t('dashboards.parameterLabel')}</Label>
        <Input
          id="par-label"
          value={p.label}
          maxLength={100}
          onChange={(e) => {
            setP({ ...p, label: e.currentTarget.value })
          }}
        />
      </div>
      <div className="grid grid-cols-2 gap-3">
        {field('par-default', t('dashboards.parameterDefault'), p.default, (n) => {
          setP({ ...p, default: n ?? 0 })
        })}
        {field('par-step', t('dashboards.parameterStep'), p.step, (n) => {
          setP({ ...p, step: n })
        })}
        {field('par-min', t('dashboards.parameterMin'), p.min, (n) => {
          setP({ ...p, min: n })
        })}
        {field('par-max', t('dashboards.parameterMax'), p.max, (n) => {
          setP({ ...p, max: n })
        })}
      </div>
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
