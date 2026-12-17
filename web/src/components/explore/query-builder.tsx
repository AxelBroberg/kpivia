// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { Filter, X } from 'lucide-react'
import { useId } from 'react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { NativeSelect } from '@/components/ui/native-select'
import {
  ALL_GRAINS,
  type BuilderField,
  type FilterOp,
  type BuilderState,
  MAX_LIMIT,
  arity,
  isTemporal,
  opsFor,
} from '@/lib/query-builder'
export function BuilderControls({
  fields,
  byRef,
  state,
  onChange,
}: {
  fields: readonly BuilderField[]
  byRef: ReadonlyMap<string, BuilderField>
  state: BuilderState
  onChange: (patch: Partial<BuilderState>) => void
}) {
  const { t } = useTranslation()
  return (
    <div className="grid content-start gap-5" role="group" aria-label={t('builder.controls')}>
      <MeasurePicker
        fields={fields}
        selected={state.measures}
        onChange={(measures) => {
          onChange({ measures })
        }}
      />
      <GroupByPicker
        fields={fields}
        byRef={byRef}
        selected={state.dimensions}
        onChange={(dimensions) => {
          onChange({ dimensions })
        }}
      />
      <FilterEditor fields={fields} byRef={byRef} state={state} onChange={onChange} />
      <SortAndLimit fields={byRef} state={state} onChange={onChange} />
    </div>
  )
}

function Section({ title, children }: { title: string; children: React.ReactNode }) {
  return (
    <fieldset className="grid gap-2 rounded-lg border p-3">
      <legend className="px-1 text-sm font-medium">{title}</legend>
      {children}
    </fieldset>
  )
}

function groupByModel(fields: readonly BuilderField[]) {
  const groups = new Map<string, { label: string; fields: BuilderField[] }>()
  for (const f of fields) {
    const g = groups.get(f.model) ?? { label: f.modelLabel, fields: [] }
    g.fields.push(f)
    groups.set(f.model, g)
  }
  return [...groups.values()]
}

function MeasurePicker({
  fields,
  selected,
  onChange,
}: {
  fields: readonly BuilderField[]
  selected: string[]
  onChange: (next: string[]) => void
}) {
  const { t } = useTranslation()
  const groups = groupByModel(fields.filter((f) => f.kind === 'measure'))
  return (
    <Section title={t('builder.measures')}>
      {groups.length === 0 && (
        <p className="text-sm text-muted-foreground">{t('builder.noMeasures')}</p>
      )}
      {groups.map((g) => (
        <div key={g.label} className="grid gap-1">
          <p className="text-xs font-medium text-muted-foreground">{g.label}</p>
          {g.fields.map((f) => (
            <label key={f.ref} className="flex items-center gap-2 text-sm">
              <input
                type="checkbox"
                className="size-4 accent-primary"
                checked={selected.includes(f.ref)}
                onChange={(e) => {
                  onChange(
                    e.target.checked ? [...selected, f.ref] : selected.filter((r) => r !== f.ref),
                  )
                }}
              />
              {f.label}
            </label>
          ))}
        </div>
      ))}
    </Section>
  )
}

