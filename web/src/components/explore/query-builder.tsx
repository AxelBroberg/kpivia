// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useMutation, useQuery } from '@tanstack/react-query'
import { Compass, Filter, Hash, Layers, Plus, Save, X } from 'lucide-react'
import { useId, useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { createQuestion } from '@/api/content'
import { modelsQueryOptions, runSemanticQuery } from '@/api/semantic'
import { QueryError } from '@/components/admin/common'
import { FormError } from '@/components/auth/fields'
import { EmptyState } from '@/components/shell/page'
import { Badge } from '@/components/ui/badge'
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
import { Skeleton } from '@/components/ui/skeleton'
import {
  ALL_GRAINS,
  type BuilderField,
  type BuilderState,
  MAX_LIMIT,
  arity,
  buildFields,
  drillInto,
  fromQuery,
  type SemanticQuery,
  isTemporal,
  opsFor,
  toQuery,
} from '@/lib/query-builder'
import { createTranslator } from '@/viz/i18n'
import { withModelFormats } from '@/viz/model-format'
import { ColumnNames, FormatPanel } from '@/components/format/format-panel'
import { ChartStylePanel, type ChartStyle } from '@/components/format/chart-style-panel'
import { TableStylePanel, type TableStyle } from '@/components/format/table-style-panel'
import { RulesEditor } from '@/components/format/rules-editor'
import type { ConditionalRule } from '@/viz/settings'
import type { FormatOptions } from '@/viz/format'
import { getVizPalette } from '@/viz/palette'
import { VIZ_TYPES } from '@/viz/registry'
import type { VizType } from '@/viz/settings'
import { Visualization } from '@/viz/Visualization'

import { FreshnessBadge } from './freshness-badge'
import { FreshnessRefresh } from './freshness-refresh'

type RunData = Awaited<ReturnType<typeof runSemanticQuery>>

export interface QueryBuilderProps {
  /** Start from this query (the document editor's stored query). */
  initial?: SemanticQuery
  /** Called with the query after every change; the Explore page does not need it. */
  onQueryChange?: (query: SemanticQuery | undefined) => void
  /** Hides "save as question" where the query is saved with a document instead. */
  hideSave?: boolean
}

/** The visual query builder: pick metrics, groupings and filters; the chart follows. */
export function QueryBuilder({ initial, onQueryChange, hideSave }: QueryBuilderProps = {}) {
  const { t } = useTranslation()
  const models = useQuery(modelsQueryOptions)
  const [state, setStateRaw] = useState<BuilderState>(() => fromQuery(initial))
  const [chartType, setChartType] = useState<VizType | ''>('')
  const [formats, setFormats] = useState<Record<string, FormatOptions>>({})
  const [labels, setLabels] = useState<Record<string, string>>({})
  const [style, setStyle] = useState<ChartStyle & TableStyle>({})
  const [rules, setRules] = useState<ConditionalRule[]>([])

  const fields = useMemo(() => buildFields(models.data ?? []), [models.data])
  const byRef = useMemo(() => new Map(fields.map((f) => [f.ref, f])), [fields])
  const query = useMemo(() => toQuery(state, byRef), [state, byRef])

  const result = useQuery({
    queryKey: ['semantic', 'run', query],
    queryFn: async ({ signal }) => {
      if (!query) throw new Error('no query')
      return withModelFormats(
        await runSemanticQuery(query, signal),
        (models.data ?? []).map((m) => m.model),
      )
    },
    enabled: query !== undefined,
    retry: false,
    staleTime: 30_000,
  })

  const setState = (next: BuilderState) => {
    setStateRaw(next)
    onQueryChange?.(toQuery(next, byRef))
  }
  const update = (patch: Partial<BuilderState>) => {
    setState({ ...state, ...patch })
  }

  if (models.isPending) return <Skeleton className="h-96 w-full" />
  if (models.isError) {
    return (
      <QueryError
        error={models.error}
        icon={Compass}
        title={t('builder.title')}
        permission="query.builder"
      />
    )
  }
  if (fields.length === 0) {
    return (
      <EmptyState icon={Layers} title={t('builder.noModelsTitle')}>
        {t('builder.noModelsBody')}
      </EmptyState>
    )
  }

  return (
    <div className="grid gap-6 lg:grid-cols-[22rem_minmax(0,1fr)]">
      <BuilderControls fields={fields} byRef={byRef} state={state} onChange={update} />

      <section aria-label={t('builder.results')} className="grid min-w-0 content-start gap-3">
        <ResultPane
          query={query}
          result={result}
          state={state}
          byRef={byRef}
          fields={fields}
          chartType={chartType}
          onChartType={setChartType}
          formats={formats}
          onFormats={setFormats}
          labels={labels}
          onLabels={setLabels}
          rules={rules}
          onRules={setRules}
          style={style}
          onStyle={setStyle}
          onDrill={setState}
          hideSave={hideSave}
        />
      </section>
    </div>
  )
}

/** The pickers for metrics, groupings, filters and sort; shared with the report designer. */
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
                    const op = opsFor(next.type).includes(f.op) ? f.op : 'eq'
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

/** The result of a builder query: summary, freshness, chart switch, format, drill and save. */
export function ResultPane({
  query,
  result,
  state,
  byRef,
  fields,
  chartType,
  onChartType,
  formats,
  onFormats,
  labels,
  onLabels,
  rules,
  onRules,
  style,
  onStyle,
  onDrill,
  hideSave,
}: {
  hideSave?: boolean
  query: ReturnType<typeof toQuery>
  result: { data?: RunData; error: unknown; isError: boolean; isPending: boolean }
  state: BuilderState
  byRef: ReadonlyMap<string, BuilderField>
  fields: readonly BuilderField[]
  chartType: VizType | ''
  onChartType: (t: VizType | '') => void
  formats: Record<string, FormatOptions>
  onFormats: (f: Record<string, FormatOptions>) => void
  labels: Record<string, string>
  onLabels: (l: Record<string, string>) => void
  rules: ConditionalRule[]
  onRules: (r: ConditionalRule[]) => void
  style: ChartStyle & TableStyle
  onStyle: (s: ChartStyle & TableStyle) => void
  onDrill: (next: BuilderState) => void
}) {
  const { t, i18n } = useTranslation()
  const vt = createTranslator(i18n.language)
  const palette = getVizPalette()
  const [showFormat, setShowFormat] = useState(false)
  if (!query) {
    return (
      <EmptyState icon={Layers} title={t('builder.emptyTitle')}>
        {t('builder.emptyBody')}
      </EmptyState>
    )
  }
  if (result.isError) return <FormError error={result.error} />
  if (result.isPending || !result.data) {
    return (
      <p role="status" className="text-sm text-muted-foreground">
        {t('builder.running')}
      </p>
    )
  }
  const data = result.data
  return (
    <div className="grid gap-3">
      <div className="flex flex-wrap items-center gap-2">
        <p role="status" className="flex items-center gap-2 text-sm text-muted-foreground">
          {t('sql.summary', { count: data.rowCount, ms: data.durationMs ?? 0 })}
          {data.cached && <Badge variant="secondary">{t('sql.cached')}</Badge>}
          <FreshnessBadge freshness={data.freshness} />
          <FreshnessRefresh freshness={data.freshness} />
          {data.truncated && <Badge variant="outline">{t('sql.truncated')}</Badge>}
        </p>
        <div className="ml-auto flex items-center gap-2">
          <Label htmlFor="builder-chart" className="sr-only">
            {t('builder.chartType')}
          </Label>
          <NativeSelect
            id="builder-chart"
            className="w-44"
            value={chartType}
            onChange={(e) => {
              onChartType(VIZ_TYPES.find((v) => v === e.target.value) ?? '')
            }}
          >
            <option value="">{t('builder.chartAuto')}</option>
            {VIZ_TYPES.map((v) => (
              <option key={v} value={v}>
                {vt(`viz.type.${v}` as Parameters<typeof vt>[0])}
              </option>
            ))}
          </NativeSelect>
          <Button
            variant="outline"
            aria-expanded={showFormat}
            onClick={() => {
              setShowFormat((v) => !v)
            }}
          >
            <Hash aria-hidden="true" />
            {t('format.open')}
          </Button>
          {!hideSave && (
            <SaveQuestion
              query={query}
              chartType={chartType}
              formats={formats}
              labels={labels}
              rules={rules}
              style={style}
              byRef={byRef}
            />
          )}
        </div>
      </div>
      <div className="rounded-lg border bg-card p-3">
        <Visualization
          result={data}
          type={chartType || undefined}
          settings={{ format: formats, labels, conditional: rules, ...style }}
          height={380}
        />
      </div>
      {showFormat && (
        <div className="grid gap-3 md:grid-cols-2" aria-label={t('format.title')} role="group">
          <div className="md:col-span-2">
            <ColumnNames columns={data.columns} labels={labels} onChange={onLabels} />
          </div>
          <div className="md:col-span-2">
            <ChartStylePanel
              columns={data.columns}
              palette={palette}
              style={style}
              onChange={(next) => {
                onStyle({ ...style, ...next })
              }}
            />
          </div>
          <div className="md:col-span-2">
            <TableStylePanel
              columns={data.columns}
              style={style}
              onChange={(next) => {
                onStyle({ ...style, ...next })
              }}
            />
          </div>
          <div className="md:col-span-2">
            <RulesEditor columns={data.columns} rules={rules} onChange={onRules} />
          </div>
          {data.columns.map((col, i) => (
            <FormatPanel
              key={col.name}
              column={col}
              sample={data.data[i] ?? []}
              value={formats[col.name]}
              locale={i18n.language}
              onChange={(next) => {
                const rest = Object.fromEntries(
                  Object.entries(formats).filter(([k]) => k !== col.name),
                )
                onFormats(next ? { ...rest, [col.name]: next } : rest)
              }}
            />
          ))}
        </div>
      )}
      <DrillIn state={state} fields={fields} byRef={byRef} data={data} onDrill={onDrill} />
    </div>
  )
}

function DrillIn({
  state,
  fields,
  byRef,
  data,
  onDrill,
}: {
  state: BuilderState
  fields: readonly BuilderField[]
  byRef: ReadonlyMap<string, BuilderField>
  data: RunData
  onDrill: (next: BuilderState) => void
}) {
  const { t } = useTranslation()
  const [value, setValue] = useState('')
  const [dimension, setDimension] = useState('')
  const first = state.dimensions[0]
  // A bucketed time value is not a raw column value, so it cannot be filtered on directly.
  if (!first || first.grain) return null
  const firstField = byRef.get(first.field)
  const values = [...new Set((data.data[0] ?? []).map((v) => (v === null ? '' : String(v))))]
    .filter((v) => v !== '')
    .slice(0, 100)
  const nexts = fields.filter(
    (f) => f.kind === 'dimension' && !state.dimensions.some((d) => d.field === f.ref),
  )
  if (values.length === 0 || nexts.length === 0 || !firstField) return null
  const chosen = value === '' ? (values[0] ?? '') : value
  const next = byRef.get(dimension === '' ? (nexts[0]?.ref ?? '') : dimension)
  return (
    <form
      className="flex flex-wrap items-end gap-2 rounded-lg border p-3"
      onSubmit={(e) => {
        e.preventDefault()
        if (!next) return
        const grain = isTemporal(next)
          ? (next.grains.find((g) => g === 'day') ?? next.grains[0])
          : undefined
        onDrill(drillInto(state, chosen, grain ? { field: next.ref, grain } : { field: next.ref }))
        setValue('')
        setDimension('')
      }}
    >
      <div className="grid gap-1">
        <Label htmlFor="drill-value">{t('builder.drillValue', { name: firstField.label })}</Label>
        <NativeSelect
          id="drill-value"
          value={chosen}
          onChange={(e) => {
            setValue(e.target.value)
          }}
        >
          {values.map((v) => (
            <option key={v} value={v}>
              {v}
            </option>
          ))}
        </NativeSelect>
      </div>
      <div className="grid gap-1">
        <Label htmlFor="drill-by">{t('builder.drillBy')}</Label>
        <NativeSelect
          id="drill-by"
          value={next?.ref ?? ''}
          onChange={(e) => {
            setDimension(e.target.value)
          }}
        >
          {nexts.map((f) => (
            <option key={f.ref} value={f.ref}>
              {f.label}
            </option>
          ))}
        </NativeSelect>
      </div>
      <Button type="submit" variant="outline">
        <Plus aria-hidden="true" />
        {t('builder.drill')}
      </Button>
    </form>
  )
}

function SaveQuestion({
  query,
  chartType,
  formats,
  labels,
  rules,
  style,
  byRef,
}: {
  query: NonNullable<ReturnType<typeof toQuery>>
  chartType: VizType | ''
  formats: Record<string, FormatOptions>
  labels: Record<string, string>
  rules: ConditionalRule[]
  style: ChartStyle & TableStyle
  byRef: ReadonlyMap<string, BuilderField>
}) {
  const { t } = useTranslation()
  const models = useQuery(modelsQueryOptions)
  const [open, setOpen] = useState(false)
  const [name, setName] = useState('')
  const modelName = byRef.get(query.measures?.[0] ?? query.dimensions?.[0]?.field ?? '')?.model
  const modelId = models.data?.find((m) => m.model.name === modelName)?.id
  const save = useMutation({
    mutationFn: () => {
      if (!modelId) throw new Error('no model')
      return createQuestion(name.trim(), {
        kind: 'semantic',
        modelId,
        query,
        visualisation: {
          ...(chartType ? { type: chartType } : {}),
          ...(Object.keys(formats).length ||
          Object.keys(labels).length ||
          rules.length ||
          Object.keys(style).length
            ? { settings: { format: formats, labels, conditional: rules, ...style } }
            : {}),
        },
      })
    },
    onSuccess: () => {
      toast.success(t('builder.saved'))
      setOpen(false)
      setName('')
    },
  })
  return (
    <>
      <Button
        variant="outline"
        onClick={() => {
          setOpen(true)
        }}
        disabled={!modelId}
      >
        <Save aria-hidden="true" />
        {t('builder.save')}
      </Button>
      <Dialog open={open} onOpenChange={setOpen}>
        <DialogContent>
          <form
            onSubmit={(e) => {
              e.preventDefault()
              if (name.trim()) save.mutate()
            }}
            className="grid gap-4"
          >
            <DialogHeader>
              <DialogTitle>{t('builder.saveTitle')}</DialogTitle>
              <DialogDescription>{t('builder.saveBody')}</DialogDescription>
            </DialogHeader>
            <div className="grid gap-2">
              <Label htmlFor="question-name">{t('builder.questionName')}</Label>
              <Input
                id="question-name"
                value={name}
                maxLength={200}
                onChange={(e) => {
                  setName(e.target.value)
                }}
              />
            </div>
            <FormError error={save.error} />
            <DialogFooter>
              <Button type="submit" disabled={!name.trim() || save.isPending}>
                {t('builder.save')}
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>
    </>
  )
}