function GroupByPicker({
  fields,
  byRef,
  selected,
  onChange,
}: {
  fields: readonly BuilderField[]
  byRef: ReadonlyMap<string, BuilderField>
  selected: BuilderState['dimensions']
  onChange: (next: BuilderState['dimensions']) => void
}) {
  const { t } = useTranslation()
  const id = useId()
  const available = fields.filter(
    (f) => f.kind === 'dimension' && !selected.some((d) => d.field === f.ref),
  )
  return (
    <Section title={t('builder.groupBy')}>
      <ul className="grid gap-2">
        {selected.map((d, i) => {
          const f = byRef.get(d.field)
          if (!f) return null
          return (
            <li key={d.field} className="flex items-center gap-2">
              <span className="min-w-0 flex-1 truncate text-sm">
                {f.label}
                <span className="ml-1 text-xs text-muted-foreground">{f.modelLabel}</span>
              </span>
              {isTemporal(f) && (
                <NativeSelect
                  aria-label={t('builder.grainOf', { name: f.label })}
                  className="w-28"
                  value={d.grain ?? ''}
                  onChange={(e) => {
                    const grain = ALL_GRAINS.find((g) => g === e.target.value)
                    onChange(selected.map((x, j) => (j === i ? { field: x.field, grain } : x)))
                  }}
                >
                  <option value="">{t('builder.rawValue')}</option>
                  {f.grains.map((g) => (
                    <option key={g} value={g}>
                      {t(`builder.grain.${g}`)}
                    </option>
                  ))}
                </NativeSelect>
              )}
              <Button
                variant="ghost"
                size="icon-sm"
                onClick={() => {
                  onChange(selected.filter((_, j) => j !== i))
                }}
              >
                <X aria-hidden="true" />
                <span className="sr-only">{t('builder.remove', { name: f.label })}</span>
              </Button>
            </li>
          )
        })}
      </ul>
      {available.length > 0 && (
        <div className="grid gap-1">
          <Label htmlFor={id} className="sr-only">
            {t('builder.addGrouping')}
          </Label>
          <NativeSelect
            id={id}
            value=""
            onChange={(e) => {
              const f = byRef.get(e.target.value)
              if (!f) return
              // Dates are grouped by month by default, which is what charts want.
              const grain = isTemporal(f)
                ? (f.grains.find((g) => g === 'month') ?? f.grains[0])
                : undefined
              onChange([...selected, grain ? { field: f.ref, grain } : { field: f.ref }])
            }}
          >
            <option value="">{t('builder.addGrouping')}</option>
            {groupByModel(available).map((g) => (
              <optgroup key={g.label} label={g.label}>
                {g.fields.map((f) => (
                  <option key={f.ref} value={f.ref}>
                    {f.label}
                  </option>
                ))}
              </optgroup>
            ))}
          </NativeSelect>
        </div>
      )}
    </Section>
  )
}

function FilterEditor({
  fields,
  byRef,
  state,
  onChange,
}: {
  fields: readonly BuilderField[]
  byRef: ReadonlyMap<string, BuilderField>
  state: BuilderState
  onChange: (patch: Partial<BuilderState>) => void
}) {
  const { t } = useTranslation()
  const setFilter = (id: string, patch: Partial<BuilderState['filters'][number]>) => {
    onChange({ filters: state.filters.map((f) => (f.id === id ? { ...f, ...patch } : f)) })
  }
  const first = fields.find((f) => f.kind === 'dimension') ?? fields[0]
  return (
    <Section title={t('builder.filters')}>
      <ul className="grid gap-3">
        {state.filters.map((f) => {
          const field = byRef.get(f.field)
          if (!field) return null
          const ops = opsFor(field.type)
          return (
            <li key={f.id} className="grid gap-1.5 rounded-md bg-muted/40 p-2">
              <div className="flex gap-2">
                <NativeSelect
                  aria-label={t('builder.filterField')}
                  value={f.field}
                  onChange={(e) => {
                    const next = byRef.get(e.target.value)
                    if (!next) return
                    const op = (opsFor(next.type) as FilterOp[]).includes(f.op) ? f.op : 'eq'
                    setFilter(f.id, { field: next.ref, op, value: '' })
                  }}
                >
                  {groupByModel(fields).map((g) => (
                    <optgroup key={g.label} label={g.label}>
                      {g.fields.map((x) => (
                        <option key={x.ref} value={x.ref}>
                          {x.label}
                        </option>
                      ))}
                    </optgroup>
                  ))}
                </NativeSelect>
                <Button
                  variant="ghost"
                  size="icon-sm"
                  onClick={() => {
                    onChange({ filters: state.filters.filter((x) => x.id !== f.id) })
                  }}
                >
                  <X aria-hidden="true" />
                  <span className="sr-only">
                    {t('builder.removeFilter', { name: field.label })}
                  </span>
                </Button>
              </div>
              <div className="flex gap-2">
                <NativeSelect
                  aria-label={t('builder.filterOperator', { name: field.label })}
                  className="w-40"
                  value={f.op}
                  onChange={(e) => {
                    const op = ops.find((o) => o === e.target.value)
                    if (op) setFilter(f.id, { op })
                  }}
                >
                  {ops.map((op) => (
                    <option key={op} value={op}>
                      {t(`builder.op.${op}`)}
                    </option>
                  ))}
                </NativeSelect>
                {arity(f.op) !== 'none' && (
                  <Input
                    aria-label={t('builder.filterValue', { name: field.label })}
                    placeholder={
                      arity(f.op) === 'many' || arity(f.op) === 'two'
                        ? t('builder.valuesHint')
                        : t('builder.valueHint')
                    }
                    value={f.value}
                    onChange={(e) => {
                      setFilter(f.id, { value: e.target.value })
                    }}
                  />
                )}
              </div>
            </li>
          )
        })}
      </ul>
      <Button
        variant="outline"
        size="sm"
        className="w-fit"
        disabled={!first}
        onClick={() => {
          if (!first) return
          onChange({
            filters: [
              ...state.filters,
              { id: crypto.randomUUID(), field: first.ref, op: 'eq', value: '' },
            ],
          })
        }}
      >
        <Filter aria-hidden="true" />
        {t('builder.addFilter')}
      </Button>
    </Section>
  )
}

function SortAndLimit({
  fields,
  state,
  onChange,
}: {
  fields: ReadonlyMap<string, BuilderField>
  state: BuilderState
  onChange: (patch: Partial<BuilderState>) => void
}) {
  const { t } = useTranslation()
  const sortable = [
    ...state.measures.map((ref) => ({ ref, grain: undefined })),
    ...state.dimensions.map((d) => ({ ref: d.field, grain: d.grain })),
  ]
  const keyOf = (s: { ref: string; grain?: string }) => `${s.ref}|${s.grain ?? ''}`
  const value = state.sort ? keyOf({ ref: state.sort.field, grain: state.sort.grain }) : ''
  return (
    <Section title={t('builder.sortAndLimit')}>
      <div className="flex gap-2">
        <NativeSelect
          aria-label={t('builder.sortBy')}
          value={value}
          onChange={(e) => {
            const found = sortable.find((s) => keyOf(s) === e.target.value)
            onChange({
              sort: found
                ? {
                    field: found.ref,
                    grain: found.grain,
                    desc: state.sort?.desc ?? found.grain === undefined,
                  }
                : undefined,
            })
          }}
        >
          <option value="">{t('builder.noSort')}</option>
          {sortable.map((s) => (
            <option key={keyOf(s)} value={keyOf(s)}>
              {fields.get(s.ref)?.label ?? s.ref}
            </option>
          ))}
        </NativeSelect>
        <NativeSelect
          aria-label={t('builder.sortDirection')}
          className="w-36"
          disabled={!state.sort}
          value={state.sort?.desc ? 'desc' : 'asc'}
          onChange={(e) => {
            if (state.sort) onChange({ sort: { ...state.sort, desc: e.target.value === 'desc' } })
          }}
        >
          <option value="desc">{t('builder.descending')}</option>
          <option value="asc">{t('builder.ascending')}</option>
        </NativeSelect>
      </div>
      <div className="grid gap-1">
        <Label htmlFor="builder-limit">{t('builder.limit')}</Label>
        <Input
          id="builder-limit"
          type="number"
          min={1}
          max={MAX_LIMIT}
          value={state.limit}
          onChange={(e) => {
            onChange({ limit: Number(e.target.value) })
          }}
        />
      </div>
    </Section>
  )
}
